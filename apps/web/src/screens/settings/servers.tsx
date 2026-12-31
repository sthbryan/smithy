// Servers, the TUI's /servers: the machines this device talks to (switch, add by join string,
// address or Tailscale peer, rename, make default, remove, browse) and the desktop app's local daemon.
import { useEffect, useState } from "preact/hooks";
import { statusLine, type ServerRow, useServers } from "../../components/servers";
import { Badge, Box, Btn, Drop, Fold, Harness, I, Menu, Row, Switch } from "../../kit/kit";
import { authHeaders, currentServer, getTarget, pickServer } from "../../lib/auth";
import { getJSON } from "../../lib/client";
import { unreachable } from "../../lib/loaderr";
import type { ProjectList } from "../../lib/projects";
import {
  connectingLabel,
  desktopLocal,
  joinServer,
  listPeers,
  type LocalState,
  makeDefault,
  needsCode,
  type Peer,
  removeServer,
  renameServer,
  searchFailed,
  sortServers,
  transportOf,
} from "../../lib/servers";
import type { Sess } from "../../lib/store";
import { transport } from "../../lib/transport";
import { Ask, Field, Modal, type Question, say, SRow, why } from "./parts";
import { Failed } from "../failed";

// read is a GET on a server: this machine's daemon straight, a saved one through the /v1/servers proxy.
async function read<T>(server: string, path: string): Promise<T> {
  if (server) return getJSON<T>(`/v1/servers/${encodeURIComponent(server)}${path}`);
  const t = getTarget();
  const r = await transport().fetch(t.base + path, { headers: authHeaders(t.token) });
  if (!r.ok) throw new Error(`HTTP ${r.status}`);
  return r.json() as Promise<T>;
}

// open goes to a project or a session of a server, moving this tab there if it is another one.
function open(server: string, hash: string, dir?: string) {
  try {
    if (dir) localStorage.setItem("smithy.dir", dir);
  } catch {
    /* no storage: the project is picked again */
  }
  if (server === currentServer()) {
    location.hash = hash;
    if (dir) location.reload();
  } else pickServer(server, hash);
}

// Inside is a server's projects and their latest sessions, without switching to it.
function Inside({ server }: { server: string }) {
  const [t, set] = useState<{ p: ProjectList["projects"]; s: Sess[] } | "error" | null>(null);
  useEffect(() => {
    Promise.all([
      read<ProjectList>(server, "/v1/projects"),
      read<{ sessions: Sess[] }>(server, "/v1/sessions?limit=50"),
    ]).then(
      ([p, s]) => set({ p: p.projects ?? [], s: (s.sessions ?? []).filter((x) => !x.archived) }),
      () => set("error"),
    );
  }, [server]);
  if (t === null) return <p class="set-inside t3">Reading projects</p>;
  if (t === "error") return <p class="set-inside t3">Could not read its projects.</p>;
  if (!t.p.length) return <p class="set-inside t3">No projects yet.</p>;
  return (
    <div class="set-inside">
      {t.p.map((p) => (
        <>
          <Row lead={<I n="folder" />} t={p.name} d={p.dir} on={() => open(server, "#/new", p.dir)} />
          {t.s
            .filter((s) => s.dir === p.dir)
            .slice(0, 8)
            .map((s) => (
              <Row
                cls="set-sub"
                lead={<Harness a={s.agent} z={26} />}
                t={s.title || s.id}
                on={() => open(server, `#/s/${encodeURIComponent(s.id)}`)}
              />
            ))}
        </>
      ))}
    </div>
  );
}

function Card({
  name,
  title,
  desc,
  state,
  def,
  acts,
}: {
  name: string;
  title: string;
  desc: string;
  state: "here" | "online" | "offline" | "connecting";
  def: boolean;
  acts: preact.ComponentChildren;
}) {
  const [shown, setShown] = useState(false);
  const off = state === "offline";
  return (
    <div class="set-server">
      <section class={state === "here" ? "on" : off ? "off" : ""} aria-label={"Server " + title}>
        <span class="ic">
          <I n="server" z={20} />
        </span>
        <div class="tx">
          <b>
            {title}
            {state === "here" ? (
              <Badge k="ok">on it</Badge>
            ) : off ? (
              <Badge>not reachable</Badge>
            ) : state === "online" ? (
              <Badge k="ok">online</Badge>
            ) : null}
            {def && <Badge>default</Badge>}
          </b>
          <span class="d">{desc}</span>
        </div>
        <span class="set-acts">
          {!off && state !== "connecting" && (
            <Btn k="g" on={() => setShown(!shown)}>
              {shown ? "Hide projects" : "Projects"}
            </Btn>
          )}
          {acts}
        </span>
      </section>
      <Fold open={shown}>
        <Inside server={name} />
      </Fold>
    </div>
  );
}

