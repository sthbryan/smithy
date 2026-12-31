// A session's linked work as GET /v1/sessions/{id}/links returns it (and session_links pushes
// it live): its PRs, its Linear and GitHub issues, its artifacts and what was attached to it, in the
// same words as the TUI's /links.
import type { LinkArtifact, LinkFile, LinkURL } from "./api.gen";
import { api } from "./auth";

export type LinkPR = {
  url: string;
  number: number;
  title: string;
  state: string;
  draft?: boolean;
  mergeable?: string;
  review?: string;
  checks?: string;
  additions: number;
  deletions: number;
  head?: string;
};
export type LinkIssue = {
  kind: "linear" | "github";
  id: string;
  title: string;
  url: string;
  status: string;
  assignee?: string;
  milestone?: string;
};
export type Links = {
  session: string;
  prs: LinkPR[];
  issues: LinkIssue[];
  urls?: LinkURL[];
  artifacts?: LinkArtifact[];
  files?: LinkFile[];
  error?: string;
  checked: string;
};
export type Work = { prs: (LinkPR & { sessions: string[] })[]; issues: (LinkIssue & { sessions: string[] })[] };

async function json<T>(path: string, init?: RequestInit): Promise<T> {
  const r = await api(path, init);
  if (!r.ok) throw new Error((await r.text()).trim() || `HTTP ${r.status}`);
  return r.json();
}

const at = (id: string) => "/v1/sessions/" + encodeURIComponent(id) + "/links";
export const loadLinks = (id: string) => json<Links>(at(id));
/** attach puts an artifact, a link, an issue or a file of the project (ref) beside a conversation. */
export const attach = (id: string, ref: string, title = "") =>
  json<Links>(at(id), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ref, title }),
  });
/** detach takes ref off a conversation; it deletes nothing. */
export const detach = (id: string, ref: string) =>
  json<Links>(at(id) + "?ref=" + encodeURIComponent(ref), { method: "DELETE" });
/** linkCount is how many things are linked to a conversation. */
export const linkCount = (l?: Links) =>
  l ? [l.prs, l.issues, l.urls, l.artifacts, l.files].reduce((n, x) => n + (x?.length ?? 0), 0) : 0;
export const loadWork = (dir: string) => json<Work>("/v1/links" + (dir ? "?dir=" + encodeURIComponent(dir) : ""));

const lines = (p: LinkPR) => `+${p.additions} −${p.deletions}`;

const line = (l: (string | undefined)[]) =>
  l
    .filter(Boolean)
    .join(", ")
    .replace(/^./, (c) => c.toUpperCase());
const word = (t = "") => t.toLowerCase().replaceAll("_", " ");

export const prHint = (p: LinkPR) =>
  line([
    word(p.state),
    lines(p),
    p.draft ? "draft" : "",
    p.checks && "checks " + p.checks,
    word(p.review),
    p.mergeable === "UNKNOWN" ? "" : word(p.mergeable),
  ]);

export const issueHint = (i: LinkIssue) => line([word(i.status), i.assignee, i.milestone]);

export const prTone = (p: LinkPR) =>
  p.state === "MERGED" || p.checks === "green" ? "done" : p.checks === "red" || p.state === "CLOSED" ? "fail" : "run";

export function linkSummary(l: Links | undefined): string {
  if (!l) return "";
  const prs = (l.prs ?? []).map((p) =>
    `PR #${p.number} ${p.checks || (p.state !== "OPEN" ? p.state.toLowerCase() : "")} ${lines(p)}`.replace(/  +/g, " "),
  );
  const issues = (l.issues ?? []).map((i) => `${i.id} ${i.status}`);
  return [...prs, ...issues].join(" · ");
}
