import { useEffect, useRef } from "react";

/* ══ Unblo ASCII Wake Logo ═══════════════════════════════
   Interactive halftone/ASCII version of the Unblo mark:
   a rounded square with a diagonal Blush Rose -> Saffron
   gradient and a negative-space 45-degree nib-cut "U".
   Pointer drags a warm shimmering ASCII wake through it;
   clicking sends an expanding ring wave across the logo. */

const W = 420;
const H = 360;
const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v));

export const RAMPS: Record<string, string[]> = {
  Classic: [" ", ".", ":", "-", "=", "+", "*", "#", "%", "@"],
  Blocks: [" ", "·", "░", "▒", "▓", "█"],
  Dots: [" ", "·", "•", "●"],
  Binary: [" ", ".", ":", "0", "1"],
};

/* Rounded square SDF + negative-space nib-cut "U" monogram (Unblo Option 02) */
const HALF = 136;
const CORNER = 37;

function unbloLogo(x: number, y: number): number {
  const qx = Math.abs(x) - (HALF - CORNER);
  const qy = Math.abs(y) - (HALF - CORNER);
  const distOuter =
    Math.hypot(Math.max(qx, 0), Math.max(qy, 0)) +
    Math.min(Math.max(qx, qy), 0) -
    CORNER;
  if (distOuter > 0) return 0;

  /* Map into 0..96 logo coordinate space */
  const u = ((x + HALF) / (2 * HALF)) * 96;
  const v = ((y + HALF) / (2 * HALF)) * 96;

  /* Negative-space "U" with 45-degree pen-nib slice at top-right */
  const inLeftStem = u >= 20 && u <= 37 && v >= 22 && v <= 49;
  const dr = Math.hypot(u - 48, v - 49);
  const inArc = v >= 49 && dr >= 11 && dr <= 28;
  const inRightStem = u >= 59 && u <= 76 && v <= 49 && u + v >= 96;
  if (inLeftStem || inArc || inRightStem) return 0;

  /* Crisp highlight near the outer edge and subtle diagonal depth */
  const edgeBoost = distOuter > -7 ? 1 : 0;
  const diag = clamp((u + v) / 192, 0, 1);
  return edgeBoost ? 0.98 : 0.52 + 0.42 * diag;
}

/* Interpolate Blush Rose (#E54F6D) -> Warm Coral (#FF8A5B) -> Saffron (#F8C630) */
function logoColor(x: number, y: number, heat: number): string {
  const t = clamp((x + y + 2 * HALF) / (4 * HALF), 0, 1);
  let r: number, g: number, b: number;
  if (t < 0.5) {
    const k = t * 2;
    r = 229 + (255 - 229) * k;
    g = 79 + (138 - 79) * k;
    b = 109 + (91 - 109) * k;
  } else {
    const k = (t - 0.5) * 2;
    r = 255 + (248 - 255) * k;
    g = 138 + (198 - 138) * k;
    b = 91 + (48 - 91) * k;
  }
  /* Warm bright flare under the pointer wake */
  const flare = clamp(heat * 0.72, 0, 0.72);
  r = Math.round(r + (255 - r) * flare);
  g = Math.round(g + (246 - g) * flare);
  b = Math.round(b + (224 - b) * flare);
  return `rgb(${r},${g},${b})`;
}

const MONO = `"JetBrains Mono", ui-monospace, "SF Mono", SFMono-Regular, Menlo, Consolas, monospace`;
const COLD = 0.04;
const RING_S = 2.2;

