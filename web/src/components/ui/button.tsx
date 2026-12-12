import * as React from "react"
import { Slot } from "@radix-ui/react-slot"
import { cva, type VariantProps } from "class-variance-authority"

import { cn } from "@/lib/utils"

const buttonVariants = cva(
  "inline-flex items-center cursor-pointer justify-center gap-2 whitespace-nowrap rounded-md text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:size-4 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:bg-primary/90",
        destructive:
          "bg-destructive text-primary-foreground hover:bg-destructive/90",
        cool: "dark:inset-shadow-2xs dark:inset-shadow-white/10 bg-linear-to-t border border-b-2 border-zinc-950/40 from-primary to-primary/85 shadow-md shadow-primary/20 ring-1 ring-inset ring-white/25 transition-[filter] duration-200 hover:brightness-110 active:brightness-90 dark:border-x-0 text-primary-foreground dark:text-primary-foreground dark:border-t-0 dark:border-primary/50 dark:ring-white/5",
        outline:
          "border border-input bg-background hover:bg-accent hover:text-accent-foreground",
        secondary:
          "bg-secondary text-secondary-foreground hover:bg-secondary/80",
        ghost: "hover:bg-accent hover:text-accent-foreground",
        link: "text-primary underline-offset-4 hover:underline",
      },
      size: {
        default: "h-9 px-4 py-2",
        sm: "h-8 rounded-md px-3 text-xs",
        lg: "h-10 rounded-md px-8",
        icon: "h-9 w-9",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : "button"
    return (
      <Comp
        className={cn(buttonVariants({ variant, size, className }))}
        ref={ref}
        {...props}
      />
    )
  }
)
Button.displayName = "Button"

const liquidbuttonVariants = cva(
  "inline-flex items-center justify-center cursor-pointer gap-2 whitespace-nowrap rounded-full text-sm font-semibold transition-all duration-300 disabled:pointer-events-none disabled:opacity-45 [&_svg]:pointer-events-none [&_svg:not([class*='size-'])]:size-4 shrink-0 [&_svg]:shrink-0 outline-none focus-visible:ring-2 focus-visible:ring-[#E54F6D]/60",
  {
    variants: {
      variant: {
        default:
          "bg-[#E54F6D]/25 text-white hover:bg-[#E54F6D]/38 hover:scale-[1.03] active:scale-[0.98]",
        coral:
          "bg-gradient-to-r from-[#E54F6D]/85 via-[#E54F6D]/70 to-[#F8C630]/55 text-white hover:brightness-110 hover:scale-[1.03] active:scale-[0.98]",
        gold:
          "bg-[#F8C630]/25 text-[#FFF7D6] hover:bg-[#F8C630]/38 hover:scale-[1.03] active:scale-[0.98]",
        violet:
          "bg-[#724E91]/35 text-[#F8F4FC] hover:bg-[#724E91]/55 hover:scale-[1.03] active:scale-[0.98]",
        destructive:
          "bg-[#E54F6D]/35 text-[#FFE5EA] hover:bg-[#E54F6D]/55 hover:scale-[1.03] active:scale-[0.98]",
        outline:
          "bg-white/[0.04] text-[#E9DFF2] hover:bg-white/[0.1] hover:scale-[1.02] active:scale-[0.98]",
        secondary:
          "bg-[#371949]/65 text-[#E9DFF2] hover:bg-[#451F55]/85 hover:scale-[1.02] active:scale-[0.98]",
        ghost:
          "bg-transparent text-[#C7B6D6] hover:bg-white/[0.07] hover:text-white",
      },
      size: {
        default: "h-10 px-5 py-2",
        sm: "h-8 text-xs gap-1.5 px-3.5",
        lg: "h-11 px-6 text-sm",
        xl: "h-12 px-7 text-sm",
        xxl: "h-14 px-9 text-base",
        icon: "size-9",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  }
)

function LiquidButton({
  className,
  variant,
  size,
  asChild = false,
  children,
  ...props
}: React.ComponentProps<"button"> &
  VariantProps<typeof liquidbuttonVariants> & {
    asChild?: boolean
  }) {
  const Comp = asChild ? Slot : "button"

  return (
    <Comp
      data-slot="button"
      className={cn(
        "relative overflow-hidden",
        liquidbuttonVariants({ variant, size, className })
      )}
      {...props}
    >
      {/* Liquid Glass inner specular rim & depth shadow */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute top-0 left-0 z-0 h-full w-full rounded-full shadow-[0_0_8px_rgba(0,0,0,0.18),0_2px_10px_rgba(0,0,0,0.28),inset_2px_2px_0.5px_-2px_rgba(255,255,255,0.45),inset_-2px_-2px_0.5px_-2px_rgba(255,255,255,0.25),inset_1px_1px_1px_-0.5px_rgba(255,255,255,0.5),inset_-1px_-1px_1px_-0.5px_rgba(255,255,255,0.28),inset_0_0_8px_4px_rgba(255,255,255,0.09),0_0_16px_rgba(229,79,109,0.16)] transition-all"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none absolute top-0 left-0 isolate -z-10 h-full w-full overflow-hidden rounded-full"
        style={{
          backdropFilter: 'blur(12px) url("#container-glass")',
          WebkitBackdropFilter: "blur(12px)",
        }}
      />
      <span className="pointer-events-none relative z-10 inline-flex items-center justify-center gap-2">
        {children}
      </span>
    </Comp>
  )
}

function GlassFilter() {
  return (
    <svg className="hidden" aria-hidden="true">
      <defs>
        <filter
          id="container-glass"
          x="0%"
          y="0%"
          width="100%"
          height="100%"
          colorInterpolationFilters="sRGB"
        >
          <feTurbulence
            type="fractalNoise"
            baseFrequency="0.05 0.05"
            numOctaves="1"
            seed="1"
            result="turbulence"
          />
          <feGaussianBlur in="turbulence" stdDeviation="2" result="blurredNoise" />
          <feDisplacementMap
            in="SourceGraphic"
            in2="blurredNoise"
            scale="35"
            xChannelSelector="R"
            yChannelSelector="B"
            result="displaced"
          />
          <feGaussianBlur in="displaced" stdDeviation="3" result="finalBlur" />
          <feComposite in="finalBlur" in2="finalBlur" operator="over" />
        </filter>
      </defs>
    </svg>
  )
}

export { Button, buttonVariants, liquidbuttonVariants, LiquidButton, GlassFilter }
