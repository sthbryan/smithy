// Writing by talking: whether this page may listen, the recording, and the steps from a press to text.
// This machine's daemon writes it down (package dictation), also while the page is on a picked server; in the Mac app the
// Mac itself does when the person chose that.
import { useEffect, useState } from "preact/hooks";
import type { Dictation, DictationChange, DictationModels, Written } from "./api.gen";
import { api } from "./auth";
import { getJSON, send } from "./client";
import { isDesktop } from "./homeart";
import { desktopSpeech } from "./talk";
import worklet from "./micworklet.js?url&no-inline";

export const RATE = 16000;
const PATH = "/v1/dictation";
export const mb = (n: number) => Math.round(n / 1e6);

/** NAMES are the languages of all engines together; each knows some of them. */
export const NAMES: Record<string, string> = {
  en: "English",
  es: "Spanish",
  it: "Italian",
  pt: "Portuguese",
  de: "German",
  fr: "French",
  nl: "Dutch",
  pl: "Polish",
};

let now: Dictation | undefined;
const seen = new Set<() => void>();
const took = (d: Dictation) => {
  now = d;
  for (const f of seen) f();
  return d;
};
export const load = () => getJSON<Dictation>(PATH).then(took);
export const change = (c: DictationChange) => send<Dictation>("PUT", PATH, c).then(took);
/** models are the ones the person's own speech server says it has. */
export const models = () => getJSON<DictationModels>(PATH + "/models");
/** Pack is an engine that Smithy downloads. */
export type Pack = "tinyasr" | "whistle" | "bloodasr";
/** pack is how the download of that engine stands; undefined when the daemon is older than the engine. */
export const pack = (d: Dictation, e: Pack) => (e === "tinyasr" ? d : d[e]);
const files = (e: Pack) => `${PATH}/engine?engine=${e}`;
export const remove = (e: Pack = "tinyasr") => send<Dictation>("DELETE", files(e)).then(took);
/** download brings the engine to the daemon's machine; the state follows it until it is there. */
export async function download(e: Pack = "tinyasr"): Promise<Dictation> {
  let d = await send<Dictation>("POST", files(e)).then(took);
  while (pack(d, e)?.busy) {
    await new Promise((ok) => setTimeout(ok, 500));
    d = await load();
  }
  return d;
}

/** next is the engine that will be asked, "" when it is not there yet. A daemon from before the choice does not say. */
export const next = (d: Dictation) => d.next ?? (d.hex ? "hex" : d.ready ? "tinyasr" : "");
/** lang is the one language for an engine that has to be told one, "" when nobody said. */
export const lang = (d: Dictation) => (d.language === "auto" ? d.speaks : d.language);

const speech = () => desktopSpeech(window as Parameters<typeof desktopSpeech>[0]);
/** blocked is why the engine the person chose cannot be asked, when no download of ours would help. */
export function blocked(d: Dictation, inApp = !!speech()): string {
  if (d.engine === "mac" && !inApp)
    return "You chose the Mac's own recognizer, which works only in Smithy's Mac app. Here, choose another one.";
  if (d.engine === "hex" && !next(d))
    return d.hex_why || "You chose Hex, and it is not on the computer where Smithy runs.";
  if (d.engine === "whistle" && !d.whistle?.ready) return "You chose Whistle, and it is not downloaded yet.";
  if (d.engine === "bloodasr" && !d.bloodasr?.ready)
    return "You chose BloodASR, and it is not downloaded yet for the language you talk in.";
  if (d.engine === "server" && !d.server?.url) return "You chose a server of your own, and it has no address yet.";
  if (d.engine === "command" && !d.command?.line) return "You chose a program of your own, and it has no command yet.";
  if (d.engine === "command" && d.command.why) return `You chose a program of your own, and ${d.command.why}.`;
  return "";
}

/** useDictation is what the daemon says of it, the same for all who show it; undefined until it said so. */
export function useDictation(): Dictation | undefined {
  const [, again] = useState(0);
  useEffect(() => {
    const f = () => again((n) => n + 1);
    seen.add(f);
    if (!now) load().catch(() => {}); // an older daemon has none: no button
    return () => void seen.delete(f);
  }, []);
  return now;
}

