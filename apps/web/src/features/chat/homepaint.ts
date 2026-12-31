// The Home painting as a sheet of dots, that kit/pictures.ts prints: kept apart from the page so its tone
// mapping can be tested and run away from it. Dark mode lays light on a dark sheet: a dot where the painting
// is bright, in its colour lifted toward the theme's ink. Light mode is a fine-grained print on the paper (inks).
// Each painting gets its own tone curve, so a busy or dark one covers about as much of the view as a calm one
// instead of turning into an even mesh, and the dots thin out toward the middle, where the panel stands.

// The order in which the sixteen steps light a square of four by four.
const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];

// How much of the view a painting's dots cover at visibility 60, before the middle thins out.
export const COVER = { dark: 0.26, light: 0.4 };

// boxBlur is a separable box blur of a w x h grid with radius r, run twice (close to a gaussian).
function boxBlur(a: Float32Array, w: number, h: number, r: number): Float32Array {
  const pass = (src: Float32Array, n: number, len: number, at: (line: number, k: number) => number) => {
    const dst = new Float32Array(src.length);
    for (let line = 0; line < n; line++) {
      const get = (k: number) => src[at(line, Math.min(len - 1, Math.max(0, k)))];
      let s = 0;
      for (let k = -r; k <= r; k++) s += get(k);
      for (let k = 0; k < len; k++) {
        dst[at(line, k)] = s / (2 * r + 1);
        s += get(k + r + 1) - get(k - r);
      }
    }
    return dst;
  };
  let b = a;
  for (let i = 0; i < 2; i++)
    b = pass(
      pass(b, h, w, (y, x) => y * w + x),
      w,
      h,
      (x, y) => y * w + x,
    );
  return b;
}

// toneOf maps a painting's luminance grid (0..1, after auto levels) to dot density (0..1) for a
// mode: local tone mapping first (each value against its blurred surround, so a large dark mass
// keeps its shapes instead of filling solid), then the curve that brings the mean to the mode's cover. The same painting in light and dark covers about the same share of the view.
export function toneOf(lum: Float32Array, w: number, h: number, dark: boolean): Float32Array {
  const base = boxBlur(lum, w, h, Math.max(2, Math.round(Math.min(w, h) / 14)));
  const s = new Float32Array(lum.length);
  // Base and detail: the broad light of the painting is flattened (hard on paper, where a dark
  // mass would ink solid), its edges and modelling kept at more than full strength.
  const keep = dark ? 0.85 : 0.6,
    gain = dark ? 0.8 : 1.6;
  for (let i = 0; i < s.length; i++) {
    const l = Math.min(1, Math.max(0, 0.5 + (base[i] - 0.5) * keep + (lum[i] - base[i]) * (1 + gain)));
    s[i] = dark ? l : 1 - l;
  }
  const target = dark ? COVER.dark : COVER.light;
  const step = Math.max(1, Math.floor(s.length / 4000));
  // Dark: a power curve. Light: a knee, so flat midtones drop to bare paper and only the darker
  // shapes take ink (a power curve there leaves an even grey mesh over a night scene).
  const curve = dark
    ? (v: number, g: number) => Math.pow(v, g)
    : (v: number, t: number) => Math.pow(Math.max(0, (v - t) / (1 - t)), 1.2);
  const mean = (g: number) => {
    let m = 0,
      n = 0;
    for (let i = 0; i < s.length; i += step) {
      m += curve(s[i], g);
      n++;
    }
    return m / n;
  };
  let lo = dark ? 0.4 : 0,
    hi = dark ? 6 : 0.95;
  for (let k = 0; k < 16; k++) {
    const g = (lo + hi) / 2;
    if (mean(g) > target) lo = g;
    else hi = g;
  }
  const g = (lo + hi) / 2;
  for (let i = 0; i < s.length; i++) s[i] = curve(s[i], g);
  return s;
}

// calmAt is how much of the painting shows at u,v in 0..1 (view aspect a): all of it at the edges,
// a third under the panel in the middle.
export function calmAt(u: number, v: number, a: number): number {
  const d = Math.hypot((u - 0.5) * Math.min(1.6, a) * 0.9, v - 0.5);
  const e = Math.min(1, Math.max(0, (d - 0.18) / 0.32));
  return 0.35 + 0.65 * e * e * (3 - 2 * e);
}

