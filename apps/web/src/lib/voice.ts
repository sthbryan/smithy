import { loadSettings } from "./actions";

// The read-aloud voice: ui.voice, a voice name the browser lists, Smithy's own (lib/kanti), or "" for the system default.
// Read once from the daemon and kept here; the Settings row updates it as it saves.
let chosen = "";
let asked = false;

export function primeVoice() {
  if (asked) return;
  asked = true;
  loadSettings().then(
    (s) => (chosen = s.settings?.find((r) => r.key === "ui.voice")?.value ?? ""),
    () => (asked = false),
  );
}

export const chosenVoice = () => chosen;
export const keepVoice = (name: string) => ((chosen = name), (asked = true));

// The small words that tell a language, for answers read aloud. A language that is not here is read by the default voice.
const SMALL: Record<string, string> = {
  en: "the and is of to in it you that for with this are was not have be on",
  es: "el la los las de que y en un una es por para con no se lo del está ya",
  pt: "o a os as de que e em um uma é por para com não se do da está já",
  fr: "le la les des de que et en un une est pour avec ne pas ce du dans vous",
  de: "der die das und ist nicht ein eine zu mit auf für den von es ich sie wird",
  it: "il la gli le di che e in un una è per con non si del della sono ho",
};

/** langOf is the language of text by its small words, "" when they do not tell. */
export function langOf(text: string): string {
  const said = text.toLowerCase().match(/\p{L}+/gu) ?? [];
  const n = Object.entries(SMALL).map(([l, w]): [string, number] => {
    const has = new Set(w.split(" "));
    return [l, said.filter((x) => has.has(x)).length];
  });
  n.sort((a, b) => b[1] - a[1]);
  return n[0][1] > n[1][1] ? n[0][0] : "";
}

const of = (v: Pick<SpeechSynthesisVoice, "lang">) => v.lang.replace("_", "-");
const base = (l: string) => l.split("-")[0];
// Where the browser names no country for a language, the one most people speak it like.
const COMMON = ["es-419", "es-MX", "es-US", "en-US", "pt-BR", "fr-FR", "de-DE", "it-IT"];
// The good voices of macOS say so in their id; those of eloquence and speech are robots and jokes.
const GOOD: [RegExp, number][] = [
  [/premium/i, 4],
  [/enhanced|natural|neural/i, 3],
  [/eloquence|speech\.synthesis/i, -4],
];

/** voiceOf is the voice to read lang with: the chosen one when it speaks it, else the best that does, else null, the
 * system's default. */
export function voiceOf(
  list: SpeechSynthesisVoice[],
  lang = "",
  name = chosen,
  mine: readonly string[] = navigator.languages,
): SpeechSynthesisVoice | null {
  const picked = list.find((v) => v.name === name);
  if (!lang || (picked && base(of(picked)) === lang)) return picked ?? null;
  const at = (l: string[], v: SpeechSynthesisVoice) => (l.includes(of(v)) ? l.length - l.indexOf(of(v)) : 0);
  const score = (v: SpeechSynthesisVoice) =>
    GOOD.reduce((n, [r, k]) => n + (r.test(v.voiceURI + " " + v.name) ? k : 0), 0) * 100 +
    at(mine as string[], v) * 10 +
    at(COMMON, v) / 10;
  return list.filter((v) => base(of(v)) === lang).sort((a, b) => score(b) - score(a))[0] ?? picked ?? null;
}

/** aloud is what there is to hear in an answer, in paragraphs: no code, no addresses, no marks. */
export const aloud = (md: string): string[] =>
  md
    .replace(/^ {0,3}(```|~~~)[^]*?(^ {0,3}\1.*$|$(?![^]))/gm, "")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/<?https?:\/\/[^\s>)]+>?/g, "")
    .replace(/^[ \t:|-]*-{3,}[ \t:|-]*$/gm, "")
    .replace(
      /^[ \t]*\|(.*)\|[ \t]*$/gm,
      (_, r: string) =>
        r
          .split("|")
          .map((c) => c.trim())
          .filter(Boolean)
          .join(", ") + ".",
    )
    .replace(/^[ \t]*(#{1,6}|>|[-*+])[ \t]+/gm, "")
    .replace(/\*\*|__|`|~~/g, "")
    .replace(/(^|\s)[*_](\S[^*_\n]*)[*_](?=\W|$)/g, "$1$2")
    .split(/\n+/)
    .map((x) => x.trim())
    .filter((x) => /[\p{L}\p{N}]/u.test(x));

// voices lists the browser's voices; some browsers fill the list only after voiceschanged, and
// some never fire it, so an empty list settles after a short wait.
export function voices(): Promise<SpeechSynthesisVoice[]> {
  if (typeof speechSynthesis === "undefined") return Promise.resolve([]);
  const now = speechSynthesis.getVoices();
  if (now.length) return Promise.resolve(now);
  return new Promise((done) => {
    const end = () => (
      speechSynthesis.removeEventListener("voiceschanged", end),
      clearTimeout(t),
      done(speechSynthesis.getVoices())
    );
    const t = setTimeout(end, 1500);
    speechSynthesis.addEventListener("voiceschanged", end);
  });
}
