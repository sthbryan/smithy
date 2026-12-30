// How the ones at work move about the calm view. The room is cut into places; a walker holds the places
// it stands in and the ones it crosses, and never leaves them, so nobody covers anybody, nor the clock,
// nor a card, at any size. Nothing here knows the page: it says where each one is, and the page draws it.
import { finished } from "./calm";

export type Box = { x: number; y: number; w: number; h: number };
/** Size is how big each one is drawn: z the face, w and h all of it. */
export type Size = { z: number; w: number; h: number };
// The biggest that leaves room to walk is taken.
export const SIZES: Size[] = [
  { z: 92, w: 196, h: 158 },
  { z: 68, w: 172, h: 134 },
  { z: 52, w: 144, h: 116 },
  { z: 40, w: 116, h: 98 },
  { z: 30, w: 88, h: 72 },
];
const AIR = 6; // between one place and what is not to be covered

export type Grid = { w: number; h: number; cols: number; rows: number; open: boolean[]; size: number };
const hits = (a: Box, b: Box) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

export function grid(w: number, h: number, walls: Box[], size: number): Grid {
  const s = SIZES[size];
  const cols = Math.max(1, Math.floor(w / (s.w + 8))),
    rows = Math.max(1, Math.floor(h / (s.h + 6)));
  const fits = w >= s.w && h >= s.h;
  const open = Array.from({ length: cols * rows }, (_, i) => {
    const b = { x: ((i % cols) * w) / cols, y: (Math.floor(i / cols) * h) / rows, w: w / cols, h: h / rows };
    return fits && !walls.some((k) => hits(b, { x: k.x - AIR, y: k.y - AIR, w: k.w + 2 * AIR, h: k.h + 2 * AIR }));
  });
  return { w, h, cols, rows, open, size };
}
export const room = (g: Grid) => g.open.filter(Boolean).length;

/** fit is the biggest size at which n have a place each and some are left to walk through. One that is
 * already smaller grows only when there is room to spare, so the size does not come and go. */
export function fit(w: number, h: number, walls: Box[], n: number, was = 0): Grid {
  let g = grid(w, h, walls, 0);
  for (let i = 0; i < SIZES.length; i++) {
    g = grid(w, h, walls, i);
    if (room(g) >= n + Math.max(2, Math.ceil(n * (i < was ? 0.6 : 0.3)))) break;
  }
  return g;
}

type Walker = {
  id: string;
  x: number;
  y: number;
  vx: number;
  vy: number;
  // The place it is in or goes to, and all it holds meanwhile.
  at: number;
  held: number[];
  tx: number;
  ty: number;
  speed: number;
  rest: number;
  scale: number;
  // The room changed under it: it goes straight to its new place.
  lost: boolean;
};
type Talk = { from: string; to: string; age: number; sent: boolean };
/** Spark flies from one to the other: t goes from 0 to 1. */
export type Spark = { from: string; to: string; t: number };

const WAIT = 6, // a spark goes after this many seconds even when the two could not come together
  TALK = 10,
  FLY = 0.95;

export class Stroll {
  walkers = new Map<string, Walker>();
  sparks: Spark[] = [];
  /** held stands still: the one under the pointer or with the focus. */
  held = "";
  private talks: Talk[] = [];
  private front: string[] = [];
  private g: Grid = grid(1, 1, [], 0);

  constructor(
    private landed: (to: string) => void = () => {},
    private rnd: () => number = Math.random,
  ) {}

  /** set puts these in this room, those of front the nearest to its middle. */
  set(g: Grid, ids: string[], front: string[] = []) {
    const moved = g.cols !== this.g.cols || g.rows !== this.g.rows || g.w !== this.g.w || g.h !== this.g.h;
    this.g = g;
    this.front = front.filter((id) => ids.includes(id));
    for (const id of this.walkers.keys()) if (!ids.includes(id)) this.walkers.delete(id);
    const all = [...this.walkers.values()];
    if (moved) for (const w of all) w.held = [];
    // Who keeps its place first, then who lost it.
    for (const w of all)
      if (w.held.some((c) => !g.open[c])) {
        const c = this.cellOf(w.x, w.y);
        const stays = g.open[c] && w.held.includes(c);
        w.held = [];
        if (stays) this.move(w, c, w.x, w.y);
      }
    for (const w of all) if (!w.held.length) this.place(w, w.x, w.y, true);
    for (const id of ids) {
      if (this.walkers.has(id)) continue;
      const by = this.walkers.get(this.talks.find((t) => t.from === id || t.to === id)?.from ?? "");
      const w: Walker = {
        id,
        x: 0,
        y: 0,
        vx: 0,
        vy: 0,
        at: 0,
        held: [],
        tx: 0,
        ty: 0,
        speed: 0,
        rest: 0,
        scale: 1,
        lost: false,
      };
      if (!this.place(w, by?.x ?? this.rnd() * g.w, by?.y ?? this.rnd() * g.h, false)) continue;
      this.walkers.set(id, w);
    }
    for (const id of this.front) if (this.walkers.has(id)) this.walkers.get(id)!.rest = 0;
  }

