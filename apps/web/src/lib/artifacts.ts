// The Artifacts page's data: the pages agents published (GET /v1/artifacts), where each is served and
// what the page's address opens: #/artifacts, #/artifacts/<id>.
import { getTarget } from "./auth";
import { getJSON, send } from "./client";
import type { Artifact, ArtifactList } from "./api.gen";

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

const origin = () => getTarget().base || location.origin;

/** pageUrl is where the daemon serves an artifact, as this browser reaches the daemon. */
export const pageUrl = (a: Pick<Artifact, "path">, base = origin()) => base + a.path;

// An agent writes the link of the daemon's own machine; a phone or another computer reaches the same
// page at the address this app is on.
const OWN = /^http:\/\/127\.0\.0\.1:\d+(\/a\/[a-z2-7]{26}\/.*)$/;
export const reachable = (u: string, base?: string): string => {
  const m = OWN.exec(u);
  return m ? (base ?? origin()) + m[1] : u;
};
