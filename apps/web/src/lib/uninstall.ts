// Settings > Uninstall: what `smithy uninstall` finds on this computer (GET /v1/uninstall), told as a few
// lines, and the end of it: the daemon that serves the page goes too, so the page waits for it to stop
// answering and calls it no more.
import type { Uninstall, UninstallItem, UninstallStarted } from "./api.gen";
import { getJSON, postJSON, status } from "./client";

export type { Uninstall };

export const loadUninstall = () => getJSON<Uninstall>("/v1/uninstall");
export const startUninstall = (everything: boolean, stop_serve: boolean, force: boolean) =>
  postJSON<UninstallStarted>("/v1/uninstall", { everything, stop_serve, force });

// Line is what the plan's items of one kind add up to.
export type Line = { what: string; paths: string[]; size: number; yours: boolean };

export function linesOf(items: UninstallItem[]): Line[] {
  const out: Line[] = [];
  for (const x of items) {
    let l = out.find((o) => o.what === x.what && o.yours === x.yours);
    if (!l) out.push((l = { what: x.what, paths: [], size: 0, yours: x.yours }));
    if (x.path) l.paths.push(x.path);
    l.size += x.size;
  }
  return out;
}

export const sizeOf = (p: Uninstall, everything: boolean) =>
  p.items.reduce((n, x) => n + (everything || !x.yours ? x.size : 0), 0);

// where is a path as people read it, and how many more like it there are.
export const where = (paths: string[], home: string) => {
  const short = (p: string) => {
    const user = home.replace(/[/\\]\.smithy$/, "");
    return user !== home && p.startsWith(user) ? "~" + p.slice(user.length) : p;
  };
  return paths.length ? short(paths[0]) + (paths.length > 1 ? ` and ${paths.length - 1} more` : "") : "";
};

// stops says what is cut short, "" when nothing works.
export const stops = (p: Uninstall) =>
  !p.busy
    ? ""
    : p.working === 1
      ? "1 session is working. It stops where it is."
      : p.working
        ? `${p.working} sessions are working. They stop where they are.`
        : "A workflow or a background job is running. It stops where it is.";

const wait = (ms: number) => new Promise((ok) => setTimeout(ok, ms));

// goneIn waits until the daemon stops answering, and is false when it still does after so many tries.
export async function goneIn(tries = 60, every = 500, ask = () => status("/v1/hello")): Promise<boolean> {
  for (let i = 0; i < tries; i++) {
    await wait(every);
    try {
      await ask();
    } catch {
      return true;
    }
  }
  return false;
}

// forgetHere clears what this browser kept of smithy, so a new install starts from zero here too.
export async function forgetHere(w: Window = window) {
  const no = () => {};
  try {
    w.localStorage.clear();
    w.sessionStorage.clear();
  } catch {
    /* no storage: nothing was kept */
  }
  await w.navigator.serviceWorker?.getRegistrations().then((rs) => Promise.all(rs.map((r) => r.unregister())), no);
  await w.caches?.keys().then((ks) => Promise.all(ks.map((k) => w.caches.delete(k))), no);
}
