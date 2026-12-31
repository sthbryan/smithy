// Talking in any app: the desktop app's half of voice input (apps/desktop talk.rs). A browser has none.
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

/** MISSING is the one line about what macOS does not let the app do yet, by TalkState.missing. */
export const MISSING = {
  microphone: "macOS does not let Smithy use the microphone yet.",
  accessibility:
    "macOS does not let Smithy see the keys and type in other apps yet (Accessibility). Is Smithy on in that list already? Remove it there and allow it again.",
};
