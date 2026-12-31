import type { ComponentChildren } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { Btn, I, Pop, Row } from "../../kit/kit";
import { setSessionDir } from "../../lib/actions";
import { notifyError } from "../../lib/notify";
import { setPref, usePref } from "../../lib/prefs";
import { addProject, loadProjects, startDir, type ProjectList } from "../../lib/projects";
import { place, type Sess } from "../../lib/store";

const FolderPicker = lazy(() => import("../../components/folderpicker"));
const home = (dir: string) => dir.replace(/^\/(Users|home)\/[^/]+/, "~");

// Projects is the menu of a project chip: the saved ones, and a way to add another.
const Projects = ({
  list,
  at,
  choose,
  add,
  children,
}: {
  list: ProjectList | null;
  at: string;
  choose: (dir: string) => void;
  add: () => void;
  children?: ComponentChildren;
}) => (
  <>
    <h3>Project</h3>
    {(list?.projects ?? []).map((p) => (
      <Row
        key={p.dir}
        t={p.name}
        d={list?.default === p.dir ? "The default" : home(p.dir)}
        on={() => choose(p.dir)}
        cls={p.dir === at ? "cur" : ""}
        right={p.dir === at && <I n="check" z={16} />}
      />
    ))}
    <div class="foot">
      <button type="button" class="btn sm" onClick={add}>
        <I n="plus" z={15} />
        Add a folder
      </button>
      {children}
    </div>
  </>
);

/** WorksIn is the project a conversation with a bot works in. Choosing another one takes the conversation there. */
export function WorksIn({ s, host = "" }: { s: Sess; host?: string }) {
  const [list, setList] = useState<ProjectList | null>(null);
  const [open, setOpen] = useState(false);
  const [browse, setBrowse] = useState(false);
  const works = s.status === "working" || s.status === "needs_you";
  const fail = (e: unknown) => void notifyError("Could not change its project", e);
  const choose = (dir: string) => {
    setOpen(false);
    if (dir !== s.dir) setSessionDir(s.id, dir).catch(fail);
  };
  const flip = () => {
    if (!open) loadProjects().then(setList, fail);
    setOpen(!open);
  };
  return (
    <span class="an">
      <button
        type="button"
        class="ch pj"
        aria-label={`Works in ${place(s) || "no project"}`}
        title={works ? "It can change project when it finishes" : `Works in ${home(s.dir)}`}
        aria-expanded={open}
        disabled={works}
        onClick={flip}
      >
        <I n="folder" z={15} />
        <span class="cut">{place(s) || "Project"}</span>
        <I n="chev" z={13} />
      </button>
      <Pop open={open} close={() => setOpen(false)} at="start" w={300} cls="up">
        <Projects list={list} at={s.dir} choose={choose} add={() => (setOpen(false), setBrowse(true))} />
      </Pop>
      {browse && (
        <Suspense fallback={null}>
          <FolderPicker
            open={browse}
            host={host}
            start={s.dir.replace(/[\\/][^\\/]+$/, "") || "/"}
            onPick={async (d, _def, name) => choose((await addProject(d, false, name)).added ?? d)}
            onClose={() => setBrowse(false)}
          />
        </Suspense>
      )}
    </span>
  );
}

// useProject is the folder a new conversation works in: the page's current project, so the bar shows
// the same one. pick is its chip in a composer and sheet the folder dialog that add opens.
export function useProject(host: string) {
  const [list, setList] = useState<ProjectList | null>(null);
  const [error, setError] = useState("");
  const [open, setOpen] = useState(false);
  const [browse, setBrowse] = useState(false);
  const kept = usePref("dir", "");
  const dir = list ? startDir(list, kept) : "";
  const choose = (d: string) => (setOpen(false), d && setPref("dir", d));
  const fail = (e: unknown) => setError(String((e as Error)?.message ?? e));
  useEffect(() => void loadProjects().then(setList, fail), []);
  useEffect(() => void (dir && dir !== kept && setPref("dir", dir)), [dir, kept]);
  const save = async (d: string, def: boolean, name?: string) => {
    const l = await addProject(d, def || none, name); // the first one is what a chat app or an automation works in
    choose(l.added ?? d);
    setList(l);
  };
  const all = list?.projects ?? [];
  const name = [...all, ...(list?.known ?? [])].find((p) => p.dir === dir)?.name ?? "";
  const none = !!list && !all.length;
  const add = () => (setOpen(false), setBrowse(true));
  const pick = (
    <span class="an">
      <button
        type="button"
        class="ch pj"
        aria-label={name ? "Project " + name : "Add a project"}
        aria-expanded={none ? undefined : open}
        disabled={!list}
        onClick={() => (none ? add() : setOpen(!open))}
      >
        <I n="folder" z={15} />
        <span class="cut">{none ? "Add a project" : name || "Project"}</span>
        {!none && <I n="chev" z={13} />}
      </button>
      <Pop open={open} close={() => setOpen(false)} at="start" w={300} cls="up">
        <Projects list={list} at={dir} choose={choose} add={add}>
          {!!dir && list?.default !== dir && (
            <button
              type="button"
              class="btn sm g"
              onClick={() => (setOpen(false), void addProject(dir, true).then(setList, fail))}
            >
              Make {name} the default
            </button>
          )}
        </Projects>
      </Pop>
    </span>
  );
  const sheet = browse && (
    <Suspense fallback={null}>
      <FolderPicker
        open={browse}
        host={host}
        start={dir ? dir.replace(/[\\/][^\\/]+$/, "") || "/" : ""}
        onPick={save}
        onClose={() => setBrowse(false)}
      />
    </Suspense>
  );
  // The same projects as a list, to choose from without a composer.
  const rows = (
    <section data-step class="wel-list" aria-label="Projects">
      {all.map((p) => (
        <Row
          key={p.dir}
          lead={
            <span class="ic">
              <I n="folder" />
            </span>
          }
          t={p.name}
          d={home(p.dir)}
          on={() => choose(p.dir)}
          cls={p.dir === dir ? "cur" : ""}
          right={p.dir === dir && <I n="check" z={17} />}
        />
      ))}
      <div class="wel-more">
        <Btn s k="g" i="plus" on={add}>
          Add another
        </Btn>
      </div>
    </section>
  );
  return { dir, name, none, error, all, pick, rows, sheet, add };
}