type Win = {
  isSecureContext: boolean;
  navigator: { mediaDevices?: Pick<MediaDevices, "getUserMedia" | "enumerateDevices"> };
};
/** noMic is why this page cannot listen, "" when it can. A browser lists a microphone, without its name, before it may be used. */
export async function noMic(w: Win): Promise<string> {
  if (!w.isSecureContext)
    return "Browsers give the microphone only to pages on https or on this computer. Open Smithy by its https address, or in the desktop app.";
  const m = w.navigator.mediaDevices;
  if (!m?.getUserMedia) return "This browser does not give pages the microphone.";
  const l = await m.enumerateDevices().catch(() => undefined);
  return l && !l.some((d) => d.kind === "audioinput") ? "No microphone is connected to this device." : "";
}

/** useNoMic is noMic kept up to date while microphones come and go; undefined until it is known. */
export function useNoMic(): string | undefined {
  const [why, set] = useState<string>();
  useEffect(() => {
    const look = () => void noMic(window).then(set);
    look();
    const m = navigator.mediaDevices as MediaDevices | undefined;
    m?.addEventListener("devicechange", look);
    addEventListener("focus", look);
    return () => (m?.removeEventListener("devicechange", look), removeEventListener("focus", look));
  }, []);
  return why;
}

/** refused says what to do about a microphone that did not open. */
export function refused(e: unknown, w: object = window, agent = navigator.userAgent): string {
  const { name = "", message = String(e) } = (e ?? {}) as Error;
  if (name === "NotFoundError") return "No microphone was found. Connect one and press again.";
  if (name === "NotReadableError") return "The microphone does not answer. Another app may be using it.";
  if (name !== "NotAllowedError") return "The microphone did not open: " + message;
  const mac = /Mac/.test(agent) && !/iPhone|iPad/.test(agent);
  const system = mac ? "System Settings > Privacy & Security > Microphone" : "your system's privacy settings";
  if (isDesktop(w)) return `Smithy may not use the microphone. Allow it in ${system}, then open Smithy again.`;
  if (/system/i.test(message)) return `Your system keeps the microphone from this browser. Allow it in ${system}.`;
  return "The microphone is blocked for this page. Allow it in the browser's settings for this site, beside the address, then press again.";
}

/** Rec is a microphone that is on. close turns it off; what it heard has been handed over by then. */
export type Rec = { close: () => void };
type Hears = (pcm: Int16Array, peak: number) => void;

/** listen opens the microphone; gone runs when it is taken away. */
export async function listen(heard: Hears, gone: () => void): Promise<Rec> {
  const ctx = new AudioContext(); // before the wait: Safari starts one only in answer to a press
  let stream: MediaStream | undefined;
  const close = () => {
    for (const t of stream?.getTracks() ?? []) t.stop();
    void ctx.close().catch(() => {});
  };
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
    });
    await ctx.audioWorklet.addModule(worklet);
    await ctx.resume();
    const low = () => new BiquadFilterNode(ctx, { type: "lowpass", frequency: 7000 });
    const mic = new AudioWorkletNode(ctx, "mic", { numberOfOutputs: 1, channelCount: 1, channelCountMode: "explicit" });
    mic.port.onmessage = (e: MessageEvent<{ pcm: Int16Array; peak: number }>) => heard(e.data.pcm, e.data.peak);
    ctx.createMediaStreamSource(stream).connect(low()).connect(low()).connect(mic).connect(ctx.destination); // silence, and what makes it run
    stream.getAudioTracks()[0].addEventListener("ended", gone);
    return { close };
  } catch (e) {
    close();
    throw e;
  }
}

/** base64 is samples as the daemon takes them: 16 bits, the low byte first. */
export function base64(parts: Int16Array[]): string {
  let s = "";
  for (const p of parts) {
    const v = new DataView(new ArrayBuffer(p.length * 2));
    p.forEach((x, i) => v.setInt16(2 * i, x, true));
    s += String.fromCharCode(...new Uint8Array(v.buffer));
  }
  return btoa(s);
}

/** warm has the engine load while one talks; without it the first words of a while take half a second longer. */
export const warm = () =>
  void (now?.engine === "mac" ? speech()?.state(lang(now), true) : send("POST", PATH + "/warm").catch(() => {}));

