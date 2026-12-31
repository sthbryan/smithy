// The model picker, what a chip on the composer opens: the agents that are ready, search, the models of one
// by provider, and the effort when it takes one. A pick applies at once.
import type { ComponentChildren } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { Btn, Harness, I, Pop, Seg } from "../../kit/kit";
import { setSessionModel } from "../../lib/actions";
import type { BotInfo } from "../../lib/api.gen";
import { picked, type Run } from "../../lib/bots";
import { useLive } from "../../lib/live";
import { nameOf, useModelName } from "../../lib/modelname";
import { notifyError } from "../../lib/notify";
import { effortMax, effortOptions } from "../../lib/parity";
import { choice, loadModels, type ModelList, modelRows, type Ready } from "../../lib/setup";
import { agentName, type Sess, sessionModel } from "../../lib/store";
import "./modelmenu.css";
import { botTitle } from "../../kit/faces";

/** Agents is the row of agents to choose one from. */
export const Agents = ({ of, at, pick }: { of: Ready[]; at: string; pick: (r: Ready) => void }) => (
  <div class="ags" role="group" aria-label="Agent">
    {of.map((r) => {
      const name = agentName(r.name) + (r.kind === "api" ? ", by key" : "");
      return (
        <button
          type="button"
          key={r.name}
          title={name}
          aria-label={name}
          aria-pressed={r.name === at}
          onClick={() => pick(r)}
        >
          <Harness a={r.name} z={28} />
        </button>
      );
    })}
  </div>
);

// provider is a model's group, else what its id has before "/".
const provider = (id: string, group?: string) => group ?? (id.includes("/") ? id.slice(0, id.indexOf("/")) : "");
// A model called "OpenCode / Big Pickle" under its provider is only "Big Pickle".
const short = (label: string, p: string) => (p ? label.replace(/^[^/]+?\s*\/\s*(?=.)/, "") : label);
const DEFAULT = "default";

type P = {
  agent: string;
  kind?: "cli" | "api";
  model?: string; // none is chosen when it is missing
  efforts: string[];
  effort: string;
  onModel: (m: string) => void;
  onEffort: (e: string) => void;
};

/** ModelMenu is what a model chip opens. agents are the ones to choose from, over the models of the one chosen. */
export const ModelMenu = ({ agents = [], onAgent, ...p }: P & { agents?: Ready[]; onAgent?: (r: Ready) => void }) => (
  <div class="mdl">
    {agents.length > 1 && onAgent && <Agents of={agents} at={p.agent} pick={onAgent} />}
    <Models key={p.agent} {...p} />
  </div>
);

function Models({ agent, kind = "cli", model, efforts, effort, onModel, onEffort }: P) {
  const [list, setList] = useState<ModelList | null>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(true);
  const [q, setQ] = useState("");
  const [sel, setSel] = useState(-1);
  const box = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => void (matchMedia("(pointer: coarse)").matches || field.current?.focus({ preventScroll: true })), []);
  const fetch = (again: boolean) => {
    setBusy(true);
    setErr("");
    loadModels(agent, again)
      .then(
        (l) => (setList(l), setErr(l.error ?? "")),
        (e) => setErr(String(e.message ?? e)),
      )
      .finally(() => setBusy(false));
  };
  useEffect(() => fetch(false), []);
  // What the agent itself calls its default is the first row already.
  const rows = modelRows(list, q, kind).filter((r) => q || kind === "api" || r.id !== DEFAULT);
  const usual = list?.models?.find((m) => m.default && m.id !== DEFAULT);
  const at = sel < 0 ? (q ? 0 : rows.findIndex((r) => r.id === model)) : Math.min(sel, rows.length - 1);
  useEffect(() => box.current?.querySelector(".on")?.scrollIntoView({ block: "nearest" }), [at, rows.length]);
  return (
    <>
      <div class="mdl-h">
        <label class="srch">
          <I n="search" z={15} />
          <input
            placeholder={`Search ${agentName(agent)} models`}
            aria-label="Search a model"
            ref={field}
            value={q}
            spellcheck={false}
            autoComplete="off"
            onInput={(e) => (setQ(e.currentTarget.value), setSel(-1))}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                e.preventDefault();
                setSel(Math.max(0, Math.min(rows.length - 1, at + (e.key === "ArrowDown" ? 1 : -1))));
              } else if (e.key === "Enter" && rows[at]) {
                e.preventDefault();
                onModel(rows[at].id);
              }
            }}
          />
        </label>
        <Btn k="g" i="turn" load={busy} label="Ask the agent for its models again" on={() => fetch(true)} />
      </div>
      <div class={busy && !list ? "mdl-l fades wait" : "mdl-l fades"} role="listbox" aria-label="Models" ref={box}>
        {rows.map((r, i) => {
          const p = provider(r.id, r.group);
          return (
            <>
              {p && p !== provider(rows[i - 1]?.id ?? "", rows[i - 1]?.group) && <h3 role="presentation">{p}</h3>}
              <button
                type="button"
                class={i === at ? "opt on" : "opt"}
                role="option"
                aria-selected={r.id === model}
                title={r.id || r.hint}
                onClick={() => onModel(r.id)}
              >
                <b class="cut">{r.id ? short(r.label, p) : "Its default model"}</b>
                {!r.id && usual && <span class="t3 cut">{nameOf([usual], usual.id).replace(/^.*\/\s*/, "")}</span>}
                {r.id === model && <I n="check" z={15} />}
              </button>
            </>
          );
        })}
        {!rows.length && <p class="nil">{busy ? "Asking the agent" : "Write the name of a model"}</p>}
      </div>
      {err && <p class="mdl-e">{err}</p>}
      {!!efforts.length && (
        <div class="mdl-f">
          <h3>Effort</h3>
          <Seg
            v={effort || DEFAULT}
            of={efforts.map((e) => e || DEFAULT)}
            set={(e) => onEffort(e === DEFAULT ? "" : e)}
          />
        </div>
      )}
    </>
  );
}

