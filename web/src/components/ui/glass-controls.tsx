import { useEffect, useRef, useState } from "react"
import { Check, ChevronDown, ChevronUp } from "lucide-react"
import { cn } from "@/lib/utils"

export interface GlassSelectOption {
  value: string
  label: string
  hint?: string
  dotColor?: string
}

interface GlassSelectProps {
  value: string
  onChange: (value: string) => void
  options: GlassSelectOption[]
  placeholder?: string
  className?: string
  buttonClassName?: string
  compact?: boolean
  align?: "left" | "right"
  direction?: "down" | "up"
}

export function GlassSelect({
  value,
  onChange,
  options,
  placeholder = "Выберите...",
  className,
  buttonClassName,
  compact = false,
  align = "left",
  direction = "down",
}: GlassSelectProps) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  const selected = options.find((o) => o.value === value)

  useEffect(() => {
    if (!open) return
    const handleOutside = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false)
    }
    document.addEventListener("mousedown", handleOutside)
    document.addEventListener("keydown", handleKey)
    return () => {
      document.removeEventListener("mousedown", handleOutside)
      document.removeEventListener("keydown", handleKey)
    }
  }, [open])

  return (
    <div ref={ref} className={cn("relative", className)}>
      <button
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className={cn(
          "group flex w-full cursor-pointer items-center justify-between gap-2.5 rounded-xl border text-left transition-all duration-200 outline-none",
          "bg-[rgba(23,13,33,0.82)] backdrop-blur-md",
          open
            ? "border-[#E54F6D]/70 shadow-[0_0_0_3px_rgba(229,79,109,0.16),inset_0_1px_0_rgba(255,255,255,0.12)]"
            : "border-[#C7B6D6]/18 shadow-[inset_0_1px_0_rgba(255,255,255,0.06)] hover:border-[#C7B6D6]/35 hover:bg-[rgba(34,20,48,0.9)]",
          compact ? "h-8 px-3 text-xs" : "h-10 px-3.5 text-xs",
          buttonClassName
        )}
      >
        <span className="flex min-w-0 items-center gap-2">
          {selected?.dotColor && (
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{
                backgroundColor: selected.dotColor,
                boxShadow: `0 0 8px ${selected.dotColor}80`,
              }}
            />
          )}
          <span className="truncate font-medium text-[#F8F4FC]">
            {selected ? selected.label : placeholder}
          </span>
        </span>

        <span
          className={cn(
            "flex h-5 w-5 shrink-0 items-center justify-center rounded-md border border-white/10 bg-white/[0.05] text-[#C7B6D6] transition-all duration-200 group-hover:border-white/20 group-hover:text-white",
            open && "rotate-180 border-[#F8C630]/45 bg-[#F8C630]/15 text-[#F8C630]"
          )}
        >
          <ChevronDown className="h-3.5 w-3.5" />
        </span>
      </button>

      {open && (
        <div
          role="listbox"
          className={cn(
            "glass-popover absolute z-50 min-w-full overflow-hidden rounded-2xl p-1.5",
            "animate-in fade-in-0 zoom-in-95 duration-150",
            align === "right" ? "right-0" : "left-0",
            direction === "up" ? "bottom-[calc(100%+8px)]" : "top-[calc(100%+8px)]"
          )}
        >
          <div className="max-h-[260px] space-y-0.5 overflow-y-auto pr-0.5">
            {options.map((opt) => {
              const active = opt.value === value
              return (
                <button
                  key={opt.value}
                  type="button"
                  role="option"
                  aria-selected={active}
                  onClick={() => {
                    onChange(opt.value)
                    setOpen(false)
                  }}
                  className={cn(
                    "flex w-full cursor-pointer items-center justify-between gap-3 rounded-xl px-3 py-2 text-left text-xs transition-all",
                    active
                      ? "bg-gradient-to-r from-[#724E91]/55 to-[#E54F6D]/25 text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.18)]"
                      : "text-[#DDD0E8] hover:bg-white/[0.07] hover:text-white"
                  )}
                >
                  <span className="flex min-w-0 items-center gap-2.5">
                    {opt.dotColor && (
                      <span
                        className="h-2 w-2 shrink-0 rounded-full"
                        style={{
                          backgroundColor: opt.dotColor,
                          boxShadow: active ? `0 0 10px ${opt.dotColor}` : "none",
                        }}
                      />
                    )}
                    <span className="min-w-0">
                      <span className="block truncate font-medium">{opt.label}</span>
                      {opt.hint && (
                        <span className="block truncate font-mono text-[10px] text-[#BFAED0]">
                          {opt.hint}
                        </span>
                      )}
                    </span>
                  </span>
                  {active && <Check className="h-3.5 w-3.5 shrink-0 text-[#F8C630]" />}
                </button>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}

interface GlassNumberStepperProps {
  value: number
  onChange: (value: number) => void
  min: number
  max: number
  step?: number
  decimals?: number
  formatSuffix?: (val: number) => string
  accent?: "gold" | "coral" | "default"
  size?: "md" | "lg"
  className?: string
  ariaLabel?: string
}

export function GlassNumberStepper({
  value,
  onChange,
  min,
  max,
  step = 1,
  decimals = 0,
  formatSuffix,
  accent = "default",
  size = "md",
  className,
  ariaLabel,
}: GlassNumberStepperProps) {
  const formatVal = (n: number) => (decimals > 0 ? n.toFixed(decimals) : String(n))

  const clamp = (n: number) => {
    const clamped = Math.min(max, Math.max(min, n))
    const factor = Math.pow(10, decimals)
    return Math.round(clamped * factor) / factor
  }

  const [focused, setFocused] = useState(false)
  const [draft, setDraft] = useState(() => formatVal(value))

  useEffect(() => {
    if (!focused) {
      setDraft(formatVal(value))
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [value, focused, decimals])

  const commit = (rawStr: string) => {
    const normalized = rawStr.trim().replace(",", ".")
    const parsed = decimals > 0 ? parseFloat(normalized) : parseInt(normalized, 10)
    if (Number.isNaN(parsed)) {
      setDraft(formatVal(value))
      return
    }
    const next = clamp(parsed)
    onChange(next)
    setDraft(formatVal(next))
  }

  const inc = () => {
    const next = clamp(value + step)
    onChange(next)
    setDraft(formatVal(next))
  }

  const dec = () => {
    const next = clamp(value - step)
    onChange(next)
    setDraft(formatVal(next))
  }

  const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const raw = e.target.value
    const pattern = decimals > 0 ? /^[0-9]*[.,]?[0-9]*$/ : /^[0-9]*$/
    if (!pattern.test(raw)) return

    setDraft(raw)

    // Update parent live if already in valid range, without interrupting typing
    const normalized = raw.replace(",", ".")
    const parsed = decimals > 0 ? parseFloat(normalized) : parseInt(normalized, 10)
    if (!Number.isNaN(parsed) && parsed >= min && parsed <= max) {
      const factor = Math.pow(10, decimals)
      onChange(Math.round(parsed * factor) / factor)
    }
  }

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowUp") {
      e.preventDefault()
      inc()
    } else if (e.key === "ArrowDown") {
      e.preventDefault()
      dec()
    } else if (e.key === "Enter") {
      commit(draft)
    }
  }

  const atMax = value >= max
  const atMin = value <= min

  const valueColor =
    accent === "gold"
      ? "text-[#F8C630]"
      : accent === "coral"
        ? "text-[#FF9DB0]"
        : "text-white"

  return (
    <div
      className={cn(
        "group flex items-center justify-between overflow-hidden rounded-xl border border-[#C7B6D6]/18 bg-[rgba(23,13,33,0.82)] backdrop-blur-md transition-all duration-200",
        "shadow-[inset_0_1px_0_rgba(255,255,255,0.06)] focus-within:border-[#E54F6D]/70 focus-within:shadow-[0_0_0_3px_rgba(229,79,109,0.16)] hover:border-[#C7B6D6]/35",
        size === "lg" ? "h-[48px] rounded-2xl pl-4 pr-1.5" : "h-10 pl-3 pr-1",
        className
      )}
    >
      <div className="flex min-w-0 flex-1 items-baseline gap-1.5">
        <input
          type="text"
          inputMode={decimals > 0 ? "decimal" : "numeric"}
          aria-label={ariaLabel}
          value={draft}
          onFocus={() => setFocused(true)}
          onBlur={() => {
            setFocused(false)
            commit(draft)
          }}
          onChange={handleInputChange}
          onKeyDown={handleKeyDown}
          className={cn(
            "w-full min-w-[2.2ch] bg-transparent font-mono font-semibold outline-none",
            size === "lg" ? "text-sm" : "text-xs",
            valueColor
          )}
        />
        {formatSuffix && (
          <span
            className={cn(
              "shrink-0 select-none font-medium text-[#C7B6D6]",
              size === "lg" ? "pr-1.5 text-xs" : "pr-1 text-[11px]"
            )}
          >
            {formatSuffix(value)}
          </span>
        )}
      </div>

      {/* Custom sleek stacked glass arrow controls */}
      <div className="flex flex-col gap-0.5">
        <button
          type="button"
          tabIndex={-1}
          disabled={atMax}
          onClick={inc}
          aria-label="Увеличить"
          className={cn(
            "flex cursor-pointer items-center justify-center rounded-md border border-white/10 bg-gradient-to-b from-white/[0.1] to-white/[0.03] text-[#E9DFF2] transition-all duration-150",
            "hover:border-[#F8C630]/55 hover:bg-[#F8C630]/20 hover:text-[#F8C630] active:scale-90 disabled:cursor-not-allowed disabled:opacity-30",
            size === "lg" ? "h-[18px] w-7" : "h-[15px] w-6"
          )}
        >
          <ChevronUp className="h-3 w-3 stroke-[2.5]" />
        </button>
        <button
          type="button"
          tabIndex={-1}
          disabled={atMin}
          onClick={dec}
          aria-label="Уменьшить"
          className={cn(
            "flex cursor-pointer items-center justify-center rounded-md border border-white/10 bg-gradient-to-b from-white/[0.08] to-white/[0.02] text-[#E9DFF2] transition-all duration-150",
            "hover:border-[#E54F6D]/55 hover:bg-[#E54F6D]/20 hover:text-[#FF9DB0] active:scale-90 disabled:cursor-not-allowed disabled:opacity-30",
            size === "lg" ? "h-[18px] w-7" : "h-[15px] w-6"
          )}
        >
          <ChevronDown className="h-3 w-3 stroke-[2.5]" />
        </button>
      </div>
    </div>
  )
}
