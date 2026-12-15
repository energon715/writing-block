import { useState, useEffect, useCallback } from "react"
import {
  Archive,
  Download,
  RefreshCw,
  Square,
  RotateCcw,
  CheckCircle2,
  FileText,
  Clock,
  Terminal,
  Hash,
  AlertTriangle,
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
import { LiquidButton } from "@/components/ui/button"
import { GLOSSARY, InfoLabel, InfoTooltip } from "@/components/ui/info-tooltip"
import { StatusBadge, isActiveStatus, jobStepIndex } from "@/components/UnbloBrand"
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

const PIPELINE_STEPS = [
  {
    idx: 1,
    label: "1. Парсинг",
    badge: "Crawler",
    desc: "Обход robots.txt, sitemap.xml и HTML-страниц сайта (с защитой от SSRF). Извлекает структуру и темы, которые уже есть на сайте.",
  },
  {
    idx: 2,
    label: "2. Вордстат",
    badge: "Wordstat API v2",
    desc: "Из затравок (seeds) собираются реальные поисковые запросы и частотность показов в Яндекс.Вордстате с кэшированием в Postgres.",
  },
  {
    idx: 3,
    label: "3. Кластеры",
    badge: "pgvector",
    desc: "Ключи группируются по эмбеддингам, ранжируются по Score и очищаются от дублей против существующих страниц сайта.",
  },
  {
    idx: 4,
    label: "4. Генерация",
    badge: "LLM + QC",
    desc: "По каждому кластеру создаётся ТЗ-бриф, пишется SEO-статья и проводится 2-ступенчатый QC (goldmark + LLM-судья).",
  },
  {
    idx: 5,
    label: "5. Готово",
    badge: "Export / Webhook",
    desc: "Статьи сохранены со снапшотами версий, доступны в «Статье и QC», в «Журнале», для выгрузки ZIP и по Webhook.",
  },
]

const FREQ_INFO: Record<string, { label: string; title: string; desc: string }> = {
  high: {
    label: "ВЧ",
    title: "Высокочастотный запрос (ВЧ)",
    desc: "Большой объём показов в Вордстате, высокая конкуренция. Обычно служит зонтичной темой кластера.",
  },
  mid: {
    label: "СЧ",
    title: "Среднечастотный запрос (СЧ)",
    desc: "Оптимальный баланс трафика и конкуренции — основная опора для SEO-статей.",
  },
  low: {
    label: "НЧ",
    title: "Низкочастотный запрос (НЧ)",
    desc: "Точный «длинный хвост» с конкретным вопросом пользователя. Легче выходит в топ и хорошо конвертирует.",
  },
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
  const [approvedIDs, setApprovedIDs] = useState<number[]>([])
  const [actionBusy, setActionBusy] = useState(false)
  const [actionMsg, setActionMsg] = useState<string | null>(null)

  const currentID = selectedJobID ?? jobs[0]?.id ?? null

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
      setArticles(a.articles || [])
      setClusters(kw.clusters || [])
      setKeywords(kw.keywords || [])
      setEvents(ev.events || [])
      setLLMCalls(lc.llm_calls || [])
      setApprovedIDs((prev) =>
        prev.length > 0 ? prev : (a.articles || []).map((x) => x.id)
      )
    } catch {
      // keep previous state on transient error
    }
  }, [])

  useEffect(() => {
    if (!currentID) return
    setSelectedClusterID(null)
    setConfirmCancel(false)
    setApprovedIDs([])
    loadJobData(currentID)
  }, [currentID, loadJobData])

  // Real-time SSE subscription while the selected job is active.
  useEffect(() => {
    if (!currentID || !job || !isActiveStatus(job.status)) return
    const key = getStoredAPIKey()
    const url = key
      ? `/api/v1/jobs/${currentID}/stream?api_key=${encodeURIComponent(key)}`
      : `/api/v1/jobs/${currentID}/stream`

    const es = new EventSource(url)
    es.addEventListener("progress", () => {
      loadJobData(currentID)
      onRefreshJobs()
    })
    es.onerror = () => {
      es.close()
    }
    return () => es.close()
  }, [currentID, job?.status, loadJobData, onRefreshJobs])

  // Auto-reset 2-step cancel button after 3.5 seconds so it's never annoying.
  useEffect(() => {
    if (!confirmCancel) return
    const t = setTimeout(() => setConfirmCancel(false), 3500)
    return () => clearTimeout(t)
  }, [confirmCancel])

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
      setActionMsg("Генерация отменена")
      await loadJobData(currentID)
      onRefreshJobs()
    } catch (e) {
      setActionMsg(e instanceof Error ? e.message : "Ошибка отмены")
    } finally {
      setActionBusy(false)
      setTimeout(() => setActionMsg(null), 3000)
    }
  }

  async function handleRetry() {
    if (!currentID) return
    setActionBusy(true)
    try {
      await api.retryJob(currentID)
      setActionMsg("Задание перезапущено с последней точки")
      await loadJobData(currentID)
      onRefreshJobs()
    } catch (e) {
      setActionMsg(e instanceof Error ? e.message : "Ошибка перезапуска")
    } finally {
      setActionBusy(false)
      setTimeout(() => setActionMsg(null), 3000)
    }
  }

  async function handleApprove() {
    if (!currentID) return
    setActionBusy(true)
    try {
      await api.approveJob(currentID, approvedIDs)
      setActionMsg("Темы подтверждены — запущена генерация статей")
      await loadJobData(currentID)
      onRefreshJobs()
    } catch (e) {
      setActionMsg(e instanceof Error ? e.message : "Ошибка подтверждения")
    } finally {
      setActionBusy(false)
      setTimeout(() => setActionMsg(null), 3000)
    }
  }

  async function handleExportZIP() {
    if (!currentID) return
    try {
      const headers: Record<string, string> = {}
      const key = getStoredAPIKey()
      if (key) headers["X-API-Key"] = key
      const resp = await fetch(`/api/v1/jobs/${currentID}/export`, { headers })
      if (!resp.ok) {
        throw new Error(`HTTP ${resp.status}`)
      }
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
      setActionMsg(e instanceof Error ? `Ошибка экспорта ZIP: ${e.message}` : "Ошибка экспорта ZIP")
      setTimeout(() => setActionMsg(null), 3500)
    }
  }

  const filteredKeywords = selectedClusterID
    ? keywords.filter((k) => k.cluster_id === selectedClusterID)
    : keywords

  const activeSummary = jobs.find((j) => j.id === currentID)
  const stepIdx = job ? jobStepIndex(job.status) : 0

  return (
    <div className="mx-auto flex w-full max-w-[1440px] flex-col gap-3 px-4 py-3 lg:h-full lg:overflow-hidden">
      {/* Horizontal Active Job Selector Strip */}
      <div className="glass-island flex shrink-0 items-center justify-between gap-3 rounded-2xl px-4 py-2">
        <div className="flex min-w-0 flex-1 items-center gap-2 overflow-x-auto">
          <span className="shrink-0 font-mono text-[11px] font-semibold text-[#BFAED0]">
            Актуальные ({jobs.length}):
          </span>
          {jobs.length === 0 ? (
            <span className="text-xs text-[#8E7AA3]">
              Актуальный список пуст — все старые задания хранятся во вкладке «Журнал».
            </span>
          ) : (
            jobs.map((j) => (
              <button
                key={j.id}
                type="button"
                onClick={() => onSelectJob(j.id)}
                className={cn(
                  "inline-flex shrink-0 cursor-pointer items-center gap-2 rounded-xl border px-3 py-1 text-xs transition",
                  j.id === currentID
                    ? "border-[#F8C630]/55 bg-[#451F55] text-white"
                    : "border-white/10 bg-[#180E22]/75 text-[#C7B6D6] hover:border-white/25 hover:text-white"
                )}
              >
                <span className="font-mono text-[11px] text-[#F8C630]">#{j.id}</span>
                <span className="max-w-[150px] truncate font-medium">{j.site_host}</span>
                <StatusBadge status={j.status} />
              </button>
            ))
          )}
        </div>

        <div className="flex shrink-0 items-center gap-2">
          {jobs.some((j) => !isActiveStatus(j.status)) && (
            <InfoTooltip
              title={GLOSSARY.archive.title}
              badge={GLOSSARY.archive.badge}
              description={GLOSSARY.archive.description}
              side="bottom"
            >
              <LiquidButton size="sm" variant="ghost" onClick={onArchiveCompleted}>
                <Archive className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">Очистить завершённые</span>
              </LiquidButton>
            </InfoTooltip>
          )}
          <LiquidButton size="sm" variant="outline" onClick={onOpenJournal}>
            <span>Журнал →</span>
          </LiquidButton>
        </div>
      </div>

      {!job ? (
        <div className="glass-island flex flex-1 items-center justify-center rounded-3xl p-12 text-center text-sm text-[#BFAED0]">
          Выберите задание из списка выше или запустите новое.
        </div>
      ) : (
        <>
          {/* PIPELINE HEADER ISLAND */}
          <section className="glass-island shrink-0 rounded-2xl p-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2.5">
                <h2 className="text-lg font-bold text-white">
                  {activeSummary?.site_host || `Site #${job.site_id}`}
                </h2>
                <span className="rounded-lg bg-[#180E22] px-2 py-0.5 font-mono text-xs text-[#C7B6D6]">
                  #job-{job.id}
                </span>
                <StatusBadge status={job.status} />
                {actionMsg && (
                  <span className="rounded-full bg-[#F8C630]/20 px-3 py-0.5 text-xs text-[#F8C630]">
                    {actionMsg}
                  </span>
                )}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <span className="mr-1 font-mono text-xs text-[#C7B6D6]">
                  {keywords.length} ключей · {clusters.length} кластеров ·{" "}
                  <strong className="text-[#F8C630]">
                    ${job.total_cost_usd.toFixed(4)}
                  </strong>
                </span>

                <LiquidButton
                  size="sm"
                  variant="outline"
                  onClick={() => loadJobData(job.id)}
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                  <span>Обновить</span>
                </LiquidButton>

                {isActiveStatus(job.status) && (
                  <LiquidButton
                    size="sm"
                    variant="destructive"
                    disabled={actionBusy}
                    onClick={handleCancel}
                  >
                    <Square className="h-3.5 w-3.5 fill-current" />
                    <span>{confirmCancel ? "Точно остановить?" : "Остановить"}</span>
                  </LiquidButton>
                )}

                {(job.status === "failed" || job.status === "cancelled") && (
                  <LiquidButton
                    size="sm"
                    variant="gold"
                    disabled={actionBusy}
                    onClick={handleRetry}
                  >
                    <RotateCcw className="h-3.5 w-3.5" />
                    <span>Перезапустить</span>
                  </LiquidButton>
                )}

                {articles.some((a) => a.status === "checked" || a.status === "published") && (
                  <LiquidButton size="sm" variant="violet" onClick={handleExportZIP}>
                    <Download className="h-3.5 w-3.5" />
                    <span>Экспорт ZIP</span>
                  </LiquidButton>
                )}
              </div>
            </div>

            {/* 5-Step Progress Strip with hover explanations */}
            <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-5">
              {PIPELINE_STEPS.map((st) => {
                const done = stepIdx > st.idx || job.status === "done"
                const current = stepIdx === st.idx && isActiveStatus(job.status)
                return (
                  <InfoTooltip
                    key={st.idx}
                    title={st.label}
                    badge={st.badge}
                    description={st.desc}
                    side="bottom"
                    className="w-full"
                  >
                    <div
                      className={cn(
                        "flex w-full cursor-help items-center justify-between rounded-xl border px-3 py-2 text-xs font-medium transition",
                        current
                          ? "border-[#F8C630]/60 bg-[#724E91]/45 text-white shadow-[0_0_18px_rgba(114,78,145,0.4)]"
                          : done
                            ? "border-white/15 bg-[#2B163C]/80 text-[#E9DFF2]"
                            : "border-white/8 bg-[#180E22]/65 text-[#8E7AA3]"
                      )}
                    >
                      <span>{st.label}</span>
                      <span className="font-mono text-[10px]">
                        {current ? "live" : done ? "ok" : "—"}
                      </span>
                    </div>
                  </InfoTooltip>
                )
              })}
            </div>

            {/* Error Alert */}
            {job.last_error && (
              <div className="mt-3 flex items-start gap-2.5 rounded-xl border border-[#E54F6D]/45 bg-[#E54F6D]/12 px-3.5 py-2 text-xs text-[#FFB3C1]">
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-[#E54F6D]" />
                <span>{job.last_error}</span>
              </div>
            )}

            {/* Awaiting Approval Banner */}
            {job.status === "awaiting_approval" && (
              <div className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#F8C630]/45 bg-[#F8C630]/10 px-3.5 py-2">
                <div className="text-xs text-[#FFF3C4]">
                  <strong>Темы готовы к проверке.</strong> Отметьте нужные кластеры слева и
                  подтвердите запуск генерации ({approvedIDs.length} из {articles.length}).
                </div>
                <LiquidButton
                  size="sm"
                  variant="gold"
                  disabled={actionBusy || approvedIDs.length === 0}
                  onClick={handleApprove}
                >
                  <CheckCircle2 className="h-4 w-4" />
                  <span>Генерировать выбранные ({approvedIDs.length})</span>
                </LiquidButton>
              </div>
            )}
          </section>

          {/* CORE SPLIT VIEW (fills remaining viewport height with internal scroll) */}
          <section className="grid min-h-0 flex-1 gap-4 lg:grid-cols-12">
            {/* Left: Clusters & Planned Articles */}
            <div className="glass-island flex min-h-0 flex-col rounded-2xl p-4 lg:col-span-4">
              <div className="mb-2.5 flex shrink-0 items-center justify-between">
                <InfoLabel
                  label={<span className="text-sm font-bold text-white">Кластеры тем и статьи</span>}
                  title="Кластеры семантического ядра"
                  badge="pgvector"
                  description="Группы близких по смыслу запросов из Вордстата. Нажмите на карточку, чтобы отфильтровать таблицу ключей справа."
                />
                <button
                  type="button"
                  onClick={() => setSelectedClusterID(null)}
                  className="cursor-pointer font-mono text-[11px] text-[#F8C630] hover:underline"
                >
                  Все ({clusters.length})
                </button>
              </div>

              <div className="min-h-0 flex-1 space-y-2.5 overflow-y-auto pr-1">
                {articles.length === 0 && clusters.length === 0 ? (
                  <div className="rounded-2xl border border-white/10 bg-[#180E22]/60 p-6 text-center text-xs text-[#BFAED0]">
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
                        onClick={() => setSelectedClusterID(art.cluster_id)}
                        className={cn(
                          "cursor-pointer rounded-2xl border p-3 transition-all",
                          isSelected
                            ? "border-[#F8C630]/60 bg-[#2E153E]/90"
                            : "border-white/10 bg-[#180E22]/75 hover:border-white/25"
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
                                className="mt-1 h-4 w-4 accent-[#F8C630]"
                              />
                            )}
                            <div className="min-w-0">
                              <div className="line-clamp-2 text-xs font-semibold text-white">
                                {art.title || cl?.name || `Статья #${art.id}`}
                              </div>
                              <div className="mt-1 flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-[#BFAED0]">
                                {cl?.intent && (
                                  <InfoTooltip
                                    title={GLOSSARY.intent.title}
                                    badge={cl.intent}
                                    description={GLOSSARY.intent.description}
                                  >
                                    <span className="cursor-help rounded bg-[#371949] px-1.5 py-0.5 text-[#E9DFF2]">
                                      {cl.intent}
                                    </span>
                                  </InfoTooltip>
                                )}
                                {cl && (
                                  <InfoTooltip
                                    title={GLOSSARY.score.title}
                                    badge={cl.score.toFixed(2)}
                                    description={GLOSSARY.score.description}
                                  >
                                    <span className="cursor-help text-[#F8C630]">
                                      score {cl.score.toFixed(2)}
                                    </span>
                                  </InfoTooltip>
                                )}
                              </div>
                            </div>
                          </div>
                          <StatusBadge status={art.status} />
                        </div>

                        <div className="mt-2.5 flex items-center justify-between border-t border-white/8 pt-2">
                          <span className="font-mono text-[10px] text-[#BFAED0]">
                            article #{art.id} · попыток: {art.attempts}
                          </span>
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation()
                              onOpenArticle(art.id)
                            }}
                            className="inline-flex cursor-pointer items-center gap-1 text-xs font-semibold text-[#F8C630] hover:underline"
                          >
                            <FileText className="h-3.5 w-3.5" />
                            <span>Открыть статью →</span>
                          </button>
                        </div>
                      </div>
                    )
                  })
                )}
              </div>
            </div>

            {/* Right: Wordstat Keywords / Audit Events / LLM Calls */}
            <div className="glass-island flex min-h-0 flex-col rounded-2xl p-4 lg:col-span-8">
              <div className="mb-3 flex shrink-0 flex-wrap items-center justify-between gap-3">
                <div className="inline-flex rounded-xl bg-[#180E22]/85 p-1">
                  {[
                    { id: "keywords", label: `Ключи Wordstat (${filteredKeywords.length})`, icon: Hash },
                    { id: "events", label: `Журнал событий (${events.length})`, icon: Clock },
                    { id: "llm", label: `Вызовы LLM (${llmCalls.length})`, icon: Terminal },
                  ].map((tab) => {
                    const Icon = tab.icon
                    return (
                      <button
                        key={tab.id}
                        type="button"
                        onClick={() => setRightTab(tab.id as "keywords" | "events" | "llm")}
                        className={cn(
                          "inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition",
                          rightTab === tab.id
                            ? "bg-[#724E91] text-white"
                            : "text-[#BFAED0] hover:text-white"
                        )}
                      >
                        <Icon className="h-3.5 w-3.5" />
                        <span>{tab.label}</span>
                      </button>
                    )
                  })}
                </div>
              </div>

              {/* Tab 1: Keywords Table */}
              {rightTab === "keywords" && (
                <div className="min-h-0 flex-1 overflow-auto rounded-2xl border border-white/10 bg-[#180E22]/70">
                  <table className="w-full text-left text-xs">
                    <thead className="sticky top-0 z-10 bg-[#22162B] font-mono text-[11px] text-[#BFAED0]">
                      <tr>
                        <th className="px-4 py-2.5">
                          <InfoLabel
                            label="Запрос (Wordstat)"
                            title={GLOSSARY.wordstat.title}
                            badge={GLOSSARY.wordstat.badge}
                            description={GLOSSARY.wordstat.description}
                            side="bottom"
                            showIcon={false}
                          />
                        </th>
                        <th className="px-3 py-2.5 text-right">
                          <InfoLabel
                            label="Показы"
                            title="Частотность в месяц"
                            badge="Wordstat"
                            description="Количество показов поискового запроса в Яндексе за последний месяц по выбранному региону."
                            side="bottom"
                            showIcon={false}
                          />
                        </th>
                        <th className="px-3 py-2.5 text-center">
                          <InfoLabel
                            label="Группа"
                            title={GLOSSARY.freqGroup.title}
                            badge={GLOSSARY.freqGroup.badge}
                            description={GLOSSARY.freqGroup.description}
                            side="bottom"
                            showIcon={false}
                          />
                        </th>
                        <th className="px-3 py-2.5 text-right">
                          <InfoLabel
                            label="Score"
                            title={GLOSSARY.score.title}
                            badge={GLOSSARY.score.badge}
                            description={GLOSSARY.score.description}
                            side="bottom"
                            showIcon={false}
                          />
                        </th>
                        <th className="px-3 py-2.5 text-right">
                          <InfoLabel
                            label="Роль"
                            title="Роль ключа в статье"
                            badge="SEO"
                            description="«главный» — основной ключ для H1/Title; «доп.» — LSI и подзаголовки H2; «исключён» — отфильтрованный дубль или мусор."
                            side="bottom"
                            showIcon={false}
                          />
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-white/6">
                      {filteredKeywords.length === 0 ? (
                        <tr>
                          <td colSpan={5} className="p-8 text-center text-[#8E7AA3]">
                            Ключевые запросы ещё не собраны.
                          </td>
                        </tr>
                      ) : (
                        filteredKeywords.map((kw) => {
                          const freq = FREQ_INFO[kw.freq_group ?? "low"] || FREQ_INFO.low
                          return (
                            <tr key={kw.id} className="hover:bg-white/[0.03]">
                              <td className="px-4 py-2 font-medium text-[#F8F4FC]">
                                {kw.phrase}
                              </td>
                              <td className="px-3 py-2 text-right font-mono text-[#E9DFF2]">
                                {kw.shows.toLocaleString("ru-RU")}
                              </td>
                              <td className="px-3 py-2 text-center font-mono text-[11px]">
                                <InfoTooltip
                                  title={freq.title}
                                  badge={freq.label}
                                  description={freq.desc}
                                >
                                  <span className="cursor-help rounded bg-white/8 px-2 py-0.5 text-[#C7B6D6]">
                                    {freq.label}
                                  </span>
                                </InfoTooltip>
                              </td>
                              <td className="px-3 py-2 text-right font-mono text-[#F8C630]">
                                {kw.score.toFixed(2)}
                              </td>
                              <td className="px-3 py-2 text-right">
                                {kw.is_main ? (
                                  <span className="rounded-full bg-[#F8C630]/20 px-2.5 py-0.5 font-mono text-[10px] font-semibold text-[#F8C630]">
                                    главный
                                  </span>
                                ) : kw.is_excluded ? (
                                  <span className="rounded-full bg-[#E54F6D]/20 px-2.5 py-0.5 font-mono text-[10px] text-[#FF9DB0]">
                                    исключён
                                  </span>
                                ) : (
                                  <span className="rounded-full bg-[#724E91]/30 px-2.5 py-0.5 font-mono text-[10px] text-[#E9DFF2]">
                                    доп.
                                  </span>
                                )}
                              </td>
                            </tr>
                          )
                        })
                      )}
                    </tbody>
                  </table>
                </div>
              )}

              {/* Tab 2: Audit Timeline Events */}
              {rightTab === "events" && (
                <div className="min-h-0 flex-1 space-y-2 overflow-y-auto pr-1">
                  {events.length === 0 ? (
                    <div className="rounded-2xl border border-white/10 bg-[#180E22]/60 p-8 text-center text-xs text-[#8E7AA3]">
                      Событий пока нет.
                    </div>
                  ) : (
                    events.map((ev) => (
                      <div
                        key={ev.id}
                        className="flex items-start justify-between gap-3 rounded-xl border border-white/8 bg-[#180E22]/75 px-4 py-2.5 text-xs"
                      >
                        <div className="space-y-0.5">
                          <div className="flex items-center gap-2">
                            <span className="rounded bg-[#371949] px-2 py-0.5 font-mono text-[10px] text-[#F8C630]">
                              {ev.event_type}
                            </span>
                            {ev.article_id && (
                              <span className="font-mono text-[10px] text-[#BFAED0]">
                                article #{ev.article_id}
                              </span>
                            )}
                          </div>
                          <p className="text-[#F8F4FC]">{ev.message}</p>
                        </div>
                        <span className="shrink-0 font-mono text-[10px] text-[#8E7AA3]">
                          {new Date(ev.created_at).toLocaleTimeString("ru-RU")}
                        </span>
                      </div>
                    ))
                  )}
                </div>
              )}

              {/* Tab 3: LLM Calls Log */}
              {rightTab === "llm" && (
                <div className="min-h-0 flex-1 overflow-auto rounded-2xl border border-white/10 bg-[#180E22]/70">
                  <table className="w-full text-left text-xs">
                    <thead className="sticky top-0 z-10 bg-[#22162B] font-mono text-[11px] text-[#BFAED0]">
                      <tr>
                        <th className="px-3 py-2.5">Шаг</th>
                        <th className="px-3 py-2.5">Модель</th>
                        <th className="px-3 py-2.5 text-right">Токены (in/out)</th>
                        <th className="px-3 py-2.5 text-right">Время</th>
                        <th className="px-3 py-2.5 text-right">Цена</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-white/6 font-mono text-[11px]">
                      {llmCalls.map((c) => (
                        <tr key={c.id} className="hover:bg-white/[0.03]">
                          <td className="px-3 py-2 text-[#E9DFF2]">{c.step}</td>
                          <td className="px-3 py-2 text-[#C7B6D6]">
                            {c.provider} / {c.model}
                          </td>
                          <td className="px-3 py-2 text-right text-[#E9DFF2]">
                            {c.prompt_tokens} / {c.completion_tokens}
                          </td>
                          <td className="px-3 py-2 text-right text-[#BFAED0]">
                            {(c.duration_ms / 1000).toFixed(1)}s
                          </td>
                          <td className="px-3 py-2 text-right text-[#F8C630]">
                            ${c.cost_usd.toFixed(5)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </section>
        </>
      )}
    </div>
  )
}
