package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/crawler"
	"unblo-service/internal/db"
	"unblo-service/internal/grpckit"
	"unblo-service/internal/keywords"
	"unblo-service/internal/llm"
	"unblo-service/internal/publisher"
	"unblo-service/internal/qc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type StepFunc func(context.Context, db.Job) error

type Step struct {
	StepFunc   StepFunc
	NextStatus string
}

type Deps struct {
	Pool      *pgxpool.Pool
	Queries   *db.Queries
	Config    *config.Config
	Crawler   crawler.SiteCrawler
	LLM       llm.LLM
	Embedder  llm.Embedder
	Keywords  keywords.KeywordSource
	QC        *qc.Checker
	Publisher publisher.Publisher
}

type Worker struct {
	pool          *pgxpool.Pool
	queries       *db.Queries
	cfg           *config.Config
	crawler       crawler.SiteCrawler
	llm           llm.LLM
	embedder      llm.Embedder
	keywords      keywords.KeywordSource
	qc            *qc.Checker
	publisher     publisher.Publisher
	transitionMap map[string]Step
}

func New(deps Deps) *Worker {
	w := &Worker{
		pool:      deps.Pool,
		queries:   deps.Queries,
		cfg:       deps.Config,
		crawler:   deps.Crawler,
		llm:       deps.LLM,
		embedder:  deps.Embedder,
		keywords:  deps.Keywords,
		qc:        deps.QC,
		publisher: deps.Publisher,
	}

	w.transitionMap = map[string]Step{
		"pending": {
			StepFunc:   w.stepPending,
			NextStatus: "crawling",
		},
		"crawling": {
			StepFunc:   w.stepCrawling,
			NextStatus: "collecting_keywords",
		},
		"collecting_keywords": {
			StepFunc:   w.stepCollectingKeywords,
			NextStatus: "planning",
		},
		"planning": {
			StepFunc:   w.stepPlanning,
			NextStatus: "generating",
		},
		"generating": {
			StepFunc:   w.stepGenerating,
			NextStatus: "done",
		},
	}

	return w
}

func (w *Worker) Run(ctx context.Context, workerID int) {
	slog.Info("worker started", "worker_id", workerID)
	defer slog.Info("worker stopped", "worker_id", workerID)

	for {
		if ctx.Err() != nil {
			return
		}

		processed, err := w.processOnce(ctx)
		if err != nil {
			slog.Error("worker loop error", "worker_id", workerID, "error", err)
			if err := sleepCtx(ctx, w.cfg.Worker.BaseCheckDelay); err != nil {
				return
			}
			continue
		}

		if !processed {
			if err := sleepCtx(ctx, w.cfg.Worker.BaseCheckDelay); err != nil {
				return
			}
		}
	}
}

