import { cn } from "@/lib/utils"

export function UnbloMark({
  size = 28,
  className,
}: {
  size?: number
  className?: string
}) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 96 96"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={cn("shrink-0", className)}
      aria-hidden="true"
    >
      <rect width="96" height="96" rx="24" fill="var(--accent)" />
      <path
        d="M 20 22 L 37 22 L 37 49 A 11 11 0 0 0 59 49 L 59 37 L 76 20 L 76 49 A 28 28 0 0 1 20 49 Z"
        fill="#111318"
      />
    </svg>
  )
}

type BadgeTone = "neutral" | "accent" | "accent2" | "success" | "warning" | "danger"

const STATUS_META: Record<string, { label: string; tone: BadgeTone }> = {
  pending: { label: "В очереди", tone: "neutral" },
  crawling: { label: "Парсинг", tone: "accent2" },
  collecting_keywords: { label: "Wordstat", tone: "accent2" },
  planning: { label: "Кластеры", tone: "accent2" },
  awaiting_approval: { label: "Ждёт апрува", tone: "warning" },
  generating: { label: "Генерация", tone: "accent" },
  brief_ready: { label: "Бриф готов", tone: "accent2" },
  generated: { label: "Черновик", tone: "warning" },
  checked: { label: "QC пройден", tone: "success" },
  published: { label: "Опубликована", tone: "success" },
  done: { label: "Готово", tone: "success" },
  failed: { label: "Ошибка", tone: "danger" },
  cancelled: { label: "Отменено", tone: "neutral" },
}

const TONE_STYLES: Record<BadgeTone, React.CSSProperties> = {
  neutral: {
    backgroundColor: "var(--bg-subtle)",
    borderColor: "var(--border-default)",
    color: "var(--text-secondary)",
  },
  accent: {
    backgroundColor: "var(--accent-soft)",
    borderColor: "var(--accent-border)",
    color: "var(--accent)",
  },
  accent2: {
    backgroundColor: "var(--accent-2-soft)",
    borderColor: "var(--accent-2-border)",
    color: "var(--accent-2-text)",
  },
  success: {
    backgroundColor: "var(--success-soft)",
    borderColor: "var(--success-border)",
    color: "var(--success-text)",
  },
  warning: {
    backgroundColor: "var(--warning-soft)",
    borderColor: "var(--warning-border)",
    color: "var(--warning-text)",
  },
  danger: {
    backgroundColor: "var(--danger-soft)",
    borderColor: "var(--danger-border)",
    color: "var(--danger-text)",
  },
}

const DOT_COLOR: Record<BadgeTone, string> = {
  neutral: "var(--text-muted)",
  accent: "var(--accent)",
  accent2: "var(--accent-2)",
  success: "var(--success)",
  warning: "var(--warning)",
  danger: "var(--danger)",
}

export function StatusBadge({
  status,
  className,
}: {
  status: string
  className?: string
}) {
  const meta = STATUS_META[status] || { label: status, tone: "neutral" as const }
  return (
    <span
      style={TONE_STYLES[meta.tone]}
      className={cn(
        "inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-[11px] font-medium",
        className
      )}
    >
      <span
        className="h-1.5 w-1.5 shrink-0 rounded-full"
        style={{ backgroundColor: DOT_COLOR[meta.tone] }}
      />
      <span>{meta.label}</span>
    </span>
  )
}

export function jobStepIndex(status: string): number {
  switch (status) {
    case "pending":
      return 0
    case "crawling":
      return 1
    case "collecting_keywords":
      return 2
    case "planning":
    case "awaiting_approval":
      return 3
    case "generating":
      return 4
    case "done":
      return 5
    default:
      return 0
  }
}

export function isActiveStatus(status: string): boolean {
  return !["done", "failed", "cancelled"].includes(status)
}
