// What this conversation is about and what it made: its artifacts, the pull requests and tasks, what you or its
// agent attached, and the sessions it comes from or goes on in.
import type { ComponentChildren } from "preact";
import { useEffect, useState } from "preact/hooks";
import { Badge, Btn, Dialog, Empty, Grp, type Icon, Row } from "../../kit/kit";
import { type Artifact, artifactHref, cameFrom, loadArtifacts } from "../../lib/artifacts";
import { safeHref } from "../../lib/href";
import { openFiles } from "../../lib/jump";
import { attach, detach, issueHint, linkCount, type Links as L, loadLinks, prHint, prTone } from "../../lib/links";
import { sentence } from "../../lib/ledger";
import { fails, notifyUndo, why } from "../../lib/notify";
import { href } from "../../lib/router";
import { ago, agentName, type Sess, type Store } from "../../lib/store";
import { Pic } from "./about";

export function Links({ store, s }: { store: Store; s: Sess }) {
  const pushed = store.links?.[s.id];
  const [got, set] = useState<L>();
  const [err, setErr] = useState("");
  const [adds, setAdds] = useState(false);
  useEffect(() => {
    if (!pushed) loadLinks(s.id).then(set, (e) => setErr(String((e as Error).message ?? e)));
  }, []);
  const l = pushed ?? got;
  const at = (id?: string) => (id ? store.sessions[id] : undefined);
  const kin: [Sess | undefined, string, "up" | "fork" | "fwd"][] = [
    [at(s.parent), "It called this one", "up"],
    [at(s.fork_of), "This one is a copy of it", "fork"],
    [at(s.cut_from), "This one continued from it", "up"],
    ...Object.values(store.sessions)
      .filter((x) => x.fork_of === s.id)
      .map((x) => [x, "A copy of this one", "fork"] as [Sess, string, "fork"]),
    [at(s.cut_to), "It continues there", "fwd"],
  ];
  const family = kin.filter((x) => x[0]);
  const none = l && !linkCount(l);
  const linked = l && linkCount(l) > (l.artifacts?.length ?? 0);
  const drop = (ref: string, title: string) =>
    void detach(s.id, ref).then((x) => {
      set(x);
      void notifyUndo("Taken off this conversation", () => void attach(s.id, ref, title).then(set, fails("Could not")));
    }, fails("Could not take it off"));
  const off = (ref: string, name: string, title = "") => (
    <Btn s k="g" i="x" label={`Take ${name} off this conversation`} on={() => drop(ref, title)} />
  );
  const add = (
    <Btn s k="g" i="plus" on={() => setAdds(true)}>
      Attach
    </Btn>
  );
  // The first part has the button; with nothing linked it is in the empty state.
  const head = (first: boolean) => (first ? add : undefined);
  return (
    <>
      {none && (
        <Empty
          i="link"
          t="Nothing linked yet"
          d="Artifacts made here, and the tasks and pull requests a message names, show here. You can also attach a link or a file."
        >
          <Btn i="plus" on={() => setAdds(true)}>
            Attach
          </Btn>
        </Empty>
      )}
      {(err || l?.error) && <p class="nil">Could not read the links: {err || l?.error}</p>}
      {!!l?.artifacts?.length && (
        <Grp t="Artifacts" r={head(true)}>
          {l.artifacts.map((a) => (
            <Row
              key={a.id}
              lead={<Pic n="panel" />}
              t={a.title}
              href={artifactHref(a.id)}
              on={() => (cameFrom.hash = location.hash)}
              right={off(a.ref, a.title, a.title)}
            />
          ))}
        </Grp>
      )}
      {l && linked && (
        <Grp t="Linked" r={head(!l.artifacts?.length)}>
          {l.prs?.map((p) => (
            <Row
              key={p.url}
              lead={<Pic n="merge" />}
              t={`${p.number} ${p.title}`}
              d={prHint(p)}
              href={safeHref(p.url)}
              right={
                <>
                  <Badge k={{ done: "ok", fail: "fail", run: "" }[prTone(p)] as "ok"}>
                    {p.checks || p.state.toLowerCase()}
                  </Badge>
                  {off(p.url, "pull request " + p.number)}
                </>
              }
            />
          ))}
          {l.issues?.map((i) => (
            <Row
              key={i.url}
              lead={<Pic n="list" />}
              t={`${i.id} ${i.title}`}
              d={issueHint(i)}
              href={safeHref(i.url)}
              right={off(i.url || i.id, i.id)}
            />
          ))}
          {l.urls?.map((u) => (
            <Row
              key={u.url}
              lead={<Pic n={u.kind === "repo" ? "code" : "link"} />}
              t={u.title}
              d={u.kind === "repo" ? "Repository" : u.host}
              href={safeHref(u.url)}
              right={off(u.url, u.title, u.title)}
            />
          ))}
          {l.files?.map((f) => (
            <Row
              key={f.path}
              lead={<Pic n="file" />}
              t={f.title}
              d={f.path}
              on={() => openFiles(s.id, f.path)}
              right={off(f.ref, f.title, f.title)}
            />
          ))}
        </Grp>
      )}
      {!!family.length && (
        <Grp t="Family">
          {family.map(([x, what, i]) => (
            <Row
              key={what + x!.id}
              lead={<Pic n={i} />}
              t={x!.title}
              d={`${what}, ${agentName(x!.agent)}`}
              href={href({ name: "session", id: x!.id })}
            />
          ))}
        </Grp>
      )}
      <Attach open={adds} close={() => setAdds(false)} id={s.id} has={l} done={set} />
    </>
  );
}

