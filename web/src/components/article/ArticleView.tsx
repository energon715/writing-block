import { useCallback, useEffect, useState } from "react"
import Markdown from "react-markdown"
import {
  ArrowLeft,
  Check,
  ClipboardList,
  Copy,
  FileCode2,
  FileText,
  History,
  Loader2,
  RefreshCw,
  RotateCcw,
} from "lucide-react"
import { api, ArticleDetail, ArticleVersion, LLMCallItem } from "@/lib/api"
import { JobProgressSnapshot, useJobStream } from "@/hooks/useJobStream"
import { Button } from "@/components/ui/button"
import { StatusBadge } from "@/components/UnbloBrand"
import { QcSidebar } from "@/components/article/QcSidebar"
import { cn } from "@/lib/utils"

interface ArticleViewProps {
  articleID: number | null
  onBackToJob: (jobID: number) => void
  onBackToJournal: () => void
  onRefreshJobs: () => void
}

const TERMINAL_JOB_STATUSES = ["done", "failed", "cancelled"]
const TERMINAL_ARTICLE_STATUSES = ["checked", "published", "failed", "cancelled"]

export function ArticleView({
  articleID,
  onBackToJob,
  onBackToJournal,
  onRefreshJobs,
}: ArticleViewProps) {
  const [article, setArticle] = useState<ArticleDetail | null>(null)
  const [versions, setVersions] = useState<ArticleVersion[]>([])
  const [llmCalls, setLLMCalls] = useState<LLMCallItem[]>([])
  const [loading, setLoading] = useState(false)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [tab, setTab] = useState<"article" | "brief" | "markdown" | "versions">("article")

  const [copied, setCopied] = useState(false)
  const [showRegen, setShowRegen] = useState(false)
  const [feedback, setFeedback] = useState("")
  const [busy, setBusy] = useState(false)
  const [regenerating, setRegenerating] = useState(false)
  const [regenMessage, setRegenMessage] = useState<string | null>(null)
  const [notice, setNotice] = useState<{
    text: string
    tone: "neutral" | "success" | "danger"
  } | null>(null)

  const flashNotice = useCallback(
    (text: string, tone: "neutral" | "success" | "danger" = "neutral", ms = 4000) => {
      setNotice({ text, tone })
      window.setTimeout(() => setNotice(null), ms)
    },
    []
  )

  const loadArticle = useCallback(async (id: number) => {
    setLoading(true)
    setLoadError(null)
    try {
      const [a, v] = await Promise.all([
        api.getArticle(id),
        api.listArticleVersions(id),
      ])
      setArticle(a)
      setVersions(v.versions || [])
      const lc = await api.listJobLLMCalls(a.job_id)
      setLLMCalls((lc.llm_calls || []).filter((c) => c.article_id === id))
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : "Не удалось загрузить статью")
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    setRegenerating(false)
    setRegenMessage(null)
    setShowRegen(false)
    if (!articleID) {
      setArticle(null)
      return
    }
    loadArticle(articleID)
  }, [articleID, loadArticle])

  // Subscribe to live job progress while regenerating or while the article is
  // actively being generated so the UI refreshes automatically when finished.
  const isInProgress =
    regenerating ||
    article?.status === "pending" ||
    article?.status === "brief_ready"

  const handleSnapshot = useCallback(
    (snap: JobProgressSnapshot) => {
      if (!articleID || !article || snap.id !== article.job_id) return
      const target = snap.articles?.find((a) => a.id === articleID)
      if (snap.last_event?.message) {
        setRegenMessage(snap.last_event.message)
      }
      if (target) {
        setArticle((prev) => (prev ? { ...prev, status: target.status } : prev))
      }

      const finished =
        TERMINAL_JOB_STATUSES.includes(snap.status) ||
        (target && TERMINAL_ARTICLE_STATUSES.includes(target.status))

      if (finished) {
        setRegenerating(false)
        setRegenMessage(null)
        loadArticle(articleID)
        onRefreshJobs()
        if (regenerating) {
          if (target?.status === "failed" || snap.status === "failed") {
            flashNotice("Перегенерация завершилась с ошибкой", "danger", 5000)
          } else {
            flashNotice("Новая версия статьи готова", "success", 4500)
          }
        }
      }
    },
    [articleID, article, regenerating, loadArticle, onRefreshJobs, flashNotice]
  )

  useJobStream(article?.job_id ?? null, Boolean(article && isInProgress), handleSnapshot)

  function handleCopy() {
    if (!article?.body) return
    navigator.clipboard.writeText(article.body)
    setCopied(true)
    window.setTimeout(() => setCopied(false), 2000)
  }

  async function handleRegenerate() {
    if (!article) return
    setBusy(true)
    try {
      await api.regenerateArticle(article.id, feedback)
      setFeedback("")
      setShowRegen(false)
      setRegenerating(true)
      setRegenMessage("Статья поставлена в очередь на перегенерацию...")
      setArticle((prev) => (prev ? { ...prev, status: "pending" } : prev))
      flashNotice("Прошлая версия сохранена в снапшотах", "neutral", 3500)
      onRefreshJobs()
    } catch (e) {
      flashNotice(
        e instanceof Error ? e.message : "Ошибка перегенерации",
        "danger",
        5000
      )
    } finally {
      setBusy(false)
    }
  }

  async function handleRestore(versionNum: number) {
    if (!article) return
    setBusy(true)
    try {
      const restored = await api.restoreArticleVersion(article.id, versionNum)
      setArticle(restored)
      flashNotice(`Восстановлен снапшот v${versionNum}`, "success")
      await loadArticle(article.id)
    } catch (e) {
      flashNotice(
        e instanceof Error ? e.message : "Ошибка восстановления",
        "danger"
      )
    } finally {
      setBusy(false)
    }
  }

  if (!articleID) {
    return (
      <div className="mx-auto max-w-4xl">
        <div className="surface rounded-xl px-6 py-12 text-center">
          <p className="text-sm text-[var(--text-secondary)]">
            Статья не выбрана. Откройте любую статью из журнала или очереди заданий.
          </p>
          <Button variant="outline" size="sm" onClick={onBackToJournal} className="mt-4">
            Перейти в журнал →
          </Button>
        </div>
      </div>
    )
  }

  if (!article && loading) {
    return (
      <div className="mx-auto max-w-6xl py-16 text-center text-xs text-[var(--text-muted)]">
        Загрузка статьи #{articleID}...
      </div>
    )
  }

  if (!article) {
    return (
      <div className="mx-auto max-w-4xl">
        <div className="surface rounded-xl px-6 py-12 text-center">
          <p className="text-sm text-[var(--text-secondary)]">
            {loadError || `Статья #${articleID} не найдена.`}
          </p>
          <Button variant="outline" size="sm" onClick={onBackToJournal} className="mt-4">
            Вернуться в журнал
          </Button>
        </div>
      </div>
    )
  }

  const titleLen = article.meta_title?.length || 0
  const descLen = article.meta_description?.length || 0

  return (
    <div className="mx-auto w-full max-w-6xl space-y-4">
      {/* Breadcrumb */}
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--text-secondary)]">
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => onBackToJob(article.job_id)}
            className="inline-flex cursor-pointer items-center gap-1.5 hover:text-[var(--text-primary)]"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            <span>К заданию #{article.job_id}</span>
          </button>
          <span className="text-[var(--text-muted)]">/</span>
          <button
            type="button"
            onClick={onBackToJournal}
            className="cursor-pointer hover:text-[var(--text-primary)]"
          >
            Журнал
          </button>
        </div>
        <span className="font-mono text-[11px] text-[var(--text-muted)]">
          article #{article.id} · попыток: {article.attempts}
        </span>
      </div>

      {/* Live regeneration status banner */}
      {isInProgress && (
        <div
          style={{
            backgroundColor: "var(--accent-soft)",
            borderColor: "var(--accent-border)",
          }}
          className="flex items-center justify-between gap-3 rounded-xl border px-4 py-2.5 text-xs text-[var(--text-primary)]"
        >
          <span className="flex items-center gap-2 font-medium">
            <Loader2
              className="h-3.5 w-3.5 animate-spin"
              style={{ color: "var(--accent)" }}
            />
            <span>
              {regenerating ? "Идёт перегенерация…" : "Статья в работе…"}
              {regenMessage && (
                <span className="ml-1.5 font-normal text-[var(--text-secondary)]">
                  {regenMessage}
                </span>
              )}
            </span>
          </span>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">
            обновится автоматически
          </span>
        </div>
      )}

      {notice && (
        <div
          style={
            notice.tone === "success"
              ? {
                  backgroundColor: "var(--success-soft)",
                  borderColor: "var(--success-border)",
                  color: "var(--success-text)",
                }
              : notice.tone === "danger"
                ? {
                    backgroundColor: "var(--danger-soft)",
                    borderColor: "var(--danger-border)",
                    color: "var(--danger-text)",
                  }
                : undefined
          }
          className={cn(
            "rounded-xl border px-4 py-2 text-xs",
            notice.tone === "neutral" && "surface-subtle text-[var(--text-primary)]"
          )}
        >
          {notice.text}
        </div>
      )}

      <div className="grid items-start gap-4 lg:grid-cols-12">
        {/* Main content column */}
        <section className="surface rounded-xl p-5 lg:col-span-8">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-default)] pb-3.5">
            <div className="inline-flex flex-wrap rounded-lg border border-[var(--border-default)] bg-[var(--bg-subtle)] p-0.5">
              {[
                { id: "article" as const, label: "Статья", icon: FileText },
                { id: "brief" as const, label: "Бриф", icon: ClipboardList },
                { id: "markdown" as const, label: "Markdown", icon: FileCode2 },
                {
                  id: "versions" as const,
                  label: `Снапшоты (${versions.length})`,
                  icon: History,
                },
              ].map((t) => {
                const Icon = t.icon
                const active = tab === t.id
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => setTab(t.id)}
                    className={cn(
                      "inline-flex cursor-pointer items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                      active
                        ? "bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs"
                        : "text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                    )}
                  >
                    <Icon className="h-3.5 w-3.5" />
                    <span>{t.label}</span>
                  </button>
                )
              })}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <StatusBadge status={article.status} />
              <Button size="sm" variant="outline" onClick={handleCopy}>
                {copied ? (
                  <Check
                    className="h-3.5 w-3.5"
                    style={{ color: "var(--success-text)" }}
                  />
                ) : (
                  <Copy className="h-3.5 w-3.5" />
                )}
                <span>{copied ? "Скопировано" : "Копировать MD"}</span>
              </Button>
              <Button
                size="sm"
                variant="secondary"
                disabled={isInProgress}
                onClick={() => setShowRegen((v) => !v)}
              >
                <RefreshCw className="h-3.5 w-3.5" />
                <span>Перегенерировать</span>
              </Button>
            </div>
          </div>

          {showRegen && (
            <div className="surface-subtle mt-4 space-y-2.5 rounded-lg p-3.5">
              <div className="text-xs font-semibold text-[var(--text-primary)]">
                Перегенерировать статью #{article.id}
              </div>
              <p className="text-[11px] text-[var(--text-muted)]">
                Текущая версия автоматически сохранится во вкладке «Снапшоты».
              </p>
              <textarea
                rows={2}
                value={feedback}
                onChange={(e) => setFeedback(e.target.value)}
                placeholder="Опционально: редакторские правки (например, добавь примеры и сократи вступление)"
                className="field w-full rounded-lg p-2.5 text-xs"
              />
              <div className="flex justify-end gap-2">
                <Button size="sm" variant="ghost" onClick={() => setShowRegen(false)}>
                  Отмена
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  disabled={busy}
                  onClick={handleRegenerate}
                >
                  <span>Запустить</span>
                </Button>
              </div>
            </div>
          )}

          {/* SERP Meta strip */}
          {tab === "article" && (
            <div className="surface-subtle mt-4 space-y-1.5 rounded-lg px-3.5 py-2.5 text-xs">
              <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                  <span className="shrink-0 rounded border border-[var(--border-default)] bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] font-medium text-[var(--text-secondary)]">
                    TITLE
                  </span>
                  <span className="truncate font-medium text-[var(--text-primary)]">
                    {article.meta_title || "—"}
                  </span>
                </div>
                <span
                  className="shrink-0 font-mono text-[11px]"
                  style={{
                    color:
                      titleLen <= 60 ? "var(--text-muted)" : "var(--danger-text)",
                  }}
                >
                  {titleLen} / 60
                </span>
              </div>
              <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                  <span className="shrink-0 rounded border border-[var(--border-default)] bg-[var(--bg-surface)] px-1.5 py-0.5 font-mono text-[10px] font-medium text-[var(--text-secondary)]">
                    DESC
                  </span>
                  <span className="truncate text-[var(--text-secondary)]">
                    {article.meta_description || "—"}
                  </span>
                </div>
                <span
                  className="shrink-0 font-mono text-[11px]"
                  style={{
                    color:
                      descLen <= 160 ? "var(--text-muted)" : "var(--danger-text)",
                  }}
                >
                  {descLen} / 160
                </span>
              </div>
            </div>
          )}

          <div className="mt-5">
            {tab === "article" && (
              <div className="article-prose">
                {article.body ? (
                  <Markdown>{article.body}</Markdown>
                ) : (
                  <p className="text-sm text-[var(--text-muted)]">
                    Текст статьи ещё генерируется или отсутствует.
                  </p>
                )}
              </div>
            )}

            {tab === "brief" && (
              <div className="space-y-3 text-xs">
                {article.brief ? (
                  <>
                    <div className="grid gap-3 sm:grid-cols-2">
                      <div className="surface-subtle rounded-lg p-3.5">
                        <div className="text-[11px] text-[var(--text-muted)]">
                          Главный ключ
                        </div>
                        <div className="mt-1 text-sm font-semibold text-[var(--text-primary)]">
                          {article.brief.main_keyword || "—"}
                        </div>
                      </div>
                      <div className="surface-subtle rounded-lg p-3.5">
                        <div className="text-[11px] text-[var(--text-muted)]">
                          Интент и объём
                        </div>
                        <div className="mt-1 text-sm font-semibold text-[var(--text-primary)]">
                          {article.brief.intent || "—"} · {article.brief.min_words}–
                          {article.brief.max_words} слов
                        </div>
                      </div>
                    </div>

                    <div className="surface-subtle rounded-lg p-3.5">
                      <div className="text-[11px] text-[var(--text-muted)]">
                        Дополнительные ключи
                      </div>
                      <div className="mt-2 flex flex-wrap gap-1.5">
                        {(article.brief.secondary_keywords || []).map((k, idx) => (
                          <span
                            key={idx}
                            className="rounded-md border border-[var(--border-default)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] text-[var(--text-secondary)]"
                          >
                            {k}
                          </span>
                        ))}
                      </div>
                    </div>

                    <div className="surface-subtle rounded-lg p-3.5">
                      <div className="text-[11px] text-[var(--text-muted)]">
                        Структура H2
                      </div>
                      <ul className="mt-2 list-disc space-y-1 pl-4 text-[var(--text-primary)]">
                        {(article.brief.h2_sections || []).map((s, idx) => (
                          <li key={idx}>{s}</li>
                        ))}
                      </ul>
                    </div>

                    {(article.brief.tone || article.brief.target_audience) && (
                      <div className="surface-subtle rounded-lg p-3.5">
                        <div className="text-[11px] text-[var(--text-muted)]">
                          Тон и целевая аудитория
                        </div>
                        {article.brief.tone && (
                          <p className="mt-1 text-[var(--text-primary)]">
                            {article.brief.tone}
                          </p>
                        )}
                        {article.brief.target_audience && (
                          <p className="mt-1 text-[var(--text-secondary)]">
                            {article.brief.target_audience}
                          </p>
                        )}
                      </div>
                    )}
                  </>
                ) : (
                  <p className="text-[var(--text-muted)]">Бриф ещё не сформирован.</p>
                )}
              </div>
            )}

            {tab === "markdown" && (
              <pre className="surface-subtle overflow-x-auto whitespace-pre-wrap rounded-lg p-4 font-mono text-xs leading-relaxed text-[var(--text-primary)]">
                {article.body || ""}
              </pre>
            )}

            {tab === "versions" && (
              <div className="space-y-2.5">
                {versions.length === 0 ? (
                  <div className="surface-subtle rounded-lg px-4 py-8 text-center text-xs text-[var(--text-muted)]">
                    Снапшоты создаются автоматически при каждой генерации и
                    перегенерации.
                  </div>
                ) : (
                  versions.map((v) => (
                    <div key={v.id} className="surface-subtle rounded-lg p-3.5">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="rounded border border-[var(--border-default)] bg-[var(--bg-surface)] px-2 py-0.5 font-mono text-xs font-semibold text-[var(--text-primary)]">
                            v{v.version_num}
                          </span>
                          <span className="font-mono text-[11px] text-[var(--text-secondary)]">
                            {v.reason}
                          </span>
                          <span className="font-mono text-[11px] text-[var(--text-muted)]">
                            {new Date(v.created_at).toLocaleString("ru-RU")}
                          </span>
                        </div>
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={busy || isInProgress}
                          onClick={() => handleRestore(v.version_num)}
                        >
                          <RotateCcw className="h-3.5 w-3.5" />
                          <span>Восстановить</span>
                        </Button>
                      </div>
                      <div className="mt-2 text-xs font-medium text-[var(--text-primary)]">
                        {v.title || "Без заголовка"}
                      </div>
                      {v.body && (
                        <p className="mt-1 line-clamp-2 text-[11px] text-[var(--text-muted)]">
                          {v.body}
                        </p>
                      )}
                    </div>
                  ))
                )}
              </div>
            )}
          </div>
        </section>

        <QcSidebar article={article} llmCalls={llmCalls} />
      </div>
    </div>
  )
}
