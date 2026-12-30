// Gate is what the app shows when the daemon refuses or does not answer, and in the app build
// (desktop shell, detached PWA) when no server is set yet or the server speaks another API
// version, and everywhere when the daemon runs another smithy version than this build (lib/version):
// then it offers the one-click update. In the desktop app it is also the first screen: this computer,
// which the app sets up by itself, or another one. Loaded lazily: a working first load never needs it.
import "./gate.css";
import type { ComponentChildren } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { getTarget } from "../lib/auth";
import { safeHref } from "../lib/href";
import { desktopLocal, desktopShell, localScreen, type LocalState } from "../lib/servers";
import { checkBase, daemonUI, saveTarget } from "../lib/target";
import type { Target } from "../lib/transport";
import { isLoopback, stuckPlan, updateDaemon, updatePlan } from "../lib/update";
import type { VersionSkew } from "../lib/version";
import type { Sky } from "../kit/dots";
import { Btn } from "../kit/kit";
import { still } from "../kit/move";
import { useHomeBg } from "../lib/homebg";
import { Dots, EMBER, rgb, useMode } from "../shell/backdrop";
import { Mark } from "./mark";

// GateAuth is the check that failed: denied, down (error), and in the app build unset or skew.
export type GateAuth = { state: string; error?: string; target?: Target; app?: string; daemon?: string };

// The bots' light above and the forge below, which stay while the screens in front of them change. The light is
// for what happens on this computer and the forge for another one: the button under the pointer calls its own,
// and while smithy is being set up the mark calls both.
const sky: Sky = { light: ["#7DE8CF", "#5B8DEF", "#9E76E8", "#F0A8DC"].map(rgb), ember: EMBER, level: 0.45, calls: [] };
let working = false;
const call = (...calls: Sky["calls"]) => {
  sky.calls = calls;
  sky.still?.();
};
const aim = (e?: EventTarget | null) => {
  if (working) return;
  const b = (e as Element | null)?.closest?.(".gate .btn:not(:disabled)") ?? undefined;
  if (b === (sky.calls[0] ?? sky.calls[1])) return;
  const here = b?.matches(".p") && !b.closest("form");
  call(here ? b : undefined, here ? undefined : b);
};
function Light() {
  const mode = useMode();
  const on = useHomeBg() !== "none";
  useEffect(() => {
    const over = (e: Event) => aim(e.target);
    const key = (e: Event) => (e.target as Element).matches(":focus-visible") && aim(e.target);
    const out = () => aim();
    const l = [
      ["pointerover", over],
      ["focusin", key],
      ["focusout", out],
      ["pointercancel", out],
    ] as const;
    l.forEach(([n, f]) => document.addEventListener(n, f));
    document.documentElement.addEventListener("pointerleave", out);
    return () => {
      l.forEach(([n, f]) => document.removeEventListener(n, f));
      document.documentElement.removeEventListener("pointerleave", out);
    };
  }, []);
  return (
    <div class="gate-light" aria-hidden="true">
      {on && <Dots key={mode} make={(k, cv) => k.meet(cv, sky, still())} />}
    </div>
  );
}

// Card is the one screen of the gate: the mark, what happened, and what to do about it. The strip on
// top lets the desktop window be dragged where there is no bar. The light is low while something is wrong, and
// at its full while smithy works.
function Card(p: { title: string; children: ComponentChildren; alert?: boolean; work?: boolean }) {
  const card = useRef<HTMLDivElement>(null);
  const mark = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    sky.card = card.current;
    sky.level = p.work ? 1 : p.alert ? 0.2 : 0.45;
    working = !!p.work;
    if (working) call(mark.current!, mark.current!);
    else call();
    return () => (working = false);
  }, [p.title, p.alert, p.work]);
  return (
    <main class="gate">
      <div class="gate-drag" data-tauri-drag-region />
      <div class="gate-card" ref={card} role={p.alert ? "alert" : undefined}>
        <span class="gate-mark" ref={mark}>
          <Mark />
        </span>
        <h1>{p.title}</h1>
        {p.children}
      </div>
    </main>
  );
}

const Err = ({ children }: { children: string }) =>
  children ? (
    <p class="gate-err" role="alert">
      {children}
    </p>
  ) : null;

