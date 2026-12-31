// What the home lists under its composer: the sessions last touched. What waits on you is the kit's DecisionRow.
import { botTitle } from "../kit/faces";
import { resultLine } from "./agenttree";
import { background, type Sess, type Store } from "./store";
import { failure, turnText } from "./turnmeta";

export const HOME_ROWS = 3;
export const RECENT_ROWS = 5;
const moved = (s: Sess) => s.active || s.updated;

/** recentSessions is the sessions last touched, newest first: one for each bot, and no archived ones, background runs or
 * work for a group. */
export function recentSessions(ss: Sess[], limit = RECENT_ROWS): Sess[] {
  const bots = new Set<string>();
  return ss
    .filter((s) => !s.archived && !background(s) && !s.group)
    .sort((a, b) => moved(b).localeCompare(moved(a)))
    .filter((s) => !s.bot || (!bots.has(s.bot) && bots.add(s.bot)))
    .slice(0, limit);
}

/** flat is one line of Markdown as plain words. */
export const flat = (line: string): string =>
  line
    .replace(/^(?:(?:#+|[>*-])\s+)+/, "")
    .replace(/\*\*|`/g, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1");

/** lastSaid is the last thing said in a session, or its result, as one plain line. */
export function lastSaid(st: Store, s: Sess): string {
  if (s.bots) {
    const it = st.convo[s.id]?.filter((x) => x.kind === "agent" && turnText(x)).at(-1);
    return it?.kind === "agent" ? `${botTitle(it.bot)}: ${flat(turnText(it).split("\n")[0])}` : "";
  }
  if (s.status === "failed" && s.detail) return failure(s.detail).text;
  const l = flat(resultLine(st, s.id));
  return /^NO_REPLY\b/.test(l) ? "Nothing to tell." : l;
}
