// Gate is what the app shows when the daemon refuses or does not answer, and in the app build
// (desktop shell, detached PWA) when no server is set yet or the server speaks another API
// version, and everywhere when the daemon runs another smithy version than this build (lib/version):
// then it offers the one-click update. In the desktop app it is also the first screen: this computer,
// which the app sets up by itself, or another one. Loaded lazily: a working first load never needs it.
import "./gate.css";
import type { ComponentChildren } from "preact";
import { createContext } from "preact";
import { useContext, useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { opened } from "../features/chat/opening";
import { getTarget, SERVER } from "../lib/auth";
import { reloadBots } from "../lib/bots";
import { safeHref } from "../lib/href";
import { desktopLocal, desktopShell, localScreen, type LocalState } from "../lib/servers";
import { loadSetup } from "../lib/live";
import { checkBase, daemonUI, FOUND, saveTarget } from "../lib/target";
import type { Target } from "../lib/transport";
import { isLoopback, stuckPlan, updateDaemon, updatePlan } from "../lib/update";
import type { VersionSkew } from "../lib/version";
import type { Sky } from "../kit/dots";
import { Btn } from "../kit/kit";
import { enter, keep, still } from "../kit/move";
import { useBorn, useHomeBg } from "../lib/homebg";
import { Dots, EMBER, rgb, useMode } from "../shell/backdrop";
import { Mark } from "./mark";

// GateAuth is the check that failed: denied, down (error), and in the app build unset or skew.
export type GateAuth = { state: string; error?: string; target?: Target; app?: string; daemon?: string };
// Again asks once more where the page stands and gives the answer: once it is ok the gate opens by itself.
type Again = () => Promise<{ state: string; error?: string }>;
const Ask = createContext<Again>(() => Promise.resolve({ state: "down" }));
const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));

// The bots' light above and the forge below, which stay while the screens in front of them change. The light is
// for what happens on this computer and the forge for another one: the button under the pointer calls its own,
// and while smithy is being set up the mark calls both.
const sky: Sky = { light: ["#7DE8CF", "#5B8DEF", "#9E76E8", "#F0A8DC"].map(rgb), ember: EMBER, level: 0.45, calls: [] };
let working = false;
// What calls goes out where it was before it lights up somewhere else: it would jump from one place to the other.
const had = [0, 1].map(() => ({ e: undefined as Element | undefined, t: 0 }));
let later = 0;
const call = (...to: Sky["calls"]) => {
  const now = performance.now();
  sky.calls.forEach((e, i) => e && (had[i] = { e, t: now }));
  const wait = to.map((e, i) => (e && had[i].e && had[i].e !== e && !still() ? had[i].t + 400 - now : 0));
  const ms = Math.max(0, ...wait);
  clearTimeout(later);
  if (ms) later = window.setTimeout(() => call(...to), ms);
  sky.calls = ms ? [] : to;
  sky.still?.();
};
const aim = (e?: EventTarget | null) => {
  if (working) return;
  const b = (e as Element | null)?.closest?.(".gate .btn:not(:disabled)") ?? undefined;
  if (b === (sky.calls[0] ?? sky.calls[1])) return;
  const here = b?.matches(".p") && !b.closest("form");
  call(here ? b : undefined, here ? undefined : b);
};
// glide is the place of the words on their way from one card to another: the light opens for the new one little by
// little.
const glide = (from: Element | null | undefined, to: Element | null, ms = 800) => {
  if (!from || !to) return to;
  const a = from.getBoundingClientRect();
  const t0 = performance.now();
  return {
    getBoundingClientRect: () => {
      const b = to.getBoundingClientRect();
      const t = Math.min(1, (performance.now() - t0) / ms);
      const k = t * t * (3 - 2 * t);
      const [left, top, width, height] = (["left", "top", "width", "height"] as const).map(
        (n) => a[n] + (b[n] - a[n]) * k,
      );
      return { left, top, width, height };
    },
  } as Element;
};

type Leave = { born: boolean; gone: () => void };
function Light({ leave }: { leave?: Leave }) {
  const mode = useMode();
  const on = useHomeBg() !== "none";
  const light = useRef<HTMLDivElement>(null);
  // Behind the welcome it stays, clear of what is being asked, until the first bot brings its own light or the home
  // its background. That one is drawn first, and then this one goes out.
  useEffect(() => {
    if (!leave) return;
    let off = false;
    const see = () => {
      const met = document.querySelector(".met");
      if (met && !leave.born) return;
      o.disconnect();
      const drawn = () =>
        [...document.querySelectorAll<HTMLElement>(".app > :is(.back, .forge).on canvas")].some(
          (c) => c.style.opacity === "1",
        );
      void (async () => {
        for (let i = 0; on && i < 40 && (leave.born || document.querySelector(".is-home")) && !drawn(); i++)
          await pause(40);
        if (off) return;
        // The bot's light takes a second to grow; the home's background is there already.
        const ms = leave.born ? 1200 : 500;
        const root = document.documentElement;
        root.style.setProperty("--gate-out", ms + "ms");
        root.dataset.gate = "out";
        await fade(light.current!, ms, false); // nothing moves in it, so with less motion too
        if (off) return;
        delete root.dataset.gate;
        leave.gone();
      })();
    };
    const o = new MutationObserver(see);
    o.observe(document.getElementById("app")!, { childList: true, subtree: true });
    see();
    return () => ((off = true), o.disconnect());
  }, [!!leave, leave?.born]);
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
    <div class="gate-light" aria-hidden="true" ref={light}>
      {on && <Dots key={mode} make={(k, cv) => k.meet(cv, sky, still())} />}
    </div>
  );
}

