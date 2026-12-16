import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react"
import { createPortal } from "react-dom"
import { Check, ChevronDown } from "lucide-react"
import { cn } from "@/lib/utils"

export interface GlassSelectOption {
  value: string
  label: string
  hint?: string
  disabled?: boolean
}

export interface GlassSelectProps {
  label?: string
  value: string | null
  onValueChange?: (value: string) => void
  onChange?: (value: string) => void
  options: GlassSelectOption[]
  placeholder?: string
  className?: string
  compact?: boolean
  align?: "left" | "right"
  direction?: "down" | "up"
  ariaLabel?: string
}

/**
 * Liquid-glass select: capsule trigger that springs open into a portaled frosted
 * menu whose options arrive one by one (never clipped by stacking contexts or
 * scroll containers).
 */
export function GlassSelect({
  label,
  value,
  onValueChange,
  onChange,
  options,
  placeholder = "Выберите...",
  className,
  compact = false,
  align = "left",
  direction = "down",
  ariaLabel,
}: GlassSelectProps) {
  const [open, setOpen] = useState(false)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState<{
    top: number
    left: number
    width: number
    up: boolean
  } | null>(null)

  const selected = options.find((o) => o.value === value)

  const emitChange = (next: string) => {
    onValueChange?.(next)
    onChange?.(next)
  }

  const updatePos = useCallback(() => {
    const el = triggerRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    const margin = 10
    const width = Math.max(rect.width, 168)
    const spaceBelow = window.innerHeight - rect.bottom
    const spaceAbove = rect.top
    const up =
      direction === "up"
        ? spaceAbove > 180 || spaceAbove > spaceBelow
        : spaceBelow < 220 && spaceAbove > spaceBelow
    const rawLeft = align === "right" ? rect.right - width : rect.left
    const left = Math.max(margin, Math.min(window.innerWidth - margin - width, rawLeft))
    setPos({
      top: up ? rect.top - 8 : rect.bottom + 8,
      left,
      width,
      up,
    })
  }, [align, direction])

  useLayoutEffect(() => {
    if (!open) {
      setPos(null)
      return
    }
    updatePos()
    window.addEventListener("scroll", updatePos, true)
    window.addEventListener("resize", updatePos)
    return () => {
      window.removeEventListener("scroll", updatePos, true)
      window.removeEventListener("resize", updatePos)
    }
  }, [open, updatePos])

  useEffect(() => {
    if (!open) return
    const handleOutside = (e: MouseEvent) => {
      const target = e.target as Node
      if (
        triggerRef.current &&
        !triggerRef.current.contains(target) &&
        (!listRef.current || !listRef.current.contains(target))
      ) {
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
    <div className={cn("relative", className)}>
      {label && (
        <span className="mb-1.5 block text-xs text-[var(--text-secondary)]">{label}</span>
      )}

      <button
        ref={triggerRef}
        type="button"
        aria-label={ariaLabel || label}
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className={cn(
          "liquid-glass liquid-glass-interactive liquid-sheen flex w-full cursor-pointer items-center justify-between gap-2 rounded-full text-left text-xs",
          compact ? "h-8 px-3" : "h-9 px-3.5",
          open && "border-[var(--accent-border)]"
        )}
      >
        <span
          className={cn(
            "relative z-10 truncate font-medium",
            selected ? "text-[var(--text-primary)]" : "text-[var(--text-muted)]"
          )}
        >
          {selected ? selected.label : placeholder}
        </span>
        <ChevronDown
          className={cn(
            "relative z-10 h-3.5 w-3.5 shrink-0 text-[var(--text-muted)] transition-transform duration-200",
            open && "rotate-180 text-[var(--text-primary)]"
          )}
        />
      </button>

      {open &&
        pos &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            ref={listRef}
            role="listbox"
            style={{
              position: "fixed",
              top: pos.top,
              left: pos.left,
              width: pos.width,
              transform: pos.up ? "translateY(-100%)" : undefined,
            }}
            className="z-[100]"
          >
            <div
              style={
                {
                  "--pop-y": pos.up ? "6px" : "-6px",
                  transformOrigin: pos.up
                    ? align === "right"
                      ? "bottom right"
                      : "bottom left"
                    : align === "right"
                      ? "top right"
                      : "top left",
                } as React.CSSProperties
              }
              className="glass-popover animate-glass-pop overflow-hidden rounded-[22px] p-1.5"
            >
              <div className="max-h-[250px] space-y-0.5 overflow-y-auto">
                {options.map((opt, idx) => {
                  const active = opt.value === value
                  return (
                    <button
                      key={opt.value}
                      type="button"
                      role="option"
                      disabled={opt.disabled}
                      aria-selected={active}
                      style={{ animationDelay: `${Math.min(idx, 8) * 18}ms` }}
                      onClick={() => {
                        if (opt.disabled) return
                        emitChange(opt.value)
                        setOpen(false)
                      }}
                      className={cn(
                        "animate-glass-item flex w-full cursor-pointer items-center justify-between gap-2.5 rounded-2xl px-3 py-2 text-left text-xs transition-colors disabled:pointer-events-none disabled:opacity-40",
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
          </div>,
          document.body
        )}
    </div>
  )
}
