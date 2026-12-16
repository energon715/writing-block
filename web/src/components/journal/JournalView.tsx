import { useCallback, useEffect, useState } from "react"
import {
  Archive,
  ArchiveRestore,
  ChevronLeft,
  ChevronRight,
  Ellipsis,
  FileText,
  Layers,
  Search,
  Trash2,
} from "lucide-react"
import { api, JobSummary, JournalArticleItem } from "@/lib/api"
import { Button } from "@/components/ui/button"
import {
  GlassButtonGroup,
  GlassButtonGroupItem,
  GlassMenu,
  GlassMenuContent,
  GlassMenuItem,
  GlassMenuSeparator,
  GlassMenuTrigger,
  GlassSelect,
} from "@/components/liquid-glass"
import { InfoTooltip } from "@/components/ui/info-tooltip"
import { StatusBadge, isActiveStatus } from "@/components/UnbloBrand"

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
    const t = window.setTimeout(() => {
      setDebouncedSearch(search.trim())
      setPage(0)
    }, 250)
    return () => window.clearTimeout(t)
  }, [search])

  useEffect(() => {
    if (!confirmClear) return
    const t = window.setTimeout(() => setConfirmClear(false), 3500)
    return () => window.clearTimeout(t)
  }, [confirmClear])

  useEffect(() => {
    if (confirmDeleteID === null) return
    const t = window.setTimeout(() => setConfirmDeleteID(null), 3500)
    return () => window.clearTimeout(t)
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
    window.setTimeout(() => setNotice(null), 3500)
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
          ? `Перенесено в архив: ${res.archived_count}`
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
        flashNotice(`Задание #${j.id} возвращено в актуальные`)
      } else {
        await api.archiveJob(j.id)
        flashNotice(`Задание #${j.id} перенесено в архив`)
      }
      await loadData()
      onRefreshActiveJobs()
    } catch (e) {
      flashNotice(e instanceof Error ? e.message : "Ошибка изменения архива")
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
      flashNotice(`Задание #${id} удалено`)
      await loadData()
      onRefreshActiveJobs()
    } catch (e) {
      flashNotice(e instanceof Error ? e.message : "Ошибка удаления")
    }
  }

  const total = section === "articles" ? articlesTotal : jobsTotal
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  return (
    <div className="w-full space-y-3">
      <section className="surface rounded-[24px] p-3.5">
        <div className="flex flex-wrap items-center gap-2">
          <GlassButtonGroup aria-label="Раздел журнала">
            <GlassButtonGroupItem
              active={section === "articles"}
              tone={section === "articles" ? "accent2" : "default"}
              onClick={() => {
                setSection("articles")
                setStatusFilter("")
                setPage(0)
              }}
              className="gap-1.5"
            >
              <FileText />
              <span>Статьи</span>
            </GlassButtonGroupItem>
            <GlassButtonGroupItem
              active={section === "jobs"}
              tone={section === "jobs" ? "accent2" : "default"}
              onClick={() => {
                setSection("jobs")
                setStatusFilter("")
                setPage(0)
              }}
              className="gap-1.5"
            >
              <Layers />
              <span>Задания</span>
            </GlassButtonGroupItem>
          </GlassButtonGroup>

          <div className="field flex h-9 min-w-[200px] flex-1 items-center gap-2 rounded-full px-3.5">
            <Search className="h-3.5 w-3.5 shrink-0 text-[var(--text-muted)]" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={
                section === "articles"
                  ? "Поиск по заголовку, домену или теме..."
                  : "Поиск по домену или требованиям..."
              }
              className="w-full bg-transparent text-xs text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:outline-none"
            />
          </div>

          <GlassSelect
            value={statusFilter}
            onValueChange={(v) => {
              setStatusFilter(v)
              setPage(0)
            }}
            className="w-[162px]"
            ariaLabel="Фильтр по статусу"
            options={
              section === "articles"
                ? [
                    { value: "", label: "Все статусы" },
                    { value: "checked", label: "QC пройден" },
                    { value: "published", label: "Опубликована" },
                    { value: "generated", label: "Черновик" },
                    { value: "failed", label: "Ошибка" },
                    { value: "cancelled", label: "Отменена" },
                  ]
                : [
                    { value: "", label: "Все статусы" },
                    { value: "done", label: "Готово" },
                    { value: "generating", label: "Генерация" },
                    { value: "failed", label: "Ошибка" },
                    { value: "cancelled", label: "Отменено" },
                  ]
            }
          />

          <GlassSelect
            value={archiveFilter}
            onValueChange={(v) => {
              setArchiveFilter(v as "all" | "active" | "archived")
              setPage(0)
            }}
            align="right"
            className="w-[148px]"
            ariaLabel="Фильтр по архиву"
            options={[
              { value: "all", label: "Все записи" },
              { value: "active", label: "Актуальные" },
              { value: "archived", label: "Только архив" },
            ]}
          />

          <Button
            size="sm"
            variant={confirmClear ? "primary" : "outline"}
            onClick={handleArchiveCompleted}
          >
            <Archive className="h-3.5 w-3.5" />
            <span>{confirmClear ? "Точно в архив?" : "Очистить готовые"}</span>
          </Button>
        </div>
        {notice && (
          <div className="mt-2 px-1 text-xs font-medium text-[var(--text-secondary)]">
            {notice}
          </div>
        )}
      </section>

      <section className="surface overflow-hidden rounded-[24px]">
        <div className="flex items-center justify-between border-b border-[var(--border-default)] px-4 py-2.5 text-xs text-[var(--text-muted)]">
          <span className="font-mono">
            Найдено: <strong className="text-[var(--text-primary)]">{total}</strong>{" "}
            {section === "articles" ? "статей" : "заданий"}
          </span>
          {loading && <span className="font-mono">Загрузка...</span>}
        </div>

        <div className="overflow-x-auto">
          {section === "articles" ? (
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[var(--border-default)] bg-[var(--bg-subtle)] font-mono text-[11px] text-[var(--text-secondary)]">
                <tr>
                  <th className="px-4 py-2.5 font-medium">Статья / Тема</th>
                  <th className="px-3 py-2.5 font-medium">Сайт</th>
                  <th className="px-3 py-2.5 text-center font-medium">
                    <InfoTooltip
                      title="Quality Control (QC)"
                      description="Двухступенчатая проверка: программный аудит структуры и оценка LLM-судьи по 10-балльной шкале."
                      side="bottom"
                    >
                      <span className="cursor-help border-b border-dotted border-[var(--border-strong)]">
                        QC
                      </span>
                    </InfoTooltip>
                  </th>
                  <th className="px-3 py-2.5 text-right font-medium">Слова</th>
                  <th className="px-3 py-2.5 text-center font-medium">Статус</th>
                  <th className="px-3 py-2.5 text-right font-medium">Дата</th>
                  <th className="px-4 py-2.5 text-right font-medium">Действие</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-default)]">
                {articles.length === 0 ? (
                  <tr>
                    <td
                      colSpan={7}
                      className="px-4 py-12 text-center text-xs text-[var(--text-muted)]"
                    >
                      По выбранным фильтрам статей не найдено.
                    </td>
                  </tr>
                ) : (
                  articles.map((a) => {
                    const prog = a.qc_report?.programmatic
                    const judge = a.qc_report?.judge
                    const score = judge?.score
                    const tipLines = [
                      judge?.summary,
                      prog
                        ? `Слов: ${prog.word_count}, H2: ${prog.h2_count}, плотность: ${(
                            prog.keyword_density * 100
                          ).toFixed(2)}%`
                        : null,
                    ]
                      .filter(Boolean)
                      .join(" · ")

                    return (
                      <tr
                        key={a.id}
                        onClick={() => onOpenArticle(a.id)}
                        className="cursor-pointer transition-colors hover:bg-[var(--bg-subtle)]"
                      >
                        <td className="max-w-[520px] px-4 py-2.5">
                          <div className="truncate font-medium text-[var(--text-primary)]">
                            {a.title || a.cluster_name || `Статья #${a.id}`}
                          </div>
                          <div className="mt-0.5 flex items-center gap-2 font-mono text-[10px] text-[var(--text-muted)]">
                            <span>
                              #{a.id} · job #{a.job_id}
                            </span>
                            {a.is_archived && (
                              <span className="rounded-full border border-[var(--border-default)] bg-[var(--bg-subtle)] px-2 py-0.5">
                                архив
                              </span>
                            )}
                          </div>
                        </td>
                        <td className="px-3 py-3 font-mono text-[11px] text-[var(--text-secondary)]">
                          {a.site_host}
                        </td>
                        <td className="px-3 py-3 text-center font-mono text-[11px]">
                          {score != null ? (
                            <InfoTooltip
                              title={`QC #${a.id} · ${
                                judge?.passed ? "пройдено" : "нужна правка"
                              }`}
                              description={
                                tipLines || "Проверено программным аудитом и LLM-судьёй."
                              }
                            >
                              <span
                                style={{
                                  color: judge?.passed
                                    ? "var(--success-text)"
                                    : "var(--warning-text)",
                                }}
                                className="cursor-help font-semibold"
                              >
                                {score.toFixed(1)}/10
                              </span>
                            </InfoTooltip>
                          ) : (
                            <span className="text-[var(--text-muted)]">—</span>
                          )}
                        </td>
                        <td className="px-3 py-3 text-right font-mono text-[11px] text-[var(--text-secondary)]">
                          {prog?.word_count ?? "—"}
                        </td>
                        <td className="px-3 py-3 text-center">
                          <StatusBadge status={a.status} />
                        </td>
                        <td className="px-3 py-3 text-right font-mono text-[11px] text-[var(--text-muted)]">
                          {new Date(a.created_at).toLocaleDateString("ru-RU")}
                        </td>
                        <td className="px-4 py-3 text-right">
                          <span className="font-medium text-[var(--accent)]">
                            Открыть →
                          </span>
                        </td>
                      </tr>
                    )
                  })
                )}
              </tbody>
            </table>
          ) : (
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[var(--border-default)] bg-[var(--bg-subtle)] font-mono text-[11px] text-[var(--text-secondary)]">
                <tr>
                  <th className="px-4 py-2.5 font-medium">Задание / Сайт</th>
                  <th className="px-3 py-2.5 text-center font-medium">Статьи</th>
                  <th className="px-3 py-2.5 text-right font-medium">Расход</th>
                  <th className="px-3 py-2.5 text-center font-medium">Статус</th>
                  <th className="px-3 py-2.5 text-right font-medium">Создано</th>
                  <th className="px-4 py-2.5 text-right font-medium">Действия</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border-default)]">
                {jobs.length === 0 ? (
                  <tr>
                    <td
                      colSpan={6}
                      className="px-4 py-12 text-center text-xs text-[var(--text-muted)]"
                    >
                      По выбранным фильтрам заданий не найдено.
                    </td>
                  </tr>
                ) : (
                  jobs.map((j) => (
                    <tr
                      key={j.id}
                      className="transition-colors hover:bg-[var(--bg-subtle)]"
                    >
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-[11px] text-[var(--text-muted)]">
                            #{j.id}
                          </span>
                          <span className="font-medium text-[var(--text-primary)]">
                            {j.site_host}
                          </span>
                          {j.archived_at && (
                            <span className="rounded-full border border-[var(--border-default)] bg-[var(--bg-subtle)] px-2 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                              архив
                            </span>
                          )}
                        </div>
                        {j.last_error && (
                          <div
                            className="mt-0.5 max-w-[340px] truncate text-[11px]"
                            style={{ color: "var(--danger-text)" }}
                          >
                            {j.last_error}
                          </div>
                        )}
                      </td>
                      <td className="px-3 py-3 text-center font-mono text-[var(--text-secondary)]">
                        {j.completed_articles} / {j.articles_count}
                      </td>
                      <td className="px-3 py-3 text-right font-mono text-[var(--text-primary)]">
                        ${j.total_cost_usd.toFixed(4)}
                      </td>
                      <td className="px-3 py-3 text-center">
                        <StatusBadge status={j.status} />
                      </td>
                      <td className="px-3 py-3 text-right font-mono text-[11px] text-[var(--text-muted)]">
                        {new Date(j.created_at).toLocaleString("ru-RU")}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <GlassButtonGroup aria-label={`Действия для задания ${j.id}`}>
                          <GlassButtonGroup material="clear">
                            <GlassButtonGroupItem onClick={() => onSelectJob(j.id)}>
                              <span>Открыть</span>
                            </GlassButtonGroupItem>
                          </GlassButtonGroup>

                          {!isActiveStatus(j.status) && (
                            <GlassMenu>
                              <GlassButtonGroup>
                                <GlassMenuTrigger asChild>
                                  <GlassButtonGroupItem
                                    aria-label="Ещё действия"
                                    className="px-0"
                                  >
                                    <Ellipsis />
                                  </GlassButtonGroupItem>
                                </GlassMenuTrigger>
                              </GlassButtonGroup>
                              <GlassMenuContent align="end">
                                <GlassMenuItem onSelect={() => handleToggleArchiveJob(j)}>
                                  {j.archived_at ? (
                                    <>
                                      <ArchiveRestore />
                                      <span>Вернуть в актуальные</span>
                                    </>
                                  ) : (
                                    <>
                                      <Archive />
                                      <span>Перенести в архив</span>
                                    </>
                                  )}
                                </GlassMenuItem>
                                <GlassMenuSeparator />
                                <GlassMenuItem
                                  destructive
                                  closeOnSelect={confirmDeleteID === j.id}
                                  onSelect={() => handleDeleteJob(j.id)}
                                >
                                  <Trash2 />
                                  <span>
                                    {confirmDeleteID === j.id
                                      ? "Подтвердить удаление"
                                      : "Удалить навсегда"}
                                  </span>
                                </GlassMenuItem>
                              </GlassMenuContent>
                            </GlassMenu>
                          )}
                        </GlassButtonGroup>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}
        </div>

        {totalPages > 1 && (
          <div className="flex items-center justify-between border-t border-[var(--border-default)] px-4 py-3">
            <span className="font-mono text-xs text-[var(--text-muted)]">
              Страница {page + 1} из {totalPages}
            </span>
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={page <= 0}
                onClick={() => setPage((p) => Math.max(0, p - 1))}
              >
                <ChevronLeft className="h-3.5 w-3.5" />
                <span>Назад</span>
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={page + 1 >= totalPages}
                onClick={() => setPage((p) => Math.min(totalPages - 1, p + 1))}
              >
                <span>Вперёд</span>
                <ChevronRight className="h-3.5 w-3.5" />
              </Button>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
