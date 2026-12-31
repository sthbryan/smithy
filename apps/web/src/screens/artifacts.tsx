// Artifacts: the pages agents made for you, and one of them open. A page is code an agent wrote, so it
// runs in a sandboxed frame with an origin of its own (ADR 0028).
import { useEffect, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Confirm } from "../components/pick";
import { Btn, Empty, Harness, I, Page, Row, Switch } from "../kit/kit";
import { setSetting } from "../lib/actions";
import {
  type Artifact,
  artifactAt,
  artifactHref,
  type ArtifactList,
  ARTIFACTS_HREF,
  cameFrom,
  loadArtifacts,
  pageUrl,
  removeArtifact,
} from "../lib/artifacts";
import { currentServer } from "../lib/auth";
import { safeHref } from "../lib/href";
import { fails, tell } from "../lib/notify";
import { projectName } from "../lib/scope";
import { ago, agentName } from "../lib/store";
import { useLoad, Wait } from "./reachparts";
import "./artifacts.css";

// How often an open page asks for news: an agent that publishes again shows without a reload.
const EVERY = 4000;
const SANDBOX = "allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox";

const about = (a: Artifact) =>
  [a.agent && agentName(a.agent), a.folder && projectName(a.folder), ago(a.updated)].filter(Boolean).join(", ");

const Open = ({ a }: { a: Artifact }) => (
  <a
    class="ib s"
    href={safeHref(pageUrl(a))}
    target="_blank"
    rel="noopener noreferrer"
    aria-label={`Open ${a.title} in a new tab`}
  >
    <I n="out" z={16} />
  </a>
);

function One({ a, on }: { a?: Artifact; on: boolean }) {
  if (!a || !on)
    return (
      <Page t="Artifact" up={cameFrom.hash || ARTIFACTS_HREF}>
        <Empty
          i="panel"
          t={a ? "Artifacts are off" : "This artifact is gone"}
          d={a ? "Turn them on to see it again." : "It was deleted, or it is on another machine."}
        />
      </Page>
    );
  return (
    <Page t={a.title} up={cameFrom.hash || ARTIFACTS_HREF} tools={!currentServer() && <Open a={a} />}>
      {currentServer() ? (
        <Empty i="panel" t="It is on another machine" d={`Open Smithy on ${currentServer()} to see it.`} />
      ) : (
        <iframe class="art" key={a.updated} title={a.title} src={pageUrl(a)} sandbox={SANDBOX} />
      )}
    </Page>
  );
}

export default function Artifacts() {
  const id = artifactAt(useHashLocation()[0]);
  const { data, set, err, again } = useLoad<ArtifactList>(loadArtifacts);
  const [del, setDel] = useState<Artifact>();
  const [sure, setSure] = useState(false);
  useEffect(() => {
    const t = setInterval(() => document.visibilityState === "visible" && void again(), EVERY);
    return () => clearInterval(t);
  }, []);
  if (!id) cameFrom.hash = "";
  if (!data) return <Page t="Artifacts">{<Wait what="the artifacts" err={err} again={again} />}</Page>;
  if (id) return <One key={id} a={data.artifacts.find((a) => a.id === id)} on={data.on} />;
  const flip = (on: boolean) => {
    set({ ...data, on });
    void setSetting("artifacts.enabled", String(on))
      .then(() => tell({ k: "ok", t: `Artifacts are ${on ? "on" : "off"}` }))
      .catch(fails("Could not change it"))
      .finally(again);
  };
  const remove = (a: Artifact) => {
    set({ ...data, artifacts: data.artifacts.filter((x) => x.id !== a.id) });
    void removeArtifact(a.id).catch(fails("Could not delete it")).finally(again);
  };
  return (
    <Page t="Artifacts" tools={<Switch on={data.on} set={flip} label="Artifacts" />}>
      {!data.artifacts.length || !data.on ? (
        <Empty
          i="panel"
          t={data.on ? "No artifacts yet" : "Artifacts are off"}
          d={
            data.on
              ? "Ask any agent for a report, a mockup or a chart as an artifact. It shows here, not as a file in your project."
              : "Agents cannot publish pages, and the ones you have are kept but not shown."
          }
        >
          {!data.on && (
            <Btn k="p" on={() => flip(true)}>
              Turn on
            </Btn>
          )}
        </Empty>
      ) : (
        data.artifacts.map((a) => (
          <Row
            key={a.id}
            lead={
              a.agent ? (
                <Harness a={a.agent} z={36} />
              ) : (
                <span class="ic">
                  <I n="panel" />
                </span>
              )
            }
            t={a.title}
            d={about(a)}
            href={artifactHref(a.id)}
            right={
              <>
                {!currentServer() && <Open a={a} />}
                <button
                  type="button"
                  class="ib s"
                  aria-label={`Delete ${a.title}`}
                  onClick={() => (setDel(a), setSure(true))}
                >
                  <I n="trash" z={16} />
                </button>
              </>
            }
          />
        ))
      )}
      <Confirm
        open={sure}
        close={() => setSure(false)}
        t={`Delete ${del?.title ?? ""}?`}
        act="Delete"
        on={() => del && remove(del)}
      >
        Its link stops working. This cannot be undone.
      </Confirm>
    </Page>
  );
}
