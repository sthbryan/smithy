// What writes down your voice, of one's own: a speech server, or a program on the computer where Smithy runs.
import { useEffect, useState } from "preact/hooks";
import { Btn } from "../../kit/kit";
import type { Dictation, DictationChange, DictationModels } from "../../lib/api.gen";
import { copyText } from "../../lib/copy";
import { change, models } from "../../lib/dictation";
import { failed, SRow, Txt } from "./parts";

/** goes is where the sound goes with a server of one's own, in a few words. */
export function goes(d: Dictation): string {
  const to = d.server.goes;
  return !to
    ? "Goes to the address you give"
    : to === "here"
      ? "Stays on your computer"
      : to === "network"
        ? "Stays on your network"
        : `Goes to ${to}`;
}

const put = (c: DictationChange) => void change(c).catch(failed("Could not save it"));

const Example = ({ of, text }: { of: string; text: string }) => (
  <span class="set-eg">
    <code>{text}</code>
    <Btn s k="g" i="copy" label={"Copy the example for " + of} on={() => copyText(text)} />
  </span>
);

/** Own is what the chosen one needs, and nothing while another is chosen. */
export function Own({ d }: { d: Dictation }) {
  if (d.engine === "server" && d.server) return <Server d={d} />;
  if (d.engine === "command" && d.command) return <Program d={d} />;
  return null;
}

// Value is a setting one can change here, or only read from a device that is paired.
const Value = ({ d, v, ...p }: { d: Dictation } & Parameters<typeof Txt>[0]) =>
  d.editable ? <Txt v={v} {...p} /> : <code class="set-ro">{v || "Not set"}</code>;
const ELSEWHERE = "You can change it on the computer where Smithy runs.";

function Server({ d }: { d: Dictation }) {
  const { url, model, key, goes: to } = d.server;
  const [has, setHas] = useState<DictationModels | null>(null);
  useEffect(() => {
    let on = true;
    setHas(null);
    if (url)
      void models().then(
        (m) => on && setHas(m),
        () => {},
      );
    return () => void (on = false);
  }, [url, key]);
  return (
    <div class="set-own">
      <SRow
        wide
        t="Address"
        d={
          <>
            {!url
              ? "Up to /v1, such as http://127.0.0.1:8080/v1. On your own network http is fine, elsewhere https."
              : to === "here"
                ? "The sound stays on the computer where Smithy runs."
                : to === "network"
                  ? "The sound stays on your network."
                  : `The sound goes to ${to}.`}
            {!d.editable && " " + ELSEWHERE}
          </>
        }
      >
        <Value
          d={d}
          label="Address of the speech server"
          placeholder="http://127.0.0.1:8080/v1"
          v={url}
          set={(server) => put({ server })}
        />
      </SRow>
      {url && (
        <>
          <SRow
            wide
            t="Model"
            d={
              has?.error ? (
                <span class="set-bad" role="status">{`Could not ask for its models: ${has.error}.`}</span>
              ) : has?.models.length ? (
                "Choose one the server has, or write a name."
              ) : (
                "Only if the server asks for one."
              )
            }
          >
            <Value
              d={d}
              label="Model of the speech server"
              placeholder="None"
              v={model}
              of={has?.models}
              set={(model) => put({ model })}
            />
          </SRow>
          <SRow
            wide={!key}
            t="Key"
            d={key ? "Stored with your other keys. It is not shown again." : "Only if the server asks for one."}
          >
            {!d.editable ? null : key ? (
              <Btn k="g" on={() => put({ key: "" })}>
                Remove key
              </Btn>
            ) : (
              <Key />
            )}
          </SRow>
        </>
      )}
      {!url && (
        <SRow
          wide
          t="For example"
          d="The server of whisper.cpp, with a model you downloaded. Its address is then http://127.0.0.1:8080/v1."
        >
          <Example
            of="whisper.cpp"
            text="whisper-server -m ~/models/ggml-small.bin -l auto --inference-path /v1/audio/transcriptions"
          />
        </SRow>
      )}
    </div>
  );
}

function Key() {
  const [v, set] = useState("");
  return (
    <form class="set-txt" onSubmit={(e) => (e.preventDefault(), v && put({ key: v }))}>
      <input
        class="inp"
        type="password"
        aria-label="Key of the speech server"
        placeholder="None"
        autoComplete="off"
        value={v}
        onInput={(e) => set(e.currentTarget.value)}
      />
      {v && (
        <button type="submit" class="btn p">
          Save
        </button>
      )}
    </form>
  );
}

function Program({ d }: { d: Dictation }) {
  const { line, why } = d.command;
  return (
    <div class="set-own">
      <SRow
        wide
        t="Command"
        d={
          line && why ? (
            <span class="set-bad" role="status">
              {why.replace(/^./, (x) => x.toUpperCase())}.
            </span>
          ) : (
            <>
              {
                "{file} becomes the sound, a WAV file, and {language} the code of the language you chose, or auto. The program prints the words, or JSON with them in “text”."
              }
              {!d.editable && " " + ELSEWHERE}
            </>
          )
        }
      >
        <Value
          d={d}
          label="Command that writes it down"
          placeholder="my-program {file}"
          v={line}
          set={(command) => put({ command })}
        />
      </SRow>
      {!line && (
        <SRow wide t="For example" d="whisper.cpp, with a model you downloaded, and WhisperKit on a Mac.">
          <Example of="whisper.cpp" text="whisper-cli -m ~/models/ggml-small.bin -l {language} -nt -f {file}" />
          <Example of="WhisperKit" text="whisperkit-cli transcribe --audio-path {file}" />
        </SRow>
      )}
    </div>
  );
}

/** Apps is for who dictates with an app already. */
export const Apps = () => (
  <p class="set-note">
    Do you dictate with Wispr Flow, superwhisper, Handy, VoiceInk or FluidVoice? They type into Smithy as into any app:
    there is nothing to set up here.
  </p>
);
