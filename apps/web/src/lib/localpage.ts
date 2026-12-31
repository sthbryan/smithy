// The pages a session serves on this machine (http://localhost:5173) and shows beside its chat (ADR 0030): which
// addresses are one, where a chat names them, and what the frame they run in may do.
import type { LocalPage } from "./api.gen";
import { currentServer, getTarget } from "./auth";
import { getJSON } from "./client";
import { isDesktop } from "./homeart";
import type { Item } from "./store";
import { isLoopback } from "./update";

/** What such a page may do in its frame. It keeps its own origin, or the scripts of most dev servers would not load;
 * that is never the app's own (localPage). It gets no way to the top window, and no dialogs: they would hold the app. */
export const SANDBOX =
  "allow-scripts allow-same-origin allow-forms allow-downloads allow-popups allow-popups-to-escape-sandbox";

/** rights is a sandbox as this window can hold it. The desktop app hands every new window to your browser, pressed or not,
 * where a browser stops the ones nobody pressed: there a page opens none. */
export const rights = (sandbox: string, w: object = window): string =>
  isDesktop(w) ? sandbox.replace(/ allow-popups\S*/g, "") : sandbox;

const base = () => getTarget().base || (typeof location === "undefined" ? "http://localhost" : location.origin);
/** isHere says that the browser and the pages are on the same machine: localhost is another one everywhere else. */
export const isHere = () => !currentServer() && isLoopback(new URL(base()).hostname);

const port = (u: URL) => u.port || (u.protocol === "https:" ? "443" : "80");
/** localPage is u as the pane opens it, or "" when it is no page of this machine, or it is Smithy itself. */
export function localPage(u: string, own = base()): string {
  try {
    const x = new URL(u);
    // What a server prints when it listens everywhere is not an address to open.
    if (/^(0\.0\.0\.0|\[::1?\])$/.test(x.hostname)) x.hostname = "localhost";
    const ok = /^https?:$/.test(x.protocol) && /^(localhost|127\.0\.0\.1)$/.test(x.hostname) && !x.username;
    const app = new URL(own);
    return ok && !(isLoopback(app.hostname) && port(app) === port(x)) ? x.href : "";
  } catch {
    return "";
  }
}

/** typedPage reads what somebody writes as an address: 5173, :5173/about, localhost:5173. */
export function typedPage(t: string, own?: string): string {
  const s = t.trim();
  return localPage(/^https?:\/\//i.test(s) ? s : "http://" + s.replace(/^:?(?=\d+(\/|$))/, "localhost:"), own);
}

/** short is an address as people say it. */
export const short = (u: string) => u.replace(/^https?:\/\//, "").replace(/\/$/, "");

export const URLS =
  /\bhttps?:\/\/(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1?\])(?::\d+)?(?![\w@:-]|\.\w)(?:[/?#][^\s"'`<>\\^{}|]*)?/gi;
// The colours of a terminal can stand in the middle of an address.
// oxlint-disable-next-line no-control-regex
const COLOURS = /\x1b\[[\d;]*m/g;
/** pagesIn are the local addresses in a text, without the punctuation of the sentence. */
export const pagesIn = (t: string, own?: string): string[] =>
  t.includes("://")
    ? [...t.replace(COLOURS, "").matchAll(URLS)].flatMap(
        (m) => localPage(m[0].replace(/[).,;:!?\]*_]+$/, ""), own) || [],
      )
    : [];

// A long output is read once, not at every word that comes after it.
const read = new WeakMap<object, [string, string[]]>();
function once(k: object, t: string): string[] {
  const was = read.get(k);
  if (was?.[0] === t) return was[1];
  const l = pagesIn(t);
  read.set(k, [t, l]);
  return l;
}

/** pagesOf are the pages a chat names, the last one first and one for each server: the address its agent wrote last,
 * else the first one a command printed. */
export function pagesOf(items: Item[]): string[] {
  const m = new Map<string, string>();
  const put = (u: string, wrote: boolean) => {
    const k = port(new URL(u));
    if (m.has(k) && !wrote) return;
    m.delete(k);
    m.set(k, u);
  };
  for (const it of items) {
    if (it.kind === "shell") once(it.x, it.x.lines.map((l) => l.text).join("\n")).forEach((u) => put(u, false));
    if (it.kind !== "agent") continue;
    for (const p of it.parts) {
      if (p.kind === "text") once(p, p.text).forEach((u) => put(u, true));
      if (p.kind === "tools") p.tools.forEach((t) => once(t, t.output ?? "").forEach((u) => put(u, false)));
    }
  }
  return [...m.values()].reverse();
}

/** look asks this machine how a page would end in the frame, which a browser does not say; "" when it cannot tell. */
export const look = (url: string): Promise<string> =>
  getJSON<LocalPage>("/v1/localpage?" + new URLSearchParams({ url, from: location.origin })).then(
    (r) => r.state,
    () => "",
  );

let fenced = false;
/** fence keeps the frames of the desktop app on this machine and its own daemon, as the header of the daemon does for
 * the page it serves (web.CSP): its own policy lets every https address in. */
export function fence(): void {
  const own = getTarget().base;
  if (fenced || !own) return;
  fenced = true;
  const m = document.createElement("meta");
  m.httpEquiv = "Content-Security-Policy";
  const local = ["http://localhost:*", "http://127.0.0.1:*", "https://localhost:*", "https://127.0.0.1:*"];
  m.content = `frame-src ${[own, ...local].join(" ")}`;
  document.head.append(m);
}
