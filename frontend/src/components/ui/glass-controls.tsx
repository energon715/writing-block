import { useEffect, useState } from "react"
import { ChevronDown, ChevronUp } from "lucide-react"
import {
  GlassSelect,
  type GlassSelectOption,
} from "@/components/liquid-glass/glass-select"
import { cn } from "@/lib/utils"

export type SelectOption = GlassSelectOption

interface SelectProps {
  label?: string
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

export function Select({ value, onChange, ...rest }: SelectProps) {
  return <GlassSelect value={value} onValueChange={onChange} {...rest} />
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
        "field flex items-center justify-between overflow-hidden rounded-full",
        size === "lg" ? "h-10 pl-4 pr-1.5" : "h-9 pl-3.5 pr-1.5",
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
          className="flex h-3.5 w-5 cursor-pointer items-center justify-center rounded-full text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-30"
        >
          <ChevronUp className="h-3 w-3" />
        </button>
        <button
          type="button"
          tabIndex={-1}
          disabled={value <= min}
          onClick={dec}
          aria-label="Уменьшить"
          className="flex h-3.5 w-5 cursor-pointer items-center justify-center rounded-full text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-30"
        >
          <ChevronDown className="h-3 w-3" />
        </button>
      </div>
    </div>
  )
}
