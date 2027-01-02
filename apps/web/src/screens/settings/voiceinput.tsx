// Voice input: the microphone in the message box, the language one talks in, and what writes it down.
import { type ComponentChildren, Fragment } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { Badge, Box, Btn, I, Seg, Switch } from "../../kit/kit";
import type { Dictation } from "../../lib/api.gen";
import {
  blocked,
  change,
  download,
  type Heard,
  lang,
  listen,
  load,
  mb,
  NAMES,
  next,
  type Pack,
  pack as packOf,
  type Phase,
  remove,
  type Talk,
  talk,
  useDictation,
  useNoMic,
  warm,
  writeDown,
} from "../../lib/dictation";
import { safeHref } from "../../lib/href";
import { word } from "../../lib/settingwords";
import { cue } from "../../lib/sound";
import {
  blockedBy,
  desktopSpeech,
  desktopTalk,
  type MacSpeech,
  MODES,
  seenLine,
  type TalkMode,
  type TalkSeen,
  type TalkState,
} from "../../lib/talk";
import { failed, Pick, SRow } from "./parts";
import { Apps, goes, Own } from "./voiceown";

const HERE = "Stays on your computer";

export default function VoiceInput() {
  const d = useDictation();
  const none = useNoMic();
  const [busy, setBusy] = useState<Pack | "">("");
  const get = (e: Pack) => void download(e).catch(failed("Could not download the speech engine"));
  useEffect(
    () =>
      void load().then(
        (x) => {
          for (const e of ["tinyasr", "whistle", "bloodasr"] as const) if (packOf(x, e)?.busy) get(e);
        },
        () => {},
      ),
    [],
  );
  if (!d) return null; // an older daemon has no such thing
  const drop = async (e: Pack) => {
    setBusy(e);
    await remove(e).catch(failed("Could not remove the speech engine"));
    setBusy("");
  };
  return (
    <>
      <Box t="Talk instead of typing">
        <SRow
          id="set-mic"
          t="Microphone in the message box"
          d={
            none
              ? "Not shown here. " + none
              : "Talk, and the words are written where the cursor is. You still send them."
          }
        >
          <Switch
            label="Microphone in the message box"
            on={d.on}
            set={(on) => void change({ on }).catch(failed("Could not save it"))}
          />
        </SRow>
        {d.on && (
          <>
            <SRow t="Language" d="Words of another language in between are fine.">
              <Pick
                menu
                label="Language you talk in"
                v={d.language}
                of={["auto", ...(d.choices ?? d.languages)].map((l): [string, string] => [
                  l,
                  word("dictation.language", l),
                ])}
                set={(language) => void change({ language }).catch(failed("Could not save it"))}
              />
            </SRow>
            <Engines d={d} busy={busy} get={get} drop={drop} />
            <Own d={d} />
            {none === "" && <TryIt d={d} />}
            {d.whistle && <Apps />}
          </>
        )}
      </Box>
      {d.on && <AnyApp />}
    </>
  );
}

type Line = { v: string; to: string; d: string; off?: boolean; beta?: boolean; act?: ComponentChildren };
type EnginesProps = { d: Dictation; busy: Pack | ""; get: (e: Pack) => void; drop: (e: Pack) => void };

