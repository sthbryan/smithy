import { useEffect, useState } from "preact/hooks";

// Per-browser layout choices (sidebar and side panel, open or hidden) in localStorage; a private window or
// blocked storage just gets the default.
type S = Pick<Storage, "getItem" | "setItem">;
const ls = (): S | undefined => (typeof localStorage === "undefined" ? undefined : localStorage);

export function pref(k: string, fallback: string, s: S | undefined = ls()): string {
  try {
    return s?.getItem("smithy." + k) ?? fallback;
  } catch {
    return fallback;
  }
}

export function setPref(k: string, v: string, s: S | undefined = ls()): void {
  try {
    s?.setItem("smithy." + k, v);
  } catch {
    // storage blocked: the choice lasts this page only
  }
  if (typeof dispatchEvent === "function") dispatchEvent(new CustomEvent("smithy-pref", { detail: k }));
}

/** useMain is the main bot of the smithy you are on, as its last list said (lib/bots). */
export const useMain = () => usePref("main", "smithy");

/** useSimple says the home is the simple one: one list of what needs you, in place of the last sessions. */
export const useSimple = () => usePref("home", "advanced") === "simple";
/** useAside says the bots are in a list at the left and not on top. A phone has no side for them. */
export const useAside = (width: number) => usePref("bots", "top") === "side" && width > 720;

// usePref follows a pref, also when another part of the page (Settings) changes it.
export function usePref(k: string, fallback: string): string {
  const [v, set] = useState(() => pref(k, fallback));
  useEffect(() => {
    const on = () => set(pref(k, fallback));
    addEventListener("smithy-pref", on);
    return () => removeEventListener("smithy-pref", on);
  }, [k, fallback]);
  return v;
}