// useSetup puts this computer's smithy in place with the copy the desktop app carries. Once it says ok
// the shell opens the window again on it, so it stays busy until then. ask is what it would stop. With
// replace it also takes the place of a newer smithy.
function useSetup() {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [ask, setAsk] = useState("");
  const [replace, setReplace] = useState(false);
  const go = async (force = false, replace = false) => {
    setBusy(true);
    setErr("");
    setAsk("");
    setReplace(replace);
    const a = await desktopLocal(window as never)!.use(force, replace);
    if (a.ok) return;
    setBusy(false);
    if (a.busy) setAsk(a.error || `${a.busy} working`);
    else setErr(a.error || "It did not work, and smithy did not say why.");
  };
  return { busy, err, ask, replace, go, yes: () => go(true, replace), no: () => setAsk("") };
}

// Working is what stands in the way of the setup: sessions that would stop.
const Working = ({ s }: { s: ReturnType<typeof useSetup> }) => (
  <Card title={s.ask} alert>
    <p>
      To go on, smithy has to start again on this computer, and what is working stops where it is. A session goes on
      with the next message you send it.
    </p>
    <div class="gate-two">
      <Btn k="p" on={() => void s.yes()}>
        Go on
      </Btn>
      <Btn on={s.no}>Not now</Btn>
    </div>
  </Card>
);

const Doing = ({ t }: { t: string }) => (
  <Card title={t} work>
    <p role="status">
      It is copied to its place, your coding agents get its skills, and it starts. Then this window opens on it.
    </p>
    <i class="spin" />
  </Card>
);

// Version is the blocking screen for a version skew, with the update that fits where the page runs, and
// what else there is to do when the app got none. other goes to another computer (the desktop app only).
function Version({ skew, other }: { skew: VersionSkew; other?: () => void }) {
  const base = getTarget().base;
  const host = new URL(base || location.href).hostname;
  const invoke = desktopShell(window as never);
  const where = { appBuild: import.meta.env.MODE === "app", desktop: !!invoke, local: isLoopback(host), host };
  const plan = updatePlan(skew, where);
  const [stuck, setStuck] = useState<{ err: string; reads?: boolean } | null>(null);
  const [busy, setBusy] = useState("");
  const [err, setErr] = useState("");
  const setup = useSetup();
  const go = async () => {
    setErr("");
    if (plan.action === "reload" || plan.action === "command") return location.reload();
    if (plan.action === "desktop") {
      setBusy("Updating the app…");
      // It opens again on the new version; it answers only when there is none, or it did not work.
      const why = await invoke!("update_app").then(
        () => "",
        (e: unknown) => String(e),
      );
      const here = where.local ? await desktopLocal(window as never)!.check() : null;
      setBusy("");
      return setStuck({ err: why, reads: here?.reads });
    }
    // The desktop app carries the version it needs; without it the daemon updates itself.
    const st = await desktopLocal(window as never)
      ?.state()
      .catch(() => null);
    if (st?.bundled) return setup.go();
    setBusy("Updating…");
    const why = await updateDaemon(base, skew.app, host);
    if (!why) return location.reload();
    setBusy("");
    setErr(why);
  };
  if (setup.ask) return <Working s={setup} />;
  if (setup.busy)
    return <Doing t={setup.replace ? `Putting v${skew.app} on this computer` : "Updating smithy on this computer"} />;
  const away = other && !where.local && <Btn on={other}>Use another one</Btn>;
  if (stuck) {
    const p = stuckPlan(skew, where, stuck.err, stuck.reads);
    return (
      <Card title={p.title} alert>
        <Err>{stuck.err}</Err>
        <p>{p.text}</p>
        <a class="btn p" href={safeHref(daemonUI(getTarget()))} target="_blank" rel="noopener noreferrer">
          Open it in the browser
        </a>
        <Btn load={!!busy} off={!!busy} on={() => void go()}>
          {busy || "Look for an update again"}
        </Btn>
        {away}
        {p.cannot && <p class="gate-note">{p.cannot}</p>}
        {p.put && (
          <>
            <p class="gate-note">{p.put.text}</p>
            <Btn on={() => void setup.go(false, true)}>{p.put.label}</Btn>
          </>
        )}
        <Err>{setup.err}</Err>
      </Card>
    );
  }
  return (
    <Card title={plan.title} alert>
      <p>{plan.text}</p>
      {plan.action === "command" && <code class="gate-cmd">{plan.command}</code>}
      <Btn k="p" load={!!busy} off={!!busy} on={() => void go()}>
        {busy || plan.label}
      </Btn>
      <Err>{err || setup.err}</Err>
      {plan.action === "command" && away}
      {plan.action === "daemon" && (!invoke || err || setup.err) && (
        <p class="gate-note">
          Or type <code>{plan.command}</code> in a terminal, then open the app again.
        </p>
      )}
    </Card>
  );
}