// Engines is who can write it down: a line each to choose by, with where the sound goes. One that is not there says what
// it needs.
function Engines({ d, busy, get, drop }: EnginesProps) {
  const root = useRef<HTMLDivElement>(null);
  const mac = useMacSpeech(d);
  // pack is one that Smithy downloads: how far it is, and what to press.
  const pack = (v: Pack, p: Pick<Dictation, "ready" | "busy" | "got" | "size" | "error">, about: string): Line => ({
    v,
    to: HERE,
    d:
      about +
      (p.busy
        ? ` Downloading, ${mb(p.got)} of ${mb(p.size)} MB.`
        : p.ready
          ? " Downloaded."
          : " " + (p.error || `Not downloaded yet: ${mb(p.size)} MB, once.`)),
    act: p.ready ? (
      <Btn k="g" load={busy === v} on={() => drop(v)}>
        Remove {mb(p.size)} MB
      </Btn>
    ) : (
      <Btn load={p.busy} on={() => get(v)}>
        Download
      </Btn>
    ),
  });
  const known = (of: string[]) => of.map((l) => NAMES[l] ?? l).join(", ") + ".";
  const hex = d.hex_version ? `Hex ${d.hex_version}` : "Hex";
  const who = { hex, tinyasr: "TinyASR" }[next(d)];
  const hexIsHere = d.hex || !!d.hex_why;
  const all: Line[] = [
    {
      v: "auto",
      to: HERE,
      d:
        "Hex when it works, else TinyASR." +
        (d.engine !== "auto"
          ? ""
          : who
            ? ` Now it is ${who}.`
            : " Neither is ready yet: download TinyASR, or get Hex."),
    },
    {
      v: "hex",
      to: HERE,
      d: d.hex
        ? `${hex} is on the computer where Smithy runs. Hears best, and knows the languages of the model you chose in it.`
        : d.hex_why ||
          "Hears best. A free app of its own, with a model of about 700 MB. It is not on the computer where Smithy runs.",
      off: !d.hex,
      act: !hexIsHere && (
        <a class="btn" href={safeHref("https://github.com/anomalyco/hex")} target="_blank" rel="noreferrer">
          Get Hex
        </a>
      ),
    },
    pack("tinyasr", d, `Small and quick, made by Telegram. ${known(d.languages)}`),
    {
      v: "mac",
      to: "Stays on this Mac",
      d: !mac
        ? "Only in Smithy's Mac app."
        : mac.why ||
          `Nothing to download from Smithy. It needs Dictation on in System Settings, Keyboard, and hears one language at a time: ${mac.language}.`,
      off: !mac,
    },
  ];
  if (d.whistle) {
    all.push(pack("whistle", d.whistle, `Smaller still, made by Cactus. Hears worse. ${known(d.whistle.languages)}`));
    const b = d.bloodasr;
    if (b)
      all.push({
        ...pack(
          "bloodasr",
          b,
          `TinyASR's models in a third of the memory, and slower. A new project, so expect surprises. One download for each language, now ${(b.wants ?? []).map((l) => NAMES[l] ?? l).join(" and ")}. It knows ${known(b.languages)}`,
        ),
        beta: true,
      });
    all.push(
      {
        v: "server",
        to: goes(d),
        d: "One you run, or a company's, that takes sound the way OpenAI's does.",
      },
      {
        v: "command",
        to: "Goes to that program",
        d: "One on the computer where Smithy runs. It gets the sound as a file and prints the words.",
      },
    );
  }
  const at = all.findIndex((e) => e.v === d.engine);
  const set = (engine: string) => void change({ engine }).catch(failed("Could not save it"));
  const key = (e: KeyboardEvent) => {
    const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (!by || (e.target as Element).getAttribute("role") !== "radio") return;
    e.preventDefault();
    let to = at;
    do to = (to + by + all.length) % all.length;
    while (all[to].off && to !== at);
    set(all[to].v);
    root.current?.querySelectorAll<HTMLElement>("[role=radio]")[to]?.focus();
  };
  return (
    <>
      <SRow id="set-engine" t="What writes it down" d="Each one says where the sound goes. Smithy does not keep it." />
      <div class="set-engs" role="radiogroup" aria-label="What writes it down" ref={root} onKeyDown={key}>
        {all.map((e, i) => (
          <Fragment key={e.v}>
            {e.v === "server" && <h3 role="presentation">Use your own</h3>}
            <div>
              <button
                type="button"
                class="ro"
                role="radio"
                aria-checked={i === at}
                tabIndex={i === Math.max(at, 0) ? 0 : -1}
                disabled={e.off && i !== at}
                onClick={() => set(e.v)}
              >
                <i />
                <span class="tx">
                  <b>
                    {word("dictation.engine", e.v)} {e.beta && <Badge>Beta</Badge>} <small>{e.to}</small>
                  </b>
                  <span class="d">{e.d}</span>
                </span>
              </button>
              {e.act}
            </div>
          </Fragment>
        ))}
      </div>
    </>
  );
}

// useMacSpeech is what the Mac's own recognizer would do for the person's language, null where there is none.
function useMacSpeech(d: Dictation): MacSpeech | null {
  const [s, set] = useState<MacSpeech | null>(null);
  const l = lang(d);
  useEffect(() => {
    const look = () =>
      void desktopSpeech(window as Parameters<typeof desktopSpeech>[0])
        ?.state(l)
        .then(set);
    look();
    addEventListener("focus", look); // back from System Settings
    return () => removeEventListener("focus", look);
  }, [l]);
  return s;
}

