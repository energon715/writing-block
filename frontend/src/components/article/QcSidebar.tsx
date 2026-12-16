import { CheckCircle2, XCircle } from "lucide-react"
import { ArticleDetail, LLMCallItem } from "@/lib/api"
import { InfoTooltip } from "@/components/ui/info-tooltip"

interface QcSidebarProps {
  article: ArticleDetail
  llmCalls: LLMCallItem[]
}

export function QcSidebar({ article, llmCalls }: QcSidebarProps) {
  const qc = article.qc_report
  const prog = qc?.programmatic
  const judge = qc?.judge
  const minWordsThreshold = article.brief?.min_words || 300

  const checks = prog
    ? [
        {
          label: `Заголовки H1 (${prog.h1_count}) / H2 (${prog.h2_count})`,
          ok: prog.h1_count === 1 && prog.h2_count >= 1,
          val: prog.h1_count === 1 && prog.h2_count >= 1 ? "OK" : "FAIL",
        },
        {
          label: "Meta title / description",
          ok:
            prog.meta_title_len > 0 &&
            prog.meta_title_len <= 60 &&
            prog.meta_description_len <= 160,
          val: `${prog.meta_title_len} / ${prog.meta_description_len}`,
        },
        {
          label: `Объём (мин. ${minWordsThreshold})`,
          ok: prog.word_count >= minWordsThreshold,
          val: `${prog.word_count}`,
        },
        {
          label: "Плотность главного ключа",
          ok: prog.keyword_density <= 0.06,
          val: `${(prog.keyword_density * 100).toFixed(2)}%`,
        },
      ]
    : []

  const totalCost = llmCalls.reduce((acc, c) => acc + c.cost_usd, 0)

  return (
    <aside className="flex min-w-0 flex-col gap-3 lg:sticky lg:top-[72px] lg:max-h-[calc(100vh-88px)]">
      <section className="surface flex min-h-0 flex-initial flex-col overflow-hidden rounded-[24px]">
        <div className="flex shrink-0 items-start justify-between gap-3 px-4 pt-4 pb-3">
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <h3 className="truncate text-sm font-semibold text-[var(--text-primary)]">
                Проверка качества
              </h3>
              <InfoTooltip
                title="Quality Control (QC)"
                description="Двухступенчатая проверка: программный аудит структуры (goldmark AST, мета-теги, объём, плотность ключа) и оценка LLM-судьи по 10-балльной шкале."
                side="bottom"
              >
                <span className="cursor-help rounded-full border border-[var(--border-default)] bg-[var(--bg-subtle)] px-1.5 py-0.5 font-mono text-[10px] font-medium text-[var(--text-secondary)]">
                  QC
                </span>
              </InfoTooltip>
            </div>
            <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">
              Программный аудит и LLM-судья
            </p>
          </div>

          {judge && (
            <InfoTooltip
              title={`Оценка LLM-судьи · ${judge.passed ? "пройдено" : "нужна правка"}`}
              description="Порог прохождения — 7.0 / 10. Оценивается польза, структура, отсутствие воды и соответствие брифу."
              side="bottom"
            >
              <div
                style={{
                  backgroundColor: judge.passed
                    ? "var(--success-soft)"
                    : "var(--danger-soft)",
                  borderColor: judge.passed
                    ? "var(--success-border)"
                    : "var(--danger-border)",
                  color: judge.passed ? "var(--success-text)" : "var(--danger-text)",
                }}
                className="shrink-0 cursor-help whitespace-nowrap rounded-full border px-2.5 py-1 font-mono text-xs font-semibold"
              >
                {judge.score.toFixed(1)}
                <span className="text-[10px] font-normal opacity-80"> / 10</span>
              </div>
            </InfoTooltip>
          )}
        </div>

        <div className="min-h-0 flex-initial overflow-y-auto px-4 pb-4">
          {prog ? (
            <div className="space-y-1.5">
              {checks.map((row) => (
                <div
                  key={row.label}
                  className="surface-subtle flex items-center justify-between gap-2 rounded-2xl px-3 py-2 text-xs"
                >
                  <span className="flex min-w-0 items-center gap-2 text-[var(--text-primary)]">
                    {row.ok ? (
                      <CheckCircle2
                        className="h-3.5 w-3.5 shrink-0"
                        style={{ color: "var(--success-text)" }}
                      />
                    ) : (
                      <XCircle
                        className="h-3.5 w-3.5 shrink-0"
                        style={{ color: "var(--danger-text)" }}
                      />
                    )}
                    <span className="truncate">{row.label}</span>
                  </span>
                  <span
                    className="shrink-0 font-mono text-[11px] font-medium"
                    style={{
                      color: row.ok ? "var(--text-secondary)" : "var(--danger-text)",
                    }}
                  >
                    {row.val}
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-xs text-[var(--text-muted)]">
              Отчёт QC ещё не сформирован.
            </p>
          )}

          {prog?.issues && prog.issues.length > 0 && (
            <div className="mt-3 space-y-1">
              {prog.issues.map((iss, idx) => (
                <div
                  key={idx}
                  style={{
                    backgroundColor: "var(--danger-soft)",
                    borderColor: "var(--danger-border)",
                    color: "var(--danger-text)",
                  }}
                  className="rounded-2xl border px-3 py-2 text-[11px]"
                >
                  {iss}
                </div>
              ))}
            </div>
          )}

          {judge && (
            <div className="mt-3.5 space-y-2 border-t border-[var(--border-default)] pt-3.5">
              <div className="text-[11px] font-medium text-[var(--text-muted)]">
                Вердикт LLM-судьи
              </div>
              <p className="surface-subtle rounded-2xl p-3 text-xs leading-relaxed text-[var(--text-secondary)]">
                {judge.summary}
              </p>
              {judge.issues && judge.issues.length > 0 && (
                <ul className="space-y-1.5">
                  {judge.issues.map((iss, idx) => (
                    <li
                      key={idx}
                      style={{
                        backgroundColor: "var(--warning-soft)",
                        borderColor: "var(--warning-border)",
                        color: "var(--warning-text)",
                      }}
                      className="rounded-2xl border px-3 py-2 text-[11px] leading-relaxed"
                    >
                      • {iss}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </div>
      </section>

      <section className="surface flex max-h-[200px] shrink-0 flex-col overflow-hidden rounded-[24px]">
        <div className="flex shrink-0 items-center justify-between gap-2 px-4 pt-3.5 pb-2.5">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            Вызовы LLM
          </h3>
          <span
            className="rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-medium"
            style={{
              backgroundColor: "var(--accent-2-soft)",
              borderColor: "var(--accent-2-border)",
              color: "var(--accent-2-text)",
            }}
          >
            ${totalCost.toFixed(4)}
          </span>
        </div>

        <div className="min-h-0 flex-initial overflow-y-auto px-4 pb-3.5">
          {llmCalls.length === 0 ? (
            <p className="text-xs text-[var(--text-muted)]">Нет записей вызовов.</p>
          ) : (
            <div className="space-y-1.5 font-mono text-[11px]">
              {llmCalls.map((c) => (
                <div
                  key={c.id}
                  className="surface-subtle flex items-center justify-between gap-2 rounded-2xl px-3 py-1.5"
                >
                  <span className="shrink-0 text-[var(--text-primary)]">{c.step}</span>
                  <span
                    title={c.model}
                    className="min-w-0 truncate text-[var(--text-muted)]"
                  >
                    {c.model}
                  </span>
                  <span className="shrink-0 text-[var(--text-secondary)]">
                    {(c.duration_ms / 1000).toFixed(1)}s
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      </section>
    </aside>
  )
}
