import React, { useState, useRef, useEffect, useCallback } from "react"
import { createPortal } from "react-dom"
import { cn } from "@/lib/utils"

interface TooltipProps {
  title?: string
  description: string
  side?: "top" | "bottom"
  children: React.ReactNode
  className?: string
  delayMs?: number
}

/**
 * Opaque, high-contrast tooltip rendered in a portal so it never bleeds text
 * from underneath or gets clipped by scroll containers. Used sparingly.
 */
export function InfoTooltip({
  title,
  description,
  side = "top",
  children,
  className,
  delayMs = 180,
}: TooltipProps) {
  const triggerRef = useRef<HTMLSpanElement>(null)
  const timerRef = useRef<number | null>(null)
  const [open, setOpen] = useState(false)
  const [coords, setCoords] = useState<{
    top: number
    left: number
    placement: "top" | "bottom"
  } | null>(null)

  const updatePosition = useCallback(() => {
    const el = triggerRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    const width = 264
    const margin = 10

    let placement: "top" | "bottom" = side
    if (side === "top" && rect.top < 110) placement = "bottom"
    if (side === "bottom" && window.innerHeight - rect.bottom < 110) placement = "top"

    const left = Math.max(
      margin + width / 2,
      Math.min(window.innerWidth - margin - width / 2, rect.left + rect.width / 2)
    )
    setCoords({
      top: placement === "top" ? rect.top - 8 : rect.bottom + 8,
      left,
      placement,
    })
  }, [side])

  const show = () => {
    if (timerRef.current) window.clearTimeout(timerRef.current)
    timerRef.current = window.setTimeout(() => {
      updatePosition()
      setOpen(true)
    }, delayMs)
  }

  const hide = () => {
    if (timerRef.current) window.clearTimeout(timerRef.current)
    timerRef.current = null
    setOpen(false)
  }

  useEffect(() => {
    return () => {
      if (timerRef.current) window.clearTimeout(timerRef.current)
    }
  }, [])

  useEffect(() => {
    if (!open) return
    window.addEventListener("scroll", updatePosition, true)
    window.addEventListener("resize", updatePosition)
    return () => {
      window.removeEventListener("scroll", updatePosition, true)
      window.removeEventListener("resize", updatePosition)
    }
  }, [open, updatePosition])

  return (
    <>
      <span
        ref={triggerRef}
        onMouseEnter={show}
        onMouseLeave={hide}
        onFocus={show}
        onBlur={hide}
        className={cn("inline-flex items-center", className)}
      >
        {children}
      </span>
      {open &&
        coords &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            role="tooltip"
            style={{
              position: "fixed",
              top: coords.top,
              left: coords.left,
              backgroundColor: "var(--bg-tooltip)",
              color: "var(--text-tooltip)",
              borderColor: "var(--border-strong)",
              transform:
                coords.placement === "top"
                  ? "translate(-50%, -100%)"
                  : "translate(-50%, 0)",
            }}
            className="pointer-events-none z-[120] w-[264px] animate-[tooltipFade_120ms_ease-out] rounded-2xl border px-3.5 py-2.5 text-left shadow-lg"
          >
            {title && <div className="text-[11px] font-semibold">{title}</div>}
            <p
              className="mt-0.5 text-[11px] leading-relaxed"
              style={{ color: "var(--text-tooltip-muted)" }}
            >
              {description}
            </p>
          </div>,
          document.body
        )}
    </>
  )
}
