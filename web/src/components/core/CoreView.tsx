import { useCallback, useEffect, useRef, useState } from "react"
import {
  AlertTriangle,
  Archive,
  CheckCircle2,
  Clock,
  Download,
  FileText,
  Hash,
  RefreshCw,
  RotateCcw,
  Square,
  Terminal,
} from "lucide-react"
import {
  api,
  ArticleSummary,
  ClusterItem,
  getStoredAPIKey,
  JobDetail,
  JobEventItem,
  JobSummary,
  KeywordItem,
  LLMCallItem,
} from "@/lib/api"
import { JobProgressSnapshot, useJobStream } from "@/hooks/useJobStream"
import { Button } from "@/components/ui/button"
import {
  GlassButtonGroup,
  GlassButtonGroupItem,
} from "@/components/liquid-glass"
import { StatusBadge, isActiveStatus } from "@/components/UnbloBrand"
import { PipelineBar } from "@/components/core/PipelineBar"
import { KeywordsTable } from "@/components/core/KeywordsTable"
import { cn } from "@/lib/utils"

interface CoreViewProps {
  jobs: JobSummary[]
  selectedJobID: number | null
  onSelectJob: (id: number) => void
  onOpenArticle: (articleID: number) => void
  onOpenJournal: () => void
  onArchiveCompleted: () => Promise<void>
  onRefreshJobs: () => void
}

