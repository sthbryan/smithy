// What stands behind the home, kept on this device: moving dots in the colours of who you write to, one of
// the desktop app's images, or nothing.
import { useEffect, useState } from "preact/hooks";
import type { Parts } from "../kit/faces";
import { isDesktop } from "./homeart";
import { useMain, usePref } from "./prefs";
export type HomeBg = "glow" | "painting" | "none";
type Choice = { v: HomeBg; label: string; hint: string };
const DOTS: Choice = { v: "glow", label: "Dots", hint: "The light of the bot you are writing to" },
  IMAGES: Choice = { v: "painting", label: "Images", hint: "Public-domain paintings, printed in dots" },
  OFF: Choice = { v: "none", label: "Off", hint: "The plain ground" };
const desktop = () => typeof window !== "undefined" && isDesktop(window);

/** homeBgs is what can stand there: the images come with the desktop app. */
export const homeBgs = (app = desktop()): Choice[] => (app ? [IMAGES, DOTS, OFF] : [DOTS, OFF]);
/** homeBgOf reads the choice kept: off stays off, and one that is not here any more gets the dots. */
export const homeBgOf = (kept: string, app: boolean): HomeBg =>
  homeBgs(app).find((x) => x.v === kept)?.v ?? (app && !kept ? "painting" : "glow");
export const useHomeBg = (): HomeBg => homeBgOf(usePref("home_bg", ""), desktop());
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
