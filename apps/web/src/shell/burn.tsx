// What stands beside a chat. A coding session has the forge: it burns in the colours of who is working,
// throws sparks at each step they take, and burns low when nobody is. A bot has a light of its own, in the
// colours of its face, that hangs from above. Either can be put out; the forge can fill the
// screen.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import type { Heat } from "../kit/dots";
import { colorsOf, isSmith, type Parts, pick, botTitle } from "../kit/faces";
import { Btn, I, useFaces, Who } from "../kit/kit";
import { enter, still } from "../kit/move";
import { Stay } from "../kit/settle";
import { useBorn, useFire, useHomeBg } from "../lib/homebg";
import { asks } from "../lib/crew";
import { calmKey, finished, toggleFull } from "../lib/calm";
import { sendMessage, type useLive } from "../lib/live";
import { fails } from "../lib/notify";
import { setPref } from "../lib/prefs";
import { open, place, type Sess, sessions, type Store } from "../lib/store";
import { doing } from "../lib/toolname";
import { Dots, EMBER, rgb, useMode, useStay } from "./backdrop";
import "./burn.css";

const Ask = lazy(() => import("../features/chat/ask"));
const Crew = lazy(() => import("./crew"));

type Live = ReturnType<typeof useLive>;
/** working is every session with a turn running, the one asked for first. */
export const working = (s: Store, first?: string) =>
  sessions(s)
    .filter((x) => x.status === "working" && !x.archived)
    .sort((a, b) => Number(b.id === first) - Number(a.id === first));
const tint = (s: Sess | undefined, faces: Record<string, Parts>) =>
  s?.bot ? colorsOf(faces[s.bot] ?? pick(s.bot)).map(rgb) : EMBER;
// Every tool a working session ran is a blow of the hammer.
const blows = (st: Store, w: Sess[]) =>
  w.reduce((n, s) => {
    const last = st.convo[s.id]?.at(-1);
    return n + (st.convo[s.id]?.length ?? 0) + (last?.kind === "agent" ? last.parts.length : 0);
  }, 0);

// What a working session does now, else what it is about.
export const now = (st: Store, s: Sess) =>
  /^queued:/.test(s.detail ?? "")
    ? "Waiting for a free place"
    : doing(st.convo[s.id]) || s.detail || (s.bot ? s.title : place(s));

// How strong a bot's light is while it does nothing: enough to be seen in a chat with no words yet.
const REST = 0.65;
// rest is how strong the fire is when nobody works.
function useHeat(st: Store, first?: Sess, rest = 0.45): Heat {
  const faces = useFaces();
  const w = working(st, first?.id);
  const h = useRef<Heat>({ left: tint(first, faces), right: tint(first, faces), level: 0, steps: 0 });
  Object.assign(h.current, {
    left: tint(w[0] ?? first, faces),
    right: tint(w[1] ?? w[0] ?? first, faces),
    level: first?.status === "working" ? 1 : Math.min(1, rest + (w.length ? 0.15 + w.length * 0.1 : 0)),
    steps: blows(st, w),
  });
  return h.current;
}

// Beside is one of the two, drawn while it is on and until it has gone out.
function Beside({ kind, on, h }: { kind: "fire" | "light"; on: boolean; h: Heat }) {
  const mode = useMode();
  const up = useStay(on, 650);
  // What does not move is drawn again when it changes.
  const key = mode + (still() ? [h.left, h.right, h.level].join() : "");
  return (
    <div class={`forge ${on ? "on" : ""}`}>{up && <Dots key={key} make={(k, cv) => k[kind](cv, h, still())} />}</div>
  );
}

type BurnProps = { s?: Sess; w: number; show: boolean; live: Live; bot?: string };
/** Burn stays on the page: s is the chat on screen, or nobody's, and what is beside it goes out by itself. bot is
 * whose own page this is: it has its light there too, as that is where you meet one you have not written to. */
