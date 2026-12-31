// The desktop app's half of voice input: talking to type in other apps (apps/desktop talk.rs), and the Mac's own
// recognizer (speech.rs). A browser has neither.
import { desktopShell } from "./servers";

export type TalkState = {
  supported: boolean;
  on: boolean;
  keys: string;
  pairs: [id: string, name: string][];
  missing: "" | "microphone" | "accessibility";
};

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
      set: (on: boolean, keys: string) => inv("set_talk", { on, keys }),
      permit: () => inv("permit_talk"),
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

/** MISSING is the one line about what macOS does not let the app do yet, by TalkState.missing. */
export const MISSING = {
  microphone: "macOS does not let Smithy use the microphone yet.",
  accessibility:
    "macOS does not let Smithy see the keys and type in other apps yet (Accessibility). Is Smithy on in that list already? Remove it there and allow it again.",
};
