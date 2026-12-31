// The home: the face you write to, the composer, then what waits on you and what is recent, or the one list
// of the simple home. On a first day, the steps to start (docs/design/web.md, Pages).
import type { ComponentChildren } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { navigate } from "wouter-preact/use-hash-location";
import { DecisionRow } from "../../kit/decision";
import { play } from "../../kit/face";
import { Btn, Face, Harness, I, type Icon, Pop, Row, Who } from "../../kit/kit";
import { arrive, enter, still } from "../../kit/move";
import { botChat, picked, useBots, useBotsNow } from "../../lib/bots";
import { APP } from "../../lib/channels";
import { groups, MIN, newGroup, who } from "../../lib/group";
import { HOME_ROWS, lastSaid, recentSessions } from "../../lib/home";
import { useTo } from "../../lib/homebg";
import { arrived, loadSetup, sendMessage, startSession, useLive } from "../../lib/live";
import { notifyError } from "../../lib/notify";
import * as round from "../../lib/round";
import { effortOptions } from "../../lib/parity";
import { pref, setPref, useMain, useSimple } from "../../lib/prefs";
import { go } from "../../lib/router";
import { choice, isDefault, type Ready, type Setup } from "../../lib/setup";
import { ageShort } from "../../lib/sesslist";
import { type Step, stepsAgain, stepsOf, takeAgain } from "../../lib/you";
import { ago, agentName, open, place, type Sess, STATUS_WORD } from "../../lib/store";
import { look } from "../../shell/list";
import { Composer } from "./composer";
import { firstTime, opening } from "./opening";
import { useProject, WorksIn } from "./projectpick";
import "./newsession.css";
import { botTitle } from "../../kit/faces";

const ModelMenu = lazy(() => import("./modelmenu").then((m) => ({ default: m.ModelMenu })));

const BotRun = lazy(() => import("./modelmenu").then((m) => ({ default: m.BotRun })));
const ModelChip = lazy(() => import("./modelmenu").then((m) => ({ default: m.ModelChip })));

const Simple = lazy(() => import("./simple"));
const Agents = lazy(() => import("./modelmenu").then((m) => ({ default: m.Agents })));

const STARTERS: Record<string, string> = {
  smelt: "Fix the failing checks on this branch",
  scout: "Explain how this project is laid out",
  tend: "Get my open pull requests green",
  ledger: "Record the last decision",
  warden: "Run the tasks in tasks/ in parallel",
};

const modelOf = (r: Ready, s: Setup) =>
  !s.chosen || !isDefault(r, s.default)
    ? ""
    : r.kind === "api"
      ? s.default.agent.split("/").slice(1).join("/")
      : (s.default.model ?? "");

const Welcome = lazy(() => import("../you/welcome"));

/** NewSession is the home, after the welcome when nobody saw it yet or somebody asks for it again. The very
 * first time on a device it waits for that answer (a moment at most), so that the home does not show and go. */
export function NewSession(p: Omit<Parameters<typeof Home>[0], "hello" | "fresh">) {
  const [met] = useState(() => pref("met", "") === "1");
  const [again] = useState(takeAgain);
  // Its steps are set when it opens: what they do changes what is left, and it must not go half way.
  const [steps, setSteps] = useState<Step[] | null>(null);
  const [done, setDone] = useState(false);
  const [hello, setHello] = useState("");
  const [late, setLate] = useState(false);
  const { setup } = p;
  const now = steps ?? (setup ? (again ? stepsAgain(setup) : stepsOf(setup)) : []);
  useEffect(() => void (setup && !steps && setSteps(now)), [setup]);
  useEffect(() => {
    if (setup) setPref("met", setup.welcome ? "" : "1");
  }, [setup]);
  useEffect(() => {
    const t = setTimeout(() => setLate(true), 1500);
    return () => clearTimeout(t);
  }, []);
  // What the home does not bring in by itself rises too when it follows the welcome.
  useLayoutEffect(() => {
    if (done)
      document.querySelectorAll("#main > .view :is(.met-you, .home-slot)").forEach((e) => enter(e, 0, 8, 60, 260));
  }, [done]);
  if (setup && now.length && !done)
    return (
      <Suspense fallback={null}>
        <Welcome setup={setup} steps={now} done={(name) => (setHello(name), setDone(true), void loadSetup())} />
      </Suspense>
    );
  return setup || met || late ? <Home {...p} hello={hello} fresh={done} /> : null;
}

