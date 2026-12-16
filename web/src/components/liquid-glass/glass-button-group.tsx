import * as React from "react"
import { cn } from "@/lib/utils"

interface GlassButtonGroupContextValue {
  inGroup: boolean
}

const GlassButtonGroupContext = React.createContext<GlassButtonGroupContextValue>({
  inGroup: false,
})

export interface GlassButtonGroupProps extends React.HTMLAttributes<HTMLDivElement> {
  material?: "frosted" | "clear"
}

/**
 * Groups related liquid-glass controls. When children are nested
 * GlassButtonGroups (e.g. a toolbar of separate pills), the outer container
 * only spaces them; a leaf group wraps its items in a single shared pill body.
 */
export function GlassButtonGroup({
  material = "frosted",
  className,
  children,
  ...props
}: GlassButtonGroupProps) {
  const { inGroup } = React.useContext(GlassButtonGroupContext)

  const hasNestedGroup = React.Children.toArray(children).some(
    (child) =>
      React.isValidElement(child) &&
      (child.type === GlassButtonGroup ||
        (child.type as { displayName?: string }).displayName === "GlassMenu")
  )

  if (!inGroup && hasNestedGroup) {
    return (
      <div
        role="group"
        className={cn("inline-flex flex-wrap items-center gap-2", className)}
        {...props}
      >
        <GlassButtonGroupContext.Provider value={{ inGroup: false }}>
          {children}
        </GlassButtonGroupContext.Provider>
      </div>
    )
  }

  return (
    <div
      role="group"
      className={cn(
        "glass-group-body liquid-sheen inline-flex items-center rounded-full p-1",
        material === "clear" ? "liquid-glass-clear" : "liquid-glass",
        className
      )}
      {...props}
    >
      <GlassButtonGroupContext.Provider value={{ inGroup: true }}>
        {children}
      </GlassButtonGroupContext.Provider>
    </div>
  )
}

export interface GlassButtonGroupItemProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  /** Optional text revealed smoothly beside the icon on hover/focus (or via --glass-open: 1). */
  reveal?: string
  /** Keep the reveal label expanded regardless of hover. */
  open?: boolean
  active?: boolean
  tone?: "default" | "primary" | "accent2" | "danger"
}

export const GlassButtonGroupItem = React.forwardRef<
  HTMLButtonElement,
  GlassButtonGroupItemProps
>(
  (
    {
      reveal,
      open,
      active = false,
      tone = "default",
      className,
      children,
      type = "button",
      ...props
    },
    ref
  ) => {
    const toneClass =
      tone === "primary"
        ? "bg-[var(--accent)] text-[var(--accent-fg)]"
        : tone === "accent2"
          ? "bg-[var(--accent-2-soft)] text-[var(--accent-2-text)]"
          : tone === "danger"
            ? "text-[var(--danger-text)] hover:bg-[var(--danger-soft)]"
            : active
              ? "bg-[var(--bg-hover)] text-[var(--text-primary)] shadow-xs"
              : "text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]/70 hover:text-[var(--text-primary)]"

    return (
      <button
        ref={ref}
        type={type}
        data-open={open ? "true" : undefined}
        className={cn(
          "glass-group-item relative z-10 inline-flex h-7 min-w-7 shrink-0 cursor-pointer items-center justify-center rounded-full px-2.5 text-xs font-medium whitespace-nowrap transition-colors duration-150 disabled:pointer-events-none disabled:opacity-45 [&_svg]:h-3.5 [&_svg]:w-3.5 [&_svg]:shrink-0",
          toneClass,
          className
        )}
        {...props}
      >
        {children}
        {reveal && <span className="glass-reveal-label">{reveal}</span>}
      </button>
    )
  }
)
GlassButtonGroupItem.displayName = "GlassButtonGroupItem"
