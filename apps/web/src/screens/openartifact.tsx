// One artifact, open: where it comes from, a way to ask for a change, and the page. A page is code an agent wrote, so
// it runs in a sandboxed frame with an origin of its own (ADR 0028).
import { useState } from "preact/hooks";
import { Confirm } from "../components/pick";
import { Btn, Empty, type Icon, Menu, Page, Seg } from "../kit/kit";
import { type Artifact, askText, madeBy, pageUrl } from "../lib/artifacts";
import { currentServer } from "../lib/auth";
import { newTopic, talkTitle, useBots } from "../lib/bots";
import { draftOf, writeIn } from "../lib/chatstate";
import { setPref } from "../lib/prefs";
import { loadProjects, startDir } from "../lib/projects";
import { go, href } from "../lib/router";
import { projectName } from "../lib/scope";
import { ago } from "../lib/store";

const SANDBOX = "allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox";
// A title that would be cut beside the buttons of a phone gets a line of its own there.
const LONG = 16;

function From({ a }: { a: Artifact }) {
  const who = madeBy(a);
  return (
    <p class={a.title.length > LONG ? "art-by long" : "art-by"}>
      {who ? `Made by ${who}` : "Added from the command line"}
      {a.from ? (
        <>
          {" in "}
          <a href={href({ name: "session", id: a.from.id })}>{talkTitle(a.from) || "New session"}</a>
          {a.from.archived && " (archived)"}
        </>
      ) : (
        a.folder && ` in ${projectName(a.folder)}`
      )}
      , <span>changed {ago(a.updated)}</span>
      {a.session && !a.from && ". Its conversation was deleted"}
    </p>
  );
}

export function OpenArtifact({
  a,
  on,
  up,
  menu,
}: {
  a?: Artifact;
  on: boolean;
  up: string;
  menu?: [Icon, string, () => void, boolean?][];
}) {
  const [size, setSize] = useState("Wide");
  const [none, setNone] = useState(false);
  const { list } = useBots();
  if (!a || !on)
    return (
      <Page t="Artifact" up={up}>
        <Empty
          i="panel"
          t={a ? "Artifacts are off" : "This artifact is gone"}
          d={a ? "Turn them on to see it again." : "It was deleted, or it is on another machine."}
        />
      </Page>
    );
  const away = currentServer();
  const to = a.from && !a.from.archived ? a.from.id : "";
  const ask = () => {
    if (!to) return setNone(true);
    writeIn(to, askText(draftOf(to).text, a.title));
    go({ name: "session", id: to });
  };
  // A new one is with the bot that made it, or with an agent on its project, when they are still there.
  const anew = async () => {
    writeIn("home", askText(draftOf("home").text, a.title, pageUrl(a)));
    const l = a.folder ? await loadProjects().catch(() => null) : null;
    if (l && startDir(l, a.folder!) === a.folder) setPref("dir", a.folder!);
    if (a.bot && list?.bots.some((b) => b.name === a.bot && b.state !== "off")) location.hash = "#" + newTopic(a.bot);
    else (setPref("to", "code"), go({ name: "new" }));
  };
  return (
    <Page
      t={<span title={a.title}>{a.title}</span>}
      up={up}
      tools={
        <>
          {!away && <Seg v={size} of={["Wide", "Phone"]} set={setSize} label="Width of the page" />}
          {(to || !away) && (
            <Btn i="chat" label="Ask for a change" on={ask}>
              <span class="art-wide">Ask for a change</span>
              <span class="art-short">Change</span>
            </Btn>
          )}
          {menu && <Menu of={menu} />}
        </>
      }
    >
      <From a={a} />
      {away ? (
        <Empty i="panel" t="It is on another machine" d={`Open Smithy on ${away} to see it.`} />
      ) : (
        <iframe
          class={size === "Phone" ? "art thin" : "art"}
          key={a.updated}
          title={a.title}
          src={pageUrl(a)}
          sandbox={SANDBOX}
        />
      )}
      <Confirm
        open={none}
        close={() => setNone(false)}
        t={
          a.from
            ? "Its conversation is archived"
            : a.session
              ? "Its conversation was deleted"
              : "It has no conversation here"
        }
        act="New conversation"
        k="p"
        i="chat"
        on={() => void anew()}
      >
        Ask for the change in a new one. It opens with the link of this page written, and nothing is sent until you do.
      </Confirm>
    </Page>
  );
}