/** RunChip is an agent with its model and effort, and the menu to pick others. Without at once, another agent
 * changes nothing until you pick its model. */
export function RunChip({
  at: { agent, model, effort },
  ran,
  save,
  now,
  note,
  open,
  setOpen,
}: {
  at: Run;
  // ran is the model the agent said it runs, shown when you picked none.
  ran?: string;
  save: (r: Run) => void;
  now?: boolean;
  note?: (look: string) => ComponentChildren;
  open: boolean;
  setOpen: (o: boolean) => void;
}) {
  const { setup } = useLive();
  const ready = setup?.agents.filter((a) => a.ready) ?? [];
  // An agent by key has its model in its name: api:<provider>/<model>.
  const own = (a: string) => a.replace(/^acp:/, "").replace(/^(api:[^/]+)\/.*$/, "$1");
  const here = own(agent);
  // Looking at the models of another agent changes nothing yet.
  const [look, setLook] = useState("");
  useEffect(() => setLook(""), [open]);
  const at = look || here;
  const row = ready.find((r) => r.name === at);
  const kind = at.startsWith("api:") ? "api" : "cli";
  const efforts = effortOptions(at);
  const id = sessionModel(agent, model);
  const name = useModelName(here, id || ran || "", !!(id || ran));
  const put = (a: string, m: string, e: string) =>
    save({ agent: a, model: m, effort: effortOptions(own(a)).length ? e : "" });
  const pick = (m: string) => {
    const c = kind === "api" ? choice(row ?? { name: at, kind, ready: true, detail: "" }, m) : null;
    if (kind === "api" && !c) return;
    put(c?.agent ?? (look ? at : agent), c ? "" : m, effort);
    setOpen(false);
  };
  // One by key needs a model first.
  const turn = (r: Ready) => {
    if (r.name === here) setLook("");
    else if (now && r.kind !== "api") (setLook(""), put(r.name, "", effort));
    else setLook(r.name);
  };
  return (
    <span class="an">
      <button
        type="button"
        class="ch mdl-c"
        aria-haspopup="dialog"
        aria-expanded={open}
        title={`${agentName(agent)}: agent, model and effort`}
        onClick={() => setOpen(!open)}
      >
        <Harness a={agent} z={20} />
        <span class="cut">{name || agentName(agent)}</span>
        {effort && <span class="t3">{effort}</span>}
        <I n="chev" z={13} />
      </button>
      <Pop open={open} close={() => setOpen(false)} at="start" w={330} cls="up">
        <ModelMenu
          agents={ready}
          onAgent={turn}
          agent={at}
          kind={kind}
          model={look ? undefined : id}
          efforts={look || kind === "api" ? [] : efforts}
          effort={effort}
          onModel={pick}
          onEffort={(e) => put(agent, model, e)}
        />
        {note?.(look)}
      </Pop>
    </span>
  );
}

/** BotRun is what a bot starts its next conversation with, before the first message to it: the pick holds for that
 * one (lib/bots, picked). */
export function BotRun({ b, open, setOpen }: { b: BotInfo; open: boolean; setOpen: (o: boolean) => void }) {
  const [at, setAt] = useState<Run>(picked[b.name] ?? { model: "", effort: "", ...b.uses });
  if (!at.agent) return null;
  return (
    <RunChip
      now
      at={at}
      save={(r) => (setAt(r), void (picked[b.name] = r))}
      open={open}
      setOpen={setOpen}
      note={(look) => (
        <p class="mdl-n">
          {look ? (
            `Pick a model for ${agentName(look)}.`
          ) : (
            <>
              For this conversation. To change it for good, <a href={"#/newbot/" + b.name}>edit {botTitle(b.name)}</a>.
            </>
          )}
        </p>
      )}
    />
  );
}

/** ModelChip is what an open conversation runs on: its agent, model and effort. Another agent goes on with
 * what was said so far. */
export function ModelChip({
  s,
  onTop,
  ...p
}: {
  s: Sess;
  ran?: string;
  open: boolean;
  setOpen: (o: boolean) => void;
  onTop?: () => void;
}) {
  const [was, setWas] = useState<Run>();
  // The pick shows at once; the session's own event then says the same.
  useEffect(() => setWas(undefined), [s.agent, s.model, s.effort]);
  const save = (r: Run) => {
    setWas(r);
    setSessionModel(s.id, r.model, r.effort, r.agent === s.agent ? "" : r.agent).then(
      () => r.effort && r.effort === effortMax() && r.effort !== s.effort && onTop?.(),
      (x) => (setWas(undefined), void notifyError("Could not change what it runs on", x)),
    );
  };
  return (
    <RunChip
      {...p}
      at={was ?? { agent: s.agent, model: s.model ?? "", effort: s.effort ?? "" }}
      save={save}
      note={(look) => look && <p class="mdl-n">Pick a model and {agentName(look)} goes on with this conversation.</p>}
    />
  );
}
