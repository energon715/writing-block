import { cn } from "@/lib/utils"
import { InfoTooltip, STATUS_DESCRIPTIONS } from "@/components/ui/info-tooltip"

export function UnbloMark({ size = 56, className }: { size?: number; className?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 96 96"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={cn(
        "drop-shadow-[0_12px_28px_rgba(229,79,109,0.34)]",
        className
      )}
    >
      <defs>
        <linearGradient id="unbloBrandGrad" x1="12" y1="8" x2="86" y2="90" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#E54F6D" />
          <stop offset="52%" stopColor="#FF8A5B" />
          <stop offset="100%" stopColor="#F8C630" />
        </linearGradient>
      </defs>
      <rect width="96" height="96" rx="26" fill="url(#unbloBrandGrad)" />
      <path
        d="M 20 22 L 37 22 L 37 49 A 11 11 0 0 0 59 49 L 59 37 L 76 20 L 76 49 A 28 28 0 0 1 20 49 Z"
        fill="#22162B"
      />
    </svg>
  )
}

export function AmbientGlow() {
  return (
    <div aria-hidden="true" className="pointer-events-none fixed inset-0 -z-10 overflow-hidden">
      {/* Top coral-rose glow */}
      <div className="absolute -top-36 left-[12%] h-[340px] w-[520px] rounded-full bg-[#E54F6D]/22 blur-[120px]" />
      {/* Top-right warm gold glow */}
      <div className="absolute -top-44 right-[6%] h-[360px] w-[460px] rounded-full bg-[#F8C630]/18 blur-[130px]" />
      {/* Center-left deep violet orb */}
      <div className="absolute top-[38%] -left-24 h-[420px] w-[420px] rounded-full bg-[#724E91]/22 blur-[130px]" />
      {/* Bottom gradient horizon glow */}
      <div className="absolute -bottom-44 left-[22%] h-[320px] w-[520px] rounded-full bg-[#F8C630]/15 blur-[130px]" />
      <div className="absolute -bottom-44 right-[16%] h-[320px] w-[520px] rounded-full bg-[#E54F6D]/18 blur-[130px]" />
    </div>
  )
}

export function StatusBadge({ status }: { status: string }) {
  const styles: Record<string, { label: string; cls: string }> = {
    pending: { label: "в очереди", cls: "bg-[#724E91]/30 text-[#E9DFF2] border-[#724E91]/50" },
    crawling: { label: "парсинг", cls: "bg-[#6C5CE7]/25 text-[#DCD6FF] border-[#6C5CE7]/50" },
    collecting_keywords: { label: "wordstat", cls: "bg-[#7E6BFF]/25 text-[#E3DEFF] border-[#7E6BFF]/50" },
    planning: { label: "кластеры", cls: "bg-[#724E91]/35 text-[#F2E6FF] border-[#724E91]/60" },
    awaiting_approval: { label: "ждет подтвержд.", cls: "bg-[#F8C630]/20 text-[#F8C630] border-[#F8C630]/50" },
    generating: { label: "генерация", cls: "bg-[#F8C630]/25 text-[#F8C630] border-[#F8C630]/50" },
    brief_ready: { label: "бриф готов", cls: "bg-[#7E6BFF]/25 text-[#DDD6FF] border-[#7E6BFF]/50" },
    generated: { label: "текст готов", cls: "bg-[#F8C630]/20 text-[#F8C630] border-[#F8C630]/40" },
    checked: { label: "qc пройден", cls: "bg-emerald-500/20 text-emerald-300 border-emerald-400/40" },
    published: { label: "опубликована", cls: "bg-emerald-500/25 text-emerald-200 border-emerald-400/50" },
    done: { label: "готово", cls: "bg-[#724E91]/40 text-[#F8F4FC] border-[#BFAED0]/30" },
    failed: { label: "ошибка", cls: "bg-[#E54F6D]/25 text-[#FF9DB0] border-[#E54F6D]/50" },
    cancelled: { label: "отменено", cls: "bg-white/10 text-[#C7B6D6] border-white/20" },
  }
  const s = styles[status] || { label: status, cls: "bg-white/10 text-[#E9DFF2] border-white/20" }
  const desc = STATUS_DESCRIPTIONS[status]
  const badgeEl = (
    <span
      className={cn(
        "inline-flex items-center rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-medium tracking-tight",
        desc && "cursor-help",
        s.cls
      )}
    >
      {s.label}
    </span>
  )

  if (!desc) return badgeEl
  return (
    <InfoTooltip
      title={desc.title}
      description={desc.description}
      badge={status}
      side="top"
    >
      {badgeEl}
    </InfoTooltip>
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
