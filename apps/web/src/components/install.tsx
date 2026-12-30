// The question before an agent is installed: the exact command that will run, and the other ways to do it
// that this machine has (docs/harnesses.md, Install an agent).
import { useEffect, useState } from "preact/hooks";
import { Btn, Dialog } from "../kit/kit";
import { type Ready, WAY } from "../lib/setup";
import { agentName } from "../lib/store";
import "./install.css";

export function InstallAsk({
  r,
  where,
  close,
  on,
}: {
  r: Ready | null; // the agent it asks about, null while it asks nothing
  where: string;
  close: () => void;
  on: (r: Ready, way: string) => void;
}) {
  const [way, setWay] = useState("");
  // What it says stays while the window goes away.
  const [last, setLast] = useState(r);
  useEffect(() => {
    if (r) (setLast(r), setWay(r.ways?.[0]?.with ?? ""));
  }, [r]);
  const ways = last?.ways ?? [];
  return (
    <Dialog
      open={!!r}
      close={close}
      t={`Install ${last?.display || agentName(last?.name ?? "")}?`}
      w={520}
      foot={
        <>
          <Btn k="g" on={close}>
            Cancel
          </Btn>
          <Btn k="p" i="down" on={() => (close(), last && on(last, way))}>
            Install
          </Btn>
        </>
      }
    >
      <p>{ways.length > 1 ? `Choose how. The command runs on ${where}.` : `This command runs on ${where}.`}</p>
      {ways.length > 1 ? (
        <div class="ways" role="radiogroup" aria-label="How to install it">
          {ways.map((w) => (
            <button
              type="button"
              class="ro"
              role="radio"
              key={w.with}
              aria-checked={w.with === way}
              onClick={() => setWay(w.with)}
            >
              <i />
              <span class="tx">
                <b>{WAY[w.with] ?? w.with}</b>
                <code>{w.command}</code>
              </span>
            </button>
          ))}
        </div>
      ) : (
        <code class="ways-one">{ways[0]?.command ?? last?.fix}</code>
      )}
    </Dialog>
  );
}
