import { useEffect, useRef, useState } from "react"
import { cn } from "@/lib/utils"

interface PortalEntryProps {
  visible: boolean
  onEnterComplete: () => void
}

const PERMUTATION = [
  151,160,137,91,90,15,131,13,201,95,96,53,194,233,7,225,140,
  36,103,30,69,142,8,99,37,240,21,10,23,190,6,148,247,120,
  234,75,0,26,197,62,94,252,219,203,117,35,11,32,57,177,33,
  88,237,149,56,87,174,20,125,136,171,168,68,175,74,165,71,
  134,139,48,27,166,77,146,158,231,83,111,229,122,60,211,133,
  230,220,105,92,41,55,46,245,40,244,102,143,54,65,25,63,161,
  1,216,80,73,209,76,132,187,208,89,18,169,200,196,135,130,
  116,188,159,86,164,100,109,198,173,186,3,64,52,217,226,250,
  124,123,5,202,38,147,118,126,255,82,85,212,207,206,59,227,
  47,16,58,17,182,189,28,42,223,183,170,213,119,248,152,2,44,
  154,163,70,221,153,101,155,167,43,172,9,129,22,39,253,19,98,
  108,110,79,113,224,232,178,185,112,104,218,246,97,228,251,34,
  242,193,238,210,144,12,191,179,162,241,81,51,145,235,249,14,
  239,107,49,192,214,31,181,199,106,157,184,84,204,176,115,121,
  50,45,127,4,150,254,138,236,205,93,222,114,67,29,24,72,243,
  141,128,195,78,66,215,61,156,180,
]

const P = new Array<number>(512)
for (let i = 0; i < 256; i++) P[256 + i] = P[i] = PERMUTATION[i]

const fade = (t: number) => t * t * t * (t * (t * 6 - 15) + 10)
const lerp = (t: number, a: number, b: number) => a + t * (b - a)
const grad = (h: number, x: number, y: number, z: number) => {
  h &= 15
  const u = h < 8 ? x : y
  const v = h < 4 ? y : h === 12 || h === 14 ? x : z
  return ((h & 1) === 0 ? u : -u) + ((h & 2) === 0 ? v : -v)
}

function simplex3(x: number, y: number, z: number) {
  const X = Math.floor(x) & 255
  const Y = Math.floor(y) & 255
  const Z = Math.floor(z) & 255
  x -= Math.floor(x)
  y -= Math.floor(y)
  z -= Math.floor(z)
  const u = fade(x)
  const v = fade(y)
  const w = fade(z)
  const A = P[X] + Y
  const AA = P[A] + Z
  const AB = P[A + 1] + Z
  const B = P[X + 1] + Y
  const BA = P[B] + Z
  const BB = P[B + 1] + Z
  return lerp(
    w,
    lerp(
      v,
      lerp(u, grad(P[AA], x, y, z), grad(P[BA], x - 1, y, z)),
      lerp(u, grad(P[AB], x, y - 1, z), grad(P[BB], x - 1, y - 1, z))
    ),
    lerp(
      v,
      lerp(u, grad(P[AA + 1], x, y, z - 1), grad(P[BA + 1], x - 1, y, z - 1)),
      lerp(u, grad(P[AB + 1], x, y - 1, z - 1), grad(P[BB + 1], x - 1, y - 1, z - 1))
    )
  )
}

const FLUID_PALETTE: [number, number, number][] = [
  [114, 78, 145],
  [114, 78, 145],
  [155, 114, 207],
  [108, 92, 231],
  [184, 134, 224],
  [229, 79, 109],
  [255, 126, 107],
  [248, 198, 48],
]

const DOTS_RAMP = [" ", "·", "•", "●"]

