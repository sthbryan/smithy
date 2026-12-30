// Taking smithy off this computer: what goes, what stays, and the two ways to do it. The plan is the
// daemon's, the same `smithy uninstall` lists in a terminal.
import { useEffect, useState } from "preact/hooks";
import { Box, Btn, Empty, I, type Icon, Row, Switch } from "../../kit/kit";
import { currentServer } from "../../lib/auth";
import { bytes } from "../../lib/storage";
import {
  type Line,
  linesOf,
  loadUninstall,
  sizeOf,
  startUninstall,
  stops,
  type Uninstall,
  where,
} from "../../lib/uninstall";
import { showGone } from "../../components/gone";
import { Loading } from "../../components/loading";
import { Failed } from "../failed";
import { copy, Field, Modal, SRow, why } from "./parts";

const WORD = "remove";

const NEVER: [Icon, string, string][] = [
  ["folder", "Your projects", "Their files, their branches and their worktrees."],
  ["terminal", "Your coding agents", "Claude Code, Codex and the others, with their logins and the tools they use."],
];

function Confirm({
  p,
  everything,
  close,
  again,
}: {
  p: Uninstall;
  everything: boolean;
  close: () => void;
  again: () => void;
}) {
  const [typed, setTyped] = useState("");
  const [serve, setServe] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const sure = !everything || typed.trim().toLowerCase() === WORD;
  const go = async (e?: Event) => {
    e?.preventDefault();
    if (!sure || busy) return;
    setBusy(true);
    setErr("");
    try {
      const { log } = await startUninstall(everything, serve, p.busy);
      showGone({ plan: p, everything, log });
    } catch (x) {
      setBusy(false);
      if (why(x) === "smithy is working") again();
      else setErr(why(x));
    }
  };
  return (
    <Modal
      t={everything ? "Remove everything?" : "Remove smithy from this computer?"}
      close={close}
      foot={
        <>
          <Btn k="g" on={close}>
            Keep smithy
          </Btn>
          <Btn k="d" load={busy} off={!sure || busy} on={() => void go()}>
            {everything ? "Remove everything" : "Remove smithy"}
          </Btn>
        </>
      }
    >
      <form class="set-gone" onSubmit={(e) => void go(e)}>
        {p.busy && <p class="set-err">{stops(p)}</p>}
        <p>
          {everything
            ? "Your bots, chats, plans and keys are deleted with smithy, and there is no way to get them back."
            : `smithy stops and goes. Your bots, chats, plans and keys stay in ${where([p.home], p.home)} for the next time.`}
        </p>
        {p.serve && (
          <SRow t="Turn off tailscale serve too" d={`It sends ${p.serve} to smithy, and would lead nowhere.`}>
            <Switch label="Turn off tailscale serve too" on={serve} set={setServe} />
          </SRow>
        )}
        {everything && (
          <Field
            t={
              <span>
                Type <b class={"set-word" + (sure ? " ok" : "")}>{WORD}</b> to go on
              </span>
            }
          >
            <input
              class="inp"
              placeholder={WORD}
              value={typed}
              autocomplete="off"
              autoCapitalize="none"
              spellcheck={false}
              onInput={(e) => setTyped(e.currentTarget.value)}
            />
          </Field>
        )}
        {err && (
          <p class="set-err" role="alert">
            {err}
          </p>
        )}
      </form>
    </Modal>
  );
}

export default function Remove() {
  const [p, setP] = useState<Uninstall | null>(null);
  const [err, setErr] = useState<{ text: string; status?: number } | null>(null);
  const [ask, setAsk] = useState<"" | "keep" | "all">("");
  const cur = currentServer();
  const load = () =>
    void loadUninstall().then(
      (x) => (setP(x), setErr(null)),
      (e) => setErr({ text: why(e), status: (e as { status?: number }).status }),
    );
  useEffect(() => (cur ? undefined : load()), []);
  if (cur || err?.status === 403)
    return (
      <Box>
        <Empty
          i="trash"
          t="smithy is removed on the computer where it runs"
          d={
            cur
              ? `Go back to this computer to remove its own, or type smithy uninstall on ${cur}.`
              : "Open Settings there, or type smithy uninstall in its terminal. To forget it here, sign out in Devices."
          }
        />
      </Box>
    );
  if (err) return <Failed what="what would go" err={err.text} again={load} />;
  if (!p) return <Loading page={false} label="Looking for what smithy put here" />;
  if (p.refused)
    return (
      <Box>
        <Empty i="trash" t="smithy cannot remove itself here" d={p.refused} />
      </Box>
    );
  const lines = linesOf(p.items);
  const line = (l: Line) => (
    <Row
      key={l.what + l.yours}
      t={l.what}
      d={l.paths.length ? <span title={l.paths.join("\n")}>{where(l.paths, p.home)}</span> : undefined}
      right={l.size > 0 ? <span class="set-size">{bytes(l.size)}</span> : undefined}
    />
  );
  return (
    <>
      <Box>
        <SRow
          id="set-remove"
          t="Remove smithy, keep my things"
          d={`Frees ${bytes(sizeOf(p, false))}. Your bots, chats, plans and keys stay for the next time.`}
        >
          <Btn on={() => setAsk("keep")}>Remove smithy</Btn>
        </SRow>
        <SRow
          id="set-remove-all"
          t="Remove everything"
          d={
            p.home_kept
              ? `Frees ${bytes(sizeOf(p, true))}. ${p.home} stays: ${p.home_kept}.`
              : `Frees ${bytes(sizeOf(p, true))}. As if smithy had never been here.`
          }
        >
          <Btn k="d" on={() => setAsk("all")}>
            Remove everything
          </Btn>
        </SRow>
      </Box>
      <Box t="Goes either way">{lines.filter((l) => !l.yours).map(line)}</Box>
      {lines.some((l) => l.yours) && <Box t="Goes only with everything">{lines.filter((l) => l.yours).map(line)}</Box>}
      <Box t="Stays">
        {p.stays.map((s) => (
          <Row
            key={s.what}
            lead={
              <span class="ic">
                <I n="info" />
              </span>
            }
            t={s.what}
            d={s.command ? <code class="set-wrap">{s.how}</code> : <span class="set-wrap">{s.how}</span>}
            right={
              s.command ? (
                <Btn i="copy" label={"Copy " + s.how} on={() => copy(s.how, "Command copied")}>
                  Copy
                </Btn>
              ) : undefined
            }
          />
        ))}
        {NEVER.map(([i, t, d]) => (
          <Row
            key={t}
            lead={
              <span class="ic">
                <I n={i} />
              </span>
            }
            t={t}
            d={<span class="set-wrap">{d}</span>}
          />
        ))}
      </Box>
      {ask && <Confirm p={p} everything={ask === "all"} close={() => setAsk("")} again={() => (setAsk(""), load())} />}
    </>
  );
}