export function CoreView({
  jobs,
  selectedJobID,
  onSelectJob,
  onOpenArticle,
  onOpenJournal,
  onArchiveCompleted,
  onRefreshJobs,
}: CoreViewProps) {
  const [job, setJob] = useState<JobDetail | null>(null)
  const [articles, setArticles] = useState<ArticleSummary[]>([])
  const [clusters, setClusters] = useState<ClusterItem[]>([])
  const [keywords, setKeywords] = useState<KeywordItem[]>([])
  const [events, setEvents] = useState<JobEventItem[]>([])
  const [llmCalls, setLLMCalls] = useState<LLMCallItem[]>([])

  const [selectedClusterID, setSelectedClusterID] = useState<number | null>(null)
  const [rightTab, setRightTab] = useState<"keywords" | "events" | "llm">("keywords")
  const [confirmCancel, setConfirmCancel] = useState(false)
  const [confirmArchive, setConfirmArchive] = useState(false)
  const [approvedIDs, setApprovedIDs] = useState<number[]>([])
  const [actionBusy, setActionBusy] = useState(false)
  const [actionMsg, setActionMsg] = useState<string | null>(null)

  const currentID = selectedJobID ?? jobs[0]?.id ?? null
  const prevStatusRef = useRef<string | null>(null)
  const prevArticleCountRef = useRef<number>(0)

  const flashMsg = (text: string, ms = 3000) => {
    setActionMsg(text)
    window.setTimeout(() => setActionMsg(null), ms)
  }

  const loadJobData = useCallback(async (id: number) => {
    try {
      const [j, a, kw, ev, lc] = await Promise.all([
        api.getJob(id),
        api.listJobArticles(id),
        api.listJobKeywords(id),
        api.listJobEvents(id),
        api.listJobLLMCalls(id),
      ])
      setJob(j)
      const list = a.articles || []
      setArticles(list)
      setClusters(kw.clusters || [])
      setKeywords(kw.keywords || [])
      setEvents(ev.events || [])
      setLLMCalls(lc.llm_calls || [])
      prevStatusRef.current = j.status
      prevArticleCountRef.current = list.length
      setApprovedIDs((prev) => (prev.length > 0 ? prev : list.map((x) => x.id)))
    } catch {
      // keep previous state on transient error
    }
  }, [])

  useEffect(() => {
    if (!currentID) {
      setJob(null)
      prevStatusRef.current = null
      prevArticleCountRef.current = 0
      return
    }
    setSelectedClusterID(null)
    setConfirmCancel(false)
    setApprovedIDs([])
    prevStatusRef.current = null
    prevArticleCountRef.current = 0
    loadJobData(currentID)
  }, [currentID, loadJobData])

  // Apply SSE progress snapshots directly from event.data without firing REST
  // calls on every 2-second tick. Heavy lists (keywords, events, llm-calls) are
  // refreshed only when the job transitions to a new pipeline stage or creates
  // new planned article rows.
  const handleSnapshot = useCallback(
    (snap: JobProgressSnapshot) => {
      if (!currentID || snap.id !== currentID) return

      setJob((prev) =>
        prev
          ? {
              ...prev,
              status: snap.status,
              total_cost_usd: snap.total_cost_usd,
              last_error: snap.last_error ?? null,
            }
          : prev
      )

      if (snap.articles && snap.articles.length > 0) {
        const byID = new Map(snap.articles.map((a) => [a.id, a]))
        setArticles((prev) =>
          prev.map((art) => {
            const next = byID.get(art.id)
            if (!next) return art
            return {
              ...art,
              status: next.status,
              title: next.title ?? art.title,
            }
          })
        )
      }

      if (snap.last_event) {
        const le = snap.last_event
        setEvents((prev) => {
          if (prev.some((e) => e.id === le.id)) return prev
          return [
            ...prev,
            {
              id: le.id,
              job_id: snap.id,
              event_type: le.event_type,
              message: le.message,
              created_at: le.created_at,
            },
          ]
        })
      }

      const stageChanged =
        prevStatusRef.current !== null && prevStatusRef.current !== snap.status
      const newArticlesAppeared =
        (snap.articles?.length ?? 0) > prevArticleCountRef.current

      prevStatusRef.current = snap.status
      if (snap.articles) {
        prevArticleCountRef.current = snap.articles.length
      }

      if (stageChanged || newArticlesAppeared) {
        loadJobData(currentID)
        onRefreshJobs()
      }
    },
    [currentID, loadJobData, onRefreshJobs]
  )

  const streamEnabled = Boolean(currentID && job && isActiveStatus(job.status))
  useJobStream(currentID, streamEnabled, handleSnapshot)

  useEffect(() => {
    if (!confirmCancel) return
    const t = window.setTimeout(() => setConfirmCancel(false), 3500)
    return () => window.clearTimeout(t)
  }, [confirmCancel])

  useEffect(() => {
    if (!confirmArchive) return
    const t = window.setTimeout(() => setConfirmArchive(false), 3500)
    return () => window.clearTimeout(t)
  }, [confirmArchive])

  async function handleCancel() {
    if (!currentID) return
    if (!confirmCancel) {
      setConfirmCancel(true)
      return
    }
    setActionBusy(true)
    try {
      await api.cancelJob(currentID)
      setConfirmCancel(false)
      flashMsg("Генерация отменена")
      await loadJobData(currentID)
      onRefreshJobs()
    } catch (e) {
      flashMsg(e instanceof Error ? e.message : "Ошибка отмены")
    } finally {
      setActionBusy(false)
    }
  }

  async function handleRetry() {
    if (!currentID) return
    setActionBusy(true)
    try {
      await api.retryJob(currentID)
      flashMsg("Задание перезапущено")
      await loadJobData(currentID)
      onRefreshJobs()
    } catch (e) {
      flashMsg(e instanceof Error ? e.message : "Ошибка перезапуска")
    } finally {
      setActionBusy(false)
    }
  }

  async function handleApprove() {
    if (!currentID) return
    setActionBusy(true)
    try {
      await api.approveJob(currentID, approvedIDs)
      flashMsg("Темы подтверждены — запущена генерация статей")
      await loadJobData(currentID)
      onRefreshJobs()
    } catch (e) {
      flashMsg(e instanceof Error ? e.message : "Ошибка подтверждения")
    } finally {
      setActionBusy(false)
    }
  }

  async function handleExportZIP() {
    if (!currentID) return
    try {
      const headers: Record<string, string> = {}
      const key = getStoredAPIKey()
      if (key) headers["X-API-Key"] = key
      const resp = await fetch(`/api/v1/jobs/${currentID}/export`, { headers })
      if (!resp.ok) throw new Error(`HTTP ${resp.status}`)
      const blob = await resp.blob()
      const objectURL = URL.createObjectURL(blob)
      const a = document.createElement("a")
      a.href = objectURL
      a.download = `job_${currentID}_articles.zip`
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(objectURL)
    } catch (e) {
      flashMsg(
        e instanceof Error ? `Ошибка экспорта ZIP: ${e.message}` : "Ошибка экспорта ZIP",
        3500
      )
    }
  }

  const filteredKeywords = selectedClusterID
    ? keywords.filter((k) => k.cluster_id === selectedClusterID)
    : keywords

  const activeSummary = jobs.find((j) => j.id === currentID)

  return (
    <div className="w-full space-y-3">
      {/* Active job selector strip */}
      <div className="surface flex flex-wrap items-center justify-between gap-2 rounded-[24px] px-3.5 py-2">
        <div className="flex min-w-0 flex-1 items-center gap-2 overflow-x-auto py-0.5">
          <span className="shrink-0 pl-1 text-xs font-medium text-[var(--text-muted)]">
            Актуальные ({jobs.length})
          </span>
          {jobs.length === 0 ? (
            <span className="text-xs text-[var(--text-muted)]">
              — пусто, старые задания хранятся в журнале.
            </span>
          ) : (
            jobs.map((j) => (
              <button
                key={j.id}
                type="button"
                onClick={() => onSelectJob(j.id)}
                className={cn(
                  "inline-flex shrink-0 cursor-pointer items-center gap-2 rounded-full border px-3 py-1 text-xs transition-colors",
                  j.id === currentID
                    ? "border-[var(--accent-2-border)] bg-[var(--accent-2-soft)] text-[var(--text-primary)]"
                    : "border-[var(--border-default)] bg-[var(--bg-subtle)] text-[var(--text-secondary)] hover:border-[var(--border-strong)] hover:text-[var(--text-primary)]"
                )}
              >
                <span className="font-mono text-[11px] text-[var(--text-muted)]">
                  #{j.id}
                </span>
                <span className="max-w-[150px] truncate font-medium">{j.site_host}</span>
                <StatusBadge status={j.status} />
              </button>
            ))
          )}
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {jobs.some((j) => !isActiveStatus(j.status)) && (
            <Button
              size="sm"
              variant="ghost"
              onClick={async () => {
                if (!confirmArchive) {
                  setConfirmArchive(true)
                  return
                }
                setConfirmArchive(false)
                await onArchiveCompleted()
              }}
            >
              <Archive className="h-3.5 w-3.5" />
              <span>{confirmArchive ? "Точно в архив?" : "Очистить готовые"}</span>
            </Button>
          )}
          <Button size="sm" variant="outline" onClick={onOpenJournal}>
            <span>Журнал →</span>
          </Button>
        </div>
      </div>

      {!job ? (
        <div className="surface rounded-[24px] px-6 py-14 text-center text-sm text-[var(--text-secondary)]">
          Выберите задание из списка выше или запустите новое в разделе «Запуск».
        </div>
      ) : (
        <>
          {/* Job Header & Pipeline */}
          <section className="surface space-y-3 rounded-[24px] p-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2.5">
                <h2 className="text-base font-semibold text-[var(--text-primary)]">
                  {activeSummary?.site_host || `Сайт #${job.site_id}`}
                </h2>
                <span className="rounded-full border border-[var(--border-default)] bg-[var(--bg-subtle)] px-2.5 py-0.5 font-mono text-[11px] text-[var(--text-secondary)]">
                  #{job.id}
                </span>
                <StatusBadge status={job.status} />
                {actionMsg && (
                  <span className="text-xs font-medium text-[var(--text-secondary)]">
                    · {actionMsg}
                  </span>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2.5">
                <span className="font-mono text-xs text-[var(--text-secondary)]">
                  {keywords.length} ключей · {clusters.length} кластеров · $
                  {job.total_cost_usd.toFixed(4)}
                </span>

                <GlassButtonGroup aria-label="Действия с заданием">
                  <GlassButtonGroup material="clear">
                    <GlassButtonGroupItem
                      reveal="Обновить"
                      aria-label="Обновить"
                      onClick={() => loadJobData(job.id)}
                    >
                      <RefreshCw />
                    </GlassButtonGroupItem>
                  </GlassButtonGroup>

                  {isActiveStatus(job.status) && (
                    <GlassButtonGroup>
                      <GlassButtonGroupItem
                        tone="danger"
                        disabled={actionBusy}
                        onClick={handleCancel}
                        reveal={confirmCancel ? "Точно остановить?" : "Остановить"}
                        open={confirmCancel}
                        className="sm:[--glass-open:1]"
                      >
                        <Square className="fill-current" />
                      </GlassButtonGroupItem>
                    </GlassButtonGroup>
                  )}

                  {(job.status === "failed" || job.status === "cancelled") && (
                    <GlassButtonGroup>
                      <GlassButtonGroupItem
                        tone="primary"
                        disabled={actionBusy}
                        onClick={handleRetry}
                        reveal="Перезапустить"
                        open
                      >
                        <RotateCcw />
                      </GlassButtonGroupItem>
                    </GlassButtonGroup>
                  )}

                  {articles.some(
                    (a) => a.status === "checked" || a.status === "published"
                  ) && (
                    <GlassButtonGroup>
                      <GlassButtonGroupItem
                        tone="accent2"
                        onClick={handleExportZIP}
                        reveal="Экспорт ZIP"
                        className="sm:[--glass-open:1]"
                      >
                        <Download />
                      </GlassButtonGroupItem>
                    </GlassButtonGroup>
                  )}
                </GlassButtonGroup>
              </div>
            </div>

            <PipelineBar status={job.status} />

            {job.last_error && (
              <div
                style={{
                  backgroundColor: "var(--danger-soft)",
                  borderColor: "var(--danger-border)",
                  color: "var(--danger-text)",
                }}
                className="flex items-start gap-2 rounded-2xl border px-4 py-2.5 text-xs"
              >
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                <span>{job.last_error}</span>
              </div>
            )}

            {job.status === "awaiting_approval" && (
              <div
                style={{
                  backgroundColor: "var(--warning-soft)",
                  borderColor: "var(--warning-border)",
                }}
                className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-4 py-3"
              >
                <div className="text-xs text-[var(--text-primary)]">
                  <strong>Темы готовы к проверке.</strong> Отметьте нужные кластеры и
                  подтвердите запуск генерации ({approvedIDs.length} из {articles.length}).
                </div>
                <Button
                  size="sm"
                  variant="primary"
                  disabled={actionBusy || approvedIDs.length === 0}
                  onClick={handleApprove}
                >
                  <CheckCircle2 className="h-3.5 w-3.5" />
                  <span>Генерировать выбранные ({approvedIDs.length})</span>
                </Button>
              </div>
            )}
          </section>

          {/* Split view: Clusters/Articles + Keywords/Events/LLM */}
          <div className="grid items-start gap-3.5 lg:grid-cols-[310px_minmax(0,1fr)] xl:grid-cols-[340px_minmax(0,1fr)]">
            <section className="surface flex min-w-0 flex-col overflow-hidden rounded-[24px] lg:sticky lg:top-[72px] lg:max-h-[calc(100vh-88px)]">
              <div className="flex shrink-0 items-center justify-between px-4 pt-3.5 pb-2.5">
                <h3 className="text-sm font-semibold text-[var(--text-primary)]">
                  Кластеры и статьи
                </h3>
                {selectedClusterID !== null && (
                  <button
                    type="button"
                    onClick={() => setSelectedClusterID(null)}
                    className="cursor-pointer text-xs font-medium text-[var(--accent-2-text)] hover:underline"
                  >
                    Все ({clusters.length})
                  </button>
                )}
              </div>

              <div className="min-h-0 flex-initial space-y-2 overflow-y-auto px-3.5 pb-3.5">
                {articles.length === 0 && clusters.length === 0 ? (
                  <div className="surface-subtle rounded-2xl px-4 py-8 text-center text-xs text-[var(--text-muted)]">
                    Кластеры появятся после этапа планирования.
                  </div>
                ) : (
                  articles.map((art) => {
                    const cl = clusters.find((c) => c.id === art.cluster_id)
                    const isSelected = selectedClusterID === art.cluster_id
                    const isApproved = approvedIDs.includes(art.id)

                    return (
                      <div
                        key={art.id}
                        onClick={() =>
                          setSelectedClusterID(isSelected ? null : art.cluster_id)
                        }
                        className={cn(
                          "cursor-pointer rounded-2xl border p-3.5 transition-colors",
                          isSelected
                            ? "border-[var(--accent-2-border)] bg-[var(--accent-2-soft)]"
                            : "border-[var(--border-default)] bg-[var(--bg-subtle)] hover:border-[var(--border-strong)]"
                        )}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="flex min-w-0 items-start gap-2">
                            {job.status === "awaiting_approval" && (
                              <input
                                type="checkbox"
                                checked={isApproved}
                                onClick={(e) => e.stopPropagation()}
                                onChange={(e) => {
                                  setApprovedIDs((prev) =>
                                    e.target.checked
                                      ? [...prev, art.id]
                                      : prev.filter((x) => x !== art.id)
                                  )
                                }}
                                style={{ accentColor: "var(--accent)" }}
                                className="mt-0.5 h-4 w-4 cursor-pointer"
                              />
                            )}
                            <div className="min-w-0">
                              <div className="line-clamp-2 text-xs font-medium text-[var(--text-primary)]">
                                {art.title || cl?.name || `Статья #${art.id}`}
                              </div>
                              <div className="mt-1 flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-[var(--text-muted)]">
                                {cl?.intent && (
                                  <span className="rounded-full border border-[var(--border-default)] bg-[var(--bg-surface)] px-2 py-0.5 text-[var(--text-secondary)]">
                                    {cl.intent}
                                  </span>
                                )}
                                {cl && <span>score {cl.score.toFixed(2)}</span>}
                              </div>
                            </div>
                          </div>
                          <StatusBadge status={art.status} />
                        </div>

                        <div className="mt-2.5 flex items-center justify-between border-t border-[var(--border-default)] pt-2">
                          <span className="font-mono text-[10px] text-[var(--text-muted)]">
                            #{art.id} · попыток: {art.attempts}
                          </span>
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation()
                              onOpenArticle(art.id)
                            }}
                            className="inline-flex cursor-pointer items-center gap-1 text-xs font-medium text-[var(--accent)] hover:underline"
                          >
                            <FileText className="h-3 w-3" />
                            <span>Открыть →</span>
                          </button>
                        </div>
                      </div>
                    )
                  })
                )}
              </div>
            </section>

            <section className="surface min-w-0 rounded-[24px] p-4">
              <div className="-mx-3 -mt-2 mb-1.5 max-w-[calc(100%+1.5rem)] overflow-x-auto px-3 py-2 sm:mx-0 sm:mt-0 sm:mb-3.5 sm:max-w-none sm:overflow-visible sm:p-0">
                <GlassButtonGroup aria-label="Разделы задания">
                  {[
                    {
                      id: "keywords" as const,
                      label: `Ключи Wordstat (${filteredKeywords.length})`,
                      icon: Hash,
                    },
                    {
                      id: "events" as const,
                      label: `События (${events.length})`,
                      icon: Clock,
                    },
                    {
                      id: "llm" as const,
                      label: `Вызовы LLM (${llmCalls.length})`,
                      icon: Terminal,
                    },
                  ].map((tab) => {
                    const Icon = tab.icon
                    const active = rightTab === tab.id
                    return (
                      <GlassButtonGroupItem
                        key={tab.id}
                        active={active}
                        tone={active ? "accent2" : "default"}
                        onClick={() => setRightTab(tab.id)}
                        className="gap-1.5"
                      >
                        <Icon />
                        <span>{tab.label}</span>
                      </GlassButtonGroupItem>
                    )
                  })}
                </GlassButtonGroup>
              </div>

              {rightTab === "keywords" && <KeywordsTable keywords={filteredKeywords} />}

              {rightTab === "events" && (
                <div className="max-h-[calc(100vh-200px)] space-y-2 overflow-y-auto pr-0.5">
                  {events.length === 0 ? (
                    <div className="surface-subtle rounded-2xl px-4 py-10 text-center text-xs text-[var(--text-muted)]">
                      Событий пока нет.
                    </div>
                  ) : (
                    events.map((ev) => (
                      <div
                        key={ev.id}
                        className="surface-subtle flex items-start justify-between gap-3 rounded-2xl px-4 py-2.5 text-xs"
                      >
                        <div className="min-w-0 space-y-0.5">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="rounded-full border border-[var(--border-default)] bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
                              {ev.event_type}
                            </span>
                            {ev.article_id && (
                              <span className="font-mono text-[10px] text-[var(--text-muted)]">
                                article #{ev.article_id}
                              </span>
                            )}
                          </div>
                          <p className="text-[var(--text-primary)]">{ev.message}</p>
                        </div>
                        <span className="shrink-0 font-mono text-[10px] text-[var(--text-muted)]">
                          {new Date(ev.created_at).toLocaleTimeString("ru-RU")}
                        </span>
                      </div>
                    ))
                  )}
                </div>
              )}

              {rightTab === "llm" && (
                <div className="max-h-[calc(100vh-200px)] overflow-auto rounded-[18px] border border-[var(--border-default)]">
                  <table className="w-full text-left text-xs">
                    <thead className="sticky top-0 z-10 border-b border-[var(--border-default)] bg-[var(--bg-subtle)] font-mono text-[11px] text-[var(--text-secondary)]">
                      <tr>
                        <th className="px-3 py-2.5 font-medium">Шаг</th>
                        <th className="px-3 py-2.5 font-medium">Модель</th>
                        <th className="px-3 py-2.5 text-right font-medium">
                          Токены (in/out)
                        </th>
                        <th className="px-3 py-2.5 text-right font-medium">Время</th>
                        <th className="px-3 py-2.5 text-right font-medium">Цена</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[var(--border-default)] font-mono text-[11px]">
                      {llmCalls.length === 0 ? (
                        <tr>
                          <td
                            colSpan={5}
                            className="px-4 py-10 text-center font-sans text-xs text-[var(--text-muted)]"
                          >
                            Вызовов LLM пока нет.
                          </td>
                        </tr>
                      ) : (
                        llmCalls.map((c) => (
                          <tr key={c.id} className="hover:bg-[var(--bg-subtle)]">
                            <td className="px-3 py-2 text-[var(--text-primary)]">
                              {c.step}
                            </td>
                            <td className="px-3 py-2 text-[var(--text-secondary)]">
                              {c.provider} / {c.model}
                            </td>
                            <td className="px-3 py-2 text-right text-[var(--text-secondary)]">
                              {c.prompt_tokens} / {c.completion_tokens}
                            </td>
                            <td className="px-3 py-2 text-right text-[var(--text-muted)]">
                              {(c.duration_ms / 1000).toFixed(1)}s
                            </td>
                            <td className="px-3 py-2 text-right text-[var(--text-primary)]">
                              ${c.cost_usd.toFixed(5)}
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          </div>
        </>
      )}
    </div>
  )
}
