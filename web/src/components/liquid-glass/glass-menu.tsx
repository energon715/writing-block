import * as React from "react"
import { createPortal } from "react-dom"
import { cn } from "@/lib/utils"

interface GlassMenuContextValue {
  open: boolean
  setOpen: React.Dispatch<React.SetStateAction<boolean>>
  anchorRef: React.RefObject<HTMLDivElement | null>
  contentRef: React.RefObject<HTMLDivElement | null>
}

const GlassMenuContext = React.createContext<GlassMenuContextValue | null>(null)

function useGlassMenu() {
  const ctx = React.useContext(GlassMenuContext)
  if (!ctx) throw new Error("GlassMenu subcomponents must be used inside <GlassMenu>")
  return ctx
}

export function GlassMenu({
  children,
  className,
}: {
  children: React.ReactNode
  className?: string
}) {
  const [open, setOpen] = React.useState(false)
  const anchorRef = React.useRef<HTMLDivElement>(null)
  const contentRef = React.useRef<HTMLDivElement>(null)

  React.useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      const target = e.target as Node
      if (
        anchorRef.current &&
        !anchorRef.current.contains(target) &&
        (!contentRef.current || !contentRef.current.contains(target))
      ) {
        setOpen(false)
      }
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false)
    }
    document.addEventListener("mousedown", onDown)
    document.addEventListener("keydown", onKey)
    return () => {
      document.removeEventListener("mousedown", onDown)
      document.removeEventListener("keydown", onKey)
    }
  }, [open])

  return (
    <GlassMenuContext.Provider value={{ open, setOpen, anchorRef, contentRef }}>
      <div ref={anchorRef} className={cn("relative inline-flex", className)}>
        {children}
      </div>
    </GlassMenuContext.Provider>
  )
}
GlassMenu.displayName = "GlassMenu"

export function GlassMenuTrigger({
  asChild = false,
  children,
}: {
  asChild?: boolean
  children: React.ReactElement<{
    onClick?: React.MouseEventHandler
    "aria-expanded"?: boolean
    "aria-haspopup"?: "menu"
  }>
}) {
  const { open, setOpen } = useGlassMenu()

  const handleClick: React.MouseEventHandler = (e) => {
    children.props.onClick?.(e)
    setOpen((v) => !v)
  }

  if (asChild) {
    return React.cloneElement(children, {
      onClick: handleClick,
      "aria-expanded": open,
      "aria-haspopup": "menu",
    })
  }

  return (
    <button
      type="button"
      onClick={handleClick}
      aria-expanded={open}
      aria-haspopup="menu"
      className="inline-flex cursor-pointer"
    >
      {children}
    </button>
  )
}

export function GlassMenuContent({
  align = "end",
  className,
  children,
}: {
  align?: "start" | "end"
  className?: string
  children: React.ReactNode
}) {
  const { open, anchorRef, contentRef } = useGlassMenu()
  const [pos, setPos] = React.useState<{
    top: number
    left: number
    up: boolean
  } | null>(null)

  const updatePos = React.useCallback(() => {
    const el = anchorRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    const menuWidth = 192
    const margin = 10
    const up = window.innerHeight - rect.bottom < 190 && rect.top > 190
    const rawLeft = align === "end" ? rect.right - menuWidth : rect.left
    const left = Math.max(margin, Math.min(window.innerWidth - margin - menuWidth, rawLeft))
    setPos({
      top: up ? rect.top - 8 : rect.bottom + 8,
      left,
      up,
    })
  }, [align, anchorRef])

  React.useLayoutEffect(() => {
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

  if (!open || !pos || typeof document === "undefined") return null

  return createPortal(
    <div
      ref={contentRef}
      role="menu"
      style={{
        position: "fixed",
        top: pos.top,
        left: pos.left,
        width: 192,
        transform: pos.up ? "translateY(-100%)" : undefined,
      }}
      className="z-[100]"
    >
      <div
        style={
          {
            "--pop-y": pos.up ? "6px" : "-6px",
            transformOrigin: pos.up
              ? align === "end"
                ? "bottom right"
                : "bottom left"
              : align === "end"
                ? "top right"
                : "top left",
          } as React.CSSProperties
        }
        className={cn(
          "glass-popover animate-glass-pop rounded-[22px] p-1.5",
          className
        )}
      >
        <div className="space-y-0.5">{children}</div>
      </div>
    </div>,
    document.body
  )
}

export function GlassMenuItem({
  destructive = false,
  onSelect,
  onClick,
  closeOnSelect = true,
  className,
  children,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  destructive?: boolean
  onSelect?: () => void
  closeOnSelect?: boolean
}) {
  const { setOpen } = useGlassMenu()

  return (
    <button
      type="button"
      role="menuitem"
      onClick={(e) => {
        onClick?.(e)
        onSelect?.()
        if (closeOnSelect) setOpen(false)
      }}
      className={cn(
        "flex w-full cursor-pointer items-center gap-2 rounded-2xl px-3 py-2 text-left text-xs font-medium transition-colors [&_svg]:h-3.5 [&_svg]:w-3.5 [&_svg]:shrink-0",
        destructive
          ? "text-[var(--danger-text)] hover:bg-[var(--danger-soft)]"
          : "text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]",
        className
      )}
      {...props}
    >
      {children}
    </button>
  )
}

export function GlassMenuSeparator() {
  return <div role="separator" className="my-1 h-px bg-[var(--border-default)]" />
}
