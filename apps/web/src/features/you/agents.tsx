// The agents step: which are installed and signed in, the button that does what is missing, and the command
// to do it by hand.
import { lazy, Suspense } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import { InstallAsk } from "../../components/install";
import { Btn, Fold, Harness, I, Row } from "../../kit/kit";
import type { AgentLogin } from "../../lib/api.gen";
import { copyText } from "../../lib/copy";
import { loadSetup } from "../../lib/live";
import { installAgent, isDefault, loadLogin, type Ready, type Setup, signIn, WAY } from "../../lib/setup";
import { agentName } from "../../lib/store";
import { HERE } from "../../lib/where";

const Key = lazy(() => import("../../screens/settings/keys").then((m) => ({ default: m.Add })));
const ModelPick = lazy(() => import("../../screens/agents").then((m) => ({ default: m.ModelPick })));

const title = (r: Ready) => r.display || agentName(r.name);
const SHOWN = 3; // of the ones that are missing, before "more"

/** useAgents is the step's state: it outlives the step, so going back finds it as it was. */
export function useAgents(first: Setup, where: string) {
  const [setup, setSetup] = useState(first);
  const [logins, setLogins] = useState<Record<string, AgentLogin>>({});
  const [chosen, setChosen] = useState("");
  const [busy, setBusy] = useState("");
  const [waits, setWaits] = useState(""); // the agent whose sign-in is open in the browser
  const [err, setErr] = useState<{ of: string; msg: string } | null>(null);
  const ready = setup.agents.filter((a) => a.ready);
  const ask = (s: Setup) =>
    Promise.all(
      s.agents
        .filter((a) => a.ready && a.kind === "cli")
        .map((a) =>
          loadLogin(a.name).then(
            (l) => setLogins((x) => ({ ...x, [a.name]: l })),
            () => {},
          ),
        ),
    );
  const look = async () => {
    const s = await loadSetup();
    if (!s) return;
    setSetup(s);
    await ask(s);
  };
  const looking = useRef(false);
  const again = async () => {
    if (looking.current) return;
    looking.current = true;
    await look();
    looking.current = false;
  };
  useEffect(() => {
    void ask(first);
    // Who went to a terminal or the browser to do it comes back to see it done.
    const back = () => void again();
    addEventListener("focus", back);
    return () => removeEventListener("focus", back);
  }, []);
  useEffect(() => {
    if (!waits) return;
    if (logins[waits]?.state === "in") return setWaits("");
    const t = setTimeout(
      () =>
        loadLogin(waits).then(
          (l) => setLogins((x) => ({ ...x, [waits]: { ...l } })),
          () => setLogins((x) => ({ ...x })),
        ),
      2000,
    );
    return () => clearTimeout(t);
  }, [waits, logins]);
  const run = async (key: string, of: string, f: () => Promise<unknown>) => {
    setBusy(key);
    setErr(null);
    await f().catch((e) => setErr({ of, msg: String(e?.message ?? e) }));
    setBusy("");
  };
  const pick =
    ready.find((a) => a.name === chosen) ??
    ready.find((a) => setup.chosen && isDefault(a, setup.default)) ??
    ready.find((a) => logins[a.name]?.state === "in") ??
    ready.find((a) => a.kind === "cli");
  return {
    setup,
    ready,
    logins,
    pick,
    busy,
    waits,
    err,
    where,
    setChosen,
    look: again,
    // One that says it is signed out cannot work; one that does not say may.
    can: !!pick && logins[pick.name]?.state !== "out" && (pick.kind === "cli" || isDefault(pick, setup.default)),
    check: () => run("check", "", look),
    install: (r: Ready, way: string) =>
      run("install " + r.name, r.name, async () => {
        const x = await installAgent(r.name, way);
        await look();
        if (!x.found)
          throw new Error(`${title(r)} was installed, but Smithy does not find it. Restart Smithy and check again.`);
        setChosen(r.name);
      }),
    login: (r: Ready) =>
      run("login " + r.name, r.name, async () => {
        await signIn(r.name);
        setWaits(r.name);
      }),
  };
}

const Command = ({ of, text }: { of: string; text: string }) => (
  <span class="wel-cmd">
    <code>{text}</code>
    <Btn s k="g" i="copy" label={"Copy the command for " + of} on={() => copyText(text)} />
  </span>
);

