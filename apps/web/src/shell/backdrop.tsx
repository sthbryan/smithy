// What stands behind the home (lib/homebg), and the switch for it. Nothing is drawn while it is off or
// while the home is not on screen.
import { useEffect, useRef, useState } from "preact/hooks";
import type { Heat, Loop } from "../kit/dots";
import { colorsOf, pick as faceOf } from "../kit/faces";
import { I, useFaces } from "../kit/kit";
import { still } from "../kit/move";
import { Seg } from "../kit/ui";
import { loadSettings, setSetting } from "../lib/actions";
import { artCredit, HOME_VIS_EVENT, homeArtOf } from "../lib/homeart";
import { useBots } from "../lib/bots";
import { type HomeBg, homeBgs, useBorn, useHomeBg, useTo } from "../lib/homebg";
import { pref, setPref } from "../lib/prefs";
import { current } from "../lib/theme";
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
  const [art, setArt] = useState(-1);
  const [vis, setVis] = useState(0.6);
  const fixed = useRef(false);
  useEffect(() => {
    document.documentElement.dataset.bg = kind;
    if (kind !== "painting" || art >= 0) return;
    void loadSettings()
      .catch(() => null)
      .then((s) => {
        const a = homeArtOf(s);
        // Off by the setting of before the switch: it stays off until somebody turns it on.
        if (a.mode === "off" && !pref("home_bg", "")) return setPref("home_bg", "none");
        fixed.current = a.mode === "fixed";
        setVis(a.vis / 100);
        setArt(fixed.current ? a.n : another(-1));
      });
  }, [kind, art]);
  useEffect(() => {
    // Settings picked another image: read the choice again.
    const f = () => setArt(-1);
    const v = (e: Event) => setVis((e as CustomEvent<number>).detail / 100);
    addEventListener("smithy:home-art", f);
    addEventListener(HOME_VIS_EVENT, v);
    return () => (removeEventListener("smithy:home-art", f), removeEventListener(HOME_VIS_EVENT, v));
  }, []);
  const next = () => {
    const n = another(art);
    setArt(n);
    if (fixed.current) void setSetting("ui.home_art", String(n)).catch(() => {});
  };
  const image = kind === "painting" && art >= 0;
  return (
    <>
      <div class={`back ${shown ? "on" : ""} b-${kind}`} aria-hidden="true">
        {up && kind === "glow" && <Glow key={mode} />}
        {up && image && <Images art={art} vis={vis} w={w} mode={mode} />}
      </div>
      {on && (
        <div class="credit">
          <BgSwitch />
          {image && (
            <>
              <button type="button" class="ib s" aria-label="Another image" title="Another image" onClick={next}>
                <I n="turn" z={15} />
              </button>
              {w >= 1200 && <span class="by">{artCredit(art)}</span>}
            </>
          )}
        </div>
      )}
    </>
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

function Glow() {
  const faces = useFaces();
  const to = useTo();
  const { list } = useBots();
  // With no bot yet the light is the house's.
  const ember = to === "code" || list?.bots.length === 0;
  const h = useRef<Heat>({ left: [], right: [], level: 1, steps: 0 }).current;
  h.left = h.right = ember ? EMBER : colorsOf(faces[to] ?? faceOf(to)).map(rgb);
  // What does not move is drawn again when it changes.
  return <Dots key={still() ? h.left.join() : ""} make={(k, cv) => k.glow(cv, h, still())} />;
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