export function UnbloAsciiLogo({
  glyphs = "Classic",
  size = 11,
  reach = 52,
  trail = 1.25,
  pull = 42,
}: {
  glyphs?: string;
  size?: number;
  reach?: number;
  trail?: number;
  pull?: number;
} = {}) {
  const cv = useRef<HTMLCanvasElement>(null);
  const knobs = useRef({ glyphs, reach, trail, pull });
  knobs.current = { glyphs, reach, trail, pull };
  const st = useRef({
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
  });

  const build = () => {
    const s = st.current;
    const c = cv.current;
    if (!c) return;
    const r = Math.min(2, window.devicePixelRatio || 1);
    s.ratio = r;
    c.width = Math.round(W * r);
    c.height = Math.round(H * r);
    s.ch = size * 0.82;
    s.cw = size * 0.62;
    s.cols = Math.floor(W / s.cw - 0.5);
    s.rows = Math.floor(H / s.ch);
    s.font = `600 ${size}px ${MONO}`;
    s.heat = new Float32Array(s.cols * s.rows);
    s.mask = new Float32Array(s.cols * s.rows);
    const ox = (s.ox = (W - s.cols * s.cw) / 2);
    const oy = (s.oy = (H - s.rows * s.ch) / 2);
    for (let j = 0; j < s.rows; j++) {
      for (let i = 0; i < s.cols; i++) {
        const x = ox + (i + 0.5 + (j & 1) * 0.5) * s.cw - W / 2;
        const y = oy + (j + 0.5) * s.ch - H / 2;
        s.mask[j * s.cols + i] = unbloLogo(x, y);
      }
    }
  };

  const stamp = (x: number, y: number, rad: number, amt: number) => {
    const s = st.current;
    x -= s.ox;
    y -= s.oy;
    const c0 = Math.max(0, Math.floor((x - rad) / s.cw));
    const c1 = Math.min(s.cols - 1, Math.ceil((x + rad) / s.cw));
    const r0 = Math.max(0, Math.floor((y - rad) / s.ch));
    const r1 = Math.min(s.rows - 1, Math.ceil((y + rad) / s.ch));
    const R2 = rad * rad;
    for (let j = r0; j <= r1; j++) {
      const dy = (j + 0.5) * s.ch - y;
      for (let i = c0; i <= c1; i++) {
        const dx = (i + 0.5) * s.cw - x;
        const q = (dx * dx + dy * dy) / R2;
        if (q >= 1) continue;
        const t = 1 - q;
        const k = j * s.cols + i;
        s.heat[k] = Math.min(1, s.heat[k] + amt * t * t);
      }
    }
  };

  const radius = () => 14 + (clamp(knobs.current.reach, 0, 100) / 100) * 62;

  const paint = () => {
    const s = st.current;
    const c = cv.current;
    if (!c || !s.cols) return;
    const g = c.getContext("2d")!;
    g.setTransform(s.ratio, 0, 0, s.ratio, 0, 0);
    g.clearRect(0, 0, W, H);

    const dot = Math.min(s.cw, s.ch) * 0.44;
    g.font = s.font;
    g.textAlign = "center";
    g.textBaseline = "middle";
    const ramp = RAMPS[knobs.current.glyphs] ?? RAMPS.Classic;
    const top = ramp.length - 1;
    const lean = (clamp(knobs.current.pull, 0, 100) / 100) * s.near;
    const rad = radius();
    const far = rad * 2;
    const far2 = far * far;
    const R2 = rad * rad;

    const rings = s.rings.map((r) => {
      const p = r.t / RING_S;
      const e = 1 - Math.pow(1 - p, 3);
      return {
        x: r.x,
        y: r.y,
        R: 8 + e * 290,
        amp: 0.65 * (1 - p) * (1 - p) * Math.min(1, p * 6),
      };
    });

    for (let j = 0; j < s.rows; j++) {
      const y = s.oy + (j + 0.5) * s.ch;
      for (let i = 0; i < s.cols; i++) {
        const k = j * s.cols + i;
        const m = s.mask[k];
        if (m <= 0) continue;
        const cx = s.ox + (i + 0.5 + (j & 1) * 0.5) * s.cw;
        let h = s.heat[k];
        if (s.near > 0.002) {
          const q = ((cx - s.hx) ** 2 + (y - s.hy) ** 2) / R2;
          if (q < 1) h = Math.max(h, 0.95 * s.near * (1 - q) * (1 - q));
        }
        for (const r of rings) {
          const d = (Math.hypot(cx - r.x, y - r.y) - r.R) / 24;
          if (d > -2.5 && d < 2.5) h += r.amp * Math.exp(-d * d);
        }
        h *= 0.6 + 0.4 * m;
        const v = Math.min(1, h);
        let u = v * top + 0.5;
        if (h > COLD) u += (hash(k, s.deal) - 0.5) * 1.6 * Math.min(1, h * 2);
        const idx = clamp(Math.floor(u), 1, top);

        let x = cx;
        let yy = y;
        if (lean > 0.002) {
          const dx = s.hx - x;
          const dy = s.hy - yy;
          const d2 = dx * dx + dy * dy;
          if (d2 < far2) {
            const f = 1 - d2 / far2;
            const d = Math.sqrt(d2) || 1;
            const mv = Math.min(d * 0.6, 14 * lean * f * f);
            x += (dx / d) * mv;
            yy += (dy / d) * mv;
          }
        }

        g.fillStyle = logoColor(cx - W / 2, y - H / 2, v);

        if (h <= COLD || idx === 1) {
          g.beginPath();
          g.arc(x, yy, Math.max(0.55, dot * Math.sqrt(m)), 0, Math.PI * 2);
          g.fill();
          continue;
        }
        g.fillText(ramp[idx], x, yy);
      }
    }
  };

  const run = () => {
    const s = st.current;
    if (s.raf) return;
    let prev = performance.now();
    const step = (t: number) => {
      const dt = Math.min(0.05, (t - prev) / 1000);
      prev = t;
      const keep = Math.exp((-dt * 3) / Math.max(0.1, knobs.current.trail));
      let warm = 0;
      for (let k = 0; k < s.heat.length; k++) {
        const h = s.heat[k] * keep;
        s.heat[k] = h < 0.003 ? 0 : h;
        if (h > warm) warm = h;
      }
      s.rings = s.rings.filter((r) => (r.t += dt) < RING_S);
      s.near += ((s.inside ? 1 : 0) - s.near) * (1 - Math.pow(0.004, dt));
      s.tick += dt;
      if (s.tick > 0.07) {
        s.tick = 0;
        s.deal++;
      }
      paint();
      const still =
        warm === 0 &&
        !s.rings.length &&
        Math.abs((s.inside ? 1 : 0) - s.near) < 0.004;
      s.raf = still ? 0 : requestAnimationFrame(step);
    };
    s.raf = requestAnimationFrame(step);
  };

  useEffect(() => {
    build();
    paint();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [size]);
  useEffect(() => {
    paint();
  }, [glyphs]);
  useEffect(
    () => () => {
      cancelAnimationFrame(st.current.raf);
      st.current.raf = 0;
    },
    []
  );

  const where = (e: React.PointerEvent) => {
    const r = e.currentTarget.getBoundingClientRect();
    const k = r.width / W;
    return { x: (e.clientX - r.left) / k, y: (e.clientY - r.top) / k };
  };

  const move = (e: React.PointerEvent) => {
    const s = st.current;
    const { x, y } = where(e);
    const rad = radius();
    if (Number.isNaN(s.lx)) {
      s.lx = x;
      s.ly = y;
    }
    const d = Math.hypot(x - s.lx, y - s.ly);
    const n = Math.max(1, Math.ceil(d / (rad / 3)));
    for (let k = 1; k <= n; k++) {
      const f = k / n;
      stamp(s.lx + (x - s.lx) * f, s.ly + (y - s.ly) * f, rad, 0.5);
    }
    s.lx = x;
    s.ly = y;
    s.hx = x;
    s.hy = y;
    s.inside = true;
    run();
  };

  return (
    <div
      className="unblo-ascii-stage"
      style={{ width: W, height: H, cursor: "crosshair", userSelect: "none" }}
      onPointerEnter={(e) => {
        st.current.lx = NaN;
        move(e);
      }}
      onPointerMove={move}
      onPointerLeave={() => {
        const s = st.current;
        s.inside = false;
        s.lx = NaN;
        run();
      }}
      onPointerDown={(e) => {
        const { x, y } = where(e);
        st.current.rings.push({ x, y, t: 0 });
        run();
      }}
      role="img"
      aria-label="Interactive ASCII halftone Unblo logo"
    >
      <canvas
        ref={cv}
        style={{ width: W, height: H, display: "block" }}
        aria-hidden="true"
      />
    </div>
  );
}

function hash(k: number, n: number) {
  let h = (k * 374761393 + n * 668265263) | 0;
  h = Math.imul(h ^ (h >>> 13), 1274126177);
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}