// Any CSS colour (hex, rgb, oklch) to 0..255 RGB, worked out once.
const known = new Map<string, number[]>();
function rgbOf(c: string): number[] {
  const had = known.get(c);
  if (had) return had;
  const x = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!;
  x.fillStyle = c;
  x.fillRect(0, 0, 1, 1);
  const d = x.getImageData(0, 0, 1, 1).data;
  const v = [d[0], d[1], d[2]];
  known.set(c, v);
  return v;
}

// The painting cover-fitted to a w x h grid: RGB plus luminance after auto levels.
function sample(img: CanvasImageSource & { width: number; height: number }, w: number, h: number, anchorY = 0.5) {
  const c = typeof OffscreenCanvas === "undefined" ? document.createElement("canvas") : new OffscreenCanvas(w, h);
  c.width = w;
  c.height = h;
  const x = c.getContext("2d", { willReadFrequently: true }) as CanvasRenderingContext2D;
  const s = Math.max(w / img.width, h / img.height);
  const dw = img.width * s,
    dh = img.height * s;
  x.drawImage(img, (w - dw) / 2, (h - dh) * anchorY, dw, dh);
  const d = x.getImageData(0, 0, w, h).data;
  const lum = new Float32Array(w * h);
  for (let i = 0; i < lum.length; i++)
    lum[i] = (0.2126 * d[i * 4] + 0.7152 * d[i * 4 + 1] + 0.0722 * d[i * 4 + 2]) / 255;
  const sorted = Float32Array.from(lum).sort();
  const lo = sorted[Math.floor(sorted.length * 0.02)],
    hi = sorted[Math.floor(sorted.length * 0.995)];
  for (let i = 0; i < lum.length; i++) lum[i] = Math.min(1, Math.max(0, (lum[i] - lo) / (hi - lo || 1)));
  return { rgb: d, lum };
}

export const isDark = () =>
  document.documentElement.dataset.mode === "dark" ||
  (!document.documentElement.dataset.mode && matchMedia("(prefers-color-scheme: dark)").matches);

// Where each painting is cut when the view is wider than it (0 top, 1 bottom): only the ones
// whose subject sits off the middle.
const ANCHOR: Record<number, number> = { 0: 0.98 };

/** Look is what a print takes from the page: its size, its density, its mode and its colours. */
export type Look = { w: number; h: number; dpr: number; dark: boolean; ink: number[]; ember: number[] };
export function lookOf(box: Element): Look {
  const { width: w, height: h } = box.getBoundingClientRect(),
    css = getComputedStyle(box),
    token = (k: string, or: string) => rgbOf(css.getPropertyValue(k).trim() || or);
  return {
    w,
    h,
    dpr: Math.min(2, devicePixelRatio || 1),
    dark: isDark(),
    ink: token("--t-text", "#888"),
    ember: token("--t-ember", "#c2410c"),
  };
}

/** Sheet is an image as a grid of dots, from the top left, four bytes each: its colour, then how much of it there is.
 * In dark mode that is how many of the sixteen steps of the dither light it, times STEP; in light mode, the ink. */
export type Sheet = {
  n: number;
  px: Uint8Array<ArrayBuffer>;
  gw: number;
  gh: number;
  w: number; // the page it was made for
  h: number;
  dark: boolean;
  alpha: number; // of a dot, or of the most ink: 0..1
};
export const STEP = 15;
export const CELL = 2.5; // css px from one light to the next
const clamp = (n: number) => Math.min(1, Math.max(0, n));
type Img = CanvasImageSource & { width: number; height: number };

/** sheetOf makes the sheet of image n at visibility vis (0..1): 0 a whisper, 0.6 the default look, 1 the full
 * painting. The dots, or the grain, are the print's (kit/pictures.ts, or paint for a small one), so a sheet stays small.
 * It needs no page, so it also runs in a worker (homeprint.ts). */
export function sheetOf(img: Img, vis: number, n: number, look: Omit<Look, "dpr">): Sheet {
  const { w, h, dark } = look,
    // An image is some 640 across: a finer sheet of ink would hold no more.
    cell = dark ? CELL : Math.max(1, w / 720),
    fit = dark ? Math.ceil : Math.round,
    gw = Math.max(1, fit(w / cell)),
    gh = Math.max(1, fit(h / cell)),
    s = sample(img, gw, gh, dark ? 0.5 : ANCHOR[n]);
  const px = dark ? lights(s, gw, gh, vis, look) : inks(s, gw, gh);
  return { n, px, gw, gh, w, h, dark, alpha: Math.min(1, dark ? 0.12 + 1.1 * vis : 0.1 + 1.15 * vis) };
}
type Sample = { rgb: ArrayLike<number>; lum: Float32Array };