// Connect sets the app build's server: its origin (https, or http too in the desktop app) and a
// paired device token. The desktop app also takes a pair link, which holds both.
function Connect({ why, back }: { why: string; back?: () => void }) {
  const [base, setBase] = useState("");
  const [token, setToken] = useState("");
  const [err, setErr] = useState(why === "no server set" ? "" : why);
  const [busy, setBusy] = useState(false);
  const local = desktopLocal(window as never);
  const link = !!local && base.trim().startsWith("smithy://");
  const go = async (e: Event) => {
    e.preventDefault();
    setErr("");
    if (link) {
      setBusy(true);
      // Paired, the shell opens the window again on it.
      return local.join(base.trim()).catch((x) => (setBusy(false), setErr(String(x))));
    }
    const b = base.trim().replace(/\/+$/, "");
    const bad = checkBase(b, location.href, !!local);
    if (bad) return setErr(bad);
    try {
      await local?.starts(false);
    } catch (x) {
      return setErr(String(x));
    }
    saveTarget(localStorage, { base: b, token: token.trim() });
    location.reload();
  };
  return (
    <form class="gate-form" onSubmit={(e) => void go(e)}>
      <label>
        {local ? "Pair link or address" : "Server"}
        <input
          placeholder={local ? "smithy://pair/… or https://…" : "https://machine.tailnet.ts.net"}
          value={base}
          onInput={(e) => setBase(e.currentTarget.value)}
          spellcheck={false}
          autoCapitalize="none"
          autocomplete="off"
        />
      </label>
      {!link && (
        <label>
          Device token
          <input
            type="password"
            placeholder={local ? "Only with an address, from smithy pair" : "From smithy pair"}
            value={token}
            onInput={(e) => setToken(e.currentTarget.value)}
            spellcheck={false}
          />
        </label>
      )}
      <Err>{err}</Err>
      <button type="submit" class="btn p" disabled={busy || !base.trim()} aria-busy={busy || undefined}>
        {busy && <i class="spin" />}
        Connect
      </button>
      {back && (
        <button type="button" class="btn" onClick={back}>
          Back
        </button>
      )}
    </form>
  );
}

const INSTALL = "curl -fsSL https://raw.githubusercontent.com/sthbryan/smithy/main/install.sh | sh";

