import { useState, useEffect, useCallback } from "react"
import {
  Archive,
  ArchiveRestore,
  ChevronLeft,
  ChevronRight,
  FileText,
  FolderArchive,
  Search,
  Trash2,
  Sparkles,
} from "lucide-react"
import { api, JobSummary, JournalArticleItem } from "@/lib/api"
import { LiquidButton } from "@/components/ui/button"
import { GlassSelect } from "@/components/ui/glass-controls"
import { GLOSSARY, InfoLabel, InfoTooltip } from "@/components/ui/info-tooltip"
import { StatusBadge, isActiveStatus } from "@/components/UnbloBrand"
import { cn } from "@/lib/utils"

interface JournalViewProps {
  onOpenArticle: (articleID: number) => void
  onSelectJob: (jobID: number) => void
  onRefreshActiveJobs: () => void
}

const PAGE_SIZE = 20

export function JournalView({
  onOpenArticle,
  onSelectJob,
  onRefreshActiveJobs,
}: JournalViewProps) {
  const [section, setSection] = useState<"articles" | "jobs">("articles")
  const [search, setSearch] = useState("")
  const [debouncedSearch, setDebouncedSearch] = useState("")
  const [statusFilter, setStatusFilter] = useState("")
  const [archiveFilter, setArchiveFilter] = useState<"all" | "active" | "archived">("all")
  const [page, setPage] = useState(0)

  const [articles, setArticles] = useState<JournalArticleItem[]>([])
  const [articlesTotal, setArticlesTotal] = useState(0)

  const [jobs, setJobs] = useState<JobSummary[]>([])
  const [jobsTotal, setJobsTotal] = useState(0)

  const [loading, setLoading] = useState(false)
  const [confirmClear, setConfirmClear] = useState(false)
  const [confirmDeleteID, setConfirmDeleteID] = useState<number | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search.trim())
      setPage(0)
    }, 250)
    return () => clearTimeout(t)
  }, [search])

  useEffect(() => {
    if (!confirmClear) return
    const t = setTimeout(() => setConfirmClear(false), 3500)
    return () => clearTimeout(t)
  }, [confirmClear])

  useEffect(() => {
    if (confirmDeleteID === null) return
    const t = setTimeout(() => setConfirmDeleteID(null), 3500)
    return () => clearTimeout(t)
  }, [confirmDeleteID])

  const loadData = useCallback(async () => {
    setLoading(true)
    try {
      if (section === "articles") {
        const res = await api.listArticlesJournal({
          q: debouncedSearch || undefined,
          status: statusFilter || undefined,
          archived: archiveFilter,
          limit: PAGE_SIZE,
          offset: page * PAGE_SIZE,
        })
        setArticles(res.articles || [])
        setArticlesTotal(res.total || 0)
      } else {
        const res = await api.listJobs({
          q: debouncedSearch || undefined,
          status: statusFilter || undefined,
          archived: archiveFilter,
          limit: PAGE_SIZE,
          offset: page * PAGE_SIZE,
        })
        setJobs(res.jobs || [])
        setJobsTotal(res.total || 0)
      }
    } finally {
      setLoading(false)
    }
  }, [section, debouncedSearch, statusFilter, archiveFilter, page])

  useEffect(() => {
    loadData()
  }, [loadData])

  function flashNotice(text: string) {
    setNotice(text)
    setTimeout(() => setNotice(null), 3500)
  }

  async function handleArchiveCompleted() {
    if (!confirmClear) {
      setConfirmClear(true)
      return
    }
    try {
      const res = await api.archiveCompletedJobs()
      setConfirmClear(false)
      flashNotice(
        res.archived_count > 0
          ? `Перенесено в архив: ${res.archived_count} завершённых заданий`
          : "Актуальный список уже чист"
      )
      await loadData()
      onRefreshActiveJobs()
    } catch (e) {
      flashNotice(e instanceof Error ? e.message : "Ошибка архивации")
    }
  }

  async function handleToggleArchiveJob(j: JobSummary) {
    try {
      if (j.archived_at) {
        await api.unarchiveJob(j.id)
        flashNotice(`Задание #${j.id} возвращено в актуальный список`)
      } else {
        await api.archiveJob(j.id)
        flashNotice(`Задание #${j.id} перенесено в архив`)
      }
      await loadData()
      onRefreshActiveJobs()
    } catch (e) {
      flashNotice(e instanceof Error ? e.message : "Ошибка изменения статуса архива")
    }
  }

  async function handleDeleteJob(id: number) {
    if (confirmDeleteID !== id) {
      setConfirmDeleteID(id)
      return
    }
    try {
      await api.deleteJob(id)
      setConfirmDeleteID(null)
      flashNotice(`Задание #${id} удалено навсегда`)
      await loadData()
      onRefreshActiveJobs()
    } catch (e) {
      flashNotice(e instanceof Error ? e.message : "Ошибка удаления")
    }
  }

  const total = section === "articles" ? articlesTotal : jobsTotal
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <div className="mx-auto flex w-full max-w-[1440px] flex-col gap-3 px-4 py-3 lg:h-full lg:overflow-hidden">
      {/* Header + Controls Island */}
      <section className="glass-island shrink-0 rounded-2xl p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl border border-[#F8C630]/35 bg-[#F8C630]/15 text-[#F8C630]">
              <FolderArchive className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-base font-bold text-white">Журнал и архив</h2>
              <p className="text-xs text-[#BFAED0]">
                Полная история всех статей и заданий с поиском и пагинацией — актуальный
                список можно чистить без потери данных
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {notice && (
              <span className="rounded-full border border-[#F8C630]/35 bg-[#F8C630]/15 px-3 py-1 text-xs text-[#F8C630]">
                {notice}
              </span>
            )}
            <InfoTooltip
              title={GLOSSARY.archive.title}
              badge={GLOSSARY.archive.badge}
              description={GLOSSARY.archive.description}
              side="bottom"
            >
              <LiquidButton
                size="sm"
                variant={confirmClear ? "gold" : "outline"}
                onClick={handleArchiveCompleted}
              >
                <Archive className="h-3.5 w-3.5" />
                <span>
                  {confirmClear
                    ? "Точно перенести завершённые в архив?"
                    : "Очистить актуальный список"}
                </span>
              </LiquidButton>
            </InfoTooltip>
          </div>
        </div>

        {/* Section Switch + Search + Filters */}
        <div className="mt-3.5 flex flex-col gap-2.5 lg:flex-row lg:items-center lg:justify-between">
          <div className="inline-flex rounded-xl bg-[#180E22]/85 p-1">
            <button
              type="button"
              onClick={() => {
                setSection("articles")
                setStatusFilter("")
                setPage(0)
              }}
              className={cn(
                "inline-flex cursor-pointer items-center gap-2 rounded-lg px-3.5 py-1.5 text-xs font-medium transition",
                section === "articles"
                  ? "bg-[#724E91] text-white"
                  : "text-[#BFAED0] hover:text-white"
              )}
            >
              <FileText className="h-3.5 w-3.5" />
              <span>Журнал статей</span>
            </button>
            <button
              type="button"
              onClick={() => {
                setSection("jobs")
                setStatusFilter("")
                setPage(0)
              }}
              className={cn(
                "inline-flex cursor-pointer items-center gap-2 rounded-lg px-3.5 py-1.5 text-xs font-medium transition",
                section === "jobs"
                  ? "bg-[#724E91] text-white"
                  : "text-[#BFAED0] hover:text-white"
              )}
            >
              <Sparkles className="h-3.5 w-3.5" />
              <span>Журнал заданий</span>
            </button>
          </div>

          <div className="flex flex-1 flex-wrap items-center justify-end gap-2">
            <div className="glass-field flex h-9 min-w-[220px] flex-1 items-center gap-2 rounded-xl px-3 lg:max-w-[340px]">
              <Search className="h-3.5 w-3.5 shrink-0 text-[#BFAED0]" />
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={
                  section === "articles"
                    ? "Поиск по заголовку, домену или теме..."
                    : "Поиск по домену или требованиям..."
                }
                className="w-full bg-transparent text-xs text-white placeholder:text-[#8E7AA3] focus:outline-none"
              />
            </div>

            <GlassSelect
              value={statusFilter}
              onChange={(v) => {
                setStatusFilter(v)
                setPage(0)
              }}
              compact
              className="w-[165px]"
              options={
                section === "articles"
                  ? [
                      { value: "", label: "Все статусы", dotColor: "#BFAED0" },
                      { value: "checked", label: "QC пройден", dotColor: "#34D399" },
                      { value: "published", label: "Опубликована", dotColor: "#10B981" },
                      { value: "generated", label: "Текст готов", dotColor: "#F8C630" },
                      { value: "failed", label: "Ошибка", dotColor: "#E54F6D" },
                      { value: "cancelled", label: "Отменена", dotColor: "#8E7AA3" },
                    ]
                  : [
                      { value: "", label: "Все статусы", dotColor: "#BFAED0" },
                      { value: "done", label: "Готово", dotColor: "#34D399" },
                      { value: "generating", label: "Генерация", dotColor: "#F8C630" },
                      { value: "failed", label: "Ошибка", dotColor: "#E54F6D" },
                      { value: "cancelled", label: "Отменено", dotColor: "#8E7AA3" },
                    ]
              }
            />

            <GlassSelect
              value={archiveFilter}
              onChange={(v) => {
                setArchiveFilter(v as "all" | "active" | "archived")
                setPage(0)
              }}
              compact
              align="right"
              className="w-[155px]"
              options={[
                { value: "all", label: "Все записи", dotColor: "#7E6BFF" },
                { value: "active", label: "Актуальные", dotColor: "#F8C630" },
                { value: "archived", label: "Только архив", dotColor: "#C7B6D6" },
              ]}
            />
          </div>
        </div>
      </section>

      {/* Main Paginated Table (fills remaining viewport height with sticky header) */}
      <section className="glass-island flex min-h-0 flex-1 flex-col overflow-hidden rounded-2xl p-4">
        <div className="mb-2.5 flex shrink-0 items-center justify-between px-1 text-xs text-[#BFAED0]">
          <span className="font-mono">
            Найдено: <strong className="text-white">{total}</strong>{" "}
            {section === "articles" ? "статей" : "заданий"}
          </span>
          {loading && <span className="font-mono text-[#F8C630]">Загрузка...</span>}
        </div>

        {section === "articles" ? (
          <div className="min-h-0 flex-1 overflow-auto rounded-2xl border border-white/10 bg-[#180E22]/75">
            <table className="w-full text-left text-xs">
              <thead className="sticky top-0 z-10 bg-[#22162B] font-mono text-[11px] text-[#BFAED0]">
                <tr>
                  <th className="px-4 py-2.5">Статья / Тема</th>
                  <th className="px-3 py-2.5">Сайт</th>
                  <th className="px-3 py-2.5 text-center">
                    <InfoLabel
                      label="QC"
                      title={GLOSSARY.qc.title}
                      badge={GLOSSARY.qc.badge}
                      description={GLOSSARY.qc.description}
                      details={[...GLOSSARY.qc.details]}
                      side="bottom"
                    />
                  </th>
                  <th className="px-3 py-2.5 text-right">Слова</th>
                  <th className="px-3 py-2.5 text-center">Статус</th>
                  <th className="px-3 py-2.5 text-right">Дата</th>
                  <th className="px-4 py-2.5 text-right">Действие</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-white/6">
                {articles.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="p-10 text-center text-[#8E7AA3]">
                      По выбранным фильтрам статей не найдено.
                    </td>
                  </tr>
                ) : (
                  articles.map((a) => {
                    const prog = a.qc_report?.programmatic
                    const judge = a.qc_report?.judge
                    const score = judge?.score
                    const words = prog?.word_count
                    return (
                      <tr
                        key={a.id}
                        onClick={() => onOpenArticle(a.id)}
                        className="cursor-pointer transition hover:bg-white/[0.04]"
                      >
                        <td className="max-w-[360px] px-4 py-2.5">
                          <div className="truncate font-semibold text-white">
                            {a.title || a.cluster_name || `Статья #${a.id}`}
                          </div>
                          <div className="mt-0.5 flex items-center gap-2 font-mono text-[10px] text-[#BFAED0]">
                            <span>#{a.id} · job #{a.job_id}</span>
                            {a.is_archived && (
                              <span className="rounded bg-white/10 px-1.5 py-0.5 text-[#C7B6D6]">
                                архив
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="px-3 py-2.5 font-mono text-[11px] text-[#E9DFF2]">
                          {a.site_host}
                        </td>
                        <td className="px-3 py-2.5 text-center font-mono text-[11px]">
                          {score != null ? (
                            <InfoTooltip
                              title={`QC-сводка статьи #${a.id}`}
                              badge={judge?.passed ? "PASSED" : "CHECK"}
                              description={
                                judge?.summary ||
                                "Статья прошла программный аудит goldmark и оценку LLM-судьи."
                              }
                              details={[
                                { label: "Оценка судьи", value: `${score.toFixed(1)} / 10`, accent: "gold" },
                                ...(prog
                                  ? [
                                      { label: "Слов / H2", value: `${prog.word_count} / ${prog.h2_count}`, accent: "emerald" as const },
                                      {
                                        label: "Плотность ключа",
                                        value: `${(prog.keyword_density * 100).toFixed(2)}%`,
                                        accent: prog.keyword_density <= 0.06 ? ("violet" as const) : ("coral" as const),
                                      },
                                    ]
                                  : []),
                              ]}
                            >
                              <span className="cursor-help rounded-md bg-[#F8C630]/15 px-2 py-0.5 font-semibold text-[#F8C630]">
                                {score.toFixed(1)}/10
                              </span>
                            </InfoTooltip>
                          ) : (
                            <span className="text-[#8E7AA3]">—</span>
                          )}
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono text-[11px] text-[#C7B6D6]">
                          {words ?? "—"}
                        </td>
                        <td className="px-3 py-2.5 text-center">
                          <StatusBadge status={a.status} />
                        </td>
                        <td className="px-3 py-2.5 text-right font-mono text-[11px] text-[#8E7AA3]">
                          {new Date(a.created_at).toLocaleDateString("ru-RU")}
                        </td>
                        <td className="px-4 py-2.5 text-right">
                          <span className="font-semibold text-[#F8C630] hover:underline">
                            Открыть →
                          </span>
                        </td>
                      </tr>
                    )
                  })
                )}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="min-h-0 flex-1 overflow-auto rounded-2xl border border-white/10 bg-[#180E22]/75">
            <table className="w-full text-left text-xs">
              <thead className="sticky top-0 z-10 bg-[#22162B] font-mono text-[11px] text-[#BFAED0]">
                <tr>
                  <th className="px-4 py-2.5">Задание / Сайт</th>
                  <th className="px-3 py-2.5 text-center">Статьи</th>
                  <th className="px-3 py-2.5 text-right">Расход</th>
                  <th className="px-3 py-2.5 text-center">Статус</th>
                  <th className="px-3 py-2.5 text-right">Создано</th>
                  <th className="px-4 py-2.5 text-right">Действия</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-white/6">
                {jobs.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="p-10 text-center text-[#8E7AA3]">
                      По выбранным фильтрам заданий не найдено.
                    </td>
                  </tr>
                ) : (
                  jobs.map((j) => (
                    <tr key={j.id} className="hover:bg-white/[0.03]">
                      <td className="px-4 py-2.5">
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-[11px] text-[#F8C630]">
                            #{j.id}
                          </span>
                          <span className="font-semibold text-white">{j.site_host}</span>
                          {j.archived_at && (
                            <span className="rounded bg-white/10 px-1.5 py-0.5 font-mono text-[10px] text-[#C7B6D6]">
                              в архиве
                            </span>
                          )}
                        </div>
                        {j.last_error && (
                          <div className="mt-0.5 max-w-[340px] truncate text-[11px] text-[#FF9DB0]">
                            {j.last_error}
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-2.5 text-center font-mono text-[#E9DFF2]">
                        {j.completed_articles} / {j.articles_count}
                      </td>
                      <td className="px-3 py-2.5 text-right font-mono text-[#F8C630]">
                        ${j.total_cost_usd.toFixed(4)}
                      </td>
                      <td className="px-3 py-2.5 text-center">
                        <StatusBadge status={j.status} />
                      </td>
                      <td className="px-3 py-2.5 text-right font-mono text-[11px] text-[#8E7AA3]">
                        {new Date(j.created_at).toLocaleString("ru-RU")}
                      </td>
                      <td className="px-4 py-2.5 text-right">
                        <div className="inline-flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={() => onSelectJob(j.id)}
                            className="cursor-pointer rounded-lg border border-white/10 bg-white/[0.05] px-2.5 py-1 text-[11px] font-medium text-white hover:bg-white/[0.12]"
                          >
                            Открыть
                          </button>

                          {!isActiveStatus(j.status) && (
                            <>
                              <button
                                type="button"
                                onClick={() => handleToggleArchiveJob(j)}
                                title={j.archived_at ? "Вернуть в актуальные" : "Перенести в архив"}
                                className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-white/10 bg-white/[0.05] px-2 py-1 text-[11px] text-[#F8C630] hover:bg-[#F8C630]/15"
                              >
                                {j.archived_at ? (
                                  <>
                                    <ArchiveRestore className="h-3.5 w-3.5" />
                                    <span>Вернуть</span>
                                  </>
                                ) : (
                                  <>
                                    <Archive className="h-3.5 w-3.5" />
                                    <span>В архив</span>
                                  </>
                                )}
                              </button>

                              <button
                                type="button"
                                onClick={() => handleDeleteJob(j.id)}
                                title="Удалить задание навсегда"
                                className={cn(
                                  "inline-flex cursor-pointer items-center gap-1 rounded-lg border px-2 py-1 text-[11px] transition",
                                  confirmDeleteID === j.id
                                    ? "border-[#E54F6D] bg-[#E54F6D]/30 text-white"
                                    : "border-white/10 bg-white/[0.04] text-[#FF9DB0] hover:bg-[#E54F6D]/15"
                                )}
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                                {confirmDeleteID === j.id && <span>Удалить?</span>}
                              </button>
                            </>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}

        {/* Pagination Bar */}
        {totalPages > 1 && (
          <div className="mt-3 flex shrink-0 items-center justify-between px-1">
            <span className="font-mono text-xs text-[#BFAED0]">
              Страница {page + 1} из {totalPages}
            </span>
            <div className="flex items-center gap-2">
              <LiquidButton
                size="sm"
                variant="outline"
                disabled={page <= 0}
                onClick={() => setPage((p) => Math.max(0, p - 1))}
              >
                <ChevronLeft className="h-3.5 w-3.5" />
                <span>Назад</span>
              </LiquidButton>
              <LiquidButton
                size="sm"
                variant="outline"
                disabled={page + 1 >= totalPages}
                onClick={() => setPage((p) => Math.min(totalPages - 1, p + 1))}
              >
                <span>Вперёд</span>
                <ChevronRight className="h-3.5 w-3.5" />
              </LiquidButton>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
