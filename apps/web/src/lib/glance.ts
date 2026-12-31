// What the small window knows (shell/small): the sessions as they are now and what they wait for, from two calls, then
// what happens. The words of a conversation and its history are of no use there, and stay out of its memory.
import { get, getJSON } from "./client";
import type { Only } from "./live";
import { blank, type Ev, seed, type Sess, type Store } from "./store";

const WANTS =
  /^(session_(started|title|status|archive|model|dir|cut|limits|tool_start|tool)|decision_(asked|answered))$/;

/** take is an event without what only a conversation shows: a tool that ended is its name. */
export function take(e: Ev): Ev | undefined {
  if (!WANTS.test(e.kind)) return;
  if (e.kind !== "session_tool") return e;
  const { id, name } = e.data as { id?: string; name?: string };
  return { ...e, data: { id, name } };
}

type Pending = Parameters<typeof seed>[1];
/** from is the store of those sessions, newest first, with the questions that are open. */
export const from = (l: Sess[], pending: Pending): Store =>
  seed({ ...blank(), order: l.map((s) => s.id), sessions: Object.fromEntries(l.map((s) => [s.id, s])) }, pending);

export const load = (): Promise<Store> =>
  Promise.all([getJSON<{ sessions: Sess[] | null }>("/v1/sessions"), get("/v1/state")]).then(([l, st]) =>
    from(l.sessions ?? [], st.pending ?? []),
  );

export const glance: Only = { load, take };
