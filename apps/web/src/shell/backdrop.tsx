// What stands behind the home (lib/homebg), and the switch for it. Nothing is drawn while it is off or
// while the home is not on screen.
import { type RefObject } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import type { Loop } from "../kit/dots";
import { colorsOf, pick as faceOf } from "../kit/faces";
import type { Sheet } from "../features/chat/homepaint";
import type { HomeDots, Scene } from "../kit/homedots";
import { I, useFaces } from "../kit/kit";
import { still } from "../kit/move";
import { Seg } from "../kit/ui";
import { loadSettings, setSetting } from "../lib/actions";
import { artCredit, artOf, HOME_VIS_EVENT, type HomeArt, homeArtOf, upNext } from "../lib/homeart";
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
import { sheetFor } from "./art";

type Kit = typeof import("../kit/dots");
type DotsP = { make: (k: Kit, cv: HTMLCanvasElement) => Loop | Promise<Loop>; ready?: () => void };
/** Dots is a canvas that moves while it is on the page. A card that forgets it (the computer slept) gets a new one.
 * ready is called once it is drawn, or cannot be. */
export function Dots({ make, ready }: DotsP) {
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
          ready?.();
        },
        () => ready?.(),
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
// The images that follow the one that is there.
let queue: number[] = [];

export function Backdrop({ on, w }: { on: boolean; w: number }) {
  const kind = useHomeBg();
  const mode = useMode();
  const shown = !useBorn() && on; // the first bot has the welcome for its own light (burn.tsx)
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
  queue = upNext(queue, art);
  const nextArt = () => took("art", String(queue[0]));
  useTurns("art", shown && kind === "painting" && !!a, kept, nextArt);
  const image = kind === "painting" && !!a && art >= 0;
  // Also while the choice of the image is on its way: what was there stays until then.
  const lit = shown && kind !== "none";
  const up = useStay(lit, 450);
  const box = useRef<HTMLDivElement>(null);
  const keepArt = (n: number) => {
    setA((a) => a && { ...a, mode: n < 0 ? "random" : "fixed", n: Math.max(0, n) });
    void setSetting("ui.home_art", n < 0 ? "random" : String(n)).catch(() => {});
  };
  return (
    <>
      <div class={`back ${lit ? "on" : ""} b-${kind}`} aria-hidden="true" ref={box}>
        {up && (
          <Ground
            key={mode + still()}
            box={box}
            dots={kind === "glow" ? dots.kind : undefined}
            image={image ? { n: art, vis: a.vis / 100, after: queue } : undefined}
          />
        )}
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
              next={() => (kept ? keepArt(queue[0]) : nextArt())}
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

type Image = { n: number; vis: number; after: number[] };
/** useSheet is the sheet of the image, or the one before while it is made, and that of the one that follows once
 * there is time to make it. */
function useSheet(box: RefObject<HTMLDivElement | null>, image?: Image): [Sheet?, Sheet?] {
  const [s, set] = useState<Sheet>();
  const [next, setNext] = useState<Sheet>();
  // A window being dragged asks many times: they are made for its new size once it rests.
  const [size, setSize] = useState("");
  useEffect(() => {
    const e = box.current!;
    let t = 0;
    const o = new ResizeObserver(() => {
      clearTimeout(t);
      t = window.setTimeout(() => setSize([e.clientWidth, e.clientHeight].join()), 120);
    });
    o.observe(e);
    return () => (clearTimeout(t), o.disconnect());
  }, []);
  useLayoutEffect(() => {
    if (!image) return;
    let gone = false;
    let t = 0;
    const get = async (n: number) => {
      const { lookOf } = await import("../features/chat/homepaint");
      return sheetFor(n, image.vis, lookOf(box.current!));
    };
    void get(image.n)
      .then((x) => gone || set(x))
      .catch(() => {});
    // After the change, not during it.
    t = window.setTimeout(async () => {
      for (const n of image.after) {
        if (gone) return;
        const x = await get(n).catch(() => undefined);
        if (!gone && n === image.after[0]) setNext(x);
      }
    }, 900);
    return () => ((gone = true), clearTimeout(t));
  }, [image?.n, image?.vis, image?.after.join(), size]);
  return [s, next];
}

// Ground is what stands there, on one canvas: whatever it is, it goes into the next the same way.
function Ground({ box, dots, image }: { box: RefObject<HTMLDivElement | null>; dots?: DotsKind; image?: Image }) {
  const h = useRef({} as Scene).current;
  const [sheet, next] = useSheet(box, image);
  // What was there stays until the image asked for is ready, and while all of it goes out.
  const kind = dots ?? (image && sheet?.n === image.n ? sheet : h.kind);
  Object.assign(h, useWho(), {
    kind,
    next: dots ? nextDots(dots) : image && next?.n === image.after[0] ? next : undefined,
  });
  useEffect(() => h.again?.());
  return <Dots make={async (_, cv) => (await import("../kit/homedots")).home(cv, h, still())} />;
}
