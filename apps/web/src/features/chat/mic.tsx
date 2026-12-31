// The microphone of the message box: press to talk, press again and it is written where the cursor is. A mouse
// held down stops when it lets go, Escape gives up. While it is on, its strip takes the place of the chips.
import { useEffect, useRef, useState } from "preact/hooks";
import { Btn, Dialog, I } from "../../kit/kit";
import type { Dictation } from "../../lib/api.gen";
import {
  blocked,
  download,
  insert,
  listen,
  load,
  mb,
  NAMES,
  next,
  type Phase,
  type Talk,
  talk,
  useDictation,
  useNoMic,
  warm,
  writeDown,
} from "../../lib/dictation";
import { notify } from "../../lib/notify";
import { cue } from "../../lib/sound";
import "./mic.css";

const HELD = 500;
const clock = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;

/** Act is something to do about what went wrong. */
export type Act = [label: string, on: () => void];
const SETTINGS: Act = ["Open settings", () => void (location.hash = "#/settings/voice")];
let told = false; // that another engine stepped in: once is enough

type Props = {
  off?: boolean;
  // onText gets what puts the words into a text, also after the box is gone: the draft of its chat is still there.
  onText: (put: (text: string, from: number, to: number) => ReturnType<typeof insert>) => void;
  onError: (why: string, acts?: Act[]) => void;
  onPhase: (p: Phase) => void;
};

export default function Mic(p: Props) {
  const d = useDictation();
  const none = useNoMic();
  return d?.on && none === "" ? <Button {...p} d={d} /> : null;
}

function Button({ d, off, onText, onError, onPhase }: Props & { d: Dictation }) {
  const [phase, setPhase] = useState<Phase>("");
  const [sec, setSec] = useState(0);
  const [ask, setAsk] = useState(false);
  const bars = useRef<HTMLSpanElement>(null);
  const out = useRef({ onText, onError, onPhase });
  out.current = { onText, onError, onPhase };
  const at = useRef<Talk | undefined>(undefined);
  const t = (at.current ??= talk(
    { listen, write: writeDown, most: d.seconds, cue },
    {
      phase: (x) => (x === "listening" && warm(), setPhase(x), out.current.onPhase(x)),
      // A voice at a usual distance peaks far under 1: the root shows it too.
      level: (n) => bars.current?.style.setProperty("--l", Math.sqrt(n).toFixed(2)),
      seconds: setSec,
      text: (h) => {
        out.current.onText((text, from, to) => insert(text, from, to, h.text));
        if (h.note && !told) notify(h.note);
        told ||= !!h.note;
      },
      // What was said is kept only when an engine failed; TinyASR can write that one down whatever the settings say.
      error: (s) => out.current.onError(s, t.phase() === "kept" ? [...tiny.current(), SETTINGS] : []),
      noEngine: () => setAsk(true),
    },
  ));
  const once = useRef("");
  const tiny = useRef<() => Act[]>(() => []);
  tiny.current = () =>
    next(d) === "tinyasr"
      ? []
      : [["Use TinyASR", () => ((once.current = "tinyasr"), d.ready ? void t.finish("tinyasr") : setAsk(true))]];
  useEffect(() => () => void (t.phase() !== "writing" && t.cancel()), []);
  useEffect(() => {
    if (!phase || ask) return;
    // Before the box and what is around it: there Escape stops the agent and Enter sends.
    const f = (e: KeyboardEvent) => {
      const enter = e.key === "Enter" && !e.shiftKey && !e.isComposing && (e.target as Element).matches?.("textarea");
      if (e.key !== "Escape" && !enter) return;
      e.preventDefault();
      e.stopPropagation();
      if (enter) void t.finish();
      else t.cancel();
    };
    addEventListener("keydown", f, true);
    return () => removeEventListener("keydown", f, true);
  }, [phase, ask]);

  const ready = !!next(d) && !blocked(d);
  const btn = useRef<HTMLButtonElement>(null);
  const down = useRef(0);
  const press = () => {
    if (ready || phase) return t.press();
    once.current = "";
    const why = blocked(d);
    if (why) onError(why, [SETTINGS]);
    else setAsk(true);
  };
  const on = phase === "listening";
  const label = on ? "Stop and write it down" : phase === "writing" ? "Writing it down" : "Talk instead of typing";
  return (
    <>
      <button
        type="button"
        ref={btn}
        class={"ch sq mic" + (on ? " on" : "")}
        aria-label={label}
        title={on || phase === "writing" ? label : `${label}. Hold it, or press again to stop`}
        aria-pressed={on}
        aria-busy={phase === "writing" || undefined}
        disabled={off && !phase}
        onPointerDown={(e) => {
          down.current = 0;
          // A finger that stays opens the system's own menus: it only taps.
          if (e.pointerType !== "mouse" || e.button || phase || !ready) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          down.current = performance.now();
          t.press();
        }}
        onPointerUp={() => {
          // Let go to answer the browser's question about the microphone: it goes on.
          if (down.current && performance.now() - down.current > HELD && t.phase() === "listening") void t.finish();
        }}
        // The click that ends such a press, if it comes at all, did its work when it began.
        onClick={(e) => !(e.detail && down.current) && press()}
      >
        {on ? <i /> : <I n="mic" z={17} />}
      </button>
      {phase && (
        <div class="mic-strip">
          {phase === "listening" && (
            <span class="mic-l" aria-hidden="true" ref={bars}>
              <i />
              <i />
              <i />
              <i />
              <i />
            </span>
          )}
          {phase === "writing" && <i class="spin" />}
          <span class="cut" role="status">
            {phase === "opening"
              ? "Waiting for the microphone"
              : phase === "listening"
                ? "Listening"
                : phase === "writing"
                  ? "Writing it down"
                  : "Not written down yet"}
          </span>
          {phase === "listening" && (
            <span class="t3 mic-t" aria-hidden="true">
              {clock(sec)}
            </span>
          )}
          <span class="sp" />
          {phase === "kept" && (
            <Btn s k="g" on={() => ((once.current = ""), ready ? void t.finish() : setAsk(true))}>
              Try again
            </Btn>
          )}
          <Btn s k="g" on={() => (t.cancel(), btn.current?.focus({ preventScroll: true }))}>
            {phase === "kept" ? "Discard" : "Cancel"}
          </Btn>
        </div>
      )}
      {ask && (
        <Engine
          d={d}
          kept={phase === "kept"}
          close={(go) => {
            setAsk(false);
            if (go && phase === "kept") void t.finish(once.current);
            else if (go) t.press();
          }}
        />
      )}
    </>
  );
}