  /** say brings the two together and sends a spark from one to the other. */
  say(from: string, to: string) {
    if (from === to || this.talks.some((t) => t.from === from && t.to === to && t.age < 4)) return;
    this.talks = [...this.talks.filter((t) => t.from !== from || t.to !== to), { from, to, age: 0, sent: false }];
    for (const id of [from, to]) {
      const w = this.walkers.get(id);
      if (w) w.rest = 0;
    }
  }

  /** step moves everybody dt seconds on. A page that draws few times a second takes it in parts. */
  step(dt: number) {
    for (let left = Math.min(dt, 0.4); left > 0; left -= 0.04) this.part(Math.min(left, 0.04));
  }
  private part(dt: number) {
    for (const t of this.talks) {
      t.age += dt;
      const a = this.walkers.get(t.from),
        b = this.walkers.get(t.to);
      if (t.sent || !a || !b || (t.age < WAIT && !(t.age > 0.6 && this.near(a.at, b.at) && this.close(a, b)))) continue;
      t.sent = true;
      t.age = Math.max(t.age, TALK - 3.5);
      this.sparks.push({ from: t.from, to: t.to, t: 0 });
    }
    this.talks = this.talks.filter((t) => t.age < TALK);
    for (const s of this.sparks) s.t += dt / FLY;
    this.sparks = this.sparks.filter((s) => {
      if (s.t >= 1) this.landed(s.to);
      return s.t < 1 && this.walkers.has(s.from) && this.walkers.has(s.to);
    });
    for (const w of this.walkers.values()) this.walk(w, dt);
  }

  /** big is how much larger the one in front is drawn: what its place allows. */
  private big(w: Walker) {
    if (!this.front.includes(w.id)) return 1;
    const s = SIZES[this.g.size];
    return Math.min(1.25, this.g.w / this.g.cols / s.w, this.g.h / this.g.rows / s.h);
  }

  private walk(w: Walker, dt: number) {
    w.scale += (this.big(w) - w.scale) * Math.min(1, dt * 4);
    if (w.id === this.held && !w.lost) {
      w.vx = w.vy = 0;
      return;
    }
    let dx = w.tx - w.x,
      dy = w.ty - w.y,
      d = Math.hypot(dx, dy);
    // Nobody stops dead at the door of a place it only goes through.
    if (d < 5 || (d < 26 && !w.lost && this.wants(w))) {
      w.lost = false;
      w.rest -= dt;
      if (w.rest <= 0 && this.free(w)) this.decide(w);
      ((dx = w.tx - w.x), (dy = w.ty - w.y), (d = Math.hypot(dx, dy)));
    }
    const v = d < 1 ? 0 : w.speed * Math.min(1, d / (w.speed * (w.lost ? 0.25 : 0.6) + 4)),
      k = Math.min(1, dt * (w.lost ? 7 : 2.6));
    w.vx += ((d && (dx / d) * v) - w.vx) * k;
    w.vy += ((d && (dy / d) * v) - w.vy) * k;
    w.x += w.vx * dt;
    w.y += w.vy * dt;
    if (w.lost) return;
    const b = this.bounds(w.held, w.scale);
    w.x = Math.min(b.x + b.w, Math.max(b.x, w.x));
    w.y = Math.min(b.y + b.h, Math.max(b.y, w.y));
    this.free(w);
  }

  // free lets go of the places it has left, and says whether it is in one alone.
  private free(w: Walker): boolean {
    if (w.held.length < 2) return true;
    const b = this.bounds([w.at], w.scale);
    if (w.x < b.x - 0.5 || w.x > b.x + b.w + 0.5 || w.y < b.y - 0.5 || w.y > b.y + b.h + 0.5) return false;
    w.held = [w.at];
    return true;
  }

  private wants = (w: Walker) => this.front.includes(w.id) || this.talks.some((t) => t.from === w.id || t.to === w.id);

