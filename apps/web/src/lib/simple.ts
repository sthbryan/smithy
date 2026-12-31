// The simple home: every bot and coding session in one list, by what it wants from you.
import { asked, botChat, type BotNow, newsOf, ownWork } from "./bots";
import { lastSaid } from "./home";
import { type Notice, unreadBy } from "./inbox";
import { type Dec, type Item, open, type Sess, type Store } from "./store";
import { doing } from "./toolname";

/** Line is a row: a question, or a bot or a session as it stands. news are the notices "Seen" marks. */
export type Line = {
  key: string;
  kind: "ask" | "fail" | "new" | "work" | "idle";
  s?: Sess;
  bot?: BotNow;
  d?: Dec;
  news: number[];
};
export type Lines = { need: Line[]; done: Line[]; work: Line[]; quiet: Line[]; more: number };
/** QUIET is how many quiet coding sessions show; all the bots do. */
export const QUIET = 6;

const moved = (s?: Sess) => s?.active || s?.updated || "";
const when = (l: Line) => l.d?.asked || moved(l.s);

/** lines puts each bot and session in one place: what needs you first, then what finished, works or rests. */
export function lines(st: Store, bots: BotNow[], code: Sess[], ns: Notice[]): Lines {
  const unread = unreadBy(ns);
  const news = (s?: Sess) =>
    ns.filter((n) => !n.read && !n.server && n.session === s?.id && n.kind !== "decision").map((n) => n.id);
  const asks = open(st);
  const waits = new Set(asks.map((d) => d.session));
  const line = (key: string, kind: Line["kind"], s?: Sess, bot?: BotNow): Line => ({
    key,
    kind,
    s,
    bot,
    news: news(s),
  });
  const need: Line[] = asks.map((d) => {
    const s = st.sessions[d.session];
    return {
      ...line(
        d.id,
        "ask",
        s,
        bots.find((b) => b.name === s?.bot),
      ),
      d,
    };
  });
  const rest: Line[] = [];
  const kind = (s: Sess): Line["kind"] =>
    s.status === "needs_you"
      ? "ask"
      : s.status === "working"
        ? "work"
        : !unread[s.id]
          ? "idle"
          : s.status === "failed"
            ? "fail"
            : "new";
  for (const b of bots) {
    if (b.asks.length) continue;
    const at = newsOf(b, unread).at;
    const s =
      (at && at.status !== "working" ? at : b.talks.find((x) => x.status === "working")) ?? botChat(b) ?? b.talks[0];
    rest.push(line("b:" + b.name, s && (s === at || s.status === "working") ? kind(s) : "idle", s, b));
  }
  for (const s of code) if (!waits.has(s.id)) rest.push(line("s:" + s.id, kind(s), s));
  const of = (...k: Line["kind"][]) =>
    rest.filter((l) => k.includes(l.kind)).sort((a, b) => when(b).localeCompare(when(a)));
  const idle = of("idle");
  const old = idle.filter((l) => !l.bot).slice(QUIET);
  return {
    need: [...need, ...of("ask", "fail")].sort((a, b) => when(b).localeCompare(when(a))),
    done: of("new"),
    work: of("work"),
    quiet: idle.filter((l) => !old.includes(l)),
    more: old.length,
  };
}

/** stepNow is what a working session does, else what it is about. */
export const stepNow = (st: Store, s: Sess) =>
  /^queued:/.test(s.detail ?? "") ? "Waiting for a free place" : doing(st.convo[s.id]) || s.detail || s.title;

/** Pair is one conversation with another: who it is with, what was asked and what came back, "" while it works.
 * out says that this one asked. */
export type Pair = { id: string; who: Sess; out: boolean; q: string; a: string; on: boolean };

/** pairs is who a session talks with, the last ones first: the one that asked it, and the ones it asked. */
export function pairs(st: Store, s: Sess, most = 3): Pair[] {
  const pair = (kid: Sess, who: Sess): Pair => {
    const q = (st.convo[kid.id] ?? []).find((x) => x.kind === "you");
    const on = kid.status === "working" || kid.status === "needs_you";
    return {
      id: kid.id,
      who,
      out: who === kid,
      q: q?.kind === "you" ? asked(q.by, q.text) : kid.title,
      a: on ? "" : lastSaid(st, kid),
      on,
    };
  };
  const up = s.parent ? st.sessions[s.parent] : undefined;
  const kids = Object.values(st.sessions)
    .filter((x) => x.parent === s.id)
    .sort((a, b) => moved(b).localeCompare(moved(a)));
  return [...(up ? [pair(s, up)] : []), ...kids.map((k) => pair(k, k))].slice(0, most);
}

/** again is the message to send once more after a failure: the last one a person wrote. */
export function again(items: Item[] = []): string {
  const last = items.filter((x) => x.kind === "you" && !ownWork(x.by)).at(-1);
  return last?.kind === "you" ? last.text : "";
}