export function PortalEntry({ visible, onEnterComplete }: PortalEntryProps) {
  const fluidCanvasRef = useRef<HTMLCanvasElement>(null)
  const asciiCanvasRef = useRef<HTMLCanvasElement>(null)
  const btnRef = useRef<HTMLButtonElement>(null)
  const fluidSpeedRef = useRef(1)
  const triggerRingRef = useRef<((x: number, y: number) => void) | null>(null)

  const [entering, setEntering] = useState(false)
  const [leaving, setLeaving] = useState(false)
  const [flash, setFlash] = useState(false)
  const [mounted, setMounted] = useState(visible)

  // Re-mount cleanly when returning to portal
  useEffect(() => {
    if (visible) {
      setMounted(true)
      setEntering(false)
      setLeaving(false)
      setFlash(false)
      fluidSpeedRef.current = 1
      const t = setTimeout(() => {
        triggerRingRef.current?.(260, 260)
      }, 120)
      return () => clearTimeout(t)
    }
  }, [visible])

  // 1. Fluid Particles Background
  useEffect(() => {
    if (!mounted) return
    const canvas = fluidCanvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext("2d", { alpha: true })
    if (!ctx) return

    const COUNT = 1850
    const NOISE_SCALE = 0.0028

    function resize() {
      if (!canvas || !ctx) return
      canvas.width = window.innerWidth
      canvas.height = window.innerHeight
      ctx.fillStyle = "#1B1024"
      ctx.fillRect(0, 0, canvas.width, canvas.height)
    }
    resize()
    window.addEventListener("resize", resize)

    const particles = Array.from({ length: COUNT }, () => ({
      x: Math.random() * canvas.width,
      y: Math.random() * canvas.height,
      size: 0.6 + Math.random() * 1.5,
      life: Math.random() * 120,
      maxLife: 110 + Math.random() * 70,
      color: FLUID_PALETTE[Math.floor(Math.random() * FLUID_PALETTE.length)],
      alphaScale: 0.22 + Math.random() * 0.22,
    }))

    let raf = 0
    const loop = () => {
      ctx.fillStyle = "rgba(27, 16, 36, 0.11)"
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      const t = Date.now() * 0.00009
      const spd = 1.85 * fluidSpeedRef.current

      for (const pt of particles) {
        pt.life += 1
        if (pt.life > pt.maxLife) {
          pt.life = 0
          pt.x = Math.random() * canvas.width
          pt.y = Math.random() * canvas.height
        }
        const opacity = Math.sin((pt.life / pt.maxLife) * Math.PI) * pt.alphaScale
        const angle = simplex3(pt.x * NOISE_SCALE, pt.y * NOISE_SCALE, t) * Math.PI * 4
        pt.x += Math.cos(angle) * spd
        pt.y += Math.sin(angle) * spd
        if (pt.x < 0) pt.x = canvas.width
        if (pt.x > canvas.width) pt.x = 0
        if (pt.y < 0) pt.y = canvas.height
        if (pt.y > canvas.height) pt.y = 0

        const [r, g, b] = pt.color
        ctx.fillStyle = `rgba(${r},${g},${b},${opacity})`
        ctx.beginPath()
        ctx.arc(pt.x, pt.y, pt.size, 0, Math.PI * 2)
        ctx.fill()
      }
      raf = requestAnimationFrame(loop)
    }
    raf = requestAnimationFrame(loop)

    return () => {
      cancelAnimationFrame(raf)
      window.removeEventListener("resize", resize)
    }
  }, [mounted])

  // 2. Interactive Dots ASCII Unblo Mark
  useEffect(() => {
    if (!mounted) return
    const cv = asciiCanvasRef.current
    const btn = btnRef.current
    if (!cv || !btn) return

    const W = 520
    const H = 520
    const HALF = 200
    const CORNER = 54
    const COLD = 0.04
    const RING_S = 2.0
    const MONO = '"JetBrains Mono", ui-monospace, "SF Mono", Menlo, Consolas, monospace'
    const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v))

    function unbloLogo(x: number, y: number) {
      const qx = Math.abs(x) - (HALF - CORNER)
      const qy = Math.abs(y) - (HALF - CORNER)
      const distOuter =
        Math.hypot(Math.max(qx, 0), Math.max(qy, 0)) +
        Math.min(Math.max(qx, qy), 0) -
        CORNER
      if (distOuter > 0) return 0

      const u = ((x + HALF) / (2 * HALF)) * 96
      const v = ((y + HALF) / (2 * HALF)) * 96

      const inLeft = u >= 20 && u <= 37 && v >= 22 && v <= 49
      const dr = Math.hypot(u - 48, v - 49)
      const inArc = v >= 49 && dr >= 11 && dr <= 28
      const inRight = u >= 59 && u <= 76 && v <= 49 && u + v >= 96
      if (inLeft || inArc || inRight) return 0

      const edge = distOuter > -9 ? 1 : 0
      const diag = clamp((u + v) / 192, 0, 1)
      return edge ? 0.98 : 0.56 + 0.4 * diag
    }

    function logoColor(x: number, y: number, heat: number) {
      const t = clamp((x + y + 2 * HALF) / (4 * HALF), 0, 1)
      let r: number, g: number, b: number
      if (t < 0.5) {
        const k = t * 2
        r = 229 + (255 - 229) * k
        g = 79 + (138 - 79) * k
        b = 109 + (91 - 109) * k
      } else {
        const k = (t - 0.5) * 2
        r = 255 + (248 - 255) * k
        g = 138 + (198 - 138) * k
        b = 91 + (48 - 91) * k
      }
      const flare = clamp(heat * 0.78, 0, 0.78)
      r = Math.round(r + (255 - r) * flare)
      g = Math.round(g + (248 - g) * flare)
      b = Math.round(b + (228 - b) * flare)
      return `rgb(${r},${g},${b})`
    }

    function hash(k: number, n: number) {
      let h = (k * 374761393 + n * 668265263) | 0
      h = Math.imul(h ^ (h >>> 13), 1274126177)
      return ((h ^ (h >>> 16)) >>> 0) / 4294967296
    }

    const knobs = { size: 13, reach: 56, trail: 1.3, pull: 46 }
    const s = {
      cols: 0,
      rows: 0,
      cw: 0,
      ch: 0,
      ox: 0,
      oy: 0,
      font: "",
      heat: new Float32Array(0),
      mask: new Float32Array(0),
      hx: -999,
      hy: -999,
      lx: NaN,
      ly: NaN,
      near: 0,
      inside: false,
      rings: [] as { x: number; y: number; t: number }[],
      deal: 0,
      tick: 0,
      raf: 0,
      ratio: 1,
    }

    function build() {
      if (!cv) return
      const r = Math.min(2, window.devicePixelRatio || 1)
      s.ratio = r
      cv.width = Math.round(W * r)
      cv.height = Math.round(H * r)
      s.ch = knobs.size * 0.82
      s.cw = knobs.size * 0.62
      s.cols = Math.floor(W / s.cw - 0.5)
      s.rows = Math.floor(H / s.ch)
      s.font = `600 ${knobs.size}px ${MONO}`
      s.heat = new Float32Array(s.cols * s.rows)
      s.mask = new Float32Array(s.cols * s.rows)
      const ox = (s.ox = (W - s.cols * s.cw) / 2)
      const oy = (s.oy = (H - s.rows * s.ch) / 2)
      for (let j = 0; j < s.rows; j++) {
        for (let i = 0; i < s.cols; i++) {
          const x = ox + (i + 0.5 + (j & 1) * 0.5) * s.cw - W / 2
          const y = oy + (j + 0.5) * s.ch - H / 2
          s.mask[j * s.cols + i] = unbloLogo(x, y)
        }
      }
    }

    const radius = () => 18 + (clamp(knobs.reach, 0, 100) / 100) * 76

    function stamp(x: number, y: number, rad: number, amt: number) {
      x -= s.ox
      y -= s.oy
      const c0 = Math.max(0, Math.floor((x - rad) / s.cw))
      const c1 = Math.min(s.cols - 1, Math.ceil((x + rad) / s.cw))
      const r0 = Math.max(0, Math.floor((y - rad) / s.ch))
      const r1 = Math.min(s.rows - 1, Math.ceil((y + rad) / s.ch))
      const R2 = rad * rad
      for (let j = r0; j <= r1; j++) {
        const dy = (j + 0.5) * s.ch - y
        for (let i = c0; i <= c1; i++) {
          const dx = (i + 0.5) * s.cw - x
          const q = (dx * dx + dy * dy) / R2
          if (q >= 1) continue
          const t = 1 - q
          const k = j * s.cols + i
          s.heat[k] = Math.min(1, s.heat[k] + amt * t * t)
        }
      }
    }

    function paint() {
      if (!cv) return
      const g = cv.getContext("2d")
      if (!g) return
      g.setTransform(s.ratio, 0, 0, s.ratio, 0, 0)
      g.clearRect(0, 0, W, H)
      const dot = Math.min(s.cw, s.ch) * 0.44
      g.font = s.font
      g.textAlign = "center"
      g.textBaseline = "middle"
      const top = DOTS_RAMP.length - 1
      const lean = (clamp(knobs.pull, 0, 100) / 100) * s.near
      const rad = radius()
      const far = rad * 2
      const far2 = far * far
      const R2 = rad * rad

      const rings = s.rings.map((r) => {
        const p = r.t / RING_S
        const e = 1 - Math.pow(1 - p, 3)
        return {
          x: r.x,
          y: r.y,
          R: 10 + e * 420,
          amp: 0.9 * (1 - p) * (1 - p) * Math.min(1, p * 7),
        }
      })

      for (let j = 0; j < s.rows; j++) {
        const y = s.oy + (j + 0.5) * s.ch
        for (let i = 0; i < s.cols; i++) {
          const k = j * s.cols + i
          const m = s.mask[k]
          if (m <= 0) continue
          const cx = s.ox + (i + 0.5 + (j & 1) * 0.5) * s.cw
          let h = s.heat[k]
          if (s.near > 0.002) {
            const q = ((cx - s.hx) ** 2 + (y - s.hy) ** 2) / R2
            if (q < 1) h = Math.max(h, 0.95 * s.near * (1 - q) * (1 - q))
          }
          for (const r of rings) {
            const d = (Math.hypot(cx - r.x, y - r.y) - r.R) / 30
            if (d > -2.5 && d < 2.5) h += r.amp * Math.exp(-d * d)
          }
          h *= 0.6 + 0.4 * m
          const v = Math.min(1, h)
          let u = v * top + 0.5
          if (h > COLD) u += (hash(k, s.deal) - 0.5) * 1.6 * Math.min(1, h * 2)
          const idx = clamp(Math.floor(u), 1, top)

          let x = cx
          let yy = y
          if (lean > 0.002) {
            const dx = s.hx - x
            const dy = s.hy - yy
            const d2 = dx * dx + dy * dy
            if (d2 < far2) {
              const f = 1 - d2 / far2
              const d = Math.sqrt(d2) || 1
              const mv = Math.min(d * 0.6, 18 * lean * f * f)
              x += (dx / d) * mv
              yy += (dy / d) * mv
            }
          }

          g.fillStyle = logoColor(cx - W / 2, y - H / 2, v)
          if (h <= COLD || idx === 1) {
            g.beginPath()
            g.arc(x, yy, Math.max(0.65, dot * Math.sqrt(m)), 0, Math.PI * 2)
            g.fill()
            continue
          }
          g.fillText(DOTS_RAMP[idx], x, yy)
        }
      }
    }

    function run() {
      if (s.raf) return
      let prev = performance.now()
      const step = (t: number) => {
        const dt = Math.min(0.05, (t - prev) / 1000)
        prev = t
        const keep = Math.exp((-dt * 3) / Math.max(0.1, knobs.trail))
        let warm = 0
        for (let k = 0; k < s.heat.length; k++) {
          const h = s.heat[k] * keep
          s.heat[k] = h < 0.003 ? 0 : h
          if (h > warm) warm = h
        }
        s.rings = s.rings.filter((r) => (r.t += dt) < RING_S)
        s.near += ((s.inside ? 1 : 0) - s.near) * (1 - Math.pow(0.004, dt))
        s.tick += dt
        if (s.tick > 0.07) {
          s.tick = 0
          s.deal++
        }
        paint()
        const still =
          warm === 0 &&
          !s.rings.length &&
          Math.abs((s.inside ? 1 : 0) - s.near) < 0.004
        s.raf = still ? 0 : requestAnimationFrame(step)
      }
      s.raf = requestAnimationFrame(step)
    }

    function where(e: PointerEvent) {
      const r = btn!.getBoundingClientRect()
      return {
        x: ((e.clientX - r.left) / r.width) * W,
        y: ((e.clientY - r.top) / r.height) * H,
      }
    }

    function move(e: PointerEvent) {
      const { x, y } = where(e)
      const rad = radius()
      if (Number.isNaN(s.lx)) {
        s.lx = x
        s.ly = y
      }
      const d = Math.hypot(x - s.lx, y - s.ly)
      const n = Math.max(1, Math.ceil(d / (rad / 3)))
      for (let k = 1; k <= n; k++) {
        const f = k / n
        stamp(s.lx + (x - s.lx) * f, s.ly + (y - s.ly) * f, rad, 0.52)
      }
      s.lx = x
      s.ly = y
      s.hx = x
      s.hy = y
      s.inside = true
      run()
    }

    const onEnter = (e: PointerEvent) => {
      s.lx = NaN
      move(e)
    }
    const onLeave = () => {
      s.inside = false
      s.lx = NaN
      run()
    }

    triggerRingRef.current = (x: number, y: number) => {
      s.rings.push({ x, y, t: 0 })
      run()
    }

    btn.addEventListener("pointerenter", onEnter)
    btn.addEventListener("pointermove", move)
    btn.addEventListener("pointerleave", onLeave)

    build()
    paint()
    const introTimer = setTimeout(() => {
      s.rings.push({ x: W * 0.64, y: H * 0.34, t: 0 })
      run()
    }, 380)

    return () => {
      clearTimeout(introTimer)
      if (s.raf) cancelAnimationFrame(s.raf)
      btn.removeEventListener("pointerenter", onEnter)
      btn.removeEventListener("pointermove", move)
      btn.removeEventListener("pointerleave", onLeave)
      triggerRingRef.current = null
    }
  }, [mounted])

  function handlePortalClick(e: React.MouseEvent<HTMLButtonElement>) {
    if (entering) return
    setEntering(true)

    const rect = e.currentTarget.getBoundingClientRect()
    const x = ((e.clientX - rect.left) / rect.width) * 520
    const y = ((e.clientY - rect.top) / rect.height) * 520
    triggerRingRef.current?.(x, y)

    fluidSpeedRef.current = 1.9

    setTimeout(() => setFlash(true), 60)
    setTimeout(() => {
      setLeaving(true)
      onEnterComplete()
    }, 150)
    setTimeout(() => {
      setFlash(false)
    }, 420)
    setTimeout(() => {
      setMounted(false)
      fluidSpeedRef.current = 1
    }, 680)
  }

  if (!mounted) return null

  return (
    <>
      <section
        aria-label="Экран входа Unblo"
        className={cn(
          "fixed inset-0 z-50 flex items-center justify-center bg-[#1B1024] will-change-[opacity,transform] transition-[opacity,transform] duration-[520ms] ease-[cubic-bezier(0.22,1,0.36,1)]",
          leaving && "pointer-events-none scale-[1.04] opacity-0"
        )}
      >
        <canvas
          ref={fluidCanvasRef}
          className="absolute inset-0 block h-full w-full"
        />

        {/* Subtle radial vignette so the center Dots mark pops cleanly */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0"
          style={{
            background:
              "radial-gradient(520px 520px at 50% 48%, rgba(27, 16, 36, 0.42) 0%, rgba(27, 16, 36, 0) 68%), radial-gradient(90% 80% at 50% 50%, transparent 55%, rgba(18, 10, 26, 0.58) 100%)",
          }}
        />

        <button
          ref={btnRef}
          type="button"
          onClick={handlePortalClick}
          title="Войти в Unblo"
          aria-label="Войти в Unblo"
          className={cn(
            "relative z-10 flex cursor-pointer items-center justify-center border-none bg-transparent p-0 outline-none transition-transform duration-[420ms] ease-[cubic-bezier(0.22,1,0.36,1)] hover:scale-[1.025] active:scale-[0.985]",
            entering && "scale-[1.08]"
          )}
        >
          <canvas
            ref={asciiCanvasRef}
            className="block h-[min(520px,84vw)] w-[min(520px,84vw)]"
          />
        </button>
      </section>

      {/* Soft translucent glow veil during crossfade into Admin */}
      <div
        aria-hidden="true"
        className={cn(
          "pointer-events-none fixed inset-0 z-[60] transition-opacity duration-[380ms] ease-out",
          flash ? "opacity-100" : "opacity-0"
        )}
        style={{
          background:
            "radial-gradient(circle at 50% 50%, rgba(248, 198, 48, 0.14) 0%, rgba(229, 79, 109, 0.12) 32%, rgba(23, 14, 32, 0.38) 100%)",
        }}
      />
    </>
  )
}
