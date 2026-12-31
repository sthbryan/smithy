// Voice input: the microphone in the message box, the language one talks in, and what writes it down.
import type { ComponentChildren } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { Box, Btn, Switch } from "../../kit/kit";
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
import { desktopSpeech, desktopTalk, type MacSpeech, MISSING, type TalkState } from "../../lib/talk";
import { failed, Pick, SRow } from "./parts";

export default function VoiceInput() {
  const d = useDictation();
  const none = useNoMic();
  const [busy, setBusy] = useState(false);
  const get = () => void download().catch(failed("Could not download the speech engine"));
  useEffect(
    () =>
      void load().then(
        (x) => x.busy && get(),
        () => {},
      ),
    [],
  );
  if (!d) return null; // an older daemon has no such thing
  const drop = async () => {
    setBusy(true);
    await remove().catch(failed("Could not remove the speech engine"));
    setBusy(false);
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
                of={["auto", ...d.languages].map((l): [string, string] => [l, word("dictation.language", l)])}
                set={(language) => void change({ language }).catch(failed("Could not save it"))}
              />
            </SRow>
            <Engines d={d} busy={busy} get={get} drop={drop} />
            {none === "" && <TryIt d={d} />}
          </>
        )}
      </Box>
      {d.on && <AnyApp />}
    </>
  );
}

// Engines is who can write it down: a line each to choose by. One that is not there says what it needs.
function Engines({ d, busy, get, drop }: { d: Dictation; busy: boolean; get: () => void; drop: () => void }) {
  const root = useRef<HTMLDivElement>(null);
  const mac = useMacSpeech(d);
  const size = mb(d.size);
  const hex = d.hex_version ? `Hex ${d.hex_version}` : "Hex";
  const who = { hex, tinyasr: "TinyASR" }[next(d)];
  const hexIsHere = d.hex || !!d.hex_why;
  const all: { v: string; d: string; off?: boolean; act?: ComponentChildren }[] = [
    {
      v: "auto",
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
    {
      v: "tinyasr",
      d:
        `Small and quick, made by Telegram. ${d.languages.map((l) => NAMES[l] ?? l).join(", ")}. ` +
        (d.busy
          ? `Downloading, ${mb(d.got)} of ${size} MB.`
          : d.ready
            ? "Downloaded."
            : d.error || `Not downloaded yet: ${size} MB, once.`),
      act: d.ready ? (
        <Btn k="g" load={busy} on={drop}>
          Remove {size} MB
        </Btn>
      ) : (
        <Btn load={d.busy} on={get}>
          Download
        </Btn>
      ),
    },
    {
      v: "mac",
      d: !mac
        ? "Only in Smithy's Mac app."
        : mac.why ||
          `Nothing to download from Smithy. It needs Dictation on in System Settings, Keyboard, and hears one language at a time: ${mac.language}.`,
      off: !mac,
    },
  ];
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
      <SRow
        id="set-engine"
        t="What writes it down"
        d="All of these work on your own machines. The sound goes to no company and is not kept."
      />
      <div class="set-engs" role="radiogroup" aria-label="What writes it down" ref={root} onKeyDown={key}>
        {all.map((e, i) => (
          <div key={e.v}>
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
                <b>{word("dictation.engine", e.v)}</b>
                <span class="d">{e.d}</span>
              </span>
            </button>
            {e.act}
          </div>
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
            why || "Talk, and see what was heard, by which engine and how long it took. Nothing is sent."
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
  const look = () => void d?.get().then(setS);
  useEffect(look, []);
  const waits = !!s?.on && !!s.missing;
  useEffect(() => {
    if (!waits) return;
    const t = setInterval(look, 1000); // the person is in System Settings
    return () => clearInterval(t);
  }, [waits]);
  if (!d || !s) return null;
  const keys = s.pairs.find(([id]) => id === s.keys)?.[1].replace(/^[A-Z]/, (x) => x.toLowerCase()) ?? "two keys";
  const set = (on: boolean, keys: string) => void d.set(on, keys).then(look, failed("Could not save it"));
  return (
    <Box t="In other apps">
      <SRow
        id="set-talk"
        t="Talk to type in other apps"
        d={
          <>
            You are in Slack, Notes or a browser: hold {keys}, say “see you at five”, let go, and those words are typed
            there. Escape gives up. The Hex app does the same, so if you have it open you need only one of them. macOS
            has to allow it, and again after each update of Smithy.
          </>
        }
      >
        <Switch label="Talk to type in other apps" on={s.on} set={(on) => set(on, s.keys)} />
      </SRow>
      {s.on && (
        <SRow t="Keys to hold">
          <Pick menu label="Keys to hold" v={s.keys} of={s.pairs} set={(keys) => set(true, keys)} />
        </SRow>
      )}
      {s.on && s.missing && (
        <SRow t="Waiting for macOS" d={MISSING[s.missing]}>
          <Btn on={() => void d.permit()}>Allow</Btn>
        </SRow>
      )}
    </Box>
  );
}