// Add takes a join string (smithy://pair/…) or a daemon's address; it asks for a code only when the
// daemon wants one.
function Add({ start, onAdded, close }: { start: string; onAdded: () => void; close: () => void }) {
  const [join, setJoin] = useState(start);
  const [code, setCode] = useState<string | null>(start ? "" : null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const go = async (e?: Event) => {
    e?.preventDefault();
    if (!join.trim() || code === "") return;
    setBusy(true);
    setErr("");
    try {
      const s = await joinServer(join.trim(), (code ?? "").trim());
      say("added " + s.name);
      onAdded();
      close();
    } catch (x) {
      if (needsCode(x)) setCode("");
      else setErr(why(x));
      setBusy(false);
    }
  };
  return (
    <Modal
      t="Add a server"
      close={close}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="plus" load={busy} off={!join.trim() || code === ""} on={() => void go()}>
            Add server
          </Btn>
        </>
      }
    >
      <form class="set-form" onSubmit={go}>
        <Field t="Address or join string">
          <input
            class="inp"
            autofocus
            placeholder="https://forge.tail1a2b.ts.net"
            value={join}
            spellcheck={false}
            autoComplete="off"
            onInput={(e) => setJoin(e.currentTarget.value)}
          />
        </Field>
        {code !== null && (
          <Field
            t="Pairing code"
            hint="Run smithy pair on that server, or paste the whole join string smithy remote on prints."
          >
            <input
              class="inp"
              value={code}
              spellcheck={false}
              autoComplete="off"
              onInput={(e) => setCode(e.currentTarget.value)}
            />
          </Field>
        )}
        {err && (
          <p class="set-err" role="alert">
            {unreachable(join, err) || err}
          </p>
        )}
        {err && unreachable(join, err) && (
          <Drop sum="Details">
            <code>{err}</code>
          </Drop>
        )}
        <button type="submit" hidden />
      </form>
    </Modal>
  );
}

// Local is this computer in the desktop app: whether the app starts its daemon, and starting or
// stopping it now.
function Local() {
  const local = desktopLocal(window as never);
  const [st, setSt] = useState<LocalState | null>(null);
  const [busy, setBusy] = useState(false);
  const [q, setQ] = useState<Question | null>(null);
  const load = () => void local?.state().then(setSt, (e) => say("error: " + why(e)));
  useEffect(load, []);
  if (!local || !st) return null;
  const pick = (on: boolean) => {
    setSt({ ...st, on });
    local.starts(on).catch((e) => (load(), say("error: " + why(e))));
  };
  // Started, the page loads again on it.
  const start = async (force = false): Promise<void> => {
    setBusy(true);
    const a = await local.use(force);
    if (a.ok) return pickServer("");
    setBusy(false);
    if (a.busy)
      return setQ({
        t: a.error ?? "Sessions are working",
        d: "What is working stops where it is. A session goes on with the next message you send it.",
        verb: "Go on",
        yes: () => start(true),
      });
    say("error: " + a.error);
    load();
  };
  const stop = () => {
    setBusy(true);
    void local
      .stop()
      .then(
        () => say("Smithy stopped on this computer"),
        (e) => say("error: " + why(e)),
      )
      .then(() => (setBusy(false), load()));
  };
  const can = st.running || st.installed || st.bundled;
  return (
    <Box t="This computer">
      <SRow
        id="set-local"
        t="Start Smithy when the app opens"
        d="Off, the app opens Smithy here only if it already runs."
      >
        <Switch label="Start Smithy when the app opens" on={st.on} set={pick} />
      </SRow>
      <Row
        t="Smithy on this computer"
        d={
          st.running
            ? "Running. Stopping it stops the sessions that run in it."
            : st.why || (can ? "Not running. Starting it opens this window on it." : "Not installed.")
        }
        right={
          can && (
            <Btn i={st.running ? "stop" : "play"} load={busy} on={() => (st.running ? stop() : void start())}>
              {st.running ? "Stop" : "Start"}
            </Btn>
          )
        }
      />
      <Ask q={q} close={() => setQ(null)} />
    </Box>
  );
}

