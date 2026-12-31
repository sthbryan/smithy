// A new group (#/newgroup), or the name and the bots of one there is (#/newgroup/<id>).
import { useState } from "preact/hooks";
import { navigate, useHashLocation } from "wouter-preact/use-hash-location";
import { Loading } from "../components/loading";
import { useProject } from "../features/chat/projectpick";
import { botTitle } from "../kit/faces";
import { Check, Empty, Face, Faces, I, Page } from "../kit/kit";
import { useBots } from "../lib/bots";
import { MAX, MIN, saveGroup, startGroup, who } from "../lib/group";
import { arrived, useLive } from "../lib/live";
import { href } from "../lib/router";
import { names } from "../lib/round";
import type { Sess } from "../lib/store";
import "./newgroup.css";

export default function NewGroup() {
  const loc = useHashLocation()[0];
  const id = decodeURIComponent(loc.split("?")[0].split("/")[2] ?? "");
  const { store, synced } = useLive();
  const { list, error } = useBots();
  const g = store.sessions[id];
  const from = new URLSearchParams(loc.split("?")[1] ?? "").get("bots");
  if (list && (!id || g?.bots)) return <Form key={id} g={g} from={from?.split(",") ?? []} />;
  return (
    <Page t={id ? "Name and bots" : "New group"} up="#/bots">
      {error && !list ? (
        <Empty i="warn" t="Could not read the bots" d={error} />
      ) : !list || !synced ? (
        <Loading page={false} label="Reading the bots" />
      ) : (
        <Empty i="users" t="This group is not here" d="It was removed, or it is on another machine." />
      )}
    </Page>
  );
}

function Form({ g, from }: { g?: Sess; from: string[] }) {
  const live = useLive();
  const all = (useBots().list?.bots ?? []).filter((b) => b.state !== "off" || g?.bots?.includes(b.name));
  const project = useProject(live.host);
  const [title, setTitle] = useState(g?.title ?? "");
  const [bots, setBots] = useState(() => g?.bots ?? from.filter((n) => all.some((b) => b.name === n)));
  const [busy, setBusy] = useState(false);
  const [bad, setBad] = useState("");
  const full = bots.length >= MAX;
  const flip = (n: string) => setBots(bots.includes(n) ? bots.filter((x) => x !== n) : full ? bots : [...bots, n]);
  const same = !!g && title.trim() === g.title && bots.join() === g.bots?.join();
  const need = bots.length < MIN ? "Choose two bots or more." : !g && !project.dir ? "Add a project first." : "";
  // The name it gets when you give it none.
  const own = names(bots.map((b) => botTitle(b)));
  const save = async () => {
    if (busy || need || same) return;
    setBusy(true);
    setBad("");
    try {
      const s = g
        ? await saveGroup(g.id, { title: title.trim(), bots })
        : await startGroup({ title: title.trim() || own, bots, dir: project.dir });
      await arrived(s.id);
      navigate(href({ name: "session", id: s.id }).slice(1));
    } catch (e) {
      setBad(String((e as Error)?.message ?? e));
      setBusy(false);
    }
  };
  return (
    <Page t={g ? "Name and bots" : "New group"} up={g ? href({ name: "session", id: g.id }) : "#/bots"}>
      <form class="nb" onSubmit={(e) => (e.preventDefault(), void save())}>
        <span class="big newgroup-big">{bots.length ? <Faces l={bots} z={112} /> : <I n="users" z={44} />}</span>
        <label>
          Name
          <input
            value={title}
            maxLength={80}
            autoComplete="off"
            placeholder={g ? g.title : own || "Release"}
            onInput={(e) => setTitle(e.currentTarget.value)}
          />
        </label>
        <div class="fld" role="group" aria-label="Bots">
          Bots
          <div class="newgroup-of">
            {all.map((b) => (
              <Check key={b.name} on={bots.includes(b.name)} set={() => flip(b.name)}>
                <Face n={b.name} z={34} />
                <span class="tx">
                  <b class="cut">{botTitle(b.name)}</b>
                  <span class="d cut">{b.about}</span>
                </span>
              </Check>
            ))}
          </div>
          {full && <p class="newgroup-hint">A group has {MAX} bots at most.</p>}
        </div>
        {!g && (
          <div class="fld newgroup-in">
            Works in
            {project.pick}
          </div>
        )}
        {(bad || project.error) && (
          <p class="newgroup-bad" role="alert">
            {bad || "Could not read the projects: " + project.error}
          </p>
        )}
        <button type="submit" class={`btn p ${busy ? "load" : ""}`} disabled={!!need || same || busy} aria-busy={busy}>
          {busy ? <i class="spin" /> : <I n={g ? "check" : "users"} z={17} />}
          {g ? "Save" : "Create group"}
        </button>
        <p class="newgroup-hint newgroup-end">
          {need ||
            (g
              ? "One that joins reads what was said before. One that leaves stops its work here."
              : "One chat with all of them. Each keeps its own model, instructions and permissions, and its own chat with you.")}
        </p>
      </form>
      {project.sheet}
    </Page>
  );
}