  private decide(w: Walker) {
    if (this.front.includes(w.id)) {
      const best = this.toMiddle(w);
      if (best === w.at) return this.stand(w, w.at, 6, 1);
      if (this.toward(w, best, 95)) return;
    }
    const t = this.talks.find((t) => t.from === w.id || t.to === w.id);
    const p = t && this.walkers.get(t.from === w.id ? t.to : t.from);
    if (p) {
      if (this.near(w.at, p.at)) return this.lean(w, p);
      if (this.toward(w, p.at, Math.max(90, Math.hypot(p.x - w.x, p.y - w.y) / 3))) return;
    }
    // A walk of a place or two, longer when there is room for it, else a few steps where it is.
    const { cols, rows, open } = this.g;
    const share = (room(this.g) - this.walkers.size) / Math.max(1, this.walkers.size);
    const most = share > 3 ? 9 : share > 1 ? 4 : 2;
    const c = w.at % cols,
      r = Math.floor(w.at / cols);
    if (this.rnd() < 0.8)
      for (let i = 0; i < 8; i++) {
        const far = most > 4 ? 2 : 1;
        const x = c + Math.round((this.rnd() * 2 - 1) * far),
          y = r + Math.round((this.rnd() * 2 - 1) * far);
        if (x < 0 || y < 0 || x >= cols || y >= rows || !open[y * cols + x] || y * cols + x === w.at) continue;
        const way = this.way(w, y * cols + x);
        if (way && way.length <= most) return this.go(w, y * cols + x, way, 15 + this.rnd() * 13, this.rnd() * 3);
      }
    this.stand(w, w.at, 10, 1 + this.rnd() * 3);
  }

  // way is every place between where it is and to, when all are free.
  private way(w: Walker, to: number): number[] | undefined {
    const { cols, open } = this.g;
    const [c0, c1] = [w.at % cols, to % cols].sort((a, b) => a - b),
      [r0, r1] = [Math.floor(w.at / cols), Math.floor(to / cols)].sort((a, b) => a - b);
    const out: number[] = [];
    for (let r = r0; r <= r1; r++)
      for (let c = c0; c <= c1; c++) {
        const i = r * cols + c;
        if (!open[i] || this.owner(i, w)) return;
        out.push(i);
      }
    return out;
  }
  private owner(c: number, not?: Walker): Walker | undefined {
    for (const w of this.walkers.values()) if (w !== not && w.held.includes(c)) return w;
  }

  private go(w: Walker, to: number, way: number[], speed: number, rest: number) {
    w.held = way;
    this.stand(w, to, speed, rest);
  }
  // stand takes a point of the place it is in, or goes to.
  private stand(w: Walker, c: number, speed = 40, rest = 0) {
    const b = this.bounds([c], this.big(w));
    Object.assign(w, { at: c, tx: b.x + this.rnd() * b.w, ty: b.y + this.rnd() * b.h, speed, rest });
  }
  // lean goes to the side of its place that is nearest to p.
  private lean(w: Walker, p: Walker) {
    const b = this.bounds([w.at], this.big(w));
    const tx = Math.min(b.x + b.w, Math.max(b.x, p.x)),
      ty = Math.min(b.y + b.h, Math.max(b.y, p.y));
    Object.assign(w, { tx, ty, speed: 40, rest: 0.3 });
  }
  private close(a: Walker, b: Walker) {
    return a.held.length + b.held.length === 2 && Math.hypot(a.vx, a.vy, b.vx, b.vy) < 14;
  }
  private near(a: number, b: number) {
    const { cols } = this.g;
    return Math.abs((a % cols) - (b % cols)) < 2 && Math.abs(Math.floor(a / cols) - Math.floor(b / cols)) < 2;
  }

  // bounds is where the middle of a walker may be so all of it stays in these places.
  private bounds(cells: number[], scale: number): Box {
    const { cols, rows, w, h, size } = this.g;
    const cw = w / cols,
      ch = h / rows,
      s = SIZES[size];
    const xs = cells.map((c) => c % cols),
      ys = cells.map((c) => Math.floor(c / cols));
    const x0 = Math.min(...xs) * cw + (s.w * scale) / 2,
      y0 = Math.min(...ys) * ch + (s.h * scale) / 2;
    return {
      x: x0,
      y: y0,
      w: Math.max(0, (Math.max(...xs) + 1) * cw - (s.w * scale) / 2 - x0),
      h: Math.max(0, (Math.max(...ys) + 1) * ch - (s.h * scale) / 2 - y0),
    };
  }
  private cellOf(x: number, y: number) {
    const { cols, rows, w, h } = this.g;
    const c = Math.min(cols - 1, Math.max(0, Math.floor((x / w) * cols))),
      r = Math.min(rows - 1, Math.max(0, Math.floor((y / h) * rows)));
    return r * cols + c;
  }
  private far(c: number, x: number, y: number) {
    const { cols, rows, w, h } = this.g;
    return Math.hypot((((c % cols) + 0.5) * w) / cols - x, ((Math.floor(c / cols) + 0.5) * h) / rows - y);
  }

