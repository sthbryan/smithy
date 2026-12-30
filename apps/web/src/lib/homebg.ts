// What stands behind the home, kept on this device: moving dots in the colours of who you write to, one of
// the desktop app's images, or nothing.
import { useEffect, useState } from "preact/hooks";
import type { Parts } from "../kit/faces";
import { isDesktop } from "./homeart";
import { useMain, usePref } from "./prefs";
export type HomeBg = "glow" | "painting" | "none";
/** DOTS_KINDS are the drawings of the dots (kit/homedots draws them), in the order they take turns. */
export const DOTS_KINDS = ["lamps", "tide", "contour", "ripples", "stars", "rain", "sun", "weave"] as const;
export type DotsKind = (typeof DOTS_KINDS)[number];
/** dotsOf reads a drawing's name, and undefined when it is none of them. */
export const dotsOf = (x: string) => DOTS_KINDS.find((k) => k === x);
/** DOTS_NAMES is each one's name on screen. */
export const DOTS_NAMES = Object.fromEntries(DOTS_KINDS.map((k) => [k, k[0].toUpperCase() + k.slice(1)])) as Record<
  DotsKind,
  string
>;
/** nextDots is the one that follows, so that going on shows all of them. */
export const nextDots = (k: DotsKind) => DOTS_KINDS[(DOTS_KINDS.indexOf(k) + 1) % DOTS_KINDS.length];
type Choice = { v: HomeBg; label: string; hint: string };
const DOTS: Choice = {
    v: "glow",
    label: "Dots",
    hint: "In the colours of who you write to: a bot's from above, the code's from below",
  },
  IMAGES: Choice = { v: "painting", label: "Images", hint: "Public-domain paintings, printed in dots" },
  OFF: Choice = { v: "none", label: "Off", hint: "The plain ground" };
const desktop = () => typeof window !== "undefined" && isDesktop(window);

/** homeBgs is what can stand there: the images come with the desktop app. */
export const homeBgs = (app = desktop()): Choice[] => (app ? [IMAGES, DOTS, OFF] : [DOTS, OFF]);
/** homeBgOf reads the choice kept: off stays off, and one that is not here any more gets the dots. */
export const homeBgOf = (kept: string, app: boolean): HomeBg =>
  homeBgs(app).find((x) => x.v === kept)?.v ?? (app && !kept ? "painting" : "glow");
export const useHomeBg = (): HomeBg => homeBgOf(usePref("home_bg", ""), desktop());
/** useDots is the drawing that stands there, and whether it stays. "dots" is the one kept, or empty while they
 * take turns; "dots_now" is the one whose turn it is. */
export function useDots(): { kind: DotsKind; kept: boolean } {
  const kept = dotsOf(usePref("dots", ""));
  const now = dotsOf(usePref("dots_now", ""));
  return { kind: kept ?? now ?? DOTS_KINDS[0], kept: !!kept };
}
/** What burns or shines beside a chat, on or off. */
export const useFire = () => usePref("forge", "on") !== "off";
/** Who the home writes to: a bot's name, or "code". */
export const useTo = () => usePref("to", useMain());

/** Born is the first bot while the welcome makes it. n grows each time there is something to see: a new face, a name kept. */
export type Born = { face: Parts; n: number; made: boolean };
let born: Born | null = null;
const BORN = "smithy:born";
export const setBorn = (b: Born | null) => {
  born = b;
  dispatchEvent(new Event(BORN));
};
/** useBorn is that bot, for its light behind the welcome. */
export const useBorn = (): Born | null => {
  const [b, set] = useState(born);
  useEffect(() => {
    const f = () => set(born);
    f();
    addEventListener(BORN, f);
    return () => removeEventListener(BORN, f);
  }, []);
  return b;
};