export function Burn({ s, w, show, live, bot }: BurnProps) {
  const lit = useFire();
  const on = lit && !!s;
  const cold = live.conn === "reconnecting" ? 0.08 : undefined;
  // The one that was here, while it goes out.
  const last = useRef(s);
  if (s) last.current = s;
  const c = last.current;
  const h = useHeat(live.store, c, cold);
  h.who = c?.id;
  h.covered = () => covered;
  if (!on) h.level = 0;
  const faces = useFaces();
  const shine = useRef<Heat>({ left: [], right: [], level: 0, steps: 0 }).current;
  if (c?.bot) {
    shine.left = shine.right = tint(c, faces);
    shine.level = !on || !s?.bot ? 0 : (cold ?? (s.status === "working" ? 1 : REST));
    shine.steps = s?.status === "working" ? blows(live.store, [s]) : 0;
    shine.who = c.id;
    shine.covered = h.covered;
  }
  const met = lit && !s && !!bot;
  if (met) {
    shine.left = shine.right = colorsOf(faces[bot] ?? pick(bot)).map(rgb);
    shine.level = cold ?? REST;
    shine.who = bot;
    shine.covered = h.covered;
  }
  // The first bot, while the welcome makes it: its light comes with it, and follows its face.
  const b = useBorn();
  const newborn = useHomeBg() !== "none" && lit && !s && !!b;
  if (newborn) {
    shine.left = shine.right = colorsOf(b.face).map(rgb);
    shine.level = b.made ? 0.8 : 0.45;
    shine.steps = b.n;
    shine.who = "born";
  }
  // The smith of the house has both: its light above and the forge at its feet.
  const smith = isSmith(newborn ? b.face : met ? (faces[bot] ?? pick(bot)) : on && s?.bot ? faces[s.bot] : undefined);
  if (smith) Object.assign(h, { left: EMBER, right: EMBER, level: shine.level * 0.8, steps: shine.steps });
  const w0 = working(live.store).filter((x) => x.id !== s?.id);
  const name = s?.bot ? "light" : "forge";
  return (
    <>
      <Beside kind="fire" on={smith || (on && !s?.bot)} h={h} />
      <Beside kind="light" on={newborn || met || (on && !!s?.bot)} h={shine} />
      {s && w >= 1100 && show && (
        <div class="shop">
          {on &&
            w >= 1240 &&
            w0.slice(0, 4).map((c) => (
              <a class="wk" key={c.id} href={"#/s/" + encodeURIComponent(c.id)}>
                <Who bot={c.bot} agent={c.agent} z={30} state="work" />
                <span class="tx">
                  <b class="cut">{botTitle(c.bot) || c.title}</b>
                  <span class="d cut">{now(live.store, c)}</span>
                </span>
              </a>
            ))}
          <div>
            <button
              type="button"
              class="ib"
              aria-pressed={on}
              aria-label={(on ? "Put out the " : "Light the ") + name}
              title={(on ? "Put out the " : "Light the ") + name}
              onClick={() => setPref("forge", on ? "off" : "on")}
            >
              <I n={s.bot ? "spark" : "flame"} />
            </button>
            {on && (
              <button
                type="button"
                class="ib"
                aria-label="Full screen"
                title="Full screen"
                onClick={() => dispatchEvent(new CustomEvent("smithy:calm"))}
              >
                <I n="full" z={16} />
              </button>
            )}
          </div>
        </div>
      )}
    </>
  );
}

// The calm view covers the page, and burns its own fire.
let covered = false;

/** CalmView waits for smithy:calm, which the forge's button and /chill send from any page. bot is who the page
 * is about: the whole screen has that bot's light, and the forge when it is about code. */
export function CalmView({ live, w, bot }: { live: Live; w: number; bot?: string }) {
  const [on, set] = useState(false);
  useEffect(() => {
    const open = () => set(true);
    addEventListener("smithy:calm", open);
    return () => removeEventListener("smithy:calm", open);
  }, []);
  // It covers the page, so the page takes no key meanwhile and gets the focus back after.
  useLayoutEffect(() => {
    if (!on) return;
    const from = document.activeElement as HTMLElement | null;
    const rest = [...(document.querySelector(".app")?.children ?? [])].filter((c) => !c.querySelector(".calm"));
    rest.forEach((c) => ((c as HTMLElement).inert = true));
    document.querySelector<HTMLElement>(".calm")?.focus({ preventScroll: true });
    return () => {
      rest.forEach((c) => ((c as HTMLElement).inert = false));
      from?.isConnected && from.focus({ preventScroll: true });
    };
  }, [on]);
  return (
    <Stay on={on} ms={260} out={[{ opacity: 1 }, { opacity: 0 }]}>
      <Calm live={live} w={w} bot={bot} close={() => set(false)} />
    </Stay>
  );
}