  // place gives w the free place nearest to x,y: it goes there, or appears in it.
  private place(w: Walker, x: number, y: number, walks: boolean): boolean {
    let best = -1;
    this.g.open.forEach((o, c) => {
      if (o && !this.owner(c, w) && (best < 0 || this.far(c, x, y) < this.far(best, x, y))) best = c;
    });
    if (best < 0) return walks && this.walkers.delete(w.id) && false;
    if (walks) this.move(w, best, x, y);
    else {
      this.go(w, best, [best], 0, this.rnd() * 2);
      [w.x, w.y] = [w.tx, w.ty];
    }
    return true;
  }

  // move takes w straight from x,y to the nearest point of a place.
  private move(w: Walker, c: number, x: number, y: number) {
    this.go(w, c, [c], 420, 0);
    const b = this.bounds([c], w.scale);
    w.tx = Math.min(b.x + b.w, Math.max(b.x, x));
    w.ty = Math.min(b.y + b.h, Math.max(b.y, y));
    w.lost = w.tx !== x || w.ty !== y;
  }

  // The nearest place to the middle that nobody else in front has.
  private toMiddle(w: Walker): number {
    const { open, w: W, h: H } = this.g;
    const d = (c: number) => Math.round(this.far(c, W / 2, H / 2));
    const mates = this.front.slice(0, this.front.indexOf(w.id)).map((id) => this.walkers.get(id)?.at);
    let best = w.at;
    open.forEach((o, c) => {
      if (o && !mates.includes(c) && (mates.includes(best) || d(c) < d(best))) best = c;
    });
    return best;
  }

  // toward takes one step on the shortest way to a place, and asks whoever is in the way to move.
  private toward(w: Walker, to: number, speed: number): boolean {
    const { cols, rows, open } = this.g;
    // From the end, so the first step is the neighbour that is nearest to it.
    const cost = new Array<number>(open.length).fill(Infinity),
      left = new Set([to]);
    cost[to] = 0;
    const around = (c: number) =>
      [c % cols ? c - 1 : -1, c % cols < cols - 1 ? c + 1 : -1, c - cols, c + cols].filter(
        (n) => n >= 0 && n < cols * rows && open[n],
      );
    while (left.size) {
      let c = -1;
      for (const i of left) if (c < 0 || cost[i] < cost[c]) c = i;
      left.delete(c);
      if (c === w.at) break;
      for (const n of around(c)) {
        const k = cost[c] + (n !== w.at && this.owner(n, w) ? 4 : 1);
        if (k < cost[n]) ((cost[n] = k), left.add(n));
      }
    }
    const next = around(w.at).reduce((a, c) => (a < 0 || cost[c] < cost[a] ? c : a), -1);
    if (next < 0 || cost[next] === Infinity) return false;
    const other = this.owner(next, w);
    if (!other) {
      this.go(w, next, [w.at, next], speed, 0);
      return true;
    }
    if (other.held.length === 1 && !this.front.includes(other.id) && other.id !== this.held) {
      const out = around(other.at).filter((c) => c !== w.at && !this.owner(c));
      if (out.length) {
        const c = out[Math.floor(this.rnd() * out.length)];
        this.go(other, c, [other.at, c], 60, 1);
      }
    }
    this.stand(w, w.at, 20, 0.4);
    return true;
  }
}

type Look = {
  sessions: Record<string, { status: string; parent?: string; bot?: string }>;
  mail?: { n: number; from: string; to: string }[];
};
/** talks is who spoke to whom between two looks: a bot that was asked, one that answers, and mail. */
export function talks(was: Look, now: Look): [string, string][] {
  const out: [string, string][] = [];
  const add = (from: string, to: string) =>
    now.sessions[from] && now.sessions[to] && !out.some(([a, b]) => a === from && b === to) && out.push([from, to]);
  const asked = (id: string) => (now.sessions[id].bot && now.sessions[id].parent) || "";
  for (const id in now.sessions) if (!was.sessions[id] && asked(id)) add(asked(id), id);
  for (const id of finished(was.sessions, now.sessions)) if (asked(id)) add(id, asked(id));
  const last = was.mail?.at(-1)?.n ?? 0;
  for (const m of now.mail ?? []) if (m.n > last) add(m.from, m.to);
  return out.slice(-4);
}
