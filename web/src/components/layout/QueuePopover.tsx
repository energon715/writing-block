import { useEffect, useRef, useState } from "react"
import { Archive, ChevronDown } from "lucide-react"
import { JobSummary } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { StatusBadge, isActiveStatus, jobStepIndex } from "@/components/UnbloBrand"

interface QueuePopoverProps {
  jobs: JobSummary[]
  onSelectJob: (jobID: number) => void
  onOpenJournal: () => void
  onArchiveCompleted: () => Promise<void>
}

export function QueuePopover({
  jobs,
  onSelectJob,
  onOpenJournal,
  onArchiveCompleted,
}: QueuePopoverProps) {
  const [open, setOpen] = useState(false)
  const [confirmClear, setConfirmClear] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  const activeJobs = jobs.filter((j) => isActiveStatus(j.status))

  useEffect(() => {
    if (!confirmClear) return
    const t = window.setTimeout(() => setConfirmClear(false), 3500)
    return () => window.clearTimeout(t)
  }, [confirmClear])

  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false)
    }
    document.addEventListener("mousedown", onDown)
    document.addEventListener("keydown", onKey)
    return () => {
      document.removeEventListener("mousedown", onDown)
      document.removeEventListener("keydown", onKey)
    }
  }, [open])

  return (
    <div ref={ref} className="relative">
      <Button
        variant="secondary"
        size="md"
        className="h-10 px-4"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
      >
        <span
          className="h-1.5 w-1.5 shrink-0 rounded-full"
          style={{
            backgroundColor:
              activeJobs.length > 0 ? "var(--accent)" : "var(--text-muted)",
          }}
        />
        <span>Очередь</span>
        <span className="font-mono text-[11px] text-[var(--text-muted)]">
          {activeJobs.length}
        </span>
        <ChevronDown className="h-3.5 w-3.5 text-[var(--text-muted)]" />
      </Button>

      {open && (
        <div
          style={{ transformOrigin: "top right" }}
          className="glass-popover animate-glass-pop absolute top-[calc(100%+10px)] right-0 z-50 w-[min(380px,92vw)] rounded-[24px] p-3"
        >
          <div className="mb-2.5 flex items-center justify-between px-1.5">
            <span className="text-xs font-semibold text-[var(--text-primary)]">
              Актуальные задания ({jobs.length})
            </span>
            {jobs.some((j) => !isActiveStatus(j.status)) && (
              <button
                type="button"
                onClick={async () => {
                  if (!confirmClear) {
                    setConfirmClear(true)
                    return
                  }
                  setConfirmClear(false)
                  await onArchiveCompleted()
                }}
                className="inline-flex cursor-pointer items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                <Archive className="h-3 w-3" />
                <span>{confirmClear ? "Точно в архив?" : "Очистить готовые"}</span>
              </button>
            )}
          </div>

          <div className="max-h-[300px] space-y-1.5 overflow-y-auto">
            {jobs.length === 0 ? (
              <div className="surface-subtle rounded-2xl px-3 py-5 text-center text-xs text-[var(--text-muted)]">
                Активных заданий нет.
              </div>
            ) : (
              jobs.slice(0, 8).map((job) => {
                const step = jobStepIndex(job.status)
                return (
                  <button
                    key={job.id}
                    type="button"
                    onClick={() => {
                      onSelectJob(job.id)
                      setOpen(false)
                    }}
                    className="w-full cursor-pointer rounded-2xl border border-[var(--border-default)] bg-[var(--bg-subtle)] p-3 text-left transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--bg-hover)]"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-medium text-[var(--text-primary)]">
                          {job.site_host}
                        </div>
                        <div className="mt-0.5 font-mono text-[11px] text-[var(--text-muted)]">
                          #{job.id} · {job.completed_articles}/{job.articles_count} · $
                          {job.total_cost_usd.toFixed(3)}
                        </div>
                      </div>
                      <StatusBadge status={job.status} />
                    </div>
                    {isActiveStatus(job.status) && (
                      <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--bg-surface)]">
                        <div
                          className="h-full rounded-full transition-all"
                          style={{
                            width: `${Math.max(10, (step / 5) * 100)}%`,
                            backgroundColor: "var(--accent)",
                          }}
                        />
                      </div>
                    )}
                  </button>
                )
              })
            )}
          </div>

          <div className="mt-2 border-t border-[var(--border-default)] pt-2">
            <button
              type="button"
              onClick={() => {
                onOpenJournal()
                setOpen(false)
              }}
              className="w-full cursor-pointer rounded-2xl py-1.5 text-center text-xs font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              Открыть весь журнал →
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
