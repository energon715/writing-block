import { useEffect, useRef, useState } from "react"
import { Check, ChevronDown, ChevronUp } from "lucide-react"
import { cn } from "@/lib/utils"

export interface SelectOption {
  value: string
  label: string
  hint?: string
}

interface SelectProps {
  value: string
  onChange: (value: string) => void
  options: SelectOption[]
  placeholder?: string
  className?: string
  compact?: boolean
  align?: "left" | "right"
  direction?: "down" | "up"
  ariaLabel?: string
}

export function Select({
  value,
  onChange,
  options,
  placeholder = "Выберите...",
  className,
  compact = false,
  align = "left",
  direction = "down",
  ariaLabel,
}: SelectProps) {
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
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className={cn(
          "field flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg text-left text-xs",
          compact ? "h-8 px-2.5" : "h-9 px-3",
          open && "border-[var(--accent)]"
        )}
      >
        <span className="truncate font-medium text-[var(--text-primary)]">
          {selected ? selected.label : placeholder}
        </span>
        <ChevronDown
          className={cn(
            "h-3.5 w-3.5 shrink-0 text-[var(--text-muted)] transition-transform duration-150",
            open && "rotate-180 text-[var(--text-primary)]"
          )}
        />
      </button>

      {open && (
        <div
          role="listbox"
          className={cn(
            "popover absolute z-50 min-w-full overflow-hidden rounded-xl p-1",
            align === "right" ? "right-0" : "left-0",
            direction === "up" ? "bottom-[calc(100%+6px)]" : "top-[calc(100%+6px)]"
          )}
        >
          <div className="max-h-[240px] space-y-0.5 overflow-y-auto">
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
                    "flex w-full cursor-pointer items-center justify-between gap-2.5 rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors",
                    active
                      ? "bg-[var(--accent-soft)] text-[var(--text-primary)]"
                      : "text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  )}
                >
                  <span className="min-w-0">
                    <span className="block truncate font-medium">{opt.label}</span>
                    {opt.hint && (
                      <span className="block truncate text-[11px] text-[var(--text-muted)]">
                        {opt.hint}
                      </span>
                    )}
                  </span>
                  {active && (
                    <Check
                      className="h-3.5 w-3.5 shrink-0"
                      style={{ color: "var(--accent)" }}
                    />
                  )}
                </button>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}

interface NumberStepperProps {
  value: number
  onChange: (value: number) => void
  min: number
  max: number
  step?: number
  decimals?: number
  formatSuffix?: (val: number) => string
  size?: "md" | "lg"
  className?: string
  ariaLabel?: string
}

export function NumberStepper({
  value,
  onChange,
  min,
  max,
  step = 1,
  decimals = 0,
  formatSuffix,
  size = "md",
  className,
  ariaLabel,
}: NumberStepperProps) {
  const formatVal = (n: number) => (decimals > 0 ? n.toFixed(decimals) : String(n))
  const clamp = (n: number) => {
    const clamped = Math.min(max, Math.max(min, n))
    const factor = Math.pow(10, decimals)
    return Math.round(clamped * factor) / factor
  }

  const [focused, setFocused] = useState(false)
  const [draft, setDraft] = useState(() => formatVal(value))

  useEffect(() => {
    if (!focused) setDraft(formatVal(value))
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

  return (
    <div
      className={cn(
        "field flex items-center justify-between overflow-hidden rounded-lg",
        size === "lg" ? "h-10 pl-3 pr-1" : "h-9 pl-2.5 pr-1",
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
          onChange={(e) => {
            const raw = e.target.value
            const pattern = decimals > 0 ? /^[0-9]*[.,]?[0-9]*$/ : /^[0-9]*$/
            if (!pattern.test(raw)) return
            setDraft(raw)
            const normalized = raw.replace(",", ".")
            const parsed =
              decimals > 0 ? parseFloat(normalized) : parseInt(normalized, 10)
            if (!Number.isNaN(parsed) && parsed >= min && parsed <= max) {
              const factor = Math.pow(10, decimals)
              onChange(Math.round(parsed * factor) / factor)
            }
          }}
          onKeyDown={(e) => {
            if (e.key === "ArrowUp") {
              e.preventDefault()
              inc()
            } else if (e.key === "ArrowDown") {
              e.preventDefault()
              dec()
            } else if (e.key === "Enter") {
              commit(draft)
            }
          }}
          className={cn(
            "w-full min-w-[2.2ch] bg-transparent font-mono font-medium text-[var(--text-primary)] outline-none",
            size === "lg" ? "text-sm" : "text-xs"
          )}
        />
        {formatSuffix && (
          <span className="shrink-0 select-none pr-1 text-xs text-[var(--text-muted)]">
            {formatSuffix(value)}
          </span>
        )}
      </div>

      <div className="flex flex-col">
        <button
          type="button"
          tabIndex={-1}
          disabled={value >= max}
          onClick={inc}
          aria-label="Увеличить"
          className="flex h-3.5 w-5 cursor-pointer items-center justify-center rounded-sm text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-30"
        >
          <ChevronUp className="h-3 w-3" />
        </button>
        <button
          type="button"
          tabIndex={-1}
          disabled={value <= min}
          onClick={dec}
          aria-label="Уменьшить"
          className="flex h-3.5 w-5 cursor-pointer items-center justify-center rounded-sm text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-30"
        >
          <ChevronDown className="h-3 w-3" />
        </button>
      </div>
    </div>
  )
}
