// What stands behind the home (lib/homebg), and the switch for it. Nothing is drawn while it is off or
// while the home is not on screen.
import { useEffect, useRef, useState } from "preact/hooks";
import type { Loop } from "../kit/dots";
import { colorsOf, pick as faceOf } from "../kit/faces";
import type { HomeDots } from "../kit/homedots";
import { I, useFaces } from "../kit/kit";
import { still } from "../kit/move";
import { Seg } from "../kit/ui";
import { loadSettings, setSetting } from "../lib/actions";
import { artCredit, artOf, HOME_VIS_EVENT, type HomeArt, homeArtOf } from "../lib/homeart";
import { facedBefore, useBots } from "../lib/bots";
import {
  DOTS_NAMES,
  type DotsKind,
  type HomeBg,
  homeBgs,
  nextDots,
  useBorn,
  useDots,
  useHomeBg,
  useTo,
} from "../lib/homebg";
import { pref, setPref, usePref } from "../lib/prefs";
import { current } from "../lib/theme";
import { took, useTurns } from "../lib/turns";
import { ARTS, printArt } from "./art";

type Kit = typeof import("../kit/dots");
/** Dots is a canvas that moves while it is on the page. A card that forgets it (the computer slept) gets a new one. */
export function Dots({ make }: { make: (k: Kit, cv: HTMLCanvasElement) => Loop | Promise<Loop> }) {
  const r = useRef<HTMLCanvasElement>(null);
  const [n, again] = useState(0);
  useEffect(() => {
    const cv = r.current!;
    let gone = false;
    let loop: Loop | undefined;
    let t = 0;
    const lost = () => (t = window.setTimeout(() => again(n + 1), 600));
    cv.addEventListener("webglcontextlost", lost);
    void import("../kit/dots")
      .then((k) => (gone ? undefined : make(k, cv)))
      .then(
        (l) => {
          if (gone) return l?.stop();
          loop = l;
          cv.style.opacity = "1";
        },
        () => {},
      );
    return () => {
      gone = true;
      clearTimeout(t);
      cv.removeEventListener("webglcontextlost", lost);
      loop?.stop();
    };
  }, [n]);
  return <canvas key={n} ref={r} class="dots" aria-hidden="true" />;
}

/** useMode is light or dark, followed. */
export function useMode() {
  const [m, set] = useState(current);
  useEffect(() => {
    const on = () => set(current());
    const o = new MutationObserver(on);
    o.observe(document.documentElement, { attributes: true, attributeFilter: ["data-mode"] });
    const q = matchMedia("(prefers-color-scheme: dark)");
    q.addEventListener("change", on);
    return () => (o.disconnect(), q.removeEventListener("change", on));
  }, []);
  return m;
}

/** useStay is on, and a moment more: what goes fades before it leaves the page, and turns around if it is called back. */
export function useStay(on: boolean, ms: number) {
  const [up, set] = useState(on);
  useEffect(() => {
    if (on) return set(true);
    const t = setTimeout(() => set(false), ms);
    return () => clearTimeout(t);
  }, [on, ms]);
  return on || up;
}

export const rgb = (c: string) => [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16));
export const EMBER = ["#FFB56B", "#F2762E", "#C2410C", "#FFD9A8"].map(rgb);
const another = (n: number) => {
  const l = ARTS.filter((x) => x !== n);
  return l[Math.floor(Math.random() * l.length)];
};

export function Backdrop({ on, w }: { on: boolean; w: number }) {
  const kind = useHomeBg();
  const mode = useMode();
  const shown = !useBorn() && on; // the first bot has the welcome for its own light (burn.tsx)
  const up = useStay(shown, 450);
  const [a, setA] = useState<HomeArt>();
  useEffect(() => {
    document.documentElement.dataset.bg = kind;
    if (kind !== "painting" || a) return;
    void loadSettings()
      .catch(() => null)
      .then((s) => {
        const a = homeArtOf(s);
        // Off by the setting of before the switch: it stays off until somebody turns it on.
        if (a.mode === "off" && !pref("home_bg", "")) return setPref("home_bg", "none");
        setA(a);
      });
  }, [kind, a]);
  useEffect(() => {
    // Settings picked another image: read the choice again.
    const f = () => setA(undefined);
    const v = (e: Event) => setA((a) => a && { ...a, vis: (e as CustomEvent<number>).detail });
    addEventListener("smithy:home-art", f);
    addEventListener(HOME_VIS_EVENT, v);
    return () => (removeEventListener("smithy:home-art", f), removeEventListener(HOME_VIS_EVENT, v));
  }, []);
  const dots = useDots();
  const nextDot = () => took("dots", nextDots(dots.kind));
  useTurns("dots", shown && kind === "glow", dots.kept, nextDot);
  const now = artOf(usePref("art_now", ""));
  const kept = a?.mode === "fixed";
  const art = kept ? a.n : now;
  const nextArt = () => took("art", String(another(art)));
  useTurns("art", shown && kind === "painting" && !!a, kept, nextArt);
  const image = kind === "painting" && !!a && art >= 0;
  const keepArt = (n: number) => {
    setA((a) => a && { ...a, mode: n < 0 ? "random" : "fixed", n: Math.max(0, n) });
    void setSetting("ui.home_art", n < 0 ? "random" : String(n)).catch(() => {});
  };
  return (
    <>
      <div class={`back ${shown ? "on" : ""} b-${kind}`} aria-hidden="true">
        {up && kind === "glow" && <Glow key={mode} kind={dots.kind} />}
        {up && image && <Images art={art} vis={a.vis / 100} w={w} mode={mode} />}
      </div>
      {on && (
        <div class="credit">
          <BgSwitch />
          {kind === "glow" && (
            <Turning
              what="dots"
              kept={dots.kept}
              next={() => (dots.kept ? setPref("dots", nextDots(dots.kind)) : nextDot())}
              keep={(on) => (took("dots", dots.kind), setPref("dots", on ? dots.kind : ""))}
            />
          )}
          {image && (
            <Turning
              what="image"
              kept={kept}
              next={() => (kept ? keepArt(another(art)) : nextArt())}
              keep={(on) => (took("art", String(art)), keepArt(on ? art : -1))}
            />
          )}
          {w >= 1200 && image && <span class="by">{artCredit(art)}</span>}
          {w >= 1200 && kind === "glow" && <span class="by">{DOTS_NAMES[dots.kind]}</span>}
        </div>
      )}
    </>
  );
}