// Here is the desktop app's first screen, when this computer has no daemon and nothing was chosen, and
// its way out when the one it was on does not answer: this computer or another one. lost says the window
// was on this computer's daemon, which stopped.
function Here({ why = "", lost }: { why?: string; lost?: boolean }) {
  const [st, setSt] = useState<LocalState | null>(null);
  const [other, setOther] = useState(!!why);
  const setup = useSetup();
  // Asked again after a try: it may have installed smithy and only not started it.
  useEffect(() => {
    if (setup.busy) return;
    const none = { running: false, installed: false, bundled: false, on: true, why: "" };
    void desktopLocal(window as never)!
      .state()
      .then(setSt, () => setSt(none));
  }, [setup.busy]);
  if (setup.ask) return <Working s={setup} />;
  if (setup.busy)
    return (
      <Doing
        t={
          st?.older
            ? "Updating smithy on this computer"
            : st?.installed
              ? "Starting smithy"
              : "Setting up smithy on this computer"
        }
      />
    );
  if (!st) return <Card title="">{null}</Card>;
  if (other)
    return (
      <Card title="Connect to another computer">
        <p>
          On that computer, type <code>smithy remote on</code> in a terminal and paste here the link it prints.
        </p>
        <Connect why={why} back={() => setOther(false)} />
      </Card>
    );
  const err = setup.err || st.why;
  const now = localScreen(st, setup.err, lost);
  // The shell opens the window again once it has started, or could not.
  if (now === "starting")
    return (
      <Card title="Starting smithy" work>
        <p role="status">The first time after an install or an update can take a minute.</p>
        <i class="spin" />
      </Card>
    );
  if (now === "older")
    return (
      <Card title="Update smithy on this computer">
        <p>
          smithy on this computer is v{st.older!.installed}, and this app brings v{st.older!.version}. Your bots, chats
          and keys stay.
        </p>
        <Btn k="p" on={() => void setup.go()}>
          Update it for me
        </Btn>
        <p class="gate-note">Or do it yourself in a terminal, then quit the app and open it again:</p>
        <code class="gate-cmd">{st.older!.update}</code>
        <Btn on={() => setOther(true)}>Connect to another computer</Btn>
      </Card>
    );
  const can = now !== "none";
  const again = !can || now === "failed";
  const update = now === "failed" && st.older?.update;
  const title = {
    none: "This app has no smithy inside",
    failed: update ? "smithy was not updated" : "smithy did not start",
    lost: "smithy stopped on this computer",
    welcome: "Welcome to smithy",
  }[now];
  return (
    <Card title={title}>
      {!can ? (
        <>
          <p>It was built without it, and smithy is not installed on this computer. Install it from a terminal:</p>
          <code class="gate-cmd">{INSTALL}</code>
          <Err>{setup.err}</Err>
        </>
      ) : err ? (
        <Err>{err}</Err>
      ) : (
        <p>
          {lost
            ? "Start it again and this window opens on it."
            : "smithy runs coding agents and bots for you, and this is where you talk to them. They can live on this computer or on another one."}
        </p>
      )}
      <Btn k="p" i={again ? "turn" : lost ? "play" : undefined} on={() => void setup.go()}>
        {again ? "Try again" : lost ? "Start it again" : "Use smithy on this computer"}
      </Btn>
      {!again && !lost && (
        <p class="gate-note">
          {st.installed
            ? "Recommended. It is installed: this starts it, and updates it if this app has a newer one."
            : "Recommended. It installs smithy for you, with its command in your terminal and its skills in your coding agents."}
        </p>
      )}
      {update && (
        <>
          <p class="gate-note">Or do it yourself in a terminal, then quit the app and open it again:</p>
          <code class="gate-cmd">{update}</code>
        </>
      )}
      <Btn on={() => setOther(true)}>Connect to another computer</Btn>
    </Card>
  );
}

export default function Gate(p: { auth: GateAuth }) {
  return (
    <>
      <Light />
      <Screen {...p} />
    </>
  );
}

function Screen({ auth }: { auth: GateAuth }) {
  const denied = auth.state === "denied";
  const skew = auth.state === "skew" && auth.target;
  const desktop = !!desktopShell(window as never);
  const [out, setOut] = useState(false);
  if (auth.state === "version" && !out)
    return (
      <Version
        skew={{ state: "version", app: auth.app ?? "", daemon: auth.daemon ?? "" }}
        other={desktop ? () => setOut(true) : undefined}
      />
    );
  if (desktop && (out || auth.state === "unset" || auth.state === "down")) {
    const host = getTarget().base && new URL(getTarget().base).hostname;
    if (out || !host) return <Here />;
    if (isLoopback(host)) return <Here lost />;
    if (auth.state === "unset") return <Here why={auth.error} />;
    return (
      <Card title={`smithy on ${host} does not answer`} alert>
        <p>Check that the computer is on, that this one can reach it, and that smithy runs there.</p>
        <Btn k="p" i="turn" on={() => location.reload()}>
          Try again
        </Btn>
        <Btn on={() => setOut(true)}>Use another one</Btn>
      </Card>
    );
  }
  if (auth.state === "unset")
    return (
      <Card title="Connect to a server">
        <p>
          A daemon served over https, with <code>daemon.origins</code> listing this page's origin.
        </p>
        <Connect why={auth.error ?? ""} />
      </Card>
    );
  if (skew)
    return (
      <Card title="This server speaks another version" alert>
        <p>
          This app and the daemon at <code>{skew.base}</code> do not share an API version. Its own page always matches
          it.
        </p>
        <Btn k="p" i="out" on={() => location.assign(daemonUI(skew))}>
          Open the server's own page
        </Btn>
      </Card>
    );
  return (
    <Card title={denied ? "Not signed in" : "The daemon did not answer"} alert>
      <p>
        {denied ? (
          <>
            On the computer where smithy runs, type <code>smithy web open</code>, or open the link that{" "}
            <code>smithy web</code> prints. This browser then stays signed in until you sign out in Settings.
          </>
        ) : (
          <>{auth.error?.replace(/^Error: /, "") || "Check that smithy daemon is running."}</>
        )}
      </p>
      <Btn i="turn" on={() => location.reload()}>
        Try again
      </Btn>
    </Card>
  );
}
