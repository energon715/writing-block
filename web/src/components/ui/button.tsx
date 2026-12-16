import * as React from "react"
import { Slot } from "@radix-ui/react-slot"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@/lib/utils"

const buttonVariants = cva(
  "inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 whitespace-nowrap rounded-full text-xs font-medium disabled:pointer-events-none disabled:opacity-45 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&>*]:relative [&>*]:z-10",
  {
    variants: {
      variant: {
        primary: "liquid-glass-primary liquid-sheen",
        accent2: "liquid-glass-accent2 liquid-sheen",
        secondary:
          "liquid-glass liquid-glass-interactive liquid-sheen text-[var(--text-primary)]",
        outline:
          "liquid-glass-clear liquid-glass-interactive liquid-sheen text-[var(--text-primary)]",
        ghost:
          "text-[var(--text-secondary)] transition-colors duration-150 hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]",
        destructive: "liquid-glass-danger liquid-sheen",
      },
      size: {
        sm: "h-8 px-3.5 text-xs",
        md: "h-9 px-4 text-xs",
        lg: "h-10 px-5 text-sm",
        icon: "h-8 w-8 p-0",
      },
    },
    defaultVariants: {
      variant: "secondary",
      size: "md",
    },
  }
)

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : "button"
    return (
      <Comp
        ref={ref}
        className={cn(buttonVariants({ variant, size, className }))}
        {...props}
      />
    )
  }
)
Button.displayName = "Button"
