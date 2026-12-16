import { useState } from "react"
import { cn } from "@/lib/utils"

export interface SwitchProps {
  label?: string
  description?: string
  checked: boolean
  onChange: (checked: boolean) => void
  disabled?: boolean
  accent?: "primary" | "accent2"
  className?: string
  ariaLabel?: string
}

/**
 * Liquid-glass toggle switch whose thumb subtly stretches into a translucent
 * refractive capsule while pressed.
 */
export function Switch({
  label,
  description,
  checked,
  onChange,
  disabled = false,
  accent = "primary",
  className,
  ariaLabel,
}: SwitchProps) {
  const [pressed, setPressed] = useState(false)
  const activeColor = accent === "accent2" ? "var(--accent-2)" : "var(--accent)"

  const control = (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel || label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      onPointerDown={() => setPressed(true)}
      onPointerUp={() => setPressed(false)}
      onPointerLeave={() => setPressed(false)}
      onPointerCancel={() => setPressed(false)}
      style={{
        backgroundColor: checked ? activeColor : "var(--switch-track-off)",
        boxShadow: "var(--switch-track-shadow)",
      }}
      className={cn(
        "relative inline-flex h-[26px] w-[46px] shrink-0 cursor-pointer items-center rounded-full p-[3px] transition-colors duration-200 disabled:pointer-events-none disabled:opacity-45",
        !label && className
      )}
    >
      <span
        style={{
          background: pressed ? "var(--switch-thumb-glass)" : "var(--switch-thumb-bg)",
          boxShadow: pressed
            ? "inset 0 1px 1px rgba(255,255,255,0.85), inset 0 -1px 1px rgba(0,0,0,0.18), 0 3px 10px rgba(0,0,0,0.28)"
            : "inset 0 1px 0.5px rgba(255,255,255,0.95), 0 2px 6px rgba(0,0,0,0.28)",
          backdropFilter: pressed ? "blur(6px) saturate(1.8)" : undefined,
          transform: checked
            ? pressed
              ? "translateX(14px) scale(1.12, 1.06)"
              : "translateX(20px)"
            : pressed
              ? "translateX(1px) scale(1.12, 1.06)"
              : "translateX(0px)",
          width: pressed ? 25 : 20,
        }}
        className="pointer-events-none block h-[20px] rounded-full transition-[transform,width,background,box-shadow] duration-220 ease-[cubic-bezier(0.22,1.35,0.36,1)]"
      />
    </button>
  )

  if (!label && !description) return control

  return (
    <div
      className={cn(
        "surface-subtle flex items-center justify-between gap-3 rounded-2xl px-3.5 py-2.5",
        className
      )}
    >
      <div className="min-w-0">
        {label && (
          <div className="text-xs font-medium text-[var(--text-primary)]">{label}</div>
        )}
        {description && (
          <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">{description}</div>
        )}
      </div>
      {control}
    </div>
  )
}