/** NoEngine: there is nothing on that machine yet that can write it down. */
export class NoEngine extends Error {}
/** Heard is the words, who wrote them down and in how many ms. note says that another engine failed first, and why. */
export type Heard = { text: string; engine: string; note: string; ms: number };
/** writeDown has the engine of the settings write it down, or this once another. What it throws can be read by people. */
export async function writeDown(parts: Int16Array[], signal: AbortSignal, engine = ""): Promise<Heard> {
  const begun = performance.now();
  const done = (w: Partial<Written>) => ({
    text: w.text ?? "",
    engine: w.engine ?? "",
    note: w.note ?? "",
    ms: performance.now() - begun,
  });
  const mac = speech();
  if (now && mac && (engine || now.engine) === "mac")
    return done({ text: await mac.hear(base64(parts), lang(now)), engine: "The Mac's own recognizer" });
  const r = await api(PATH, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ sound: base64(parts), engine: engine || undefined }),
    signal,
  }).catch((e) => {
    throw new Error("Could not write it down: " + String((e as Error)?.message ?? e));
  });
  const w = (await r.json().catch(() => ({}))) as Partial<Written>;
  if (w.no_engine) throw new NoEngine();
  if (!r.ok) throw new Error(w.error || `Could not write it down: HTTP ${r.status}`);
  return done(w);
}

// kept is sound that is not written down yet, because the engine is missing or something failed.
export type Phase = "" | "opening" | "listening" | "writing" | "kept";
type Deps = {
  listen: typeof listen;
  write: typeof writeDown;
  most: number;
  // cue is what one hears as it begins to listen, and as it stops to write it down.
  cue?: (k: "mic" | "stop") => void;
};
type Out = {
  phase: (p: Phase) => void;
  level: (peak: number) => void;
  seconds: (n: number) => void;
  text: (h: Heard) => void;
  error: (why: string) => void;
  noEngine: () => void;
};
export type Talk = ReturnType<typeof talk>;

/** talk goes from a press to text. cancel is good at any moment: nothing comes out after it. */
export function talk({ listen, write, most, cue }: Deps, out: Out) {
  let phase: Phase = "";
  let turn = 0; // what comes back to an older turn is dropped
  let rec: Rec | undefined;
  let parts: Int16Array[] = [];
  let n = 0;
  let stop = new AbortController();
  const to = (p: Phase) => {
    if (p === "listening") cue?.("mic");
    else if (p === "writing" && phase === "listening") cue?.("stop");
    out.phase((phase = p));
  };
  const off = () => (rec?.close(), (rec = undefined));

  const start = async () => {
    const mine = ++turn;
    parts = [];
    n = 0;
    to("opening");
    try {
      const r = await listen(
        (pcm, peak) => {
          if (mine !== turn || phase !== "listening") return;
          parts.push(pcm);
          const s = Math.floor((n + pcm.length) / RATE);
          if (s !== Math.floor(n / RATE)) out.seconds(s);
          n += pcm.length;
          out.level(peak);
          if (n >= (most - 1) * RATE) void finish();
        },
        () => mine === turn && phase === "listening" && void finish(),
      );
      if (mine !== turn) return r.close();
      rec = r;
      out.seconds(0);
      to("listening");
    } catch (e) {
      if (mine !== turn) return;
      to("");
      out.error(refused(e));
    }
  };

  /** finish turns the microphone off and has what was said written down; it is also how to try again, with another engine too. */
  const finish = async (engine = "") => {
    if (phase !== "listening" && phase !== "kept") return;
    const mine = turn;
    off();
    if (!n) return to("");
    stop = new AbortController();
    to("writing");
    try {
      const h = await write(parts, stop.signal, engine);
      if (mine !== turn) return;
      parts = [];
      to("");
      if (h.text) out.text(h);
      else out.error("No words were heard. Check that the right microphone is on, and try again.");
    } catch (e) {
      if (mine !== turn) return;
      to("kept");
      if (e instanceof NoEngine) out.noEngine();
      else out.error(String((e as Error)?.message ?? e));
    }
  };

  const cancel = () => {
    turn++;
    off();
    parts = [];
    stop.abort();
    if (phase) to("");
  };
  /** press is the button: it starts, and pressed again it stops and writes. */
  const press = () => void (phase === "" ? start() : phase === "opening" ? cancel() : finish());
  return { press, finish, cancel, phase: () => phase };
}

/** insert puts what was said in place of the selection, with the spaces it needs around it. */
export function insert(text: string, from: number, to: number, said: string): { text: string; caret: number } {
  const a = text.slice(0, from);
  const b = text.slice(to);
  const head = a + (a && !/[\s([{"'¿¡/@]$/.test(a) ? " " : "") + said;
  return { text: head + (b && !/^[\s.,;:!?)\]}"']/.test(b) ? " " : "") + b, caret: head.length };
}
