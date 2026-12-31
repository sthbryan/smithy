// The notices of the daemon (GET /v1/notices), one shared list: the bar's inbox draws it, and what is
// new shows as a notice on screen, with its sound, unless it is about the session you are looking at.
import { useEffect, useState } from "preact/hooks";
import { untoastAbout } from "../kit/notices";
import type { Icon } from "../kit/ui";
import { currentServer, pickServer } from "./auth";
import { getJSON, postJSON } from "./client";
import { answered, fresh, link, type Notice, type NoticeList, target, watching } from "./inbox";
import { live, watch } from "./live";
import { fails, tell } from "./notify";
import { roundPath, who } from "./round";

let list: Notice[] = [];
let seen = -1;
const subs = new Set<(l: Notice[]) => void>();

export const newsIcon = (kind: string): Icon =>
  /fail|red|error|limit/.test(kind)
    ? "warn"
    : /merge/.test(kind)
      ? "merge"
      : /decision|ask/.test(kind)
        ? "chat"
        : "check";
const bad = (kind: string) => /fail|red|error|limit/.test(kind);

// A click on the desktop app's notification names the notice it was about.
addEventListener("smithy:notice", (e) => {
  const open = () => {
    const n = list.find((n) => n.id === (e as CustomEvent<number>).detail);
    if (n) openNews(n);
    return !!n;
  };
  if (!open()) void loadNews().then(open);
});

/** openNews goes where a notice points and marks it read. */
export function openNews(n: Notice): void {
  void readNews([n.id]);
  const t = target(n, (s) => !!live().store.sessions[s]);
  if (!t) {
    if (link(n)) window.open(link(n), "_blank", "noopener");
    return;
  }
  if (t.server && t.server !== currentServer()) pickServer(t.server, t.hash);
  else location.hash = t.hash;
}

const of = (id?: string) => (id ? live().store.sessions[id] : undefined);
const onScreen = (n: Notice) =>
  watching(
    n,
    location.hash,
    document.visibilityState === "visible" && document.hasFocus(),
    n.server ? undefined : of(n.session)?.round,
  );

// What a pop-up is about: a question, a conversation, or the bots that were asked together.
const about = (n: Notice) => {
  const round = n.kind === "session_done" && !n.server && of(n.session)?.round;
  return round ? "round " + round : `${n.server ?? ""} ${n.session || n.id} ${n.decision ?? ""}`;
};

/** readNews marks notices read; none given is all of them. */
export const readNews = (ids: number[]) =>
  postJSON("/v1/notices/read", { ids }).then(loadNews, fails("Could not mark as read"));

export async function loadNews(): Promise<void> {
  const l = await getJSON<NoticeList>("/v1/notices").catch(() => null);
  if (!l) return;
  const ns = l.notices ?? [];
  const news = fresh(ns, seen);
  const quiet = news.filter(onScreen);
  for (const n of news) {
    if (n.quiet || quiet.includes(n)) continue;
    const s = n.server ? undefined : of(n.session);
    // Bots that were asked together are told of together.
    const all = s?.round && n.kind === "session_done" ? answered(ns, s.round, of) : [];
    const some = all.length > 1 && s?.round;
    // The calm view shows who finished, with what they said.
    if (!(s && !s.parent && /^session_(done|failed)$/.test(n.kind) && document.querySelector(".calm")))
      tell({
        k: bad(n.kind) ? "fail" : "news",
        t: some ? `${who(all)} answered` : n.title,
        d: some ? undefined : n.text?.split("\n")[0],
        bot: some ? undefined : s?.bot,
        agent: some ? undefined : s?.agent,
        about: about(n),
        tile: s?.bot || s?.id,
        icon: newsIcon(n.kind),
        act: ["Open", some ? () => void (location.hash = "#" + roundPath(some)) : () => openNews(n)],
        ms: 7000,
      });
    dispatchEvent(new CustomEvent("smithy:news", { detail: n }));
  }
  // What was read or answered, here or elsewhere, is no news any more.
  const still = new Set(ns.filter((n) => !n.read && !n.answered).map(about));
  for (const n of ns) if (!still.has(about(n))) untoastAbout(about(n));
  seen = Math.max(seen, ns[0]?.id ?? 0);
  list = ns;
  subs.forEach((f) => f(ns));
  if (quiet.length) void postJSON("/v1/notices/read", { ids: quiet.map((n) => n.id) }).then(loadNews, () => {});
}

/** seeNews marks read what came for the session you now look at, while you were elsewhere. */
function seeNews(): void {
  const ids = list.filter((n) => !n.read && onScreen(n)).map((n) => n.id);
  if (ids.length) void postJSON("/v1/notices/read", { ids }).then(loadNews, () => {});
}
if (typeof window !== "undefined") for (const e of ["hashchange", "focus"]) addEventListener(e, seeNews);

export function useNews(): Notice[] {
  const [l, set] = useState(list);
  useEffect(() => {
    subs.add(set);
    if (subs.size === 1) void loadNews();
    else set(list);
    const off = watch("notices", () => void loadNews());
    return () => (subs.delete(set), off());
  }, []);
  return l;
}
