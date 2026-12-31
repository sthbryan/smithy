// Voice input: the microphone in the message box, the language one talks in, and what writes it down.
import { useEffect, useState } from "preact/hooks";
import { Box, Btn, Switch } from "../../kit/kit";
import { change, download, load, mb, remove, useDictation, useNoMic } from "../../lib/dictation";
import { word } from "../../lib/settingwords";
import { desktopTalk, MISSING, type TalkState } from "../../lib/talk";
import { failed, Pick, SRow } from "./parts";

export default function VoiceInput() {
  const d = useDictation();
  const none = useNoMic();
  const [busy, setBusy] = useState(false);
  const get = () => download().catch(failed("Could not download the speech engine"));
  useEffect(
    () =>
      void load().then(
        (x) => void (x.busy && get()),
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
    <Box t="Voice input">
      <SRow
        id="set-mic"
        t="Microphone in the message box"
        d={
          none ? "Not shown here. " + none : "Talk, and the words are written where the cursor is. You still send them."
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
          <SRow
            t="Speech engine"
            d={
              d.hex
                ? "Hex writes it down, on the computer where Smithy runs."
                : d.busy
                  ? `Downloading, ${mb(d.got)} of ${mb(d.size)} MB.`
                  : d.ready
                    ? "Smithy's own writes it down, on the computer where Smithy runs. Install Hex there and it is used instead: it is larger and hears better."
                    : d.error ||
                      `Not downloaded yet: ${mb(d.size)} MB, once. What you say stays on your machines and is not kept.`
            }
          >
            {d.ready ? (
              <Btn k="g" load={busy} on={drop}>
                Remove {mb(d.size)} MB
              </Btn>
            ) : (
              !d.hex && (
                <Btn load={d.busy} on={get}>
                  Download
                </Btn>
              )
            )}
          </SRow>
          <AnyApp />
        </>
      )}
    </Box>
  );
}

// The desktop app's: the same, wherever the cursor is.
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
  const set = (on: boolean, keys: string) => void d.set(on, keys).then(look, failed("Could not save it"));
  return (
    <>
      <SRow
        id="set-talk"
        t="Talk in any app"
        d="Hold two keys in any app, talk and let go: the words are typed where the cursor is. Escape gives up. macOS has to allow it, and again after each update of Smithy."
      >
        <Switch label="Talk in any app" on={s.on} set={(on) => set(on, s.keys)} />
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
    </>
  );
}
