// The menu of a right click. On a bot or a session it is ours; the app has no other, but keeps the system's where
// it is of use: in a field, and over the text you selected.
export type At = { x: number; y: number; bot?: string; id?: string };

const picked = () => getSelection()?.isCollapsed === false;

/** noMenu takes the system's menu out of the app, where a page's Reload or Back would be out of place. */
export function noMenu() {
  // WebKit selects the word under a right click before it asks for the menu: what counts is what was selected before.
  let had = false;
  addEventListener("pointerdown", () => (had = picked()), true);
  addEventListener("contextmenu", (e) => {
    const t = e.target as Element;
    if (t.closest?.("input, textarea, [contenteditable]")) return;
    if (had && picked() && getSelection()!.containsNode(t, true)) return;
    e.preventDefault();
    if (!had) getSelection()?.removeAllRanges();
  });
}

type Known = Record<string, { bot?: string } | undefined>;
/** whom is the session and the bot of a tile of the bar, or of a link. */
export function whom(tile: string | undefined, to: string, sessions: Known): { id?: string; bot?: string } {
  const id = tile && sessions[tile] ? tile : decodeURIComponent(/^#\/s\/([^/?]+)/.exec(to)?.[1] ?? "");
  const bot = tile && !sessions[tile] ? tile : decodeURIComponent(/^#\/bots\/([^/?]+)/.exec(to)?.[1] ?? "");
  const s = sessions[id];
  return { id: s && id, bot: bot || s?.bot || undefined };
}

/** atOf is what a right click was on: a tile of the bar or, in the app, any link to a bot or a session. In a
 * browser a link keeps the browser's menu, which opens it in a new tab. */
export function atOf(e: MouseEvent, sessions: Known, app: boolean): At | undefined {
  const t = e.target as Element;
  const el = t.closest?.<HTMLElement>("[data-tile]") ?? (app ? t.closest?.<HTMLElement>("a[href], .row") : null);
  if (!el) return;
  const to = (el.matches("a") ? el : el.querySelector("a[href]"))?.getAttribute("href") ?? "";
  const w = whom(el.dataset.tile, to, sessions);
  if (!w.id && !w.bot) return;
  // The keyboard's menu key has no place of its own.
  const r = el.getBoundingClientRect();
  return { ...w, ...(e.clientX || e.clientY ? { x: e.clientX, y: e.clientY } : { x: r.left + 8, y: r.bottom - 8 }) };
}
