// The card of an artifact, in the conversation that made it: its name, and it opens inside Smithy.
import { Row } from "../kit/kit";
import { I } from "../kit/ui";
import { artifactHref, cameFrom } from "../lib/artifacts";
import type { Store } from "../lib/store";
import "./artcard.css";

export function ArtCard({ id, store }: { id: string; store: Store }) {
  const a = store.artifacts?.[id];
  if (!a) return null;
  return (
    <div class="art-c">
      <Row
        lead={
          <span class="ic">
            <I n="panel" />
          </span>
        }
        t={a.title}
        d={a.gone ? "This artifact was deleted" : "Artifact"}
        href={a.gone ? undefined : artifactHref(id)}
        on={a.gone ? undefined : () => (cameFrom.hash = location.hash)}
        right={!a.gone && <span aria-hidden="true">Open</span>}
      />
    </div>
  );
}
