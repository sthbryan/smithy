// The small previews of the artifacts load one at a time. A page whose script never ends stops the whole app with it
// where the browser runs both in one process, and then nobody can delete it from here. So each is written down before
// it loads and crossed out as soon as the app goes on: one still written there the next time is not shown small again
// until it changes.
import { pref, setPref } from "./prefs";

type S = Pick<Storage, "getItem" | "setItem">;
type Job = { k: string; show: (on: boolean) => void };
const KEY = "previews";
// How long a page has to load before the next one goes: a script from a slow place does not hold up the rest.
const LONG = 4000;
const KEEP = 50;

/** previews gives turn, which asks for the preview k to load. show(true) says it is its turn and show(false) that
 * there will be none. What turn returns is called when it has loaded, or is not wanted any more. */
export function previews(s?: S) {
  const stuck = pref(KEY, "", s).split(" ").filter(Boolean);
  const wait: Job[] = [];
  let now: Job | undefined;
  let t: ReturnType<typeof setTimeout>;
  const note = (k = "") => setPref(KEY, [...stuck.slice(-KEEP), k].filter(Boolean).join(" "), s);
  const next = () => {
    clearTimeout(t);
    now = wait.shift();
    note(now?.k);
    if (!now) return;
    t = setTimeout(() => (now?.show(false), next()), LONG);
    now.show(true);
  };
  if (typeof addEventListener === "function") addEventListener("pagehide", () => note());
  return (k: string, show: (on: boolean) => void): (() => void) => {
    if (stuck.includes(k)) return (show(false), () => {});
    const job = { k, show };
    wait.push(job);
    if (!now) next();
    return () => {
      const i = wait.indexOf(job);
      if (i >= 0) wait.splice(i, 1);
      else if (now === job) next();
    };
  };
}

export const turn = previews();
