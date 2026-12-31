// When what stands behind the home gives its place to another: the dots and the images each take turns, or one
// of them stays. How often is kept on this device ("dots_every", "art_every"), and when the last turn was.
import { useLayoutEffect, useRef } from "preact/hooks";
import { still } from "../kit/move";
import { pref, setPref, usePref } from "./prefs";

export type Every = "open" | "10m" | "hour" | "day";
export const EVERY: readonly { v: Every; label: string }[] = [
  { v: "open", label: "Each time you open it" },
  { v: "10m", label: "Every 10 minutes" },
  { v: "hour", label: "Every hour" },
  { v: "day", label: "Every day" },
];
/** everyOf reads what is kept. Nothing, or something else, is a new one each time, as the images always did. */
export const everyOf = (kept: string): Every => EVERY.find((x) => x.v === kept)?.v ?? "open";

const MS = { "10m": 6e5, hour: 36e5 };
/** left is how long until the next turn after the one at `at`; zero or less when it is time. A day ends at
 * midnight, not a day later. */
export function left(e: Every, at: number, now: number): number {
  if (e === "open") return Infinity;
  if (at > now) return 0; // the clock was set back
  if (e !== "day") return at + MS[e] - now;
  const d = new Date(at);
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1).getTime() - now;
}
/** due says whether it is time for another; opening is the moment the home comes on screen. */
export const due = (e: Every, at: number, now: number, opening: boolean) =>
  e === "open" ? opening : left(e, at, now) <= 0;

export type Turner = "dots" | "art";
/** took remembers what stands there now, since this moment. */
export const took = (k: Turner, v: string) => (setPref(k + "_at", String(Date.now())), setPref(k + "_now", v));

/** useTurns calls next when it is time, while the home is on screen and nothing is kept. A hidden page waits
 * until it is seen; with no movement wanted, only opening the home changes anything. */
export function useTurns(k: Turner, on: boolean, kept: boolean, next: () => void) {
  const every = everyOf(usePref(k + "_every", ""));
  const f = useRef(next);
  f.current = next;
  const was = useRef(false);
  // Before the first picture, so that the one before is never seen on the way in.
  useLayoutEffect(() => {
    const opening = on && !was.current;
    was.current = on;
    if (!on || kept) return;
    let t = 0;
    const look = (opening: boolean) => {
      clearTimeout(t);
      if (document.hidden && !opening) return;
      const at = () => Number(pref(k + "_at", "0")) || 0;
      if (due(every, at(), Date.now(), opening)) f.current();
      const ms = left(every, at(), Date.now());
      if (!still() && ms < Infinity) t = window.setTimeout(look, Math.max(1000, ms), false);
    };
    look(opening);
    const seen = () => still() || look(false);
    document.addEventListener("visibilitychange", seen);
    return () => (clearTimeout(t), document.removeEventListener("visibilitychange", seen));
  }, [on, kept, every, k]);
}