function Home({
  setup,
  recent: all,
  host,
  shimmer,
  onAction,
  hello,
  fresh,
}: {
  setup: Setup | null;
  recent: Sess[];
  host: string;
  shimmer?: number;
  onAction: (a: string) => void;
  hello: string; // the name of somebody who just said it: greeted this once
  fresh: boolean; // the welcome just ended: the first message is next
}) {
  const live = useLive();
  const project = useProject(host);
  const { dir } = project;
  const { list, error } = useBots();
  const known = !!list || !!error;
  const bots = useBotsNow().filter((b) => b.state !== "off");
  const rooms = groups(live.store);
  const want = useTo();
  const main = useMain();
  const bot = want === "code" ? undefined : (bots.find((b) => b.name === want) ?? bots.find((b) => b.name === main));
  const to = known ? (bot?.name ?? "code") : want;
  const chat = botChat(bot);
  // A bot that is gone is not who you write to any more: the background follows the same choice.
  useEffect(() => void (list?.bots.length && to !== want && setPref("to", to)), [list, to, want]);

  const [pick, setPick] = useState("");
  const [model, setModel] = useState("");
  const [effort, setEffort] = useState("");
  const [pop, setPop] = useState("");
  // The bots that get the same message at once; none while you write to one.
  const [some, setSome] = useState<string[]>();
  const several = some && some.length > 1 ? some : undefined;
  const [draft, setDraft] = useState<string | undefined>();
  const ready = setup?.agents.filter((a) => a.ready) ?? [];
  const missing = (setup?.agents.length ?? 0) - ready.length;
  const cur = setup?.agents.find((a) => a.name === pick);
  const noAgent = !!setup && !ready.length;
  const efforts = cur ? effortOptions(cur.name) : [];
  const choose = (r: Ready) => {
    if (!setup) return;
    setPick(r.name);
    setModel(modelOf(r, setup));
    setEffort("");
  };
  useEffect(() => {
    if (!setup || pick) return;
    const d = setup.agents.find((a) => a.ready && setup.chosen && isDefault(a, setup.default)) ?? ready[0];
    if (d) choose(d);
  }, [setup]);

  const simple = useSimple();
  const root = useRef<HTMLDivElement>(null);
  const slot = useRef<HTMLDivElement>(null);
  const first = useRef<boolean | undefined>(undefined);
  const write = () => slot.current?.querySelector("textarea")?.focus();
  useLayoutEffect(() => {
    // What travels to a chat is the composer; it may mark itself.
    const s = slot.current!;
    if (!s.querySelector("[data-fly]")) s.dataset.fly = "comp";
    if (first.current === undefined) first.current = firstTime();
    if (!first.current) arrive(root.current);
  }, []);
  useLayoutEffect(() => {
    if (!known || !first.current) return;
    first.current = false;
    opening(root.current!);
  }, [known]);

  const send = async (text: string) => {
    if (several) {
      if (!dir) return "Add a project first.";
      const r = await round.ask(several, dir, text);
      const why = round.failures(r);
      if (why) notifyError("It did not reach all of them", why);
      await Promise.all([...r.sessions.map((s) => arrived(s.id)), import("../../screens/together").catch(() => {})]);
      navigate(round.roundPath(r.id));
      return "";
    }
    let id = chat?.id ?? "";
    if (chat) await sendMessage(id, text);
    else {
      if (!dir) return "Add a project first.";
      if (!bot && !cur) return "Set up an agent first.";
      const c = cur && choice(cur, model);
      if (!bot && !c) return "Pick a model first: an agent by key needs one.";
      id = (
        await startSession(
          bot ? { bot: bot.name, ...picked[bot.name], dir, message: text } : { ...c!, effort, dir, message: text },
        )
      ).id;
    }
    if (bot) delete picked[bot.name];
    // The composer travels to the chat, so the chat has to be there when it leaves.
    await Promise.all([arrived(id), import("./talk").catch(() => {})]);
    go({ name: "session", id });
    return "";
  };

  const at = (x: string) => (some ? some.includes(x) : to === x);
  const flip = (p: string) => () => setPop(pop === p ? "" : p);
  const shut = () => setPop("");
  const talkTo = (x: string) => (setSome(undefined), setPref("to", x), shut(), write());
  const flipBot = (x: string) => {
    const l = some!.includes(x) ? some!.filter((y) => y !== x) : [...some!, x];
    setSome(l);
    if (l.length === 1) setPref("to", l[0]);
  };
  const chips = (
    <>
      <span class="an">
        <button
          type="button"
          class="ch"
          aria-label={`Who to write to: ${several ? round.names(several.map(botTitle)) : to === "code" ? "Coding session" : to}`}
          aria-expanded={pop === "to"}
          onClick={flip("to")}
        >
          {several ? (
            <Faces l={several} z={20} />
          ) : to === "code" ? (
            <Harness a={pick} z={20} />
          ) : (
            <Face n={to} z={20} />
          )}
          <span class="cut">
            {several ? several.length + " bots" : to === "code" ? "Coding session" : botTitle(to)}
          </span>
          <I n="chev" z={13} />
        </button>
        <Pop open={pop === "to"} close={shut} at="start" w={320} cls="up">
          <div class={to === "code" ? "who-code cur" : "who-code"}>
            <Row
              lead={<Harness a={pick} z={30} />}
              t="Coding session"
              d={cur ? "With " + agentName(cur.name) : "No agent is ready yet"}
              on={() => talkTo("code")}
              cls={to === "code" ? "cur" : ""}
              right={to === "code" && <I n="check" z={16} />}
            />
            {ready.length > 1 && (
              <Suspense fallback={null}>
                <Agents of={ready} at={pick} pick={(r) => (choose(r), setPref("to", "code"))} />
              </Suspense>
            )}
          </div>
          {bots.length > 0 && (
            <h3 class="who-bots">
              Bots
              {bots.length > 1 && (
                <button
                  type="button"
                  aria-pressed={!!some}
                  onClick={() => setSome(some ? undefined : bot ? [bot.name] : [])}
                >
                  {some ? "Ask one" : "Ask several"}
                </button>
              )}
            </h3>
          )}
          {bots.map((b) => (
            <Row
              key={b.name}
              lead={<Face n={b.name} z={30} mood={b.state === "working" ? "busy" : ""} />}
              t={botTitle(b.name)}
              d={b.about}
              on={() => (some ? flipBot(b.name) : talkTo(b.name))}
              cls={at(b.name) ? "cur" : ""}
              right={
                at(b.name) && (
                  <>
                    <I n="check" z={16} />
                    <span class="sr">Chosen</span>
                  </>
                )
              }
            />
          ))}
          {rooms.length > 0 && <h3>Groups</h3>}
          {rooms.map((g) => (
            <Row
              key={g.id}
              lead={<Who bots={g.bots} z={30} state={look(g)} />}
              t={g.title}
              d={who(g)}
              href={"#/s/" + encodeURIComponent(g.id)}
            />
          ))}
          <div class="foot">
            <a class="btn sm" href="#/newbot">
              <I n="plus" z={15} />
              New bot
            </a>
            {bots.length >= MIN && (
              <a class="btn sm" href={newGroup(several)}>
                <I n="users" z={15} />
                New group
              </a>
            )}
            {missing > 0 && (
              <a class="btn sm g" href="#/agents">
                Set up {missing} more {missing === 1 ? "agent" : "agents"}
              </a>
            )}
          </div>
        </Pop>
      </span>
      {chat && !several ? <WorksIn s={chat} host={host} /> : project.pick}
      {bot && !several && (
        <Suspense fallback={null}>
          {chat ? (
            <ModelChip s={chat} open={pop === "model"} setOpen={(o) => setPop(o ? "model" : "")} />
          ) : (
            <BotRun key={bot.name} b={bot} open={pop === "model"} setOpen={(o) => setPop(o ? "model" : "")} />
          )}
        </Suspense>
      )}
      {noAgent && (
        <a class="ch" href="#/agents">
          <I n="terminal" z={15} />
          <span class="cut">Set up an agent</span>
        </a>
      )}
      {!bot && !several && cur && (
        <span class="an">
          <button
            type="button"
            class="ch"
            aria-label={`Model and effort: ${[model || "Default model", effort].filter(Boolean).join(", ")}`}
            aria-expanded={pop === "model"}
            onClick={flip("model")}
          >
            <span class="cut">{model || "Default model"}</span>
            {effort && <span class="t3">{effort}</span>}
            <I n="chev" z={13} />
          </button>
          <Pop open={pop === "model"} close={shut} at="start" w={330} cls="up">
            <Suspense fallback={null}>
              <ModelMenu
                agents={ready}
                onAgent={choose}
                agent={cur.name}
                kind={cur.kind}
                model={model}
                efforts={efforts}
                effort={effort}
                onModel={(m) => (setModel(m), shut(), write())}
                onEffort={setEffort}
              />
            </Suspense>
          </Pop>
        </span>
      )}
    </>
  );

  const asks = open(live.store).sort((a, b) => b.asked.localeCompare(a.asked));
  const recent = recentSessions(all);
  const skills = setup?.skills ?? [];
  const name = to === "code" ? (cur ? agentName(cur.name) : "the agent") : to;
  return (
    <>
      <div class="scroll" data-scroll="h" ref={root}>
        <div class={simple ? "col home simple" : "col home"}>
          <Hero
            small={simple}
            several={several}
            to={to}
            agent={pick}
            known={known}
            open={pop === "to"}
            choose={setPop}
          />
          <h1 data-in="1">
            {hello
              ? `Nice to meet you, ${hello}`
              : several
                ? `What should ${round.who(several)} do?`
                : to === "code"
                  ? "What are we building?"
                  : `What should ${botTitle(to)} do?`}
          </h1>
          {hello && (
            <p class="met-you">
              It applies from your next message. Change it in <a href="#/setup/you">Settings, under You</a>.
            </p>
          )}
          <div class="slot home-slot" ref={slot}>
            <Composer
              focus={fresh}
              placeholder={
                several
                  ? `Write to ${several.length} bots`
                  : to !== "code"
                    ? `Write to ${botTitle(to)}`
                    : noAgent
                      ? "Set up an agent, then describe the change"
                      : project.none
                        ? "Add a project, then describe the change"
                        : `Describe the change to ${name}`
              }
              skills={skills}
              paths={setup?.paths}
              descs={setup?.descs}
              agent={bot || several ? "" : (cur?.name ?? "")}
              shimmer={shimmer}
              draft={draft}
              canSend={several ? !!dir : bot ? !!(chat || dir) : !!cur && !!dir}
              pills={chips}
              onSend={send}
              onAction={onAction}
            />
            {project.error && (
              <p class="home-err" role="alert">
                Could not read the projects: {project.error}
              </p>
            )}
          </div>
          {live.synced && !all.length && (
            <Start
              agents={ready}
              project={project}
              apps={[...new Set((list?.bots ?? []).flatMap((b) => b.channels.map((c) => APP[c.app] ?? c.app)))]}
              own={(list?.bots ?? []).filter((b) => !b.ours).map((b) => b.name)}
            />
          )}
          {live.synced && !all.length && skills.some((k) => STARTERS[k]) && (
            <section data-in="3">
              <h2 class="h2">Or start from a skill</h2>
              {skills
                .filter((k) => STARTERS[k])
                .slice(0, HOME_ROWS)
                .map((k) => (
                  <Row
                    key={k}
                    lead={<Tile n="spark" />}
                    t={STARTERS[k]}
                    d={"/" + k}
                    on={() => (
                      setPref("to", "code"),
                      setDraft((d) => (d === `/${k} ${STARTERS[k]}` ? d + " " : `/${k} ${STARTERS[k]}`))
                    )}
                  />
                ))}
            </section>
          )}
          {simple && (
            <Suspense fallback={null}>
              <Simple />
            </Suspense>
          )}
          {!simple && asks.length > 0 && (
            <section data-in="2">
              <h2 class="h2">
                Waiting on you
                <span class="sp" />
                {asks.length > HOME_ROWS && <Go to="decisions">{asks.length - HOME_ROWS} more</Go>}
              </h2>
              {asks.slice(0, HOME_ROWS).map((d) => (
                <DecisionRow key={d.id} d={d} sessions={live.store.sessions} />
              ))}
            </section>
          )}
          {!simple && recent.length > 0 && (
            <section data-in="3">
              <h2 class="h2">
                Recent
                <span class="sp" />
                <Go to="sessions">All sessions</Go>
              </h2>
              {recent.map((s) => (
                <Row
                  key={s.id}
                  lead={<Who bot={s.bot} bots={s.bots} agent={s.agent} z={34} state={look(s)} />}
                  t={botTitle(s.bot) || s.title || "New session"}
                  d={[
                    s.bot || s.bots ? "" : place(s),
                    s.status === "done" ? "" : s.status === "cancelled" ? "stopped" : STATUS_WORD[s.status],
                    lastSaid(live.store, s) || (s.bot ? s.title : ""),
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                  href={"#/s/" + encodeURIComponent(s.id)}
                  right={
                    <span class="t3" title={ago(s.active || s.updated)}>
                      {ageShort(s.active || s.updated)}
                    </span>
                  }
                />
              ))}
            </section>
          )}
        </div>
      </div>
      {project.sheet}
    </>
  );
}

const Tile = ({ n }: { n: Icon }) => (
  <span class="ic s">
    <I n={n} z={16} />
  </span>
);
const Go = ({ to, children }: { to: "decisions" | "sessions"; children: ComponentChildren }) => (
  <button type="button" onClick={() => go({ name: to })}>
    {children}
  </button>
);

// Hero is who you write to, large. It looks at the pointer, blinks now and then, and opens the choice of
// who to write to.
function Hero({
  small,
  several,
  to,
  agent,
  known,
  open,
  choose,
}: {
  small: boolean;
  several?: string[];
  to: string;
  agent: string;
  known: boolean;
  open: boolean;
  choose: (pop: string) => void;
}) {
  const r = useRef<HTMLButtonElement>(null);
  // A press outside closes the menu before the click lands here.
  const was = useRef(false);
  useEffect(() => {
    const face = () => r.current?.querySelector<SVGElement>(".face");
    let t = 0;
    let raf = 0;
    const live = () => {
      if (!document.hidden) play(face(), Math.random() < 0.28 ? "wink" : "blink");
      t = window.setTimeout(live, 2600 + Math.random() * 3600);
    };
    t = window.setTimeout(live, 2400);
    const look = (e: PointerEvent) => {
      if (e.pointerType !== "mouse" || still()) return;
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(() => {
        const f = face();
        if (!f) return;
        const b = f.getBoundingClientRect();
        const x = e.clientX - b.left - b.width / 2;
        const y = e.clientY - b.top - b.height / 2;
        const far = Math.hypot(x, y) || 1;
        const k = (Math.min(1, far / 260) * 6) / far;
        f.style.setProperty("--lx", String(x * k));
        f.style.setProperty("--ly", String(y * k));
      });
    };
    addEventListener("pointermove", look);
    return () => (clearTimeout(t), cancelAnimationFrame(raf), removeEventListener("pointermove", look));
  }, []);
  return (
    <button
      type="button"
      class="hero home-hero"
      ref={r}
      aria-label="Choose who to write to"
      aria-expanded={open}
      onPointerDown={() => (was.current = open)}
      onClick={(e) => {
        play(e.currentTarget.querySelector(".face"), "wink");
        choose(was.current ? "" : "to");
        was.current = false;
      }}
    >
      {!known ? null : several ? (
        <Faces l={several} z={small ? 48 : 76} />
      ) : to === "code" ? (
        <span data-fly="hero" class="f">
          <Harness a={agent} z={small ? 52 : 88} />
        </span>
      ) : (
        <Face key={to} n={to} z={small ? 56 : 96} fly="hero" cls="in" />
      )}
    </button>
  );
}

// Faces is the bots a message goes to, one over the edge of the other.
const Faces = ({ l, z }: { l: string[]; z: number }) => (
  <span class="faces" style={{ "--z": z + "px" }}>
    {l.slice(0, 5).map((n) => (
      <Face key={n} n={n} z={z} />
    ))}
  </span>
);

// Start is the first day: what is left to do, each step ticked by what is there.
function Start({
  agents,
  project,
  apps,
  own,
}: {
  agents: Ready[];
  project: ReturnType<typeof useProject>;
  apps: string[];
  own: string[];
}) {
  const main = useMain();
  const names = (l: string[]) => l.slice(0, 3).join(", ") + (l.length > 3 ? ` and ${l.length - 3} more` : "");
  const steps: [boolean, string, string, string, ComponentChildren][] = [
    [
      agents.length > 0,
      "An agent is ready",
      names(agents.map((a) => agentName(a.name))),
      "Claude Code, Codex, OpenCode or a model by key",
      <a class="btn" href="#/agents">
        <I n="terminal" z={16} />
        Set up
      </a>,
    ],
    [
      project.all.length > 0,
      "Add a project",
      names(project.all.map((p) => p.name)),
      "The folder where your code lives",
      <Btn i="folder" on={project.add}>
        Choose
      </Btn>,
    ],
    [
      apps.length > 0,
      "Talk from your phone",
      names(apps),
      "Discord, Slack or Telegram",
      <a class="btn" href="#/settings/channels">
        <I n="chat" z={16} />
        Connect
      </a>,
    ],
    [
      own.length > 0,
      "Make a bot",
      names(own.map(botTitle)),
      `Or ask ${botTitle(main)} for one`,
      <a class="btn" href="#/newbot">
        <I n="bot" z={16} />
        Make one
      </a>,
    ],
  ];
  return (
    <section data-in="2">
      <h2 class="h2">To start</h2>
      {steps.map(([done, t, is, todo, act], i) => (
        <Row
          key={t}
          lead={<span class={`tick ${done ? "done" : ""}`}>{done ? <I n="check" z={15} /> : i + 1}</span>}
          t={i || done ? t : "Set up an agent"}
          d={done ? is : todo}
          right={done ? undefined : act}
        />
      ))}
    </section>
  );
}
