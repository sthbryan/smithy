// The first time: what smithy is, who you are, and what it needs to work (docs/design/web.md, Pages). Only
// what is left to do is asked, each step can be skipped, and it never comes back on its own.
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { play } from "../../kit/face";
import { Btn, Face, type Icon } from "../../kit/kit";
import { enter, keep, still } from "../../kit/move";
import { loadSettings } from "../../lib/actions";
import { choice, isDefault, setDefault, type Setup } from "../../lib/setup";
import { place } from "../../lib/where";
import { asked, saveYou, type Step, TALKS, youOf } from "../../lib/you";
import { firstTime, opening } from "../chat/opening";
import { useProject } from "../chat/projectpick";
import { Agents, useAgents } from "./agents";
import { Apps, useApps } from "./apps";
import { How } from "./how";
import { TalkPick } from "./talkpick";
import "./you.css";

type Act = { word: string; i?: Icon; off?: boolean; on: () => unknown };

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
      play(face(), "blink");
      el.closest(".scroll")?.scrollTo(0, 0);
    }
    from.current = at;
    look(0, at ? 5 : 3);
    // The question takes the focus, or its field where there is a keyboard: on a phone that would cover the rest.
    const field = matchMedia("(pointer: fine)").matches && el.querySelector<HTMLElement>("input.big");
    (field || el.querySelector<HTMLElement>("h1"))?.focus({ preventScroll: true });
  }, [at]);

  const end = async () => {
    await asked().catch(() => {}); // it asks again next time, which is better than not letting you in
    keep("hero", root.current?.querySelector('[data-fly="hero"]'));
    done(was.name === known.current ? "" : was.name);
  };
  const go = () => (last ? end() : setAt(at + 1));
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

  const next = { word: last ? "Done" : "Continue", i: (last ? "check" : "fwd") as Icon };
  const news = { name: name.trim(), talk };
  const Q: Record<Step, { t: string; d: string; el: preact.ComponentChildren; act: Act }> = {
    hello: {
      t: "Hello, I am smithy",
      d: "Say what you want in your own words and an AI agent does the work, inside your project. I keep it all in one place and bring you the result.",
      el: <How />,
      act: { word: "Start", i: "fwd", on: go },
    },
    you: {
      t: "What should I call you?",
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
      t: agents.ready.length ? "Who does the work?" : "I need an agent to work",
      d: agents.ready.length
        ? `Agents are the programs that write and check things for you. These are on ${where}.`
        : `Agents are the programs that do the work, and there is none on ${where} yet. Install one and sign in with the account you have with its maker.`,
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
      d: `A project is a folder on ${where}. Agents read and change files there, and nowhere else you did not ask for.`,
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
          <Face n="smithy" z={96} fly="hero" cls="in" mood={talk === "warm" && step === "you" ? "glad" : ""} />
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
        <div class="wel-go">
          {at > 0 && (
            <Btn k="g" i="back" off={busy} on={() => (setErr(""), setAt(at - 1))}>
              Back
            </Btn>
          )}
          {!ends && (
            <Btn k="g" off={busy} on={() => (setErr(""), void (step === "hello" ? end() : go()))}>
              {step === "hello" ? "Skip all" : "Skip"}
            </Btn>
          )}
          <Btn k="p" i={act.i} off={act.off && !ends} load={busy} on={() => void run(ends ? end : act.on)}>
            {ends ? "Skip and finish" : act.word}
          </Btn>
        </div>
        <div class="wel-foot">
          {steps.length > 1 && (
            <span class="wel-at">
              <span class="wel-dots" role="img" aria-label={`Step ${at + 1} of ${steps.length}`} style={{ "--at": at }}>
                {steps.map((x) => (
                  <i key={x} />
                ))}
                <i />
              </span>
              {at > 0 && !last && (
                <button type="button" class="lk" onClick={() => void end()}>
                  Skip all
                </button>
              )}
            </span>
          )}
          <span>
            {step === "you"
              ? `Kept on ${where}, and sent only with your messages to the models you use.`
              : "You can do any of this later, and see it again in Settings, under You."}
          </span>
        </div>
      </div>
      {project.sheet}
    </div>
  );
}