// keys: only the owner's own connection may store one, the same rule as for the chat apps.
export function Agents({ a, where, keys }: { a: ReturnType<typeof useAgents>; where: string; keys: boolean }) {
  const [more, setMore] = useState(false);
  const [ask, setAsk] = useState<Ready | null>(null);
  const [key, setKey] = useState(false);
  const [model, setModel] = useState<Ready | null>(null);
  const missing = a.setup.agents.filter((r) => !r.ready && r.kind === "cli");
  const terminal = where === HERE ? "in a terminal" : `in a terminal on ${where}`;
  const failed = (r: Ready) =>
    a.err?.of === r.name && (
      <p class="wel-err in" role="alert">
        {a.err.msg}
      </p>
    );

  const have = (r: Ready) => {
    const l = a.logins[r.name];
    const on = a.pick?.name === r.name;
    const out = l?.state === "out";
    const api = r.kind === "api";
    const model = api && isDefault(r, a.setup.default) ? a.setup.default.agent.split("/").slice(1).join("/") : "";
    return (
      <div key={r.name}>
        <Row
          lead={<Harness a={r.name} z={36} />}
          t={title(r)}
          d={
            api
              ? model || "Your key is stored. Choose a model to use it."
              : out
                ? "Not signed in yet"
                : (l?.state === "in" ? "Signed in" : "Installed") + (on ? ", and starts your new sessions" : "")
          }
          on={api ? () => setModel(r) : () => a.setChosen(r.name)}
          cls={on ? "cur" : ""}
          right={
            <>
              {out && l.browser && where === HERE && (
                <Btn i="out" load={a.busy === "login " + r.name} on={() => void a.login(r)}>
                  {a.waits === r.name ? "Try again" : "Sign in"}
                </Btn>
              )}
              {on && !out && (!api || model) && <I n="check" z={17} />}
            </>
          }
        />
        <Fold open={out}>
          <div class="wel-how">
            {a.waits === r.name ? (
              <p role="status">
                Your browser opened to sign in. Finish there and come back. If it did not open, run this {terminal}:
              </p>
            ) : (
              <p>
                {l?.browser && where === HERE ? `Or run this ${terminal}:` : `Run this ${terminal}, then check again:`}
              </p>
            )}
            {l?.command && <Command of={title(r)} text={l.command} />}
          </div>
        </Fold>
        {failed(r)}
      </div>
    );
  };
  const lacks = (r: Ready) => {
    const busy = a.busy === "install " + r.name;
    return (
      <div key={r.name}>
        <Row
          lead={
            <span class="dim">
              <Harness a={r.name} z={36} />
            </span>
          }
          t={title(r)}
          d={
            busy
              ? "Installing it. This can take a few minutes."
              : r.ways?.length
                ? "Installs with " + (WAY[r.ways[0].with] ?? r.ways[0].with).replace(/^I/, "i")
                : r.needs
                  ? `Needs ${r.needs}, which is not on ${where}`
                  : "You install this one yourself"
          }
          right={
            r.installable && (
              <Btn i="down" load={busy} off={!!a.busy && !busy} label={"Install " + title(r)} on={() => setAsk(r)}>
                Install
              </Btn>
            )
          }
        />
        {!r.installable && r.fix && (
          <div class="wel-how">
            <p>
              {r.fix.startsWith("see ")
                ? "How to install it:"
                : `${r.needs ? `Once you have ${r.needs}, run` : "Run"} this ${terminal}, then check again:`}
            </p>
            <Command of={title(r)} text={r.fix} />
          </div>
        )}
        {failed(r)}
      </div>
    );
  };

  const check = (
    <Btn s k="g" i="turn" load={a.busy === "check"} off={!!a.busy && a.busy !== "check"} on={() => void a.check()}>
      Check again
    </Btn>
  );
  const byKey = keys && (
    <Btn s k="g" i="key" on={() => setKey(true)}>
      Use an API key
    </Btn>
  );
  const none = !a.ready.length;
  const few = none ? SHOWN : 0; // the ones to add stay out of the way of the ones there are
  return (
    <>
      {!none && (
        <section data-step class="wel-list" aria-label="Agents I found">
          <h2 class="h2">
            On {where}
            <span class="sp" />
            {check}
          </h2>
          {a.ready.map(have)}
        </section>
      )}
      <section data-step class={`wel-list ${none ? "" : "wel-add"}`} aria-label="Agents to add">
        <h2 class="h2">
          {none ? "Choose one to install" : "You can add others"}
          <span class="sp" />
          {none ? (
            check
          ) : (
            <>
              {byKey}
              {missing.length > 0 && (
                <Btn s k="g" i={more ? "up" : "chev"} on={() => setMore(!more)}>
                  {more ? "Hide them" : "See them"}
                </Btn>
              )}
            </>
          )}
        </h2>
        {missing.slice(0, few).map(lacks)}
        <Fold open={more}>{missing.slice(few).map(lacks)}</Fold>
        {none && (
          <div class="wel-more">
            {missing.length > few && (
              <Btn s k="g" i={more ? "up" : "chev"} on={() => setMore(!more)}>
                {more ? "Fewer" : `${missing.length - few} more`}
              </Btn>
            )}
            {byKey}
          </div>
        )}
      </section>
      <InstallAsk r={ask} where={where} close={() => setAsk(null)} on={(r, way) => void a.install(r, way)} />
      <Suspense fallback={null}>
        {key && <Key start="anthropic" saved={a.look} close={() => setKey(false)} />}
        {model && (
          <ModelPick
            r={model}
            s={a.setup}
            close={() => setModel(null)}
            saved={() => (a.setChosen(model.name), setModel(null), void a.look())}
          />
        )}
      </Suspense>
    </>
  );
}