// TryIt is the whole way from the microphone to words, with who did it and how long it took, or what went wrong.
function TryIt({ d }: { d: Dictation }) {
  const [phase, setPhase] = useState<Phase>("");
  const [sec, setSec] = useState(0);
  const [got, setGot] = useState<Heard | string>("");
  const at = useRef<Talk | undefined>(undefined);
  const t = (at.current ??= talk(
    { listen, write: writeDown, most: d.seconds, cue },
    {
      phase: (p) => (p === "listening" && warm(), setPhase(p)),
      level: () => {},
      seconds: setSec,
      text: setGot,
      error: setGot,
      noEngine: () => setGot("TinyASR is not downloaded yet. Download it above."),
    },
  ));
  useEffect(() => () => t.cancel(), []);
  const why = blocked(d) || (next(d) ? "" : "Nothing can write it down yet. Download TinyASR above.");
  const press = () => {
    if (phase !== "listening") {
      t.cancel(); // what an engine could not write before
      setGot("");
    }
    t.press();
  };
  const bad = typeof got === "string" && got;
  return (
    <SRow
      id="set-try"
      t="Try it"
      d={
        <span role="status">
          {phase === "opening" ? (
            "Waiting for the microphone"
          ) : phase === "listening" ? (
            `Listening, ${sec} s. Say something, then press Stop.`
          ) : phase === "writing" ? (
            "Writing it down"
          ) : bad ? (
            <span class="set-bad">{bad}</span>
          ) : typeof got === "object" ? (
            <>
              <q class="set-heard">{got.text}</q>
              {`${got.engine || "Written down"}, ${(got.ms / 1000).toFixed(1)} s. ${got.note}`}
            </>
          ) : (
            why || "Talk, and see what was heard, by which engine and how long it took. No message is sent."
          )}
        </span>
      }
    >
      <Btn i={phase === "listening" ? "stop" : "mic"} load={phase === "writing"} off={!!why && !phase} on={press}>
        {phase === "listening" ? "Stop" : phase === "opening" ? "Cancel" : got ? "Try again" : "Talk"}
      </Btn>
    </SRow>
  );
}

// AnyApp is the desktop app's: the same outside Smithy, typed where the cursor is.
function AnyApp() {
  const d = desktopTalk(window as Parameters<typeof desktopTalk>[0]);
  const [s, setS] = useState<TalkState | null>(null);
  const [came, setCame] = useState(false); // macOS allowed it while the page was open
  const look = () => void d?.get().then(setS);
  useEffect(look, []);
  const bad = s && blockedBy(s);
  const waits = !!bad;
  useEffect(() => {
    if (!waits) return;
    setCame(false);
    const t = setInterval(look, 1000); // the person is in System Settings
    return () => {
      clearInterval(t);
      setCame(true);
    };
  }, [waits]);
  if (!d || !s) return null;
  const name = s.name ?? s.pairs.find(([id]) => id === s.keys)?.[1] ?? "two keys";
  const mode = s.mode ?? "hold";
  const set = (c: Partial<TalkState>) => {
    const n = { ...s, ...c };
    setS(n);
    void d.set(n.on, n.keys, n.mode, n.rest).then(look, failed("Could not save it"));
  };
  return (
    <Box t="In other apps">
      {bad ? (
        <div class="set-stop" role="alert">
          <I n="warn" z={18} />
          <div class="tx">
            <b>{bad.t}</b>
            <span class="d">{bad.d}</span>
          </div>
          <Btn k="p" on={() => void d.permit().then(look)}>
            {bad.act}
          </Btn>
        </div>
      ) : (
        s.on &&
        came && (
          <div class="set-stop ok" role="status">
            <I n="check" z={18} />
            <div class="tx">
              <b>macOS allows it now</b>
              <span class="d">It works from here on, without a restart. Try it below or in any app.</span>
            </div>
          </div>
        )
      )}
      <SRow
        id="set-talk"
        t="Talk to type in other apps"
        d={
          <>
            You are in Slack, Notes or a browser: {HOW[mode][0](name)}, say “see you at five”, {HOW[mode][1]}, and those
            words are typed there. Escape gives up. The Hex app does the same, so if you have it open you need only one
            of them.
          </>
        }
      >
        <Switch label="Talk to type in other apps" on={s.on} set={(on) => set({ on })} />
      </SRow>
      {s.on && (
        <>
          <Keys s={s} d={d} set={(keys) => set({ keys })} />
          {s.mode && (
            <>
              <SRow t="How you use them" d={MODES.find(([m]) => m === mode)?.[2](name)}>
                <Seg
                  label="How you use them"
                  v={MODES.find(([m]) => m === mode)?.[1] ?? ""}
                  of={MODES.map(([, n]) => n)}
                  set={(n) => set({ mode: MODES.find(([, x]) => x === n)?.[0] })}
                />
              </SRow>
              <TryKeys key={s.keys + mode} s={s} d={d} />
              <SRow
                t="Keep a small sign on the screen"
                d="A thin capsule at the bottom, as a reminder. While you talk the full sign is there anyway."
              >
                <Switch label="Keep a small sign on the screen" on={!!s.rest} set={(rest) => set({ rest })} />
              </SRow>
            </>
          )}
        </>
      )}
    </Box>
  );
}

