// Artifacts: the pages agents made for you, each shown small. One of them open is openartifact.tsx.
import { useEffect, useRef, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Confirm } from "../components/pick";
import { Btn, Empty, I, type Icon, Menu, Page } from "../kit/kit";
import { setSetting } from "../lib/actions";
import {
  type Artifact,
  artifactAt,
  artifactHref,
  type ArtifactList,
  ARTIFACTS_HREF,
  cameFrom,
  loadArtifacts,
  madeBy,
  pageUrl,
  removeArtifact,
} from "../lib/artifacts";
import { currentServer } from "../lib/auth";
import { draftOf, writeIn } from "../lib/chatstate";
import { copyText } from "../lib/copy";
import { openExternal } from "../lib/href";
import { fails, tell } from "../lib/notify";
import { turn } from "../lib/previews";
import { go } from "../lib/router";
import { ago } from "../lib/store";
import { OpenArtifact } from "./openartifact";
import { useLoad, Wait } from "./reachparts";
import "./artifacts.css";

// How often an open page asks for news: an agent that publishes again shows without a reload.
const EVERY = 4000;
// How far from the screen a preview is loaded, and how long it stays there first: one you scroll past never is.
const NEAR = "120px 0px";
const REST = 120;

/** Preview is the page itself, small, and only while it is near the screen. It is a picture to you: its sandbox has
 * less than the open page's (no windows, forms or downloads), and scripts because many pages draw with one. */
function Preview({ a }: { a: Artifact }) {
  const box = useRef<HTMLDivElement>(null);
  const [near, setNear] = useState(false);
  const [at, setAt] = useState<"" | "load" | "on" | "none">("");
  const loaded = useRef(() => {});
  useEffect(() => {
    const e = box.current!;
    let t: ReturnType<typeof setTimeout>;
    const o = new IntersectionObserver(
      (es) => {
        clearTimeout(t);
        if (es[es.length - 1].isIntersecting) t = setTimeout(() => setNear(true), REST);
        else setNear(false);
      },
      { root: e.closest(".scroll"), rootMargin: NEAR },
    );
    o.observe(e);
    return () => (clearTimeout(t), o.disconnect());
  }, []);
  useEffect(() => {
    if (!near || currentServer()) return;
    const done = (loaded.current = turn(`${a.id}@${a.updated}`, (on) => setAt(on ? "load" : "none")));
    return () => (done(), setAt(""));
  }, [near, a.updated]);
  return (
    <div class="art-p" ref={box} inert aria-hidden="true">
      {currentServer() || at === "none" ? (
        <I n="panel" z={26} />
      ) : (
        at && (
          <iframe
            key={a.updated}
            class={at}
            title=""
            tabIndex={-1}
            src={pageUrl(a)}
            sandbox="allow-scripts"
            onLoad={() => (setAt("on"), loaded.current())}
          />
        )
      )}
    </div>
  );
}

const Card = ({ a, del }: { a: Artifact; del: () => void }) => (
  <li class="art-i">
    <Preview a={a} />
    <a class="tx" href={artifactHref(a.id)}>
      <b title={a.title}>{a.title}</b>
      <span class="d cut">
        {madeBy(a) || "Command line"}, {ago(a.updated)}
      </span>
    </a>
    <Menu label={`More for ${a.title}`} of={menuOf(a, del)} />
  </li>
);

/** menuOf is what can be done with an artifact, in the list and in its page. A page is only served where it is kept. */
const menuOf = (a: Artifact, del: () => void): [Icon, string, () => void, boolean?][] => [
  ...(currentServer()
    ? []
    : ([
        ["out", "Open in the browser", () => openExternal(pageUrl(a))],
        ["copy", "Copy the link", () => copyText(pageUrl(a))],
      ] as [Icon, string, () => void][])),
  ["trash", "Delete", del, true],
];

// What was read last, so that going in and out of a page does not start empty.
let last: ArtifactList | undefined;

export default function Artifacts() {
  const id = artifactAt(useHashLocation()[0]);
  const { data = last, set, err, again } = useLoad<ArtifactList>(loadArtifacts);
  const [del, setDel] = useState<Artifact>();
  const [sure, setSure] = useState(false);
  useEffect(() => {
    const t = setInterval(() => document.visibilityState === "visible" && void again(), EVERY);
    return () => clearInterval(t);
  }, []);
  // A card that is deleted goes with the button that had the focus.
  useEffect(() => {
    if (document.activeElement?.matches("body, dialog:not([open]) *"))
      document.querySelector<HTMLElement>(".page h1")?.focus({ preventScroll: true });
  }, [data?.artifacts.length]);
  if (!id) cameFrom.hash = "";
  last = data;
  const up = id ? cameFrom.hash || ARTIFACTS_HREF : undefined;
  if (!data)
    return (
      <Page t={id ? "Artifact" : "Artifacts"} up={up}>
        {err || id ? (
          <Wait what={id ? "the artifact" : "the artifacts"} err={err} again={again} />
        ) : (
          <ul class="art-g" role="status" aria-label="Loading the artifacts">
            {[0, 1, 2, 3].map((n) => (
              <li class="art-i" key={n}>
                <div class="art-p" />
                <span class="sk1">
                  <i />
                  <i />
                </span>
              </li>
            ))}
          </ul>
        )}
      </Page>
    );
  const flip = (on: boolean) => {
    set({ ...data, on });
    void setSetting("artifacts.enabled", String(on))
      .then(() => tell({ k: "ok", t: `Artifacts are ${on ? "on" : "off"}` }))
      .catch(fails(`Could not turn artifacts ${on ? "on" : "off"}`))
      .finally(again);
  };
  const remove = (a: Artifact) => {
    set({ ...data, artifacts: data.artifacts.filter((x) => x.id !== a.id) });
    if (id) location.hash = up!;
    void removeArtifact(a.id)
      .catch(fails(`Could not delete ${a.title}`))
      .finally(again);
  };
  // What you had typed there stays.
  const one = () => {
    writeIn("home", draftOf("home").text || "Make an artifact: ");
    go({ name: "new" });
  };
  const ask = (a: Artifact) => () => (setDel(a), setSure(true));
  const confirm = (
    <Confirm
      open={sure}
      close={() => setSure(false)}
      t={`Delete ${del?.title ?? ""}?`}
      act="Delete"
      on={() => del && remove(del)}
    >
      Its link stops working. This cannot be undone.
    </Confirm>
  );
  if (id) {
    const a = data.artifacts.find((x) => x.id === id);
    return (
      <>
        <OpenArtifact key={id} a={a} on={data.on} up={up!} menu={a && menuOf(a, ask(a))} />
        {confirm}
      </>
    );
  }
  return (
    <Page
      t="Artifacts"
      tools={
        // Off, the page itself says so and has the button.
        data.on && <Menu label="More" of={[["off", "Turn artifacts off", () => flip(false)]]} />
      }
    >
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
          {data.on ? (
            <Btn k="p" i="chat" on={one}>
              Ask for one
            </Btn>
          ) : (
            <Btn k="p" on={() => flip(true)}>
              Turn on
            </Btn>
          )}
        </Empty>
      ) : (
        <ul class="art-g">
          {data.artifacts.map((a) => (
            <Card key={a.id} a={a} del={ask(a)} />
          ))}
        </ul>
      )}
      {confirm}
    </Page>
  );
}
