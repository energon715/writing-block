import { KeywordItem } from "@/lib/api"
import { InfoTooltip } from "@/components/ui/info-tooltip"

const FREQ_INFO: Record<string, { label: string; title: string; desc: string }> = {
  high: {
    label: "ВЧ",
    title: "Высокочастотный (ВЧ)",
    desc: "Большой объём показов и высокая конкуренция. Обычно служит зонтичной темой кластера.",
  },
  mid: {
    label: "СЧ",
    title: "Среднечастотный (СЧ)",
    desc: "Баланс трафика и конкуренции — основная опора для SEO-статей.",
  },
  low: {
    label: "НЧ",
    title: "Низкочастотный (НЧ)",
    desc: "Точный запрос с конкретным вопросом. Проще выходит в топ и хорошо конвертирует.",
  },
}

export function KeywordsTable({ keywords }: { keywords: KeywordItem[] }) {
  return (
    <div className="max-h-[calc(100vh-200px)] overflow-auto rounded-[18px] border border-[var(--border-default)]">
      <table className="w-full text-left text-xs">
        <thead className="sticky top-0 z-10 border-b border-[var(--border-default)] bg-[var(--bg-subtle)] font-mono text-[11px] text-[var(--text-secondary)]">
          <tr>
            <th className="px-3.5 py-2.5 font-medium">Запрос</th>
            <th className="px-3 py-2.5 text-right font-medium">Показы</th>
            <th className="px-3 py-2.5 text-center font-medium">
              <InfoTooltip
                title="Частотная группа"
                description="ВЧ — высокочастотный, СЧ — среднечастотный, НЧ — низкочастотный запрос по данным Wordstat."
                side="bottom"
              >
                <span className="cursor-help border-b border-dotted border-[var(--border-strong)]">
                  Группа
                </span>
              </InfoTooltip>
            </th>
            <th className="px-3 py-2.5 text-right font-medium">
              <InfoTooltip
                title="Приоритет (Score)"
                description="Интегральная оценка ценности запроса с учётом частотности и интента."
                side="bottom"
              >
                <span className="cursor-help border-b border-dotted border-[var(--border-strong)]">
                  Score
                </span>
              </InfoTooltip>
            </th>
            <th className="px-3.5 py-2.5 text-right font-medium">Роль</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--border-default)]">
          {keywords.length === 0 ? (
            <tr>
              <td
                colSpan={5}
                className="px-4 py-10 text-center text-xs text-[var(--text-muted)]"
              >
                Ключевые запросы ещё не собраны.
              </td>
            </tr>
          ) : (
            keywords.map((kw) => {
              const freq = FREQ_INFO[kw.freq_group ?? "low"] || FREQ_INFO.low
              return (
                <tr
                  key={kw.id}
                  className="transition-colors hover:bg-[var(--bg-subtle)]"
                >
                  <td className="px-3.5 py-2 font-medium text-[var(--text-primary)]">
                    {kw.phrase}
                  </td>
                  <td className="px-3 py-2 text-right font-mono text-[var(--text-secondary)]">
                    {kw.shows.toLocaleString("ru-RU")}
                  </td>
                  <td className="px-3 py-2 text-center font-mono text-[11px]">
                    <InfoTooltip title={freq.title} description={freq.desc}>
                      <span className="cursor-help rounded-full border border-[var(--border-default)] bg-[var(--bg-subtle)] px-2 py-0.5 text-[var(--text-secondary)]">
                        {freq.label}
                      </span>
                    </InfoTooltip>
                  </td>
                  <td className="px-3 py-2 text-right font-mono text-[var(--text-primary)]">
                    {kw.score.toFixed(2)}
                  </td>
                  <td className="px-3.5 py-2 text-right">
                    {kw.is_main ? (
                      <span
                        className="rounded-full border px-2.5 py-0.5 font-mono text-[10px] font-medium"
                        style={{
                          backgroundColor: "var(--accent-soft)",
                          borderColor: "var(--accent-border)",
                          color: "var(--accent)",
                        }}
                      >
                        главный
                      </span>
                    ) : kw.is_excluded ? (
                      <span
                        className="rounded-full border px-2.5 py-0.5 font-mono text-[10px]"
                        style={{
                          backgroundColor: "var(--danger-soft)",
                          borderColor: "var(--danger-border)",
                          color: "var(--danger-text)",
                        }}
                      >
                        исключён
                      </span>
                    ) : (
                      <span className="rounded-full border border-[var(--border-default)] bg-[var(--bg-subtle)] px-2.5 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]">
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
  )
}
