// A round is one message to several bots: a conversation with each, seen together at #/together/<id>.
import { botTitle } from "../kit/faces";
import type { Round } from "./api.gen";
import { mute, ownWork, said } from "./bots";
import { send } from "./client";
import { type Item, open, type Dec, type Sess, type Store } from "./store";
import { turnText } from "./turnmeta";

export const ask = (bots: string[], dir: string, message: string) =>
  send<Round>("POST", "/v1/bots/ask", { bots, dir, message });
export const askAgain = (round: string, message: string) => send<Round>("POST", "/v1/bots/ask", { round, message });

export const roundPath = (id: string) => "/together/" + encodeURIComponent(id);
/** roundAt is the round a location names, "" for none. */
export function roundAt(loc: string): string {
  const [head, id] = loc.replace(/^#?\/?/, "").split("/");
  return head === "together" && id ? decodeURIComponent(id) : "";
}

/** names is a list as one reads it: "Smithy, docs and reviewer". */
export const names = (l: string[]): string =>
  l.length < 2 ? (l[0] ?? "") : l.slice(0, -1).join(", ") + " and " + l.at(-1);

/** who is the bots of a round as a title: by name while they are few. */
export const who = (bots: string[]): string =>
  bots.length > 3 ? bots.length + " bots" : names(bots.map((b) => botTitle(b)));

/** roundOf is the conversations of a round, in the order the bots were asked. */
export const roundOf = (st: Store, id: string): Sess[] =>
  Object.values(st.sessions)
    .filter((s) => id && s.round === id && !s.archived)
    .sort((a, b) => a.created.localeCompare(b.created) || a.id.localeCompare(b.id));

/** failures is what to tell of the bots a message did not reach, "" when it reached all. */
export const failures = (r: Round): string =>
  Object.entries(r.failed ?? {})
    .map(([bot, why]) => `${botTitle(bot)}: ${why}`)
    .join("\n");

const yours = (l: Item[]) => l.filter((x) => x.kind === "you" && !ownWork(x.by));
/** Part is what one bot has said in a round. */
export type Part = { s: Sess; asked: string; text: string; ask?: Dec; state: "work" | "ask" | "failed" | "done" };
/** parts is each bot's last answer, and what it answers: you may have gone on with one of them by itself. */
export function parts(st: Store, id: string): Part[] {
  const asks = open(st);
  return roundOf(st, id).map((s) => {
    const l = st.convo[s.id] ?? [];
    const last = yours(l).at(-1);
    const from = last ? l.indexOf(last) : -1;
    const text = l
      .slice(from + 1)
      .filter((x) => x.kind === "agent" && turnText(x) && !mute(turnText(x)))
      .at(-1);
    return {
      s,
      asked: last?.kind === "you" ? last.text : "",
      text: text ? said(turnText(text as never)) : "",
      ask: asks.find((d) => d.session === s.id),
      state:
        s.status === "needs_you" ? "ask" : s.status === "working" ? "work" : s.status === "failed" ? "failed" : "done",
    };
  });
}

/** common is the last message that went to all of them. */
export function common(st: Store, id: string): string {
  const all = roundOf(st, id).map((s) => yours(st.convo[s.id] ?? []).map((x) => (x.kind === "you" ? x.text : "")));
  return (all[0] ?? []).filter((t) => all.every((l) => l.includes(t))).at(-1) ?? "";
}

/** gather asks one bot to make one answer of all of them. */
export const gather = (question: string, ps: Part[]): string =>
  `Make one answer of these. Say where they agree, where they do not, and what you would do.\n\nThey were asked:\n\n${question}\n\n` +
  ps
    .filter((p) => p.text)
    .map((p) => `## ${botTitle(p.s.bot)}\n\n${p.text}`)
    .join("\n\n");
