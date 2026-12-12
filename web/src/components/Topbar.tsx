import { useState, useRef, useEffect } from "react"
import { ChevronDown, ChevronUp, X, ExternalLink, ArrowRight, Archive } from "lucide-react"
import { GlobalStats, JobSummary } from "@/lib/api"
import { LiquidButton } from "@/components/ui/button"
import { StatusBadge, isActiveStatus, jobStepIndex } from "@/components/UnbloBrand"
import { cn } from "@/lib/utils"

export type AppTab = "launch" | "core" | "article" | "journal" | "contexts"

interface TopbarProps {
  activeTab: AppTab
  onTabChange: (tab: AppTab) => void
  onArchiveCompleted: () => Promise<void>
  apiOnline: boolean
  stats: GlobalStats | null
  jobs: JobSummary[]
  onSelectJob: (jobID: number) => void
}

export function Topbar({
  activeTab,
  onTabChange,
  onArchiveCompleted,
  apiOnline,
  stats,
  jobs,
  onSelectJob,
}: TopbarProps) {
  const [queueOpen, setQueueOpen] = useState(false)
  const [queueFilter, setQueueFilter] = useState<"all" | "active" | "done">("all")
  const [confirmClear, setConfirmClear] = useState(false)
  const popRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!confirmClear) return
    const t = setTimeout(() => setConfirmClear(false), 3500)
    return () => clearTimeout(t)
  }, [confirmClear])

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (popRef.current && !popRef.current.contains(e.target as Node)) {
        setQueueOpen(false)
      }
    }
    if (queueOpen) document.addEventListener("mousedown", onClick)
    return () => document.removeEventListener("mousedown", onClick)
  }, [queueOpen])

  const activeJobs = jobs.filter((j) => isActiveStatus(j.status))
  const doneJobs = jobs.filter((j) => j.status === "done")
  const filteredJobs =
    queueFilter === "active"
      ? activeJobs
      : queueFilter === "done"
        ? doneJobs
        : jobs

  const navItems: { id: AppTab; label: string }[] = [
    { id: "launch", label: "Запуск" },
    { id: "core", label: "Ядро и очередь" },
    { id: "article", label: "Статья и QC" },
    { id: "journal", label: "Журнал" },
    { id: "contexts", label: "Контексты" },
  ]

  const defaultProviderLabel = stats
    ? `${stats.default_provider} · ${
        stats.providers.find((p) => p.id === stats.default_provider)?.model || "auto"
      }`
    : "LLM · loading"

  return (
    <header className="relative z-40 mx-auto w-full max-w-[1392px] px-4 pt-5">
      <div className="glass-island flex flex-wrap items-center justify-between gap-3 rounded-2xl px-5 py-3">
        {/* Left: Brand + Navigation */}
        <div className="flex flex-wrap items-center gap-5">
          <button
            type="button"
            onClick={() => onTabChange("launch")}
            title="Перейти на экран запуска"
            className="flex cursor-pointer items-center gap-2.5 text-left transition hover:opacity-85"
          >
            <span className="text-xl font-extrabold tracking-widest text-white">
              Unblo
            </span>
          </button>

          <nav className="flex flex-wrap items-center gap-1.5">
            {navItems.map((item) => {
              const active = activeTab === item.id
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => onTabChange(item.id)}
                  className={cn(
                    "cursor-pointer rounded-xl px-3.5 py-1.5 text-xs font-medium transition-all",
                    active
                      ? "bg-[#451F55] text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.16)]"
                      : "text-[#C7B6D6] hover:bg-white/[0.06] hover:text-white"
                  )}
                >
                  {item.label}
                </button>
              )
            })}
          </nav>
        </div>

        {/* Right: Health + Active LLM + Queue Popover */}
        <div className="relative flex items-center gap-2.5" ref={popRef}>
          <a
            href="/swagger/"
            target="_blank"
            rel="noreferrer"
            title="Открыть Swagger OpenAPI"
            className="hidden items-center gap-1.5 rounded-full border border-white/10 bg-[#180E22]/80 px-3 py-1.5 font-mono text-[11px] text-[#C7B6D6] transition hover:border-white/25 hover:text-white md:inline-flex"
          >
            <span>Swagger</span>
            <ExternalLink className="h-3 w-3" />
          </a>

          <div className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-[#180E22]/85 px-3 py-1.5 font-mono text-[11px] text-[#E9DFF2]">
            <span
              className={cn(
                "h-2 w-2 rounded-full",
                apiOnline
                  ? "bg-[#F8C630] shadow-[0_0_8px_#F8C630]"
                  : "bg-[#E54F6D] shadow-[0_0_8px_#E54F6D]"
              )}
            />
            <span>API · {apiOnline ? "Online" : "Offline"}</span>
          </div>

          <div
            title={defaultProviderLabel}
            className="hidden max-w-[210px] truncate rounded-full border border-white/10 bg-[#180E22]/85 px-3 py-1.5 font-mono text-[11px] text-[#C7B6D6] lg:block"
          >
            {defaultProviderLabel}
          </div>

          <LiquidButton
            size="sm"
            variant={queueOpen ? "gold" : "violet"}
            onClick={() => setQueueOpen((v) => !v)}
            className="h-9 px-3.5 text-xs"
          >
            <span
              className={cn(
                "h-2 w-2 rounded-full",
                activeJobs.length > 0 ? "bg-[#F8C630] animate-pulse" : "bg-[#E54F6D]"
              )}
            />
            <span>Очередь</span>
            <span className="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-[#170D21]/80 px-1.5 font-mono text-[11px] font-bold text-[#F8C630]">
              {activeJobs.length}
            </span>
            {queueOpen ? (
              <ChevronUp className="h-3.5 w-3.5" />
            ) : (
              <ChevronDown className="h-3.5 w-3.5" />
            )}
          </LiquidButton>

          {/* Glass Queue Popover (from OpenPencil "02 — Очередь открыта") */}
          {queueOpen && (
            <div className="glass-popover absolute top-[calc(100%+12px)] right-0 z-50 w-[min(440px,92vw)] rounded-3xl p-5">
              <div className="mb-4 flex items-center justify-between">
                <div className="flex items-center gap-2.5">
                  <h3 className="text-base font-bold text-white">Очередь заданий</h3>
                  <span className="rounded-full border border-[#F8C630]/35 bg-[#F8C630]/15 px-2.5 py-0.5 font-mono text-[11px] text-[#F8C630]">
                    {activeJobs.length} в работе
                  </span>
                </div>
                <button
                  type="button"
                  onClick={() => setQueueOpen(false)}
                  className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg bg-white/[0.06] text-[#C7B6D6] hover:bg-white/[0.12] hover:text-white"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>

              {/* Filter Tabs */}
              <div className="mb-4 grid grid-cols-3 gap-1 rounded-xl bg-[#170D21]/80 p-1">
                {[
                  { id: "all", label: `Все (${jobs.length})` },
                  { id: "active", label: `В работе (${activeJobs.length})` },
                  { id: "done", label: `Готовые (${doneJobs.length})` },
                ].map((tab) => (
                  <button
                    key={tab.id}
                    type="button"
                    onClick={() => setQueueFilter(tab.id as "all" | "active" | "done")}
                    className={cn(
                      "cursor-pointer rounded-lg py-1.5 text-xs font-medium transition",
                      queueFilter === tab.id
                        ? "bg-[#724E91] text-white"
                        : "text-[#BFAED0] hover:text-white"
                    )}
                  >
                    {tab.label}
                  </button>
                ))}
              </div>

              {/* Jobs List */}
              <div className="max-h-[340px] space-y-2.5 overflow-y-auto pr-1">
                {filteredJobs.length === 0 ? (
                  <div className="rounded-2xl border border-white/10 bg-[#170D21]/60 p-6 text-center text-xs text-[#BFAED0]">
                    Заданий пока нет. Запустите первый конвейер на главном экране.
                  </div>
                ) : (
                  filteredJobs.slice(0, 8).map((job) => {
                    const step = jobStepIndex(job.status)
                    return (
                      <div
                        key={job.id}
                        onClick={() => {
                          onSelectJob(job.id)
                          setQueueOpen(false)
                        }}
                        className={cn(
                          "cursor-pointer rounded-2xl border p-3.5 transition-all hover:bg-[#2B163C]/80",
                          job.status === "failed"
                            ? "border-[#E54F6D]/35 bg-[#2A1122]/70"
                            : isActiveStatus(job.status)
                              ? "border-[#F8C630]/35 bg-[#1C1028]/90"
                              : "border-white/10 bg-[#180E22]/80"
                        )}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <div className="truncate text-sm font-semibold text-white">
                              {job.site_host}
                            </div>
                            <div className="mt-0.5 font-mono text-[11px] text-[#BFAED0]">
                              #job-{job.id} · {job.completed_articles}/{job.articles_count} статей · $
                              {job.total_cost_usd.toFixed(3)}
                            </div>
                          </div>
                          <StatusBadge status={job.status} />
                        </div>

                        {job.status === "failed" && job.last_error ? (
                          <div className="mt-2 truncate text-[11px] text-[#FF9DB0]">
                            {job.last_error}
                          </div>
                        ) : (
                          <div className="mt-3 flex items-center gap-1.5">
                            {[1, 2, 3, 4, 5].map((i) => (
                              <div
                                key={i}
                                className={cn(
                                  "h-1 flex-1 rounded-full",
                                  i < step
                                    ? "bg-[#724E91]"
                                    : i === step
                                      ? "bg-[#F8C630]"
                                      : "bg-white/10"
                                )}
                              />
                            ))}
                          </div>
                        )}

                        <div className="mt-2 flex items-center justify-between text-[11px]">
                          <span className="text-[#BFAED0]">
                            {isActiveStatus(job.status) ? `Шаг ${step}/5` : "Завершено"}
                          </span>
                          <span className="font-medium text-[#F8C630]">Открыть →</span>
                        </div>
                      </div>
                    )
                  })
                )}
              </div>

              {/* Footer */}
              <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-white/10 pt-3">
                <span className="font-mono text-[11px] text-[#BFAED0]">
                  За 24ч: ${(stats?.daily_cost_usd ?? 0).toFixed(3)} / $
                  {(stats?.daily_budget_usd ?? 10).toFixed(2)}
                </span>
                <div className="flex items-center gap-2">
                  {jobs.some((j) => !isActiveStatus(j.status)) && (
                    <LiquidButton
                      size="sm"
                      variant={confirmClear ? "gold" : "ghost"}
                      onClick={async () => {
                        if (!confirmClear) {
                          setConfirmClear(true)
                          return
                        }
                        setConfirmClear(false)
                        await onArchiveCompleted()
                      }}
                    >
                      <Archive className="h-3.5 w-3.5" />
                      <span>{confirmClear ? "В архив?" : "Очистить"}</span>
                    </LiquidButton>
                  )}
                  <LiquidButton
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      onTabChange("journal")
                      setQueueOpen(false)
                    }}
                  >
                    <span>Журнал</span>
                    <ArrowRight className="h-3.5 w-3.5" />
                  </LiquidButton>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </header>
  )
}
