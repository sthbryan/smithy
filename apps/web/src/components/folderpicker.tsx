import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Btn, Check, Dialog, I, Row, Search } from "../kit/kit";
import { listDirs, takenBy, type DirList } from "../lib/projects";
import { Loading } from "./loading";
import "./folderpicker.css";

// FolderPicker browses the daemon machine's folders (GET /v1/fs) and hands back the one chosen,
// so nobody types a path from memory, or where to make a new one and its name. The home folder and
// those above it are only passed through: they hold far more than a project.
export default function FolderPicker({
  open,
  host,
  start,
  onPick,
  onClose,
}: {
  open: boolean;
  host: string;
  start?: string;
  onPick: (dir: string, def: boolean, name?: string) => Promise<unknown>;
  onClose: () => void;
}) {
  const [list, setList] = useState<DirList | null>(null);
  const [listErr, setListErr] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [def, setDef] = useState(false);
  const [q, setQ] = useState("");
  const [making, setMaking] = useState(false);
  const [fresh, setFresh] = useState(""); // the new folder's name
  const [taken, setTaken] = useState(""); // the folder that already has it
  const field = useRef<HTMLInputElement>(null);
  const maker = useRef<HTMLSpanElement>(null);

  const go = (dir = "") => {
    setErr("");
    setListErr("");
    setQ("");
    listDirs(dir)
      .then(setList)
      .catch((e) => setListErr(String(e.message ?? e)));
  };
  useEffect(() => {
    if (!open) return;
    setDef(false);
    make(false);
    go(start ?? "");
  }, [open]);
  const make = (on: boolean) => (setMaking(on), setFresh(""), setTaken(""), setErr(""));
  const was = useRef(false);
  // At once: what is typed right after the click is the name.
  useLayoutEffect(() => {
    if (making) field.current?.focus();
    else if (was.current) maker.current?.querySelector("button")?.focus();
    was.current = making;
  }, [making]);

  const pick = async (dir: string, name?: string) => {
    if (busy) return;
    setBusy(true);
    setErr("");
    try {
      await onPick(dir, def, name);
      onClose();
    } catch (e) {
      setErr(String((e as Error)?.message ?? e));
      setTaken(takenBy(e));
    }
    setBusy(false);
  };
  // What the window's one button does: make the folder, or open the one that has its name.
  const done = () => {
    if (taken) {
      make(false);
      go(taken);
    } else if (list && fresh.trim()) void pick(list.dir, fresh.trim());
  };
  const name = list ? (list.dir.split(/[\\/]/).filter(Boolean).pop() ?? list.dir) : "folder";
  const sep = list?.dir.includes("\\") ? "\\" : "/";
  const under = (d: string) => list!.dir.replace(/[\\/]+$/, "") + sep + d;
  const shown = (list?.dirs ?? []).filter((d) => d.toLowerCase().includes(q.trim().toLowerCase()));
  // Arrows walk the folders, Enter opens one, Backspace in an empty filter goes up.
  const keys = (e: KeyboardEvent) => {
    const box = e.currentTarget as HTMLElement;
    const rows = [...box.querySelectorAll<HTMLElement>(".fp-list button.tx")];
    const at = rows.indexOf(document.activeElement as HTMLElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const to = e.key === "ArrowDown" ? at + 1 : at - 1;
      if (to < 0) box.querySelector<HTMLElement>("input")?.focus();
      else rows[Math.min(to, rows.length - 1)]?.focus();
    } else if (e.key === "Enter" && at < 0 && (e.target as Element).matches("input") && shown[0]) {
      e.preventDefault();
      go(under(shown[0]));
    } else if (e.key === "Backspace" && !q && list?.parent) {
      e.preventDefault();
      go(list.parent);
    }
  };

  const wrong = err && (
    <p class="fp-err" role="alert">
      {err}
    </p>
  );

  return (
    <Dialog
      open={open}
      close={onClose}
      t="Add a project"
      w={520}
      foot={
        <>
          {(making ? !taken : list && !list.wide) && (
            <span class="fp-def">
              <Check on={def} set={() => setDef(!def)}>
                Make it the default
              </Check>
            </span>
          )}
          <Btn k="g" on={making ? () => make(false) : onClose}>
            {making ? "Back" : "Cancel"}
          </Btn>
          {making ? (
            <Btn k="p" i={taken ? "folder" : "plus"} load={busy} off={!fresh.trim()} on={done}>
              {taken ? "Open it" : "Make and add"}
            </Btn>
          ) : (
            list &&
            !list.wide && (
              <Btn k="p" i="plus" load={busy} on={() => void pick(list.dir)}>
                <span class="cut">Add {name}</span>
              </Btn>
            )
          )}
        </>
      }
    >
      {open && making && list && (
        <div class="fp">
          <label class="fp-new">
            Name of the new folder
            <input
              ref={field}
              class="inp"
              maxLength={60}
              autocomplete="off"
              value={fresh}
              aria-describedby="fp-in"
              onInput={(e) => (setFresh(e.currentTarget.value), setTaken(""), setErr(""))}
              onKeyDown={(e) => {
                if (e.key !== "Enter" || e.isComposing) return;
                e.preventDefault();
                done();
              }}
            />
          </label>
          <span class="t3 s13 fp-path" id="fp-in">
            It is made in {list.dir}
            {host && ` on ${host}`}
          </span>
          {wrong}
        </div>
      )}
      {open && !making && (
        <div class="fp" onKeyDown={keys}>
          <div class="fp-at">
            <button
              type="button"
              class="ib s"
              aria-label="Up one folder"
              title="Up one folder"
              disabled={!list?.parent}
              onClick={() => go(list!.parent)}
            >
              <I n="up" z={16} />
            </button>
            <span class="t3 s13 fp-path">
              {list?.dir ?? ""}
              {host && ` on ${host}`}
            </span>
            <span class="fp-make" ref={maker}>
              <Btn s k="g" i="plus" off={!list} on={() => make(true)}>
                New folder
              </Btn>
            </span>
          </div>
          {list?.wide && <p class="fp-wide">Open the folder of your project, or make a new one.</p>}
          <Search v={q} set={setQ} label="Filter folders" />
          <div class="fp-list">
            {!list && !listErr && <Loading page={false} label="Reading folders" />}
            {listErr && <p class="nil">{listErr}</p>}
            {shown.map((d) => (
              <Row key={d} lead={<I n="folder" />} t={d} on={() => go(under(d))} right={<I n="chev" z={14} />} />
            ))}
            {list && !shown.length && !listErr && (
              <p class="nil">{list.dirs.length ? "No folder matches." : "No folders here."}</p>
            )}
          </div>
          {wrong}
        </div>
      )}
    </Dialog>
  );
}