/** Turning is the next one, and whether the one that is there stays. */
function Turning(p: { what: string; kept: boolean; next: () => void; keep: (on: boolean) => void }) {
  const stay = p.kept ? "It stays. Press to let them take turns" : "Keep this one";
  return (
    <span class="turning">
      <button type="button" class="ib s" aria-label={"Next " + p.what} title={"Next " + p.what} onClick={p.next}>
        <I n="turn" z={15} />
      </button>
      <button
        type="button"
        class="ib s"
        aria-pressed={p.kept}
        aria-label="Keep this one"
        title={stay}
        onClick={() => p.keep(!p.kept)}
      >
        <I n="pin" z={15} />
      </button>
    </span>
  );
}

/** BgSwitch is the choice of what stands behind the home, the same here and in Settings. */
export function BgSwitch() {
  const kind = useHomeBg();
  const l = homeBgs();
  return (
    <span role="group" aria-label="Background" title="Background">
      <Seg
        v={l.find((x) => x.v === kind)!.label}
        of={l.map((x) => x.label)}
        set={(x) => setPref("home_bg", l.find((b) => b.label === x)!.v satisfies HomeBg)}
      />
    </span>
  );
}

/** useWho is who the home writes to, for the dots: their colours, and from which side they come. */
export function useWho(): Omit<HomeDots, "kind"> {
  const faces = useFaces();
  const to = useTo();
  const { list } = useBots();
  // With no bot yet the light is the house's. Until the list comes the last one says, so nothing changes sides.
  const below = to === "code" || (list?.bots ?? facedBefore())?.length === 0;
  return { below, tint: below ? EMBER : colorsOf(faces[to] ?? faceOf(to)).map(rgb) };
}

function Glow({ kind }: { kind: DotsKind }) {
  const h = useRef({} as HomeDots).current;
  Object.assign(h, useWho(), { kind });
  // What does not move is drawn again when it changes.
  return (
    <Dots
      key={still() ? [h.tint, h.below, kind].join() : ""}
      make={async (_, cv) => (await import("../kit/homedots")).home(cv, h, still())}
    />
  );
}

const lookAt = (e: Element) => import("../features/chat/homepaint").then((m) => m.lookOf(e));
// The last image printed, so that coming back to the home does not print it again.
let printed: { key: string; src: ImageBitmap | HTMLCanvasElement } | undefined;

// Images shows one, and the one before until the new one is there.
function Images({ art, vis, w, mode }: { art: number; vis: number; w: number; mode: string }) {
  const key = [art, vis, w, mode].join();
  const [l, set] = useState([{ key, art, vis }]);
  useEffect(() => {
    if (l.at(-1)!.key === key) return;
    // A window being dragged asks many times: it is printed once it rests.
    const t = setTimeout(() => set((l) => [...l.slice(-1), { key, art, vis }]), 120);
    return () => clearTimeout(t);
  }, [key]);
  return (
    <>
      {l.map((x) => (
        <Dots
          key={x.key}
          make={async (k, cv) => {
            const known = printed?.key === x.key ? printed.src : undefined;
            const src = known ?? (await printArt(x.art, x.vis, await lookAt(cv.parentElement!)));
            printed = { key: x.key, src };
            setTimeout(() => set((l) => l.filter((y) => y.key === x.key || l.indexOf(y) > l.indexOf(x))), 700);
            return k.image(cv, src, still(), !!known);
          }}
        />
      ))}
    </>
  );
}