const MOST = 5;
type Adds = { open: boolean; close: () => void; id: string; has?: L; done: (l: L) => void };
/** Attach is the window to attach something: what you write, or one of the last artifacts. */
function Attach({ open, close, id, has, done }: Adds) {
  const [ref, setRef] = useState("");
  const [title, setTitle] = useState("");
  const [bad, setBad] = useState("");
  const [busy, setBusy] = useState(false);
  const [arts, setArts] = useState<Artifact[]>([]);
  useEffect(() => {
    if (!open) return;
    setRef("");
    setTitle("");
    setBad("");
    loadArtifacts().then(
      (l) => setArts(l.on ? l.artifacts : []),
      () => {},
    );
  }, [open]);
  const put = (what: string, name: string) => {
    if (!what.trim() || busy) return;
    setBusy(true);
    setBad("");
    attach(id, what.trim(), name.trim())
      .then(
        (l) => (done(l), close()),
        (e) => setBad(sentence(why(e))),
      )
      .finally(() => setBusy(false));
  };
  const free = arts.filter((a) => !has?.artifacts?.some((x) => x.id === a.id)).slice(0, MOST);
  return (
    <Dialog
      open={open}
      close={close}
      t="Attach to this conversation"
      foot={
        <Btn k="p" i="check" off={!ref.trim()} load={busy} on={() => put(ref, title)}>
          Attach
        </Btn>
      }
    >
      <form onSubmit={(e) => (e.preventDefault(), put(ref, title))} class="bs-add">
        <label class={"lab" + (bad ? " bad" : "")}>
          Link or file
          <input
            class="inp"
            autocomplete="off"
            autocapitalize="off"
            spellcheck={false}
            placeholder="https://github.com/acme/app or docs/plan.md"
            value={ref}
            aria-invalid={!!bad}
            onInput={(e) => (setRef(e.currentTarget.value), setBad(""))}
          />
          <small role={bad ? "alert" : undefined}>
            {bad || "A page, a pull request, a repository, or the path of a file in this conversation's folder."}
          </small>
        </label>
        <label class="lab">
          Title, if you want another one
          <input class="inp" maxLength={120} value={title} onInput={(e) => setTitle(e.currentTarget.value)} />
        </label>
        <button type="submit" hidden />
      </form>
      {free.length > 0 && (
        <Grp t="Or an artifact">
          {free.map((a) => (
            <Row key={a.id} lead={<Pic n="panel" />} t={a.title} d={ago(a.updated)} on={() => put(a.id, title)} />
          ))}
        </Grp>
      )}
    </Dialog>
  );
}
