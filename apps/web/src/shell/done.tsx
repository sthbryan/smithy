// Who finished while you were in the calm view: what they said last, and room to answer without leaving. One is
// open; the others are a line each.
import { useState } from "preact/hooks";
import { Md } from "../components/md";
import { Btn, I, Who } from "../kit/kit";
import { botTitle } from "../kit/faces";
import { mute, said } from "../lib/bots";
import { sendMessage } from "../lib/live";
import { fails } from "../lib/notify";
import { prose, type Sess, type Store } from "../lib/store";
import { failure } from "../lib/turnmeta";

/** lastWord is the last thing a session said, whole, or why it failed. */
export function lastWord(st: Store, s: Sess): string {
  if (s.status === "failed" && s.detail) return failure(s.detail).text;
  const texts = (st.convo[s.id] ?? []).flatMap((it) =>
    it.kind === "agent"
      ? it.parts.flatMap((p) => (p.kind === "text" && p.text.trim() && !mute(p.text) ? [p.text] : []))
      : [],
  );
  const t = texts.at(-1);
  return t ? prose(s.bot ? said(t) : t).trim() : "";
}

type P = { store: Store; of: Sess[]; close: () => void; drop: (id: string) => void };
export default function Done({ store, of, close, drop }: P) {
  const [cur, setCur] = useState("");
  const [draft, setDraft] = useState<Record<string, string>>({});
  const at = of.find((s) => s.id === cur) ?? of[0];
  const name = (s: Sess) => botTitle(s.bot) || s.title;
  const write = (id: string, t: string) => setDraft((d) => ({ ...d, [id]: t }));
  const t = draft[at.id] ?? "";
  const word = lastWord(store, at);
  const state = (s: Sess) => (s.status === "failed" ? "failed" : "finished");
  return (
    <div class="calm-done">
      <section key={at.id} aria-label={`${name(at)} ${state(at)}`}>
        <header>
          <Who bot={at.bot} bots={at.bots} agent={at.agent} z={30} />
          <a class="cut" href={"#/s/" + encodeURIComponent(at.id)} onClick={close}>
            {name(at)}
          </a>
          <span class="t3">{state(at)}</span>
          <span class="sp" />
          <Btn s k="g" i="x" label="Put it away" on={() => drop(at.id)} />
        </header>
        {word && (
          <div class="calm-said" tabIndex={0} role="region" aria-label={"What " + name(at) + " said"}>
            <Md text={word} sid={at.id} />
          </div>
        )}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const text = t.trim();
            if (!text) return;
            write(at.id, "");
            sendMessage(at.id, text).catch((x) => (write(at.id, text), fails("Could not send it")(x)));
          }}
        >
          <input
            placeholder="Reply"
            aria-label={"Reply to " + name(at)}
            value={t}
            onInput={(e) => (setCur(at.id), write(at.id, e.currentTarget.value))}
          />
          <Btn
            s
            i="up"
            label="Send"
            off={!t.trim()}
            on={(e) => (e.currentTarget as HTMLElement).closest("form")!.requestSubmit()}
          />
        </form>
      </section>
      {of
        .filter((s) => s !== at)
        .map((s) => (
          <button type="button" key={s.id} onClick={() => setCur(s.id)}>
            <Who bot={s.bot} bots={s.bots} agent={s.agent} z={24} />
            <span class="cut">{name(s)}</span>
            <span class="t3">{state(s)}</span>
            <I n="chev" z={13} />
          </button>
        ))}
    </div>
  );
}