function Calm({ live, w, bot, close }: { live: Live; w: number; bot?: string; close: () => void }) {
  const cold = live.conn === "reconnecting";
  const h = useHeat(live.store, undefined, cold ? 0.08 : 0.65);
  const mode = useMode();
  const l = working(live.store);
  const faces = useFaces();
  const shine = useRef<Heat>({ left: [], right: [], level: 0, steps: 0 }).current;
  if (bot) {
    const at = l.filter((x) => x.bot === bot);
    shine.left = shine.right = colorsOf(faces[bot] ?? pick(bot)).map(rgb);
    shine.level = cold ? 0.08 : at.length ? 1 : REST;
    shine.steps = blows(live.store, at);
    shine.who = bot;
  }
  const [later, setLater] = useState<string[]>([]);
  const all = open(live.store).filter((x) => !later.includes(x.id));
  const [n, setN] = useState(0);
  const [t, setT] = useState(() => new Date());
  const r = useRef<HTMLDivElement>(null);
  const ss = live.store.sessions;
  const was = useRef(ss);
  const [done, setDone] = useState<string[]>([]);
  useEffect(() => {
    const now = finished(was.current, ss).filter((id) => !ss[id].parent);
    was.current = ss;
    if (now.length) setDone((l) => [...now, ...l.filter((id) => !now.includes(id))].slice(0, 3));
  }, [ss]);
  const full = () => void toggleFull(document.documentElement, document);
  // It comes in whole, with its light already on: a dark page first and the light after would blink.
  const [lit, setLit] = useState(false);
  useLayoutEffect(() => {
    if (!lit) {
      const t = setTimeout(() => setLit(true), 400);
      return () => clearTimeout(t);
    }
    enter(r.current, 0, 0, 0, 420);
    const cover = setTimeout(() => (covered = true), 420);
    return () => clearTimeout(cover);
  }, [lit]);
  useEffect(() => {
    const i = setInterval(() => setT(new Date()), 1000);
    const k = (e: KeyboardEvent) => {
      const typing = !!(e.target as HTMLElement).closest?.("input, textarea");
      const a = calmKey(e, typing, !!document.fullscreenElement);
      if (a === "leave") close();
      else if (a === "full") full();
      else if (a === "reply") r.current?.querySelector<HTMLInputElement>(".calm-done input")?.focus();
      else return;
      e.preventDefault();
    };
    addEventListener("keydown", k);
    return () => {
      clearInterval(i);
      covered = false;
      removeEventListener("keydown", k);
      if (document.fullscreenElement) void document.exitFullscreen();
    };
  }, []);
  const d = all[n % (all.length || 1)];
  const wait = sessions(live.store).filter((x) => !x.archived && asks(x)).length;
  return (
    <div class={lit ? "calm" : "calm dim"} ref={r} tabIndex={-1} role="dialog" aria-modal="true" aria-label="Calm view">
      <Dots
        key={mode}
        ready={() => setLit(true)}
        make={(k, cv) => (bot ? k.light(cv, shine, still(), true) : k.fire(cv, h, still(), true))}
      />
      <button type="button" class="ib" aria-label="Close" onClick={close}>
        <I n="x" />
      </button>
      <button
        type="button"
        class="ib calm-full"
        aria-label="Fill the screen"
        title="Fill the screen (F)"
        onClick={full}
      >
        <I n="full" z={17} />
      </button>
      <time>{t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false })}</time>
      <p>
        {cold
          ? "Not connected. Trying again"
          : [l.length && `${l.length} working`, wait && `${wait} ${wait === 1 ? "needs" : "need"} you`]
              .filter(Boolean)
              .join(" · ") || "Nobody is working"}
      </p>
      <Suspense fallback={null}>
        <Crew store={live.store} w={w} small={!!d} close={close} />
      </Suspense>
      {!!done.length && (
        <div class="calm-done">{done.map((id) => ss[id] && <Done key={id} s={ss[id]} close={close} />)}</div>
      )}
      {d && (
        <div class="calm-ask" onClick={(e) => (e.target as HTMLElement).closest("a, .facts button") && close()}>
          <Suspense fallback={null}>
            <Ask key={d.id} d={d} own later={() => setLater([...later, d.id])} />
          </Suspense>
          {all.length > 1 && (
            <div class="pager">
              <Btn s k="g" i="back" label="The one before" on={() => setN(n + all.length - 1)} />
              <span>
                {(n % all.length) + 1} of {all.length}
              </span>
              <Btn s k="g" i="fwd" label="The next one" on={() => setN(n + 1)} />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

// Who finished while you were here, with room for the next thing to say to them.
function Done({ s, close }: { s: Sess; close: () => void }) {
  const [t, setT] = useState("");
  const name = botTitle(s.bot) || s.title;
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (!t.trim()) return;
        sendMessage(s.id, t.trim()).then(() => setT(""), fails("Could not send it"));
      }}
    >
      <Who bot={s.bot} agent={s.agent} z={30} />
      <a class="cut" href={"#/s/" + encodeURIComponent(s.id)} onClick={close}>
        {name}
        <span>{s.status === "failed" ? "failed" : "finished"}</span>
      </a>
      <input
        placeholder="Reply"
        aria-label={"Reply to " + name}
        value={t}
        onInput={(e) => setT(e.currentTarget.value)}
      />
      <Btn
        s
        i="up"
        label="Send"
        off={!t.trim()}
        on={(e) => (e.currentTarget as HTMLElement).closest("form")!.requestSubmit()}
      />
    </form>
  );
}
