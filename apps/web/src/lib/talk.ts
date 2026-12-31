// The desktop app's half of voice input: talking to type in other apps (apps/desktop talk.rs), and the Mac's own
// recognizer (speech.rs). A browser has neither.
import { desktopShell } from "./servers";

export type TalkState = {
  supported: boolean;
  on: boolean;
  keys: string;
  pairs: [id: string, name: string][];
  missing: "" | "microphone" | "accessibility";
  // From here on, an app from before keys of one's own has none of it.
  /** name is the keys in the middle of a sentence, warn what else uses them. */
  name?: string;
  warn?: string;
  mode?: TalkMode;
  /** rest is that a small sign stays on the screen. */
  rest?: boolean;
  /** forgot is that macOS allowed it before an update, asked that it put its question since the app started. */
  forgot?: boolean;
  asked?: boolean;
};
export type TalkMode = "hold" | "tap" | "double";
/** TalkSeen is whether the keys are held now, how often they were seen, and what came of it. */
export type TalkSeen = { down: boolean; times: number; doing: "" | "listening" | "writing" | "note" };

/** talkState reads the shell's reply; anything else, such as an older app's, is "not here". */
export function talkState(v: unknown): TalkState | null {
  const s = v as TalkState | null;
  return s?.supported === true && Array.isArray(s.pairs) ? s : null;
}

/** desktopTalk is that switch, null in a browser. */
export function desktopTalk(w: Parameters<typeof desktopShell>[0]) {
  const inv = desktopShell(w);
  return (
    inv && {
      get: () => inv("talk_state").then(talkState, () => null),
      set: (on: boolean, keys: string, mode?: TalkMode, rest?: boolean) => inv("set_talk", { on, keys, mode, rest }),
      permit: () => inv("permit_talk"),
      /** record waits for the keys the person presses, null when they left it. */
      record: () => inv("record_talk") as Promise<{ keys?: string; why?: string } | null>,
      leave: () => inv("leave_talk"),
      seen: () => inv("talk_seen") as Promise<TalkSeen>,
    }
  );
}

// MacSpeech is the Mac's own recognizer: the language it takes, and what keeps it from writing ("" when nothing does).
export type MacSpeech = { supported: boolean; language: string; why: string };

/** desktopSpeech is that recognizer, null in a browser. lang is a code, "" for the system's own; ask lets macOS put its question. */
export function desktopSpeech(w: Parameters<typeof desktopShell>[0]) {
  const inv = desktopShell(w);
  return (
    inv && {
      state: (lang: string, ask = false) =>
        inv("mac_speech", { lang, ask }).then(
          (s) => ((s as MacSpeech | null)?.supported === true ? (s as MacSpeech) : null),
          () => null, // an app from before it
        ),
      hear: (sound: string, lang: string) => inv("mac_hear", { sound, lang }) as Promise<string>,
    }
  );
}

/** MODES are the ways to use the keys, with a line on each about these keys. */
export const MODES: [id: TalkMode, name: string, line: (keys: string) => string][] = [
  ["hold", "Hold", (k) => `Hold ${k} while you talk. Let go to finish.`],
  [
    "tap",
    "Tap",
    (k) => `Press ${k} once to start and once more to finish. It ends by itself after 20 seconds of silence.`,
  ],
  [
    "double",
    "Double tap",
    (k) => `Press ${k} twice quickly to start and once to finish. It ends by itself after 20 seconds of silence.`,
  ],
];

/** blockedBy is why talking to type does not work now, what to do about it and the button's name; null when it works. */
export function blockedBy(s: TalkState): { t: string; d: string; act: string } | null {
  if (!s.on || !s.missing) return null;
  if (s.missing === "microphone")
    return {
      t: "Not working: macOS keeps the microphone from Smithy",
      d: "Allow it and this page sees it at once.",
      act: "Allow the microphone",
    };
  if (s.asked)
    return {
      t: "Almost there: turn Smithy on",
      d: "In System Settings > Privacy & Security > Accessibility, turn on Smithy. This page sees it at once.",
      act: "Open System Settings",
    };
  return s.forgot
    ? {
        t: "Not working: macOS forgot its permission with the update",
        d: "System Settings may still show Smithy as on, but that is for the version before. This button clears the old entry and has macOS ask again.",
        act: "Allow again",
      }
    : {
        t: "Not working yet: macOS keeps your keys from Smithy",
        d: "Smithy needs Accessibility to see these keys and to type in other apps. If it is on in System Settings already, that is for an earlier version: this button clears it and has macOS ask.",
        act: "Allow",
      };
}

/** seenLine is the live line while one tries the keys. before is how often they were seen as the page opened. */
export function seenLine(s: TalkState, v: TalkSeen | null, before: number): { t: string; ok: boolean } {
  const k = s.name ?? "the keys";
  if (v?.doing === "listening") return { t: `Smithy sees ${k} and listens. Say something.`, ok: true };
  if (v?.doing === "writing") return { t: "Writing it down.", ok: true };
  if (v?.down) return { t: `Smithy sees ${k}.`, ok: true };
  if (v && v.times > before)
    return s.missing
      ? { t: `Smithy saw ${k} here, but not in other apps until macOS allows it.`, ok: false }
      : { t: `Smithy saw ${k}. It works like this in every app.`, ok: true };
  const how = { hold: "Hold", tap: "Press", double: "Press twice" }[s.mode ?? "hold"];
  return { t: `${how} ${k} now. This line changes when Smithy sees it.`, ok: false };
}
