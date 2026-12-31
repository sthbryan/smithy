// The inbox: what the daemon told you (GET /v1/notices), newest first, with this device's read
// marks. The daemon's inbox connector keeps the same note that drives the push; a new one here
// also shows as a toast.
import { artifactHref } from "./artifacts";
import { ago } from "./store";

export type Notice = {
  id: number;
  time: string;
  kind: string;
  server?: string;
  session?: string;
  title: string;
  text?: string;
  url?: string;
  decision?: string;
  answered?: string;
  read?: boolean;
  /** Muted: it waits in the inbox, without a pop-up or a sound. */
  quiet?: boolean;
};
export type NoticeList = { notices: Notice[]; unread: number };

type Tone = "neutral" | "accent" | "success" | "warning" | "danger";
export type Entry = { id: string; title: string; description?: string; time: string; unread: boolean; tone: Tone };

const TONE: Record<string, Tone> = {
  decision: "warning",
  pr_ready: "accent",
  blocked: "warning",
  session_done: "success",
  pr_merged: "success",
  spec_written: "accent",
  artifact: "accent",
  session_failed: "danger",
  ci_red: "danger",
  orchestrator_failed: "danger",
  serve_down: "danger",
  stuck: "danger",
  spec_failed: "danger",
};

export const tone = (kind: string): Tone => TONE[kind] ?? "neutral";

// tagged reports whether any notice came from a saved server: then every row names its server.
export const tagged = (ns: Notice[]) => ns.some((n) => !!n.server);

// rows are the notices as the panel's entries.
export function rows(ns: Notice[], now = Date.now()): Entry[] {
  const tag = tagged(ns);
  return ns.map((n) => {
    const where = tag ? (n.server || "this machine") + " · " : "";
    const desc = n.answered ? "Answered: " + n.answered : n.text?.split("\n")[0];
    return {
      id: String(n.id),
      title: n.title,
      description: desc || undefined,
      time: where + ago(n.time, now),
      unread: !n.read,
      tone: tone(n.kind),
    };
  });
}

/** hushed is a notice that only waits in the inbox, muted or small news: no toast and no sound. */
export const hushed = (n: Notice) => !!n.quiet || n.kind === "artifact_changed";

/** about is what a pop-up is about: a question, an artifact, a conversation, or the bots asked together (round). */
export const about = (n: Notice, round?: string) =>
  round && n.kind === "session_done" && !n.server
    ? "round " + round
    : `${n.server ?? ""} ${(!n.kind.startsWith("artifact") && n.session) || n.id} ${n.decision ?? ""}`;

// target is where opening a notice lands: its artifact, its session, else the decisions page for a decision;
// a notice from a saved server switches this tab to that server first. null: nowhere to go.
export function target(n: Notice, known: (id: string) => boolean): { server: string; hash: string } | null {
  const server = n.server ?? "";
  const art = /^\/a\/([a-z2-7]{26})\/$/.exec(n.url ?? "")?.[1];
  if (art) return { server, hash: artifactHref(art) };
  if (n.session && (server || known(n.session))) return { server, hash: "#/s/" + encodeURIComponent(n.session) };
  if (n.decision) return { server, hash: "#/decisions" };
  return null;
}

// link is the page a notice with nowhere to go in smithy opens: a new issue. Only https.
export const link = (n: Notice): string => (n.url?.startsWith("https://") ? n.url : "");

// fresh is the unread notices newer than seen (the newest id already shown), oldest first, for
// toasts; seen < 0 is the first load, which toasts nothing.
export function fresh(ns: Notice[], seen: number): Notice[] {
  if (seen < 0) return [];
  return ns.filter((n) => n.id > seen && !n.read).reverse();
}

/** unreadBy counts what was said and nobody read, by session. A question is not counted: it has a mark of its own. */
export function unreadBy(ns: Notice[]): Record<string, number> {
  const by: Record<string, number> = {};
  for (const n of ns)
    if (!n.read && !n.server && n.session && n.kind !== "decision") by[n.session] = (by[n.session] ?? 0) + 1;
  return by;
}

// watching reports whether the page on screen, in a focused, visible window, shows what n is about: its session, the
// answers of the round that session is in, or the decisions. Then it is not news, so it is marked read without a toast
// or a native notification.
export function watching(n: Notice, hash: string, focused: boolean, round?: string): boolean {
  if (!focused || n.server) return false;
  const at = hash.split("?")[0];
  return (
    (!!n.session && at === "#/s/" + encodeURIComponent(n.session)) ||
    (!!round && at === "#/together/" + encodeURIComponent(round)) ||
    (!!n.decision && at === "#/decisions")
  );
}

/** answered is who of a round has something new to read, in the order they answered. */
export const answered = (
  ns: Notice[],
  round: string,
  of: (id: string) => { round?: string; bot?: string } | undefined,
) =>
  ns
    .filter((n) => !n.read && !n.server && n.kind === "session_done" && n.session && of(n.session)?.round === round)
    .map((n) => of(n.session!)!.bot ?? "")
    .filter(Boolean)
    .reverse();
