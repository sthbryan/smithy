// The ones at work in the calm view, walking about. The movement is lib/stroll's; here is who walks,
// and the one loop that puts each where it says. It writes transforms only, and stops with the page hidden.
import { useEffect, useLayoutEffect, useMemo, useReducer, useRef, useState } from "preact/hooks";
import { colorsOf, pick } from "../kit/faces";
import { play } from "../kit/face";
import { useFaces, Who } from "../kit/kit";
import { enter } from "../kit/move";
import { finished } from "../lib/calm";
import { type Sess, sessions, type Store } from "../lib/store";
import { type Box, fit, type Grid, room, SIZES, Stroll, talks } from "../lib/stroll";
import { now } from "./burn";

const MOST = 20,
  FADE = 500;
// What nobody walks over.
const WALLS = ".calm > :is(time, p, .ib, .calm-done, .calm-ask)";
const TAIL = [0, 0.05, 0.1];

export default function Crew({ store, close }: { store: Store; close: () => void }) {
  const ss = store.sessions;
  const faces = useFaces();
  const layer = useRef<HTMLDivElement>(null);
  const els = useRef(new Map<string, HTMLElement>()).current;
  const [, again] = useReducer((n: number) => n + 1, 0);
  const [g, setG] = useState<Grid>();
  const walk = useMemo(() => new Stroll((to) => play(els.get(to)?.querySelector(".face"), "hop")), []);
  // Who stays a while with no turn running: it finished, or somebody talks to it.
  const stay = useRef(new Map<string, { till: number; glad: boolean }>()).current;
  const was = useRef(store);
  if (was.current !== store) {
    const t = performance.now();
    for (const id of finished(was.current.sessions, ss)) stay.set(id, { till: t + 3200, glad: true });
    for (const [from, to] of talks(was.current, store)) {
      walk.say(from, to);
      for (const id of [from, to]) stay.set(id, { till: t + 9000, glad: !!stay.get(id)?.glad });
    }
    was.current = store;
  }
  const t = performance.now();
  const asks = (s: Sess) => s.status === "needs_you";
  const works = (s: Sess) => s.status === "working" || asks(s);
  const all = sessions(store).filter((s) => !s.archived && (works(s) || (stay.get(s.id)?.till ?? 0) > t));
  const rank = (s: Sess) => (asks(s) ? 0 : stay.has(s.id) ? 1 : 2);
  const l = all.sort((a, b) => rank(a) - rank(b)).slice(0, MOST);
  const n = l.length;
  const shown = l.slice(0, g ? room(g) : 0);

  // The next moment one of them starts to go, or is gone.
  useEffect(() => {
    let next = Infinity;
    for (const [id, s] of stay) {
      if (s.till <= t) stay.delete(id);
      else next = Math.min(next, s.till - t > FADE ? s.till - FADE : s.till);
    }
    if (next === Infinity) return;
    const i = setTimeout(() => again(0), next - t + 20);
    return () => clearTimeout(i);
  });

  // The room is what the clock and the cards leave of the window.
  const look = useRef(() => {});
  look.current = () => {
    const el = layer.current;
    if (!el) return;
    const o = el.getBoundingClientRect();
    const walls = [...document.querySelectorAll(WALLS)].map((e): Box => {
      const r = e.getBoundingClientRect();
      return { x: r.left - o.left, y: r.top - o.top, w: r.width, h: r.height };
    });
    const to = fit(o.width, o.height, walls, n, g?.size);
    if (JSON.stringify(to) !== JSON.stringify(g)) setG(to);
  };
  useLayoutEffect(() => look.current());
  useEffect(() => {
    const root = layer.current!.parentElement!;
    const r = new ResizeObserver(() => look.current());
    const see = () => {
      r.disconnect();
      [root, ...root.querySelectorAll(WALLS)].forEach((e) => r.observe(e));
      look.current();
    };
    see();
    const m = new MutationObserver(see);
    m.observe(root, { childList: true });
    return () => (r.disconnect(), m.disconnect());
  }, []);

  const draw = useRef(() => {});
  draw.current = () => {
    const s = g && SIZES[g.size],
      el = layer.current;
    if (!s || !el) return;
    for (const w of walk.walkers.values()) {
      const e = els.get(w.id);
      if (e) e.style.transform = `translate3d(${w.x - s.w / 2}px,${w.y - s.h / 2}px,0) scale(${w.scale})`;
    }
    // The spark goes over the faces in a low arc, and its tail after it.
    el.querySelectorAll<HTMLElement>(":scope > i").forEach((e, i) => {
      const k = walk.sparks[Math.floor(i / TAIL.length)];
      const a = k && walk.walkers.get(k.from),
        b = k && walk.walkers.get(k.to);
      const q = k ? k.t - TAIL[i % TAIL.length] : 0;
      if (!a || !b || q <= 0) return void (e.style.opacity = "0");
      const p = q * q * (3 - 2 * q),
        up = (s.h - s.z) / 2 - 8,
        x = a.x + (b.x - a.x) * p,
        y = a.y + (b.y - a.y) * p - up - Math.sin(p * Math.PI) * s.z * 0.55;
      const of = ss[k.from]?.bot;
      e.style.color = of ? colorsOf(faces[of] ?? pick(of))[0] : "#F2762E";
      e.style.opacity = String(Math.min(1, q * 8, (1 - q) * 8) * (1 - (i % TAIL.length) * 0.3));
      e.style.transform = `translate3d(${x}px,${y}px,0) scale(${1 - (i % TAIL.length) * 0.25})`;
    });
  };

  const ids = shown.map((s) => s.id).join("\n"),
    front = shown
      .filter(asks)
      .map((s) => s.id)
      .join("\n");
  useLayoutEffect(() => {
    if (!g) return;
    const before = new Set(walk.walkers.keys());
    const split = (x: string) => x.split("\n").filter(Boolean);
    walk.set(g, split(ids), split(front));
    draw.current();
    for (const id of walk.walkers.keys())
      if (!before.has(id)) enter(els.get(id)?.firstElementChild ?? null, 0, 0, 0, 600);
  }, [g, ids, front]);

  useEffect(() => {
    let f = 0,
      last = 0;
    const run = (at: number) => {
      walk.step(last ? (at - last) / 1000 : 0);
      last = at;
      draw.current();
      f = requestAnimationFrame(run);
    };
    const go = () => {
      cancelAnimationFrame(f);
      last = 0;
      if (!document.hidden) f = requestAnimationFrame(run);
    };
    go();
    document.addEventListener("visibilitychange", go);
    return () => (cancelAnimationFrame(f), document.removeEventListener("visibilitychange", go));
  }, []);

  const size = SIZES[g?.size ?? 0];
  // One you point at waits for you.
  const hold = (id: string) => () => void (walk.held = id);
  return (
    <div class="crew walks" ref={layer} data-size={g?.size} style={{ "--w": size.w + "px", "--h": size.h + "px" }}>
      {shown.map((s) => {
        const k = stay.get(s.id);
        const busy = works(s);
        return (
          <a
            key={s.id}
            ref={(e) => void (e ? els.set(s.id, e) : els.delete(s.id))}
            href={"#/s/" + encodeURIComponent(s.id)}
            class={[asks(s) && "front", !busy && k?.glad && "fin", !busy && k && k.till - t <= FADE && "out"]
              .filter(Boolean)
              .join(" ")}
            onClick={close}
            onPointerEnter={hold(s.id)}
            onPointerLeave={hold("")}
            onFocus={hold(s.id)}
            onBlur={hold("")}
          >
            <span>
              <Who
                bot={s.bot}
                agent={s.agent}
                z={size.z}
                state={s.status === "working" ? "work" : !busy && k?.glad ? "glad" : ""}
              />
              <b>{s.bot || s.title}</b>
              <span>
                {asks(s)
                  ? "Needs you"
                  : busy
                    ? now(store, s)
                    : s.status === "failed"
                      ? "Failed"
                      : k?.glad
                        ? "Finished"
                        : s.title}
              </span>
            </span>
          </a>
        );
      })}
      {[...Array(TAIL.length * 3)].map((_, i) => (
        <i key={i} aria-hidden="true" />
      ))}
    </div>
  );
}
