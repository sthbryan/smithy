// The Artifacts page's data: the pages agents published (GET /v1/artifacts), where each is served and
// what the page's address opens: #/artifacts, #/artifacts/<id>.
import { getTarget } from "./auth";
import { getJSON, send } from "./client";
import type { Artifact, ArtifactList } from "./api.gen";
import { botTitle } from "../kit/faces";
import { agentName } from "./store";

export type { Artifact, ArtifactList } from "./api.gen";

export const ARTIFACTS_HREF = "#/artifacts";
export const artifactHref = (id: string) => `${ARTIFACTS_HREF}/${encodeURIComponent(id)}`;

export const loadArtifacts = () => getJSON<ArtifactList>("/v1/artifacts");
export const removeArtifact = (id: string) => send("DELETE", "/v1/artifacts/" + encodeURIComponent(id));

/** artifactAt is the id a location opens, "" for the list. */
export function artifactAt(loc: string): string {
  const [head, id] = loc
    .replace(/^#?\/?/, "")
    .split("?")[0]
    .split("/");
  return head === "artifacts" && /^[a-z2-7]{26}$/.test(id ?? "") ? id : "";
}

/** madeBy is who made it: its bot, else its agent; "" for one added from the command line. */
export const madeBy = (a: Pick<Artifact, "bot" | "agent">) => botTitle(a.bot) || (a.agent ? agentName(a.agent) : "");

/** askText is what the box says when you ask for a change: what you had typed there stays, over it. link is for a
 * conversation that did not make the page. */
export function askText(typed: string, title: string, link = ""): string {
  const about = `About the page ${title}${link && ` (${link})`}: `;
  if (typed.includes(about.trimEnd())) return typed;
  return [typed.trimEnd(), about].filter(Boolean).join("\n\n");
}

/** What an open artifact may do in its frame; the daemon gives it an origin of its own (ADR 0028). */
export const SANDBOX =
  "allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox";

const origin = () => getTarget().base || location.origin;

/** pageUrl is where the daemon serves an artifact, as this browser reaches the daemon. */
export const pageUrl = (a: Pick<Artifact, "path">, base = origin()) => base + a.path;

// An agent writes the link of the daemon's own machine; a phone or another computer reaches the same
// page at the address this app is on.
/** ownArtifact is the id of the artifact a link opens when it is a page of this smithy, else "". */
export const ownArtifact = (u: string) => /^http:\/\/127\.0\.0\.1:\d+\/a\/([a-z2-7]{26})\/?$/.exec(u)?.[1] ?? "";
/** cameFrom is the page a link to an artifact was in: where its back button goes. */
export const cameFrom = { hash: "" };

const OWN = /^http:\/\/127\.0\.0\.1:\d+(\/a\/[a-z2-7]{26}\/.*)$/;
export const reachable = (u: string, base?: string): string => {
  const m = OWN.exec(u);
  return m ? (base ?? origin()) + m[1] : u;
};