export default function Servers() {
  const [l, retry] = useServers();
  const [def, setDef] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [lost, setLost] = useState("");
  const [peers, setPeers] = useState<Peer[]>([]);
  const [unseen, setUnseen] = useState("");
  const [add, setAdd] = useState<string | null>(null);
  const [rename, setRename] = useState<{ from: string; to: string } | null>(null);
  const [q, setQ] = useState<Question | null>(null);
  const [trying, setTrying] = useState("");
  const load = () => {
    getJSON<{ default?: string; error?: string }>("/v1/servers").then(
      (x) => (setDef(x.default ?? ""), setError(x.error ?? ""), setLost("")),
      (e) => setLost(why(e)),
    );
    listPeers().then(
      (p) => (setPeers(p.peers ?? []), setUnseen(searchFailed(p.error))),
      (e) => (setPeers([]), setUnseen(why(e))),
    );
  };
  useEffect(load, []);
  useEffect(() => setTrying(""), [l]);
  const changed = () => (retry(), load());
  const act = (p: Promise<unknown>, ok: string) =>
    p.then(
      () => (say(ok), changed()),
      (e) => say("error: " + why(e)),
    );
  const cur = currentServer();
  const local = def === "";
  const others = sortServers(
    (l?.servers ?? []).filter((r) => !(r.id && r.id === l?.self?.id)),
    def ?? "",
  );
  const forget = (name: string) =>
    setQ({
      t: "Remove " + name + "?",
      d: "It is forgotten on this machine. Nothing on the server changes.",
      verb: "Remove",
      yes: () => act(removeServer(name), "removed " + name),
    });
  const menu = (r: ServerRow) => {
    const of: Parameters<typeof Menu>[0]["of"] = [
      ["edit", "Rename", () => setRename({ from: r.name, to: r.name })],
      ["trash", "Remove", () => forget(r.name), true],
    ];
    if (r.name !== def)
      of.unshift(["check", "Make it the default", () => act(makeDefault(r.name), r.name + " is the default")]);
    return <Menu label={"More for " + r.name} of={of} />;
  };
  const named = !!rename?.to.trim() && rename.to.trim() !== rename.from;
  const saveName = (e?: Event) => {
    e?.preventDefault();
    if (!rename || !named) return;
    void act(renameServer(rename.from, rename.to.trim()), `renamed ${rename.from} to ${rename.to.trim()}`);
    setRename(null);
  };
  return (
    <>
      <div class="set-servers" id="set-servers">
        <Card
          name=""
          title={l?.self?.host ? `This machine (${l.self.host.split(".")[0]})` : "This machine"}
          desc="Smithy on this computer"
          state={cur ? "online" : "here"}
          def={local}
          acts={
            <>
              {cur && (
                <Btn i="play" on={() => pickServer("")}>
                  Go there
                </Btn>
              )}
              {def !== null && !local && (
                <Btn k="g" on={() => act(makeDefault("local"), "this machine is the default")}>
                  Make default
                </Btn>
              )}
            </>
          }
        />
        {others.map((r) => (
          <Card
            key={r.name}
            name={r.name}
            title={r.name}
            desc={
              trying === r.name
                ? connectingLabel(transportOf(r.url))
                : r.url + (r.online ? ", " + statusLine(r).replace(" · ", ", ") : "") + (r.error ? ", " + r.error : "")
            }
            state={trying === r.name ? "connecting" : r.name === cur ? "here" : r.online ? "online" : "offline"}
            def={r.name === def}
            acts={
              <>
                {r.name !== cur && r.online && (
                  <Btn i="play" on={() => pickServer(r.name)}>
                    Go there
                  </Btn>
                )}
                {!r.online && (
                  <Btn i="turn" on={() => (setTrying(r.name), retry())}>
                    Try now
                  </Btn>
                )}
                {menu(r)}
              </>
            }
          />
        ))}
      </div>
      {lost && <Failed what="the other servers" err={lost} again={changed} />}
      {error && (
        <p class="set-err" role="alert">
          {error}
        </p>
      )}
      <section class="box" id="set-add-server">
        <h2>
          Add a server
          <span class="sp" />
          <Btn s i="plus" on={() => setAdd("")}>
            Add server
          </Btn>
        </h2>
        <div>
          {peers.map((p) => (
            <Row
              key={p.url}
              lead={
                <span class="ic">
                  <I n="globe" />
                </span>
              }
              t={p.host}
              d={`On your tailnet: ${p.url}, Smithy ${p.version}`}
              right={
                <Btn
                  i="plus"
                  on={() =>
                    joinServer(p.url, "").then(
                      (s) => (say("added " + s.name), changed()),
                      (e) => (needsCode(e) ? setAdd(p.url) : say("error: " + why(e))),
                    )
                  }
                >
                  Add
                </Btn>
              }
            />
          ))}
          {unseen && <Failed what="the machines on your tailnet" err={unseen} again={load} />}
          {!peers.length && !unseen && (
            <p class="set-none">
              Add one with its address or the join string it prints. Machines on your tailnet that run Smithy show here.
            </p>
          )}
        </div>
      </section>
      <p class="set-foot">
        The default is the server Smithy opens when you run <code>smithy</code>. Going to another server changes only
        this tab.
      </p>
      <Local />
      {add !== null && <Add start={add} onAdded={changed} close={() => setAdd(null)} />}
      {rename && (
        <Modal
          t={"Rename " + rename.from}
          close={() => setRename(null)}
          foot={
            <>
              <Btn k="g" on={() => setRename(null)}>
                Cancel
              </Btn>
              <Btn k="p" off={!named} on={() => saveName()}>
                Save
              </Btn>
            </>
          }
        >
          <form class="set-form" onSubmit={saveName}>
            <Field t="Name">
              <input
                class="inp"
                autofocus
                value={rename.to}
                spellcheck={false}
                onInput={(e) => setRename({ ...rename, to: e.currentTarget.value })}
              />
            </Field>
          </form>
        </Modal>
      )}
      <Ask q={q} close={() => setQ(null)} />
    </>
  );
}
