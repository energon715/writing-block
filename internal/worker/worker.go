package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"writing-block/internal/config"
	"writing-block/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type StepFunc func(context.Context, db.Job) error

type Step struct {
	StepFunc   StepFunc
	NextStatus string
}

type Worker struct {
	pool          *pgxpool.Pool
	queries       *db.Queries
	config        config.Worker
	transitionMap map[string]Step
}

func New(pool *pgxpool.Pool, queries *db.Queries, cfg config.Worker) *Worker {
	w := &Worker{
		pool:    pool,
		queries: queries,
		config:  cfg,
	}

	w.transitionMap = map[string]Step{
		"pending": {
			StepFunc:   w.stepStub,
			NextStatus: "crawling",
		},
		"crawling": {
			StepFunc:   w.stepStub,
			NextStatus: "collecting_keywords",
		},
		"collecting_keywords": {
			StepFunc:   w.stepStub,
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
			if err := sleepCtx(ctx, w.config.BaseCheckDelay); err != nil {
				return
			}
			continue
		}

		if !processed {
			if err := sleepCtx(ctx, w.config.BaseCheckDelay); err != nil {
				return
			}
		}
	}
}

func (w *Worker) processOnce(ctx context.Context) (bool, error) {
	lockedUntil := pgtype.Timestamptz{
		Time:  time.Now().Add(w.config.LockDuration),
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
		failErr := w.queries.FailJobAttempt(ctx, db.FailJobAttemptParams{
			ID:          job.ID,
			LastError:   "unknown status: " + job.Status,
			MaxAttempts: int32(w.config.MaxTries),
		})
		if failErr != nil {
			slog.Error("failed to record unknown status", "job_id", job.ID, "status", job.Status, "error", failErr)
		}
		return true, nil
	}

	if err := val.StepFunc(ctx, job); err != nil {
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			return false, nil
		}

		slog.Error("job step failed", "job_id", job.ID, "status", job.Status, "error", err)

		failErr := w.queries.FailJobAttempt(ctx, db.FailJobAttemptParams{
			ID:          job.ID,
			LastError:   err.Error(),
			MaxAttempts: int32(w.config.MaxTries),
		})
		if failErr != nil {
			slog.Error("failed to record job failure", "job_id", job.ID, "error", failErr)
		}
		return true, nil
	}

	if err := w.queries.UpdateJobStatus(ctx, db.UpdateJobStatusParams{
		ID:     job.ID,
		Status: val.NextStatus,
	}); err != nil {
		return true, err
	}

	slog.Info("job step completed", "job_id", job.ID, "from", job.Status, "to", val.NextStatus)
	return true, nil
}

func (w *Worker) stepStub(ctx context.Context, job db.Job) error {
	slog.Info("running stub step", "job_id", job.ID, "status", job.Status)
	return sleepCtx(ctx, time.Second)
}

func (w *Worker) stepPlanning(ctx context.Context, job db.Job) error {
	slog.Info("running planning stub", "job_id", job.ID, "articles_count", job.ArticlesCount)
	if err := sleepCtx(ctx, time.Second); err != nil {
		return err
	}

	existing, err := w.queries.ListArticlesByJob(ctx, job.ID)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}

	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	qtx := w.queries.WithTx(tx)

	for i := int32(1); i <= job.ArticlesCount; i++ {
		cluster, err := qtx.CreateCluster(ctx, db.CreateClusterParams{
			JobID:  job.ID,
			Name:   fmt.Sprintf("Topic %d for job %d", i, job.ID),
			Intent: pgtype.Text{String: "informational", Valid: true},
			Score:  pgtype.Float4{Float32: 1.0, Valid: true},
		})
		if err != nil {
			return err
		}

		if _, err := qtx.CreateArticle(ctx, db.CreateArticleParams{
			JobID:     job.ID,
			ClusterID: cluster.ID,
		}); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (w *Worker) stepGenerating(ctx context.Context, job db.Job) error {
	slog.Info("running generating stub", "job_id", job.ID)

	articles, err := w.queries.ListArticlesByJob(ctx, job.ID)
	if err != nil {
		return err
	}

	for _, article := range articles {
		if article.Status == "published" {
			continue
		}

		if err := sleepCtx(ctx, 500*time.Millisecond); err != nil {
			return err
		}

		if err := w.queries.UpdateArticleStatus(ctx, db.UpdateArticleStatusParams{
			ID:     article.ID,
			Status: "published",
		}); err != nil {
			return err
		}

		slog.Info("article stub published", "job_id", job.ID, "article_id", article.ID)
	}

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
