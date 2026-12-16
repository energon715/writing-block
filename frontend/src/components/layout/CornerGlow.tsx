import { useEffect, useRef } from "react"

/**
 * Very subtle ambient gradient anchored in the top-right corner that gently
 * drifts a few dozen pixels toward the pointer using rAF + lerp (zero React
 * re-renders on pointermove). Stays completely static under reduced motion.
 */
export function CornerGlow() {
  const glowRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const el = glowRef.current
    if (!el || typeof window === "undefined") return

    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)")
    if (reduced.matches) return

    let targetX = 0
    let targetY = 0
    let currentX = 0
    let currentY = 0
    let rafID: number | null = null

    const tick = () => {
      currentX += (targetX - currentX) * 0.045
      currentY += (targetY - currentY) * 0.045
      el.style.transform = `translate3d(${currentX.toFixed(2)}px, ${currentY.toFixed(2)}px, 0)`

      if (Math.abs(targetX - currentX) > 0.15 || Math.abs(targetY - currentY) > 0.15) {
        rafID = window.requestAnimationFrame(tick)
      } else {
        rafID = null
      }
    }

    const schedule = () => {
      if (rafID === null) {
        rafID = window.requestAnimationFrame(tick)
      }
    }

    const onMove = (e: PointerEvent) => {
      const nx = e.clientX / Math.max(1, window.innerWidth) - 0.5
      const ny = e.clientY / Math.max(1, window.innerHeight) - 0.5
      // Keep the glow anchored to the top-right corner with gentle parallax drift.
      targetX = nx * 56
      targetY = ny * 44
      schedule()
    }

    const onLeave = () => {
      targetX = 0
      targetY = 0
      schedule()
    }

    window.addEventListener("pointermove", onMove, { passive: true })
    document.addEventListener("pointerleave", onLeave)
    return () => {
      window.removeEventListener("pointermove", onMove)
      document.removeEventListener("pointerleave", onLeave)
      if (rafID !== null) window.cancelAnimationFrame(rafID)
    }
  }, [])

  return (
    <div
      aria-hidden="true"
      className="pointer-events-none fixed inset-0 z-0 overflow-hidden"
    >
      <div
        ref={glowRef}
        className="absolute -top-[260px] -right-[220px] h-[720px] w-[760px] rounded-full will-change-transform"
        style={{
          background:
            "radial-gradient(circle at 62% 38%, var(--corner-glow-1) 0%, var(--corner-glow-2) 38%, transparent 68%)",
        }}
      />
    </div>
  )
}
