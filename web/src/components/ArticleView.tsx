import { useState, useEffect, useCallback } from "react"
import Markdown from "react-markdown"
import {
  Copy,
  Check,
  RefreshCw,
  History,
  RotateCcw,
  CheckCircle2,
  XCircle,
  Sparkles,
  FileCode2,
  FileText,
  ClipboardList,
} from "lucide-react"
import { api, ArticleDetail, ArticleVersion, LLMCallItem } from "@/lib/api"
import { LiquidButton } from "@/components/ui/button"
import { StatusBadge } from "@/components/UnbloBrand"
import { cn } from "@/lib/utils"

interface ArticleViewProps {
  articleID: number | null
  onBackToCore: () => void
  onRefreshJobs: () => void
}

export function ArticleView({
  articleID,
  onBackToCore,
  onRefreshJobs,
}: ArticleViewProps) {
  const [article, setArticle] = useState<ArticleDetail | null>(null)
  const [versions, setVersions] = useState<ArticleVersion[]>([])
  const [llmCalls, setLLMCalls] = useState<LLMCallItem[]>([])
  const [tab, setTab] = useState<"article" | "brief" | "markdown" | "versions">("article")

  const [copied, setCopied] = useState(false)
  const [showRegen, setShowRegen] = useState(false)
  const [feedback, setFeedback] = useState("")
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)

  const loadArticle = useCallback(async (id: number) => {
    try {
      const [a, v] = await Promise.all([
        api.getArticle(id),
        api.listArticleVersions(id),
      ])
      setArticle(a)
      setVersions(v.versions || [])
      const lc = await api.listJobLLMCalls(a.job_id)
      setLLMCalls((lc.llm_calls || []).filter((c) => c.article_id === id))
    } catch {
      // ignore transient
    }
  }, [])

  useEffect(() => {
    if (!articleID) return
    loadArticle(articleID)
  }, [articleID, loadArticle])

  function handleCopy() {
    if (!article?.body) return
    navigator.clipboard.writeText(article.body)
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  async function handleRegenerate() {
    if (!article) return
    setBusy(true)
    try {
      await api.regenerateArticle(article.id, feedback)
      setFeedback("")
      setShowRegen(false)
      setNotice("Статья поставлена на перегенерацию (прошлая версия сохранена в снапшотах)")
      await loadArticle(article.id)
      onRefreshJobs()
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "Ошибка перегенерации")
    } finally {
      setBusy(false)
      setTimeout(() => setNotice(null), 4000)
    }
  }

  async function handleRestore(versionNum: number) {
    if (!article) return
    setBusy(true)
    try {
      const restored = await api.restoreArticleVersion(article.id, versionNum)
      setArticle(restored)
      setNotice(`Восстановлен снапшот v${versionNum}`)
      await loadArticle(article.id)
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "Ошибка восстановления")
    } finally {
      setBusy(false)
      setTimeout(() => setNotice(null), 3500)
    }
  }

  if (!articleID || !article) {
    return (
      <div className="mx-auto max-w-[1392px] px-4 pt-6">
        <div className="glass-island rounded-3xl p-12 text-center">
          <p className="text-sm text-[#C7B6D6]">
            Статья не выбрана. Откройте любую статью из вкладки «Ядро и очередь».
          </p>
          <LiquidButton variant="violet" size="sm" onClick={onBackToCore} className="mt-4">
            Перейти к заданиям →
          </LiquidButton>
        </div>
      </div>
    )
  }

  const qc = article.qc_report
  const prog = qc?.programmatic
  const judge = qc?.judge

  return (
    <div className="mx-auto w-full max-w-[1392px] px-4 pb-16 pt-5">
      <div className="grid gap-5 lg:grid-cols-12">
        {/* LEFT MAIN COLUMN: Article / Brief / Markdown / Snapshots (OpenPencil 03 — Статья и QC) */}
        <section className="glass-island flex flex-col rounded-3xl p-6 lg:col-span-8">
          {/* Action Toolbar */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-white/10 pb-4">
            <div className="inline-flex flex-wrap rounded-xl bg-[#180E22]/85 p-1">
              {[
                { id: "article", label: "Статья", icon: FileText },
                { id: "brief", label: "Бриф (ТЗ)", icon: ClipboardList },
                { id: "markdown", label: "Markdown", icon: FileCode2 },
                { id: "versions", label: `Снапшоты (${versions.length})`, icon: History },
              ].map((t) => {
                const Icon = t.icon
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => setTab(t.id as typeof tab)}
                    className={cn(
                      "inline-flex cursor-pointer items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition",
                      tab === t.id
                        ? "bg-[#724E91] text-white"
                        : "text-[#BFAED0] hover:text-white"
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

              <LiquidButton size="sm" variant="outline" onClick={handleCopy}>
                {copied ? <Check className="h-3.5 w-3.5 text-emerald-300" /> : <Copy className="h-3.5 w-3.5" />}
                <span>{copied ? "Скопировано" : "Копировать MD"}</span>
              </LiquidButton>

              <LiquidButton
                size="sm"
                variant="coral"
                onClick={() => setShowRegen((v) => !v)}
              >
                <RefreshCw className="h-3.5 w-3.5" />
                <span>Перегенерировать</span>
              </LiquidButton>
            </div>
          </div>

          {notice && (
            <div className="mt-4 rounded-xl border border-[#F8C630]/40 bg-[#F8C630]/12 px-4 py-2.5 text-xs text-[#FFF3C4]">
              {notice}
            </div>
          )}

          {/* Inline Regeneration Feedback Box */}
          {showRegen && (
            <div className="mt-4 space-y-2.5 rounded-2xl border border-[#E54F6D]/40 bg-[#180E22]/90 p-4">
              <div className="text-xs font-semibold text-white">
                Перегенерировать статью #{article.id} (текущая версия сохранится в снапшотах)
              </div>
              <textarea
                rows={2}
                value={feedback}
                onChange={(e) => setFeedback(e.target.value)}
                placeholder="Опционально: укажите редакторские правки (например, добавь больше практических примеров и убери канцеляризмы)"
                className="glass-field w-full rounded-xl p-2.5 text-xs text-white placeholder:text-[#8E7AA3]"
              />
              <div className="flex justify-end gap-2">
                <LiquidButton
                  size="sm"
                  variant="ghost"
                  onClick={() => setShowRegen(false)}
                >
                  Отмена
                </LiquidButton>
                <LiquidButton
                  size="sm"
                  variant="coral"
                  disabled={busy}
                  onClick={handleRegenerate}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  <span>Запустить перегенерацию</span>
                </LiquidButton>
              </div>
            </div>
          )}

          {/* SERP Meta Preview Strip */}
          {tab === "article" && (
            <div className="mt-4 space-y-2 rounded-2xl border border-white/10 bg-[#180E22]/75 p-4">
              <div className="flex items-center justify-between gap-2 text-xs">
                <div className="flex min-w-0 items-center gap-2">
                  <span className="shrink-0 rounded bg-[#371949] px-1.5 py-0.5 font-mono text-[10px] font-bold text-[#F8C630]">
                    TITLE
                  </span>
                  <span className="truncate font-medium text-white">
                    {article.meta_title || "—"}
                  </span>
                </div>
                <span
                  className={cn(
                    "shrink-0 font-mono text-[11px]",
                    (article.meta_title?.length || 0) <= 60
                      ? "text-[#F8C630]"
                      : "text-[#E54F6D]"
                  )}
                >
                  {article.meta_title?.length || 0} / 60
                </span>
              </div>

              <div className="flex items-center justify-between gap-2 text-xs">
                <div className="flex min-w-0 items-center gap-2">
                  <span className="shrink-0 rounded bg-[#371949] px-1.5 py-0.5 font-mono text-[10px] font-bold text-[#C7B6D6]">
                    DESC
                  </span>
                  <span className="truncate text-[#C7B6D6]">
                    {article.meta_description || "—"}
                  </span>
                </div>
                <span
                  className={cn(
                    "shrink-0 font-mono text-[11px]",
                    (article.meta_description?.length || 0) <= 160
                      ? "text-[#C7B6D6]"
                      : "text-[#E54F6D]"
                  )}
                >
                  {article.meta_description?.length || 0} / 160
                </span>
              </div>
            </div>
          )}

          {/* Tab Content */}
          <div className="mt-5 flex-1">
            {tab === "article" && (
              <div className="article-prose max-h-[680px] overflow-y-auto pr-2">
                {article.body ? (
                  <Markdown>{article.body}</Markdown>
                ) : (
                  <p className="text-sm text-[#BFAED0]">
                    Текст статьи ещё генерируется или отсутствует.
                  </p>
                )}
              </div>
            )}

            {tab === "brief" && (
              <div className="space-y-4 text-xs">
                {article.brief ? (
                  <>
                    <div className="grid gap-3 sm:grid-cols-2">
                      <div className="rounded-xl border border-white/10 bg-[#180E22]/75 p-3.5">
                        <div className="font-mono text-[10px] text-[#BFAED0]">ГЛАВНЫЙ КЛЮЧ</div>
                        <div className="mt-1 text-sm font-semibold text-[#F8C630]">
                          {article.brief.main_keyword}
                        </div>
                      </div>
                      <div className="rounded-xl border border-white/10 bg-[#180E22]/75 p-3.5">
                        <div className="font-mono text-[10px] text-[#BFAED0]">ИНТЕНТ И ОБЪЁМ</div>
                        <div className="mt-1 text-sm font-semibold text-white">
                          {article.brief.intent} · {article.brief.min_words}–{article.brief.max_words} слов
                        </div>
                      </div>
                    </div>

                    <div className="rounded-xl border border-white/10 bg-[#180E22]/75 p-3.5">
                      <div className="font-mono text-[10px] text-[#BFAED0]">ДОПОЛНИТЕЛЬНЫЕ КЛЮЧИ</div>
                      <div className="mt-2 flex flex-wrap gap-1.5">
                        {(article.brief.secondary_keywords || []).map((k, idx) => (
                          <span
                            key={idx}
                            className="rounded-full border border-[#724E91]/45 bg-[#371949]/70 px-2.5 py-0.5 text-[11px] text-[#E9DFF2]"
                          >
                            {k}
                          </span>
                        ))}
                      </div>
                    </div>

                    <div className="rounded-xl border border-white/10 bg-[#180E22]/75 p-3.5">
                      <div className="font-mono text-[10px] text-[#BFAED0]">СТРУКТУРА H2</div>
                      <ul className="mt-2 list-disc space-y-1 pl-4 text-[#E9DFF2]">
                        {(article.brief.h2_sections || []).map((s, idx) => (
                          <li key={idx}>{s}</li>
                        ))}
                      </ul>
                    </div>

                    <div className="rounded-xl border border-white/10 bg-[#180E22]/75 p-3.5">
                      <div className="font-mono text-[10px] text-[#BFAED0]">ТОН И ЦА</div>
                      <p className="mt-1 text-[#E9DFF2]">{article.brief.tone}</p>
                      <p className="mt-1 text-[#BFAED0]">{article.brief.target_audience}</p>
                    </div>
                  </>
                ) : (
                  <p className="text-[#8E7AA3]">Бриф ещё не сформирован.</p>
                )}
              </div>
            )}

            {tab === "markdown" && (
              <pre className="max-h-[680px] overflow-auto rounded-2xl border border-white/10 bg-[#140A1E] p-4 font-mono text-xs leading-relaxed text-[#E9DFF2] whitespace-pre-wrap">
                {article.body || ""}
              </pre>
            )}

            {tab === "versions" && (
              <div className="space-y-3">
                {versions.length === 0 ? (
                  <div className="rounded-2xl border border-white/10 bg-[#180E22]/60 p-8 text-center text-xs text-[#BFAED0]">
                    Снапшоты создаются автоматически при каждой генерации и перегенерации.
                  </div>
                ) : (
                  versions.map((v) => (
                    <div
                      key={v.id}
                      className="rounded-2xl border border-white/10 bg-[#180E22]/80 p-4"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span className="rounded-md bg-[#724E91]/45 px-2 py-0.5 font-mono text-xs font-bold text-white">
                            v{v.version_num}
                          </span>
                          <span className="rounded-full bg-white/8 px-2.5 py-0.5 font-mono text-[10px] text-[#F8C630]">
                            {v.reason}
                          </span>
                          <span className="font-mono text-[11px] text-[#8E7AA3]">
                            {new Date(v.created_at).toLocaleString("ru-RU")}
                          </span>
                        </div>
                        <LiquidButton
                          size="sm"
                          variant="gold"
                          disabled={busy}
                          onClick={() => handleRestore(v.version_num)}
                        >
                          <RotateCcw className="h-3.5 w-3.5" />
                          <span>Восстановить</span>
                        </LiquidButton>
                      </div>
                      <div className="mt-2 text-xs font-semibold text-white">
                        {v.title || "Без заголовка"}
                      </div>
                      <p className="mt-1 line-clamp-2 text-[11px] text-[#BFAED0]">
                        {v.body}
                      </p>
                    </div>
                  ))
                )}
              </div>
            )}
          </div>
        </section>

        {/* RIGHT SIDEBAR: QC Report + LLM Calls (OpenPencil 03 — Проверка качества) */}
        <aside className="space-y-5 lg:col-span-4">
          <div className="glass-island rounded-3xl p-6">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h3 className="text-base font-bold text-white">Проверка качества</h3>
                <p className="text-[11px] text-[#BFAED0]">
                  Программный аудит + LLM-судья
                </p>
              </div>
              {judge && (
                <div className="rounded-2xl border border-[#F8C630]/45 bg-[#180E22]/90 px-3.5 py-2 text-right font-mono">
                  <span className="text-xl font-extrabold text-[#F8C630]">
                    {judge.score.toFixed(1)}
                  </span>
                  <span className="text-xs text-[#BFAED0]"> / 10</span>
                </div>
              )}
            </div>

            {/* Programmatic checks */}
            {prog ? (
              <div className="mt-5 space-y-2">
                <div className="font-mono text-[10px] uppercase tracking-wider text-[#BFAED0]">
                  Программные проверки (goldmark)
                </div>
                {[
                  {
                    label: `Один H1 (${prog.h1_count}) и H2 (${prog.h2_count})`,
                    ok: prog.h1_count === 1 && prog.h2_count >= 1,
                    val: prog.h1_count === 1 && prog.h2_count >= 1 ? "OK" : "FAIL",
                  },
                  {
                    label: "Meta title и description в лимите",
                    ok: prog.meta_title_len > 0 && prog.meta_title_len <= 60 && prog.meta_description_len <= 160,
                    val: `${prog.meta_title_len} / ${prog.meta_description_len}`,
                  },
                  {
                    label: "Объём текста (слов)",
                    ok: prog.word_count >= 300,
                    val: `${prog.word_count}`,
                  },
                  {
                    label: "Плотность главного ключа",
                    ok: prog.keyword_density <= 0.06,
                    val: `${(prog.keyword_density * 100).toFixed(2)}%`,
                  },
                ].map((row, idx) => (
                  <div
                    key={idx}
                    className="flex items-center justify-between rounded-xl border border-white/8 bg-[#180E22]/75 px-3.5 py-2.5 text-xs"
                  >
                    <span className="flex items-center gap-2 text-[#E9DFF2]">
                      {row.ok ? (
                        <CheckCircle2 className="h-3.5 w-3.5 text-emerald-400" />
                      ) : (
                        <XCircle className="h-3.5 w-3.5 text-[#E54F6D]" />
                      )}
                      {row.label}
                    </span>
                    <span
                      className={cn(
                        "font-mono text-[11px] font-semibold",
                        row.ok ? "text-[#F8C630]" : "text-[#FF9DB0]"
                      )}
                    >
                      {row.val}
                    </span>
                  </div>
                ))}
              </div>
            ) : (
              <p className="mt-4 text-xs text-[#8E7AA3]">Отчёт QC ещё не сформирован.</p>
            )}

            {/* LLM Judge Summary & Issues */}
            {judge && (
              <div className="mt-5 space-y-2.5 border-t border-white/10 pt-4">
                <div className="font-mono text-[10px] uppercase tracking-wider text-[#BFAED0]">
                  Вердикт LLM-судьи
                </div>
                <p className="rounded-xl border border-white/8 bg-[#180E22]/75 p-3 text-xs leading-relaxed text-[#E9DFF2]">
                  {judge.summary}
                </p>
                {judge.issues && judge.issues.length > 0 && (
                  <ul className="space-y-1.5 text-[11px] text-[#FFD1DA]">
                    {judge.issues.map((iss, idx) => (
                      <li
                        key={idx}
                        className="rounded-lg border border-[#E54F6D]/30 bg-[#E54F6D]/10 px-3 py-1.5"
                      >
                        • {iss}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
          </div>

          {/* LLM Calls mini card */}
          <div className="glass-island rounded-3xl p-5">
            <div className="mb-3 flex items-center justify-between">
              <h4 className="text-sm font-bold text-white">Вызовы LLM по статье</h4>
              <span className="font-mono text-xs text-[#F8C630]">
                ${llmCalls.reduce((acc, c) => acc + c.cost_usd, 0).toFixed(4)}
              </span>
            </div>
            <div className="space-y-1.5 font-mono text-[11px]">
              {llmCalls.length === 0 ? (
                <p className="text-[#8E7AA3]">Нет записей вызовов.</p>
              ) : (
                llmCalls.map((c) => (
                  <div
                    key={c.id}
                    className="flex items-center justify-between rounded-xl border border-white/8 bg-[#180E22]/75 px-3 py-2"
                  >
                    <span className="text-white">{c.step}</span>
                    <span className="max-w-[130px] truncate text-[#BFAED0]">
                      {c.model}
                    </span>
                    <span className="text-[#F8C630]">
                      {(c.duration_ms / 1000).toFixed(1)}s
                    </span>
                  </div>
                ))
              )}
            </div>
          </div>
        </aside>
      </div>
    </div>
  )
}