const HOW: Record<TalkMode, [begin: (keys: string) => string, end: string]> = {
  hold: [(k) => `hold ${k}`, "let go"],
  tap: [(k) => `press ${k}`, "press once more"],
  double: [(k) => `press ${k} twice`, "press once more"],
};
type Desk = NonNullable<ReturnType<typeof desktopTalk>>;

// Keys is which ones: some to pick, or the person's own, which the app hears for the page does not see them all.
function Keys({ s, d, set }: { s: TalkState; d: Desk; set: (keys: string) => void }) {
  const [on, setOn] = useState(false);
  const [why, setWhy] = useState("");
  const live = useRef(false);
  const leave = () => {
    if (live.current) void d.leave();
  };
  useEffect(() => {
    addEventListener("blur", leave);
    return () => {
      removeEventListener("blur", leave);
      leave();
    };
  }, []);
  const change = async () => {
    if (live.current) return leave();
    live.current = true;
    setOn(true);
    setWhy("");
    try {
      // What cannot be used is said, and the next ones are waited for.
      for (;;) {
        const got = await d.record();
        if (got?.why) setWhy(got.why);
        else {
          if (got?.keys) set(got.keys);
          break;
        }
      }
    } catch (e) {
      failed("Could not read the keys")(e);
    }
    live.current = false;
    setOn(false);
    setWhy("");
  };
  return (
    <SRow
      id="set-talk-keys"
      t="Keys"
      d={
        <span role="status">
          {on ? (
            <>
              {why && <span class="set-bad">{why} </span>}
              Press the keys you want: one like right Option, two or three together, or a shortcut like Option+Space.
              Escape leaves it.
            </>
          ) : (
            s.warn || "Pick some, or press Change and then keys of your own."
          )}
        </span>
      }
    >
      <span class="set-keys">
        {!on && <Pick menu label="Keys" v={s.keys} of={s.pairs} set={set} />}
        {s.mode && <Btn on={() => void change()}>{on ? "Leave" : "Change"}</Btn>}
      </span>
    </SRow>
  );
}

// TryKeys shows at once that the keys are seen, and takes what is said, before one is in another app and wonders.
function TryKeys({ s, d }: { s: TalkState; d: Desk }) {
  const [v, setV] = useState<TalkSeen | null>(null);
  const before = useRef<number | undefined>(undefined);
  const box = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const look = () =>
      document.hasFocus() &&
      void d.seen().then(
        (n) => {
          before.current ??= n.times - (n.down ? 1 : 0);
          // The words go where the cursor is: here, unless the person put it in another field.
          if (n.down && !document.activeElement?.matches("input, textarea")) box.current?.focus();
          setV((o) => (o && o.down === n.down && o.times === n.times && o.doing === n.doing ? o : n));
        },
        () => {},
      );
    look();
    const t = setInterval(look, 120);
    return () => clearInterval(t);
  }, []);
  const line = seenLine(s, v, before.current ?? 0);
  return (
    <SRow
      id="set-try-keys"
      wide
      t="Try the keys"
      d={
        <span role="status" class={line.ok ? "set-seen" : ""}>
          {line.t}
        </span>
      }
    >
      <input ref={box} class="inp" aria-label="What you say comes here" placeholder="What you say comes here" />
    </SRow>
  );
}