// What works stays on screen long enough to be read: on a fast machine it would only flicker.
const READ = 700;
// And what takes longer than this calls the light to the mark: before, it would come only to go.
const LONG = 2500;
let since = 0;
const read = () => (working ? pause(since + READ - performance.now()) : undefined);

// Card is what one screen of the gate says: the mark, what happened, and what to do about it. The next one takes its
// place: the mark stays, what was said fades there and the rest comes. The light is low while something is wrong.
let last: HTMLElement | null = null;
function Card(p: { title: string; children: ComponentChildren; alert?: boolean; work?: boolean }) {
  const card = useRef<HTMLDivElement>(null);
  const mark = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    const el = card.current!;
    const old = last;
    last = el;
    if (old === el) return;
    const [m, ...rest] = el.children;
    if (old) depart(old, el.parentElement!);
    else enter(m, 0, 0, 0, 260);
    rest.forEach((e, i) => enter(e, 0, old ? 0 : 8, (old ? 80 : 0) + i * 24, old ? 320 : 260));
    // The words take the focus the button of before had, or the field where there is a keyboard.
    if (old) (fine() && el.querySelector("input") ? el.querySelector("input")! : el.querySelector("h1")!).focus();
  }, [p.title]);
  useLayoutEffect(() => {
    sky.card = card.current;
    sky.level = p.alert ? 0.2 : 0.45;
    working = !!p.work;
    if (working) since = performance.now();
    call();
    if (working) later = window.setTimeout(() => call(mark.current!, mark.current!), LONG);
    return () => (clearTimeout(later), (working = false));
  }, [p.title, p.alert, p.work]);
  return (
    <div class="gate-card" ref={card} key={p.title} role={p.alert ? "alert" : undefined}>
      <span class="gate-mark" ref={mark}>
        <Mark />
      </span>
      <h1 tabIndex={-1}>{p.title}</h1>
      {p.children}
    </div>
  );
}
const fine = () => matchMedia("(pointer: fine)").matches;

// depart puts a card that has just left the page back where it was, without its mark, to fade there.
function depart(old: HTMLElement, host: HTMLElement) {
  host.querySelectorAll(".gate-was").forEach((g) => g.remove());
  old.classList.add("gate-was");
  old.removeAttribute("role");
  old.setAttribute("aria-hidden", "true");
  old.inert = true;
  host.append(old);
  (old.firstElementChild as HTMLElement).style.visibility = "hidden";
  void fade(old).then(() => old.remove());
}
// fade goes at an even pace: most of the way in its first frames would be a cut.
const fade = (e: Element, ms = 200, less = still()) =>
  e.animate([{ opacity: 1 }, { opacity: 0 }], { duration: less ? 0 : ms, easing: "ease-in-out", fill: "forwards" })
    .finished;

function TryAgain({ k }: { k?: "p" }) {
  const retry = useContext(Ask);
  const [busy, setBusy] = useState(false);
  const go = async () => {
    setBusy(true);
    if ((await retry()).state !== "ok") setBusy(false);
  };
  return (
    <Btn k={k} i="turn" load={busy} off={busy} on={() => void go()}>
      Try again
    </Btn>
  );
}

const Err = ({ children }: { children: string }) =>
  children ? (
    <p class="gate-err" role="alert">
      {children}
    </p>
  ) : null;

