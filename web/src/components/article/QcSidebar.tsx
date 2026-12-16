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
    <aside className="space-y-4 lg:col-span-4">
      <section className="surface rounded-xl p-5">
        <div className="flex items-start justify-between gap-3">
          <div>
            <InfoTooltip
              title="Quality Control (QC)"
              description="Двухступенчатая проверка: программный аудит структуры (goldmark AST, мета-теги, объём, плотность ключа) и оценка LLM-судьи по 10-балльной шкале."
              side="bottom"
            >
              <h3 className="cursor-help border-b border-dotted border-[var(--border-strong)] text-sm font-semibold text-[var(--text-primary)]">
                Проверка качества (QC)
              </h3>
            </InfoTooltip>
            <p className="mt-1 text-xs text-[var(--text-muted)]">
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
                className="cursor-help rounded-lg border px-2.5 py-1 font-mono text-sm font-semibold"
              >
                {judge.score.toFixed(1)}
                <span className="text-[11px] font-normal opacity-80"> / 10</span>
              </div>
            </InfoTooltip>
          )}
        </div>

        {prog ? (
          <div className="mt-4 space-y-1.5">
            {checks.map((row) => (
              <div
                key={row.label}
                className="surface-subtle flex items-center justify-between gap-2 rounded-lg px-3 py-2 text-xs"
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
          <p className="mt-3 text-xs text-[var(--text-muted)]">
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
                className="rounded-lg border px-2.5 py-1.5 text-[11px]"
              >
                {iss}
              </div>
            ))}
          </div>
        )}

        {judge && (
          <div className="mt-4 space-y-2 border-t border-[var(--border-default)] pt-4">
            <div className="text-[11px] font-medium text-[var(--text-muted)]">
              Вердикт LLM-судьи
            </div>
            <p className="surface-subtle rounded-lg p-3 text-xs leading-relaxed text-[var(--text-secondary)]">
              {judge.summary}
            </p>
            {judge.issues && judge.issues.length > 0 && (
              <ul className="space-y-1">
                {judge.issues.map((iss, idx) => (
                  <li
                    key={idx}
                    style={{
                      backgroundColor: "var(--warning-soft)",
                      borderColor: "var(--warning-border)",
                      color: "var(--warning-text)",
                    }}
                    className="rounded-lg border px-2.5 py-1.5 text-[11px]"
                  >
                    • {iss}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </section>

      <section className="surface rounded-xl p-5">
        <div className="mb-3 flex items-center justify-between gap-2">
          <h3 className="text-sm font-semibold text-[var(--text-primary)]">
            Вызовы LLM
          </h3>
          <span className="font-mono text-xs text-[var(--text-secondary)]">
            ${totalCost.toFixed(4)}
          </span>
        </div>

        {llmCalls.length === 0 ? (
          <p className="text-xs text-[var(--text-muted)]">Нет записей вызовов.</p>
        ) : (
          <div className="space-y-1.5 font-mono text-[11px]">
            {llmCalls.map((c) => (
              <div
                key={c.id}
                className="surface-subtle flex items-center justify-between gap-2 rounded-lg px-3 py-1.5"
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
      </section>
    </aside>
  )
}
