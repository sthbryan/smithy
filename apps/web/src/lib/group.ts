// A group is one conversation with several bots: a session that runs nothing, where everybody's messages are. Each bot
// works for it in a session of its own.
import { botTitle } from "../kit/faces";
import { send } from "./client";
import { names } from "./round";
import { type Sess, sessions, type Store } from "./store";

export const startGroup = (g: { title: string; bots: string[]; dir: string }) => send<Sess>("POST", "/v1/sessions", g);
export const saveGroup = (id: string, g: { title: string; bots: string[] }) =>
  send<Sess>("PUT", `/v1/sessions/${encodeURIComponent(id)}/group`, g);

/** The fewest and the most bots you can give a group, as the daemon checks them. */
export const MIN = 2;
export const MAX = 12;

/** newGroup is the page where a group is made, with those bots chosen; editGroup changes one. */
export const newGroup = (bots: string[] = []) => "#/newgroup" + (bots.length ? "?bots=" + bots.join(",") : "");
export const editGroup = (id: string) => "#/newgroup/" + encodeURIComponent(id);

/** groups is every group you have, the last one used first. */
export const groups = (st: Pick<Store, "sessions" | "order">): Sess[] =>
  sessions(st as Store)
    .filter((s) => s.bots && !s.archived)
    .sort((a, b) => (b.active || b.updated).localeCompare(a.active || a.updated));

/** members is the sessions its bots work in, in the order of the bots. One that was never asked has none. */
export const members = (st: Store, g: Sess): Sess[] => {
  const all = Object.values(st.sessions).filter((s) => s.group === g.id);
  return (g.bots ?? []).flatMap((b) => all.find((s) => s.bot === b) ?? []);
};
export const atWork = (st: Store, g: Sess): Sess[] =>
  members(st, g).filter((s) => s.status === "working" || s.status === "needs_you");

/** talkOf is where you talk with who works in s: its group, else itself. */
export const talkOf = <T extends { group?: string }>(all: Record<string, T>, s: T): T => (s.group && all[s.group]) || s;

/** next is the bot that answers when you name nobody: the one you wrote to last, else the first of the group. */
export const next = (g: Sess): string => (g.bots?.includes(g.next ?? "") ? g.next! : (g.bots?.[0] ?? ""));

/** who is the bots of a group as one reads them. */
export const who = (g: Sess): string => names((g.bots ?? []).map((b) => botTitle(b)));

/** groupNow is who works in a group, in a few words. */
export function groupNow(st: Store, g: Sess): string {
  const l = atWork(st, g).map((s) => botTitle(s.bot!));
  return l.length ? `${names(l)} ${l.length > 1 ? "are" : "is"} working` : "Working";
}

/** heard is what a bot of a group was given to read, without the words smithy puts around it: who said what. */
export function heard(text: string): string {
  const l = [...text.matchAll(/^<said by="([^"]*)">\n([\s\S]*?)\n<\/said>$/gm)];
  const name = (by: string) => (by === "the person" ? "You" : botTitle(by));
  const plain = (t: string) => t.replaceAll("<\\/said", "</said").replaceAll("<\\said", "<said");
  return l.map(([, by, t]) => `${name(by)}: ${plain(t)}`).join("\n\n") || text;
}