func (w *Worker) processOnce(ctx context.Context) (bool, error) {
	lockedUntil := pgtype.Timestamptz{
		Time:  time.Now().Add(w.cfg.Worker.LockDuration),
		Valid: true,
	}

	job, err := w.queries.ClaimJob(ctx, lockedUntil)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}

	val, ok := w.transitionMap[job.Status]
	if !ok {
		failErr := w.queries.FailJobImmediately(ctx, db.FailJobImmediatelyParams{
			ID:        job.ID,
			LastError: pgtype.Text{String: "unknown status: " + job.Status, Valid: true},
		})
		if failErr != nil {
			slog.Error("failed to record unknown status", "job_id", job.ID, "status", job.Status, "error", failErr)
		}
		return true, nil
	}

	// Renew lease periodically AND watch for external cancellation (`POST /jobs/{id}/cancel`).
	stepCtx, stopWatcher, wasCancelled := w.startLeaseAndCancelWatcher(ctx, job.ID)
	stepCtx = llm.WithCallMeta(stepCtx, job.ID, nil)
	stepCtx = grpckit.WithRequestID(stepCtx, fmt.Sprintf("job-%d-%s", job.ID, job.Status))

	stepErr := val.StepFunc(stepCtx, job)
	stopWatcher()

	// If job was cancelled externally while running, exit cleanly without overwriting 'cancelled'.
	if wasCancelled() {
		slog.Info("job aborted due to user cancellation", "job_id", job.ID, "step", job.Status)
		relCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = w.queries.ReleaseJobLock(relCtx, job.ID)
		cancel()
		return true, nil
	}

	if stepErr != nil {
		if errors.Is(stepErr, context.Canceled) && ctx.Err() != nil {
			// Release lock promptly on graceful worker shutdown.
			relCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = w.queries.ReleaseJobLock(relCtx, job.ID)
			cancel()
			return false, nil
		}

		slog.Error("job step failed", "job_id", job.ID, "status", job.Status, "error", stepErr)
		w.logEvent(ctx, job.ID, nil, "step_failed", stepErr.Error(), map[string]any{"step": job.Status})

		if llm.IsPermanent(stepErr) {
			failErr := w.queries.FailJobImmediately(ctx, db.FailJobImmediatelyParams{
				ID:        job.ID,
				LastError: pgtype.Text{String: stepErr.Error(), Valid: true},
			})
			if failErr != nil {
				slog.Error("failed to mark permanent job failure", "job_id", job.ID, "error", failErr)
			}
			return true, nil
		}

		failErr := w.queries.FailJobAttempt(ctx, db.FailJobAttemptParams{
			ID:          job.ID,
			LastError:   stepErr.Error(),
			MaxAttempts: int32(w.cfg.Worker.MaxTries),
		})
		if failErr != nil {
			slog.Error("failed to record job failure", "job_id", job.ID, "error", failErr)
		}
		return true, nil
	}

	nextStatus := val.NextStatus
	if job.Status == "planning" && job.RequireApproval {
		nextStatus = "awaiting_approval"
	}

	if err := w.queries.UpdateJobStatus(ctx, db.UpdateJobStatusParams{
		ID:     job.ID,
		Status: nextStatus,
	}); err != nil {
		return true, err
	}

	w.logEvent(ctx, job.ID, nil, "status_changed", "Этап завершён: "+job.Status+" → "+nextStatus, map[string]any{
		"from": job.Status,
		"to":   nextStatus,
	})
	slog.Info("job step completed", "job_id", job.ID, "from", job.Status, "to", nextStatus)
	return true, nil
}

func (w *Worker) startLeaseAndCancelWatcher(parent context.Context, jobID int64) (context.Context, func(), func() bool) {
	stepCtx, cancelStep := context.WithCancel(parent)
	watchCtx, cancelWatch := context.WithCancel(context.Background())

	var cancelled atomic.Bool
	done := make(chan struct{})

	renewInterval := w.cfg.Worker.LeaseRenewInterval
	if renewInterval <= 0 {
		renewInterval = time.Minute
	}
	const cancelPollInterval = 3 * time.Second

	go func() {
		defer close(done)
		renewTicker := time.NewTicker(renewInterval)
		cancelTicker := time.NewTicker(cancelPollInterval)
		defer renewTicker.Stop()
		defer cancelTicker.Stop()

		for {
			select {
			case <-watchCtx.Done():
				return
			case <-cancelTicker.C:
				checkCtx, c := context.WithTimeout(watchCtx, 2*time.Second)
				status, err := w.queries.GetJobStatus(checkCtx, jobID)
				c()
				if err == nil && status == "cancelled" {
					cancelled.Store(true)
					cancelStep()
					return
				}
			case <-renewTicker.C:
				nextLock := pgtype.Timestamptz{
					Time:  time.Now().Add(w.cfg.Worker.LockDuration),
					Valid: true,
				}
				extCtx, c := context.WithTimeout(watchCtx, 3*time.Second)
				err := w.queries.ExtendJobLock(extCtx, db.ExtendJobLockParams{
					ID:          jobID,
					LockedUntil: nextLock,
				})
				c()
				if err != nil && watchCtx.Err() == nil {
					slog.Warn("failed to extend job lease", "job_id", jobID, "error", err)
				}
			}
		}
	}()

	stop := func() {
		cancelWatch()
		cancelStep()
		<-done
	}

	return stepCtx, stop, cancelled.Load
}

func (w *Worker) stepPending(ctx context.Context, job db.Job) error {
	slog.Info("starting job pipeline", "job_id", job.ID, "site_id", job.SiteID, "articles_count", job.ArticlesCount)
	w.logEvent(ctx, job.ID, nil, "job_started", "Воркер взял задание в работу", map[string]any{
		"articles_count":   job.ArticlesCount,
		"require_approval": job.RequireApproval,
	})
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
