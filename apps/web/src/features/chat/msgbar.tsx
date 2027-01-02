// What you can do with an answer: copy it, keep it at hand, hear it, or continue in a copy from it.
// Then who said it, how long it took and when. A pin is kept on this device.
import { useEffect, useRef, useState } from "preact/hooks";
import { type Icon, I } from "../../kit/kit";
import { copyText } from "../../lib/copy";
import { english, KANTI, read } from "../../lib/kanti";
import { notify } from "../../lib/notify";
import { clock } from "../../lib/turnmeta";
import { aloud, chosenVoice, langOf, primeVoice, voiceOf, voices } from "../../lib/voice";

const PINS = "smithy.pins";
const pins = (): string[] => {
  try {
    return JSON.parse(localStorage.getItem(PINS) ?? "[]");
  } catch {
    return [];
  }
};

// What is read now, whichever answer it is of: another press ends it.
let own: AudioContext | null = null;
function hush() {
  if (typeof speechSynthesis !== "undefined") speechSynthesis.cancel();
  if (own && own.state !== "closed") void own.close();
  own = null;
}

type P = { id: string; text: string; who: string; took: string; tps: string; at: string; onFork?: () => void };
export function MsgBar({ id, text, who, took, tps, at, onFork }: P) {
  const [pinned, setPinned] = useState(() => pins().includes(id));
  const [talking, setTalking] = useState(false);
  const turn = useRef(0); // the press that reads now: an older one has nothing more to say
  const speech = typeof speechSynthesis !== "undefined";
  useEffect(primeVoice, []);
  const pin = () => {
    try {
      localStorage.setItem(PINS, JSON.stringify(pinned ? pins().filter((p) => p !== id) : [...pins(), id]));
    } catch {
      /* this page only */
    }
    setPinned(!pinned);
  };
  const say = async () => {
    hush();
    const me = ++turn.current;
    const end = () => turn.current === me && setTalking(false);
    if (talking) return end();
    const parts = aloud(text);
    if (!parts.length) return;
    setTalking(true);
    const all = parts.join(" ");
    const chose = chosenVoice() === KANTI;
    // Smithy's own voice: the chosen one, or the only one where the device has none.
    if (english(all) && (chose || !speech || !speechSynthesis.getVoices().length)) {
      const ctx = new AudioContext(); // before any wait: Safari starts one only in answer to a press
      own = ctx;
      if (chose || !(await voices()).length)
        try {
          await read(ctx, parts);
          return end();
        } catch (e) {
          if (turn.current !== me) return;
          const other = speech && speechSynthesis.getVoices().length > 0;
          notify(`${KANTI} could not read it: ${(e as Error).message}.${other ? " A voice of this device does." : ""}`);
          if (!other) return end();
        }
      if (ctx.state !== "closed") void ctx.close();
    }
    const lang = langOf(all);
    const voice = voiceOf(await voices(), lang);
    if (turn.current !== me) return;
    parts.forEach((p, i) => {
      const u = new SpeechSynthesisUtterance(p);
      u.voice = voice;
      u.lang = voice?.lang ?? lang;
      if (i === parts.length - 1) u.onend = end;
      u.onerror = end;
      speechSynthesis.speak(u);
    });
  };
  const act = (n: Icon, t: string, on: () => void, pressed?: boolean) => (
    <button type="button" class="ib s" aria-label={t} title={t} aria-pressed={pressed} onClick={on}>
      <I n={n} z={15} />
    </button>
  );
  return (
    <div class={pinned || talking ? "acts on" : "acts"}>
      {text && act("copy", "Copy", () => copyText(text))}
      {onFork && act("fork", "Continue in a copy from here", onFork)}
      {act("pin", pinned ? "Do not keep at hand" : "Keep at hand", pin, pinned)}
      {text &&
        (speech || english(text)) &&
        act("sound", talking ? "Stop reading" : "Read aloud", () => void say(), talking)}
      <span class="t3">{[who, took, tps, clock(at)].filter(Boolean).join(" · ")}</span>
    </div>
  );
}
