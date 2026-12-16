import { Check } from "lucide-react"
import { isActiveStatus, jobStepIndex } from "@/components/UnbloBrand"
import { cn } from "@/lib/utils"

const PIPELINE_STEPS = [
  { idx: 1, label: "1. Парсинг" },
  { idx: 2, label: "2. Вордстат" },
  { idx: 3, label: "3. Кластеры" },
  { idx: 4, label: "4. Генерация" },
  { idx: 5, label: "5. Готово" },
]

export function PipelineBar({ status }: { status: string }) {
  const stepIdx = jobStepIndex(status)
  const active = isActiveStatus(status)

  return (
    <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
      {PIPELINE_STEPS.map((st) => {
        const done = stepIdx > st.idx || status === "done"
        const current = stepIdx === st.idx && active
        const isDiscovery = st.idx <= 3
        return (
          <div
            key={st.idx}
            className={cn(
              "flex items-center justify-between gap-2 rounded-2xl border px-3.5 py-2 text-xs font-medium",
              current
                ? isDiscovery
                  ? "border-[var(--accent-2-border)] bg-[var(--accent-2-soft)] text-[var(--text-primary)]"
                  : "border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--text-primary)]"
                : done
                  ? "border-[var(--border-default)] bg-[var(--bg-subtle)] text-[var(--text-primary)]"
                  : "border-[var(--border-default)] bg-transparent text-[var(--text-muted)]"
            )}
          >
            <span className="truncate">{st.label}</span>
            {current ? (
              <span
                className="h-2 w-2 shrink-0 rounded-full"
                style={{
                  backgroundColor: isDiscovery ? "var(--accent-2)" : "var(--accent)",
                }}
                aria-label="Выполняется"
              />
            ) : done ? (
              <Check
                className="h-3.5 w-3.5 shrink-0"
                style={{ color: "var(--success-text)" }}
                aria-label="Выполнено"
              />
            ) : (
              <span className="font-mono text-[10px]">—</span>
            )}
          </div>
        )
      })}
    </div>
  )
}
