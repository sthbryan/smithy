// The first time: what smithy is, who you are, and what it needs to work (docs/design/web.md, Pages). Only
// what is left to do is asked, each step can be skipped, and it never comes back on its own.
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Mark } from "../../components/mark";
import { play } from "../../kit/face";
import { Btn, Face, type Icon } from "../../kit/kit";
import { enter, keep, still } from "../../kit/move";
import { loadSettings } from "../../lib/actions";
import { reloadBots } from "../../lib/bots";
import { setBorn } from "../../lib/homebg";
import { choice, isDefault, setDefault, type Setup } from "../../lib/setup";
import { place } from "../../lib/where";
import { asked, saveYou, type Step, TALKS, youOf } from "../../lib/you";
import { firstTime, opening } from "../chat/opening";
import { useProject } from "../chat/projectpick";
import { Agents, useAgents } from "./agents";
import { Apps, useApps } from "./apps";
import { FirstBot, useFirstBot } from "./firstbot";
import { How } from "./how";
import { TalkPick } from "./talkpick";
import "./you.css";

type Act = { word: string; i?: Icon; end?: Icon; off?: boolean; on: () => unknown };

export default function Welcome({ setup, steps, done }: { setup: Setup; steps: Step[]; done: (name: string) => void }) {
  const [at, setAt] = useState(0);
  const [was, setWas] = useState({ name: "", talk: "" }); // what is saved
  const [name, setName] = useState("");
  const [talk, setTalk] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const where = place(setup.container);
  const agents = useAgents(setup, where);
  const project = useProject(where);
  const apps = useApps();
  const bot = useFirstBot(steps.includes("bot"));
  const root = useRef<HTMLDivElement>(null);
  const from = useRef(0);
  const known = useRef(""); // the name it had when this opened: only a new one is greeted
  const step = steps[at];
  const last = at + 1 === steps.length;

  useEffect(
    () =>
      void loadSettings().then(
        (s) => {
          const y = youOf(s.settings);
          setWas(y);
          known.current = y.name;
          setName((n) => n || y.name);
          setTalk((t) => t || y.talk);
        },
        () => {}, // without them it starts empty
      ),
    [],
  );

  // Whether something of the step is under the buttons, which then fade it out.
  useEffect(() => {
    const el = root.current!;
    const box = el.closest(".scroll")!;
    const see = () => el.toggleAttribute("data-more", box.scrollHeight - box.clientHeight - box.scrollTop > 6);
    const size = new ResizeObserver(see);
    size.observe(el);
    size.observe(box);
    box.addEventListener("scroll", see, { passive: true });
    return () => (size.disconnect(), box.removeEventListener("scroll", see));
  }, []);

  const face = () => root.current?.querySelector<SVGElement>(".hero .face");
  const look = (x: number, y: number) => {
    face()?.style.setProperty("--lx", String(x));
    face()?.style.setProperty("--ly", String(y));
  };
  useLayoutEffect(() => {
    const el = root.current!;
    if (from.current === at) {
      if (firstTime()) opening(el);
      else enter(el, 0, 10);
    } else {
      const x = at > from.current ? 26 : -26;
      el.querySelectorAll("[data-step]").forEach((e, i) => enter(e, x, 0, i * 45, 340));
      play(face(), step === "you" && bot.made ? "hop" : "blink"); // glad to have a name
      el.closest(".scroll")?.scrollTo(0, 0);
    }
    from.current = at;
    look(0, at ? 5 : 3);
    // The question takes the focus, or its field where there is a keyboard: on a phone that would cover the rest.
    const field = matchMedia("(pointer: fine)").matches && el.querySelector<HTMLInputElement>("input.big");
    (field || el.querySelector<HTMLElement>("h1"))?.focus({ preventScroll: true });
    if (field && step === "bot") field.select(); // a proposal: typing takes its place
  }, [at]);

  // From its own step on, the light behind is that of the bot being made.
  const drawn =
    at > 0 && steps.includes("bot") && at >= steps.indexOf("bot") ? (bot.who ? bot.parts : bot.face) : undefined;
  const n = bot.roll + (bot.made ? 1 : 0);
  useEffect(
    () => setBorn(drawn ? { face: drawn, n, made: !!bot.made } : null),
    [drawn && Object.values(drawn).join(), n],
  );
  useEffect(() => () => setBorn(null), []);

  const end = async () => {
    await asked().catch(() => {}); // it asks again next time, which is better than not letting you in
    await reloadBots(); // who passed the first bot has smithy from now on
    keep("hero", root.current?.querySelector('[data-fly="hero"]'));
    done(was.name === known.current ? "" : was.name);
  };
  const go = () => (step === "bot" && bot.pass(), last ? end() : setAt(at + 1));
  const run = async (f: () => unknown) => {
    if (busy) return;
    setBusy(true);
    setErr("");
    try {
      await f();
    } catch (e) {
      setErr(String((e as Error)?.message ?? e).replace(/^./, (c) => c.toUpperCase()));
    }
    setBusy(false);
  };

  const next: Omit<Act, "on"> = last ? { word: "Done", i: "check" } : { word: "Continue", end: "fwd" };
  const news = { name: name.trim(), talk };
  const Q: Record<Step, { t: string; d: string; el: preact.ComponentChildren; act: Act }> = {
    hello: {
      t: bot.who ? `Hello, I am ${bot.who}` : "Welcome to smithy",
      d:
        "Say what you want in your own words and an AI agent works on it in your project. " +
        (bot.who
          ? "I keep it all in one place and bring you the result."
          : "A bot of your own keeps it all in one place and brings you the result."),
      el: <How />,
      act: { word: "Start", end: "fwd", on: go },
    },
    bot: {
      t: "Make your first bot",
      d: "It is who you write to: it answers you, gives the work to your agents and tells you how it went. Give it a name.",
      el: <FirstBot b={bot} typing={() => look(Math.min(6, bot.typed.length * 0.9 - 6), 5)} />,
      act: { ...next, off: !bot.can, on: () => bot.save().then(go) },
    },
    you: {
      t: steps.includes("bot") ? `I am ${bot.who}. What should I call you?` : "What should I call you?",
      d: "And how should I talk to you? It is the same answer, said four ways.",
      el: (
        <>
          <input
            class="inp big"
            data-step
            aria-label="Your name"
            placeholder="Your name"
            autocomplete="given-name"
            enterkeyhint="next"
            maxLength={60}
            value={name}
            onInput={(e) => {
              setName(e.currentTarget.value);
              look(Math.min(6, e.currentTarget.value.length * 0.9 - 6), 5);
            }}
          />
          <div class="wel-w" data-step>
            <TalkPick
              of={TALKS}
              v={talk}
              label="How to talk to you"
              set={(v) => {
                setTalk(v === talk ? "" : v);
                if (v !== talk && !still()) play(face(), v === "challenge" ? "wink" : v === "warm" ? "hop" : "blink");
              }}
            />
          </div>
        </>
      ),
      act: {
        ...next,
        off: !news.name && !news.talk && !was.name && !was.talk,
        on: async () => {
          await saveYou(Object.fromEntries(Object.entries(news).filter(([f, v]) => v !== was[f as keyof typeof was])));
          setWas(news);
          await go();
        },
      },
    },
    agents: {
      t: !agents.ready.length
        ? "I need at least one agent"
        : agents.ready.length === 1
          ? "This is the agent I found"
          : "These are the agents I found",
      d: !agents.ready.length
        ? `Agents are the programs that do the work, and I found none on ${where}. Install one and sign in with the account you have with its maker.`
        : "Agents are the programs that do the work. " +
          (!agents.can
            ? "Sign in to one, so that it can start."
            : agents.ready.length === 1
              ? "It is ready to use."
              : "Choose the one that starts your new sessions."),
      el: <Agents a={agents} where={where} keys={!!apps.list?.editable} />,
      act: {
        ...next,
        off: !agents.can,
        on: async () => {
          const r = agents.pick;
          const c = r && choice(r, "");
          if (r && c && !(agents.setup.chosen && isDefault(r, agents.setup.default))) await setDefault(c);
          await go();
        },
      },
    },
    project: {
      t: project.none ? "Where is your project?" : "Your projects",
      d: `A project is a folder on ${where}. Agents work inside it.`,
      el: project.none ? null : project.rows,
      act: project.none ? { word: "Choose a folder", i: "folder", on: project.add } : { ...next, on: go },
    },
    apps: {
      t: "Talk to me from your phone?",
      d: "I can answer in a chat you already use. It needs a bot of your own there, and each app says where to get it.",
      el: <Apps a={apps} where={where} />,
      act: { ...next, off: !apps.connected, on: go },
    },
  };
  const { t, d, el, act } = Q[step];
  const ends = last && !!act.off; // nothing left to do here but leave
  useEffect(() => {
    // What was asked for is done, and its button went with it: the way on takes the focus.
    if (!act.off && document.activeElement === document.body)
      root.current?.querySelector<HTMLElement>(".wel-go .p")?.focus({ preventScroll: true });
  }, [act.off, act.word]);
  const enterKey = (e: KeyboardEvent) => {
    const on = e.target as HTMLElement;
    if (e.key !== "Enter" || e.shiftKey || e.isComposing || on.closest("dialog, a")) return;
    // Enter on a button is that button's; on the way of talking you already chose it goes on.
    if (on.closest("button") && on.getAttribute("aria-checked") !== "true") return;
    e.preventDefault();
    if (!act.off || ends) void run(ends ? end : act.on);
  };

  return (
    <div class="scroll" data-scroll="h">
      <div class="col home met" ref={root} role="region" aria-label="Welcome" onKeyDown={enterKey}>
        <span class="hero">
          {step === "bot" ? (
            <Face key={Object.values(bot.face).join()} n="" parts={bot.face} z={96} fly="hero" cls="in" />
          ) : bot.who ? (
            <Face
              n={bot.who}
              parts={bot.parts}
              z={96}
              fly="hero"
              cls="in"
              mood={talk === "warm" && step === "you" ? "glad" : ""}
            />
          ) : (
            <span class="wel-mark in">
              <Mark />
            </span>
          )}
        </span>
        <div class="wel" key={step} data-at={step}>
          <h1 data-step tabIndex={-1}>
            {t}
          </h1>
          <p data-step>{d}</p>
          {el}
          {(err || (step === "project" && project.error)) && (
            <p class="wel-err" role="alert">
              {err || "Could not read the projects: " + project.error}
            </p>
          )}
        </div>
        {/* The way on is always on screen: what does not fit scrolls behind it, and fades there. */}
        <div class="wel-end">
          <div class="wel-go">
            {at > 0 && (
              <Btn k="g" i="back" label="Back" off={busy} on={() => (setErr(""), setAt(at - 1))}>
                <span>Back</span>
              </Btn>
            )}
            <Btn
              k="p"
              i={ends ? undefined : act.i}
              end={ends ? undefined : act.end}
              off={act.off && !ends}
              load={busy}
              on={() => void run(ends ? end : act.on)}
            >
              {ends ? "Skip and finish" : act.word}
            </Btn>
            {!ends && step !== "hello" && (
              <Btn k="g" off={busy} on={() => (setErr(""), void go())}>
                Skip
              </Btn>
            )}
          </div>
          <div class="wel-foot">
            {steps.length > 1 && (
              <span class="wel-at">
                <span
                  class="wel-dots"
                  role="img"
                  aria-label={`Step ${at + 1} of ${steps.length}`}
                  style={{ "--at": at }}
                >
                  {steps.map((x) => (
                    <i key={x} />
                  ))}
                  <i />
                </span>
                {!last && (
                  <button type="button" class="lk" onClick={() => void end()}>
                    Skip all
                  </button>
                )}
              </span>
            )}
            <span>
              {step === "you"
                ? `Kept on ${where}. Agents get it with your messages.`
                : step === "bot"
                  ? "Skip this and your bot is called smithy. You can make more bots later."
                  : "You can do any of this later, and see it again in Settings, under You."}
            </span>
          </div>
        </div>
      </div>
      {project.sheet}
    </div>
  );
}