// Engine asks before the download, shows it, and goes on with what one came for.
function Engine({ d, kept, close }: { d: Dictation; kept: boolean; close: (go: boolean) => void }) {
  const [fail, setFail] = useState("");
  const get = () => {
    setFail("");
    download().catch((e) => setFail(String((e as Error)?.message ?? e)));
  };
  // It may have changed since the page asked: Hex installed, or a download that another device began.
  useEffect(
    () =>
      void load().then(
        (x) => x.busy && get(),
        () => {},
      ),
    [],
  );
  const err = fail || (d.busy ? "" : d.error);
  const ready = d.ready || (!!next(d) && !kept);
  const names = d.languages.map((l) => NAMES[l] ?? l);
  return (
    <Dialog
      open
      t="Talk instead of typing"
      close={() => close(false)}
      foot={
        <>
          <Btn k="g" on={() => close(false)}>
            {d.busy ? "Hide" : "Not now"}
          </Btn>
          {ready ? (
            <Btn k="p" i="mic" on={() => close(true)}>
              {kept ? "Write it down" : "Start talking"}
            </Btn>
          ) : (
            <Btn k="p" load={d.busy} on={get}>
              {d.busy ? `${mb(d.got)} of ${mb(d.size)} MB` : `Download ${mb(d.size)} MB`}
            </Btn>
          )}
        </>
      }
    >
      {ready ? (
        <p role="status">The speech engine is ready.</p>
      ) : (
        <>
          <p>
            Smithy needs a speech engine for this. TinyASR is a small one, made by Telegram: {mb(d.size)} MB, downloaded
            once from Hugging Face to the computer where Smithy runs. It knows {names.slice(0, -1).join(", ")} and{" "}
            {names[names.length - 1]}.
          </p>
          <p>What you say is written down there. It goes nowhere else and is not kept.</p>
          {d.hex_why && <p>{d.hex_why}</p>}
        </>
      )}
      {err && (
        <p class="mic-err" role="alert">
          {err.replace(/^./, (x) => x.toUpperCase())}
        </p>
      )}
    </Dialog>
  );
}
