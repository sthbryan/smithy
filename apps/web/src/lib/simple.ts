// The simple home: every bot and coding session in one list, by what it wants from you.
import { asked, botChat, type BotNow, newsOf, ownWork } from "./bots";
import { groupNow, talkOf } from "./group";
import { flat } from "./home";
import { type Notice, unreadBy } from "./inbox";
import { botTitle } from "../kit/faces";
import { agentName, type Dec, type Item, open, type Sess, type Store } from "./store";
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
  const waits = new Set(asks.map((d) => talkOf(st.sessions, st.sessions[d.session] ?? { id: d.session }).id));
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
  const old = idle.filter((l) => !l.bot && !l.s?.bots).slice(QUIET);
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
  s.bots
    ? groupNow(st, s)
    : /^queued:/.test(s.detail ?? "")
      ? "Waiting for a free place"
      : doing(st.convo[s.id]) || s.detail || s.title;

/** partner is who a session works with now: the one it works for, or the one that works for it (out). */
export function partner(st: Store, s: Sess): { who: Sess; out: boolean } | undefined {
  if (s.bots) return;
  const on = (x: Sess) => x.status === "working" || x.status === "needs_you";
  const up = on(s) && s.parent ? st.sessions[s.parent] : undefined;
  if (up) return { who: up, out: false };
  const kid = Object.values(st.sessions)
    .filter((x) => x.parent === s.id && on(x))
    .sort((a, b) => moved(b).localeCompare(moved(a)))[0];
  return kid && { who: kid, out: true };
}

/** Word is one message from an agent to another. */
export type Word = { who: Sess; to: Sess; text: string; at: string };
/** chatter is all that s and the agents around it have told each other, in order, as one conversation: who asked,
 * who was asked and those they asked. of is how many they are, on the ones that write now. */
export function chatter(st: Store, s: Sess): { words: Word[]; of: number; on: Sess[] } {
  const all = new Map<string, Sess>();
  let top = s;
  for (let up: Sess | undefined = s; up && !all.has(up.id); up = up.parent ? st.sessions[up.parent] : undefined)
    all.set((top = up).id, up);
  all.clear();
  all.set(top.id, top);
  const kids = new Map<string, Sess[]>();
  for (const x of Object.values(st.sessions)) if (x.parent) kids.set(x.parent, [...(kids.get(x.parent) ?? []), x]);
  for (const x of all.values()) for (const k of kids.get(x.id) ?? []) all.set(k.id, k);
  const words = [...all.values()].flatMap((to) =>
    (st.convo[to.id] ?? []).flatMap((it) => {
      const who = it.kind === "you" ? st.sessions[/^session:(.+)/.exec(it.by ?? "")?.[1] ?? ""] : undefined;
      return who && it.kind === "you" ? [{ who, to, text: asked(it.by, it.text), at: it.at }] : [];
    }),
  );
  words.sort((x, y) => x.at.localeCompare(y.at));
  return { words, of: all.size, on: words.length ? [...all.values()].filter((x) => x.status === "working") : [] };
}

/** whoIs is how you read which agent a session is: its bot, else its conversation. */
export const whoIs = (s: Sess): string => botTitle(s.bot) || s.title || agentName(s.agent);

/** topicOf is the conversation a message to or from the bot of x is in, "" when its title only repeats the message. */
export function topicOf(x: Sess, text: string): string {
  const one = (t: string) => flat(t).replace(/\s+/g, " ").trim();
  const t = one(x.title);
  return x.bot && !one(text).startsWith(t.replace(/…$/, "")) ? t : "";
}

/** reply is how it goes at x with what s sent it at that time: it answered, it works on it, or it cannot go on. */
export function reply(st: Store, s: Sess, x: Sess, at: string): "" | "answered" | "working" | "needs_you" | "failed" {
  if (st.convo[s.id]?.some((it) => it.kind === "you" && it.by === "session:" + x.id && it.at > at)) return "answered";
  return x.status === "working" || x.status === "needs_you" || x.status === "failed" ? x.status : "";
}

/** again is the message to send once more after a failure: the last one a person wrote. */
export function again(items: Item[] = []): string {
  const last = items.filter((x) => x.kind === "you" && !ownWork(x.by)).at(-1);
  return last?.kind === "you" ? last.text : "";
}