// inks is light mode for every painting: a fine-grained print on the paper. Log exposure
// opens the shadows; each value set against its surround keeps faces and masonry modelled while
// broad, nearly black areas dissolve into the paper. Ink runs from charcoal to ochre with the
// painting's warmth, as continuous tone plus grain.
export function inks({ rgb, lum }: Sample, gw: number, gh: number) {
  for (let i = 0; i < lum.length; i++) lum[i] = Math.log1p(8 * lum[i]) / Math.log(9);
  const surround = boxBlur(lum, gw, gh, Math.max(2, Math.round(gw / 35)));
  const px = new Uint8Array(gw * gh * 4);
  for (let i = 0; i < lum.length; i++) {
    const l = lum[i],
      shade = clamp(0.78 * (1 - l) + 0.72 * (surround[i] - l)),
      warmth = clamp((rgb[i * 4] - rgb[i * 4 + 2]) / 135) * (1 - 0.45 * l);
    px[i * 4] = Math.round(30 + 191 * warmth);
    px[i * 4 + 1] = Math.round(44 + 88 * warmth);
    px[i * 4 + 2] = Math.round(54 - 34 * warmth);
    px[i * 4 + 3] = Math.round(255 * clamp(shade + warmth * 0.25));
  }
  return px;
}

// lights is dark mode: dots that glow at a softer opacity.
export function lights({ rgb, lum }: Sample, gw: number, gh: number, vis: number, look: Omit<Look, "dpr" | "dark">) {
  const { ink, ember } = look,
    a = look.w / look.h;
  const tone = toneOf(lum, gw, gh, true);
  const px = new Uint8Array(gw * gh * 4);
  for (let y = 0; y < gh; y++) {
    for (let x = 0; x < gw; x++) {
      const i = y * gw + x;
      const l = lum[i];
      const c = [rgb[i * 4], rgb[i * 4 + 1], rgb[i * 4 + 2]];
      // The fire: dense accent dots.
      const hot = l > 0.8 && c[0] > c[1] * 1.15 && c[0] > c[2] * 1.3;
      const p = (hot ? 0.85 : tone[i]) * (0.4 + vis) * calmAt(x / gw, y / gh, a);
      const t = hot ? ember : ink;
      const m = (c[0] + c[1] + c[2]) / 3;
      const g = hot ? 1 : 1.25 + 0.35 * (1 - l);
      const kk = hot ? 0.5 : 0.22;
      for (let j = 0; j < 3; j++)
        px[i * 4 + j] = Math.round(Math.min(255, Math.max(0, (m + (c[j] - m) * 1.5) * g * (1 - kk) + t[j] * kk)));
      px[i * 4 + 3] = STEP * Math.min(16, Math.floor(16 * p + 0.5));
    }
  }
  return px;
}

/** paint draws img into cv without a graphics card, for the small one in Settings. */
export function paint(cv: HTMLCanvasElement, img: Img, vis: number, n: number, look: Look) {
  if (!look.w || !look.h) return;
  const { dpr } = look,
    { px, gw, gh, dark, alpha } = sheetOf(img, vis, n, look);
  const W = (cv.width = Math.round(look.w * dpr)),
    H = (cv.height = Math.round(look.h * dpr));
  const ctx = cv.getContext("2d")!,
    out = ctx.createImageData(W, H);
  const dot = (X: number, Y: number, i: number, a: number) => {
    const j = (Y * W + X) * 4;
    for (let c = 0; c < 3; c++) out.data[j + c] = px[i * 4 + c];
    out.data[j + 3] = 255 * alpha * a;
  };
  if (dark) {
    const ds = Math.round(2 * dpr);
    for (let y = 0; y < gh; y++)
      for (let x = 0; x < gw; x++) {
        const i = y * gw + x;
        if (px[i * 4 + 3] <= STEP * BAYER[(y & 3) * 4 + (x & 3)]) continue;
        const X = Math.round(x * CELL * dpr),
          Y = Math.round(y * CELL * dpr);
        for (let b = Y; b < Math.min(H, Y + ds); b++) for (let a = X; a < Math.min(W, X + ds); a++) dot(a, b, i, 1);
      }
  } else
    for (let y = 0; y < H; y++)
      for (let x = 0; x < W; x++) {
        const i = Math.floor(((y + 0.5) / H) * gh) * gw + Math.floor(((x + 0.5) / W) * gw),
          ink = px[i * 4 + 3] / 255;
        dot(x, y, i, 0.69 * ink + (Math.random() < ink ? 0.31 : 0));
      }
  ctx.putImageData(out, 0, 0);
}
