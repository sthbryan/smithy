// Kanti Tiny, the voice that is part of Smithy: this machine's daemon makes the sound (package speech), the page plays
// it. It speaks English only.
import type { Voiced } from "./api.gen";
import { postJSON } from "./client";
import { langOf } from "./voice";

export const KANTI = "Kanti Tiny";

/** english says whether text is for it. One too short to tell is when it has only English letters and the person's
 * device is in English. */
export function english(text: string, mine: readonly string[] = navigator.languages): boolean {
  const lang = langOf(text);
  return lang === "en" || (!lang && /^en\b/.test(mine[0] ?? "") && !/[^\0-\x7f‘’“”–—…]/.test(text));
}

const MOST = 280; // letters at a time: some twenty seconds, which take a tenth of one to make
/** pieces are paragraphs cut where a sentence ends, else between words, so that the first is heard at once. */
export function pieces(parts: string[]): string[] {
  const out: string[] = [];
  for (const p of parts) {
    let rest = p;
    while (rest.length > MOST) {
      const head = rest.slice(0, MOST);
      const end = Math.max(...[...head.matchAll(/[.!?;:]["')\]]*\s/g)].map((m) => m.index + m[0].length), 0);
      const at = end || head.lastIndexOf(" ") + 1 || MOST;
      out.push(rest.slice(0, at).trim());
      rest = rest.slice(at);
    }
    if (rest.trim()) out.push(rest.trim());
  }
  return out;
}

const samples = (sound: string): Float32Array<ArrayBuffer> => {
  const raw = atob(sound);
  const b = Uint8Array.from(raw, (c) => c.charCodeAt(0));
  return Float32Array.from(new Int16Array(b.buffer, 0, b.length >> 1), (x) => x / 32768);
};

const PAUSE = 0.2; // seconds between two pieces
const AHEAD = 20; // seconds of sound that wait their turn

/** read plays parts one after the other on ctx, which was made in the press that asked for it, and closes it. It settles
 * when the last was heard, or when ctx was closed to stop it; it fails when nothing could be read. */
export async function read(ctx: AudioContext, parts: string[]): Promise<void> {
  const open = () => ctx.state !== "closed";
  try {
    let at = 0;
    let why: unknown;
    for (const text of pieces(parts)) {
      const v = await postJSON<Voiced>("/v1/speech", { text }).catch((e: unknown) => void (why = e));
      if (!open()) return;
      if (!v?.sound) continue; // one piece without words does not end the rest
      const x = samples(v.sound);
      const b = ctx.createBuffer(1, x.length, v.rate ?? 24000);
      b.copyToChannel(x, 0);
      const s = ctx.createBufferSource();
      s.buffer = b;
      s.connect(ctx.destination);
      at = Math.max(at, ctx.currentTime + 0.02);
      s.start(at);
      at += b.duration + PAUSE;
      while (open() && at - ctx.currentTime > AHEAD) await sleep(500);
    }
    if (!at) throw why ?? new Error("there is nothing to read");
    while (open() && ctx.currentTime < at - PAUSE) await sleep(100);
  } finally {
    if (open()) void ctx.close();
  }
}
const sleep = (ms: number) => new Promise((ok) => setTimeout(ok, ms));