// useSetup puts this computer's smithy in place with the copy the desktop app carries. Once it says ok the page
// goes on with it, so it stays busy until then. ask is what it would stop. With replace it also takes the place
// of a newer smithy.
function useSetup() {
  const retry = useContext(Ask);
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
    const at = a.ok ? await retry() : undefined;
    if (at?.state === "ok") return;
    await read();
    setBusy(false);
    if (at) setErr(at.error || "It started, but it does not answer.");
    else if (a.busy) setAsk(a.error || `${a.busy} working`);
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
    <p role="status">It is copied to its place, your coding agents get its skills, and it starts.</p>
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
  const retry = useContext(Ask);
  const go = async () => {
    setErr("");
    // This page is the old version's: the new one is another page.
    if (plan.action === "reload" || plan.action === "command") return reload();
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
    if (!why) return reload();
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
  const retry = useContext(Ask);
  const local = desktopLocal(window as never);
  const link = !!local && base.trim().startsWith("smithy://");
  const go = async (e: Event) => {
    e.preventDefault();
    if (busy) return;
    setErr("");
    const b = base.trim().replace(/\/+$/, "");
    const bad = link ? "" : checkBase(b, location.href, !!local);
    if (bad) return setErr(bad);
    setBusy(true);
    try {
      if (link) {
        // With a daemon here too the other computer is seen through it, by its name.
        const name = await local!.join(base.trim());
        if (name) sessionStorage.setItem(SERVER, String(name));
      } else {
        await local?.starts(false);
        saveTarget(localStorage, { base: b, token: token.trim() });
      }
      const at = await retry();
      if (at.state === "ok") return;
      setErr(at.error || "That computer does not answer. Check that it is on and that smithy runs there.");
    } catch (x) {
      setErr(String(x));
    }
    setBusy(false);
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
      <label>
        Device token
        <input
          type="password"
          placeholder={link ? "The link has it" : local ? "Only with an address, from smithy pair" : "From smithy pair"}
          value={link ? "" : token}
          disabled={link}
          onInput={(e) => setToken(e.currentTarget.value)}
          spellcheck={false}
        />
      </label>
      <Err>{err}</Err>
      <button type="submit" class="btn p" disabled={!base.trim()} aria-busy={busy || undefined}>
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
  const retry = useContext(Ask);
  const [n, setN] = useState(0);
  // Asked again after a try: it may have installed smithy and only not started it.
  useEffect(() => {
    if (setup.busy) return;
    const none = { running: false, installed: false, bundled: false, on: true, why: "" };
    void desktopLocal(window as never)!
      .state()
      .then(setSt, () => setSt(none));
  }, [setup.busy, n]);
  // The shell says how the start it was in ended. Who is writing another computer's address goes on with that.
  useEffect(() => {
    const on = (e: Event) => {
      e.preventDefault();
      const { base } = (e as CustomEvent<Target>).detail;
      if (base && !(other && isLoopback(new URL(base).hostname))) void retry();
      else void Promise.resolve(read()).then(() => setN((n) => n + 1));
    };
    addEventListener(FOUND, on);
    return () => removeEventListener(FOUND, on);
  }, [other]);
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
  if (!st) return null;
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
            ? "Start it again to go on."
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

// What to have at hand before the page opens, so that it comes in whole.
const warm = () =>
  Promise.all([
    loadSetup(),
    reloadBots(),
    import("../shell/frame"),
    import("../features/chat/newsession"),
    import("../features/you/welcome"),
  ]).catch(() => {});

// reload leaves the ground alone on screen, which is how the next page starts.
const reload = async () => {
  await Promise.all([...document.querySelectorAll(".gate, .gate-light canvas")].map((e) => fade(e, 220)));
  location.reload();
};

type Props = { auth: GateAuth; ok: boolean; again: Again; open: () => void; gone: () => void };
/** Gate opens once ok says so: the page comes in under it (open), its words leave, and its light stays behind the
 * welcome until there is another one to take its place (gone). */
export default function Gate({ auth, ok, again, open, gone }: Props) {
  const [at, setAt] = useState<"shut" | "open" | "lit">("shut");
  const gate = useRef<HTMLElement>(null);
  const born = !!useBorn();
  useEffect(() => () => void (last = null), []);
  useEffect(() => {
    if (!ok) return;
    let off = false;
    call(); // it is done: the light goes back while the page gets ready
    void Promise.all([Promise.race([warm(), pause(2500)]), read()]).then(() => {
      if (off) return;
      setAt("open");
      document.documentElement.dataset.gate = "";
      opened();
      keep("hero", gate.current!.querySelector(".gate-card:not(.gate-was) .gate-mark"));
      open();
    });
    return () => (off = true);
  }, [ok]);
  // The page is there when its view has something in it.
  useLayoutEffect(() => {
    if (at !== "open") return;
    const see = () => {
      const view = document.querySelector("#main > .view");
      if (!view?.firstElementChild) return;
      end();
      const held = document.activeElement === document.body || gate.current!.contains(document.activeElement);
      document.documentElement.dataset.gate = "lit";
      document.querySelectorAll(".app > .bar, .tabs").forEach((e) => enter(e, 0, 0, 0, 420));
      const met = view.querySelector(".met");
      sky.card = met && still() ? met : glide(sky.card, met);
      sky.level = 0.4;
      call();
      if (view.querySelector(".wel-mark")) gate.current!.querySelector<HTMLElement>(".gate-mark")!.style.opacity = "0";
      const box = fine() && view.querySelector<HTMLElement>(".home-slot textarea");
      if (held) (box || document.getElementById("main")!).focus({ preventScroll: true });
      void fade(gate.current!).then(() => setAt("lit"));
    };
    const o = new MutationObserver(see);
    const t = setTimeout(() => (end(), setAt("lit")), 5000); // a page that never comes is not waited for
    const end = () => (o.disconnect(), clearTimeout(t));
    o.observe(document.getElementById("app")!, { childList: true, subtree: true });
    see();
    return end;
  }, [at]);
  return (
    <Ask.Provider value={again}>
      <Light leave={at === "lit" ? { born, gone } : undefined} />
      {at !== "lit" && (
        <main class="gate" ref={gate}>
          <div class="gate-drag" data-tauri-drag-region />
          <Screen auth={auth} />
        </main>
      )}
    </Ask.Provider>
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
        <TryAgain k="p" />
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
      <TryAgain />
    </Card>
  );
}
