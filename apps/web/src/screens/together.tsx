// What several bots answer to the same message, one under another as it comes, and a field to write to all of them.
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { useHashLocation } from "wouter-preact/use-hash-location";
import { Md } from "../components/md";
import { DecisionRow } from "../kit/decision";
import { botTitle } from "../kit/faces";
import { Btn, Empty, Face, I, Page } from "../kit/kit";
import { Composer } from "../features/chat/composer";
import { arrived, startSession, useLive } from "../lib/live";
import { fails, notifyError } from "../lib/notify";
import { useMain } from "../lib/prefs";
import { go } from "../lib/router";
import { askAgain, common, failures, gather, type Part, parts, roundAt, who } from "../lib/round";
import { splitAttached } from "../lib/images";
import { stepNow } from "../lib/simple";
import { failure } from "../lib/turnmeta";
import { ago } from "../lib/store";
import "./together.css";

export default function Together() {
  const id = roundAt(useHashLocation()[0]);
  const { store, synced, setup } = useLive();
  const [busy, setBusy] = useState(false);
  const main = useMain();
  const all = parts(store, id);
  if (!all.length)
    return (
      <Page t="Asked together" up="#/new">
        {synced && <Empty i="chat" t="This is not here any more" d="Its conversations were archived or removed." />}
      </Page>
    );
  const question = common(store, id);
  const said = all.filter((p) => p.text);
  const left = all.filter((p) => p.state === "work" || p.state === "ask").length;
  const one = async () => {
    setBusy(true);
    await startSession({ bot: main, dir: all[0].s.dir, message: gather(question, all) }).then(
      async (s) => (await arrived(s.id), go({ name: "session", id: s.id })),
      fails("Could not ask for one answer"),
    );
    setBusy(false);
  };
  const send = async (text: string) => {
    const r = await askAgain(id, text);
    const why = failures(r);
    if (why) notifyError("It did not reach all of them", why);
    return "";
  };
  return (
    <Page
      t={who(all.map((p) => p.s.bot!))}
      up="#/new"
      tools={
        said.length > 1 && (
          <Btn i="merge" load={busy} off={left > 0} on={() => void one()}>
            Make one answer
          </Btn>
        )
      }
    >
      {question && <div class="me tg-me">{splitAttached(question).text}</div>}
      <p class="tg-n t3" role="status">
        {left ? `${all.length - left} of ${all.length} have answered` : "All of them have answered"}
      </p>
      {all.map((p) => (
        <One key={p.s.id} p={p} question={question} />
      ))}
      <div class="tg-c">
        <Composer
          id={id}
          placeholder={`Write to all ${all.length}`}
          skills={setup?.skills ?? []}
          paths={setup?.paths}
          descs={setup?.descs}
          onSend={send}
          onAction={() => {}}
        />
      </div>
    </Page>
  );
}

function One({ p, question }: { p: Part; question: string }) {
  const { store } = useLive();
  const { s } = p;
  const [all, setAll] = useState(false);
  const [long, setLong] = useState(false);
  const r = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (r.current && !all) setLong(r.current.scrollHeight > r.current.clientHeight + 4);
  }, [p.text, all]);
  const name = botTitle(s.bot!);
  return (
    <article class="tg" aria-label={name}>
      <header>
        <Face n={s.bot!} z={32} mood={p.state === "work" ? "busy" : ""} />
        <b class="cut">{name}</b>
        <span class="t3 cut">
          {p.state === "work" ? (
            <span class="shim">{stepNow(store, s)}</span>
          ) : p.state === "ask" ? (
            "Needs you"
          ) : (
            ago(s.active || s.updated)
          )}
        </span>
        <span class="sp" />
        <a class="btn g sm" href={"#/s/" + encodeURIComponent(s.id)}>
          <I n="chat" z={15} />
          Open chat
        </a>
      </header>
      {p.asked !== question && <p class="tg-q">You asked it: {splitAttached(p.asked).text}</p>}
      {p.state === "failed" && <p class="tg-bad">{failure(s.detail).text || "It stopped before it answered"}</p>}
      {p.text && (
        <div class={"tg-a" + (long && !all ? " long" : "")} data-all={all || undefined} ref={r}>
          <Md text={p.text} sid={s.id} />
        </div>
      )}
      {(long || all) && (
        <Btn k="g" s on={() => setAll(!all)}>
          {all ? "Show less" : "Show all"}
        </Btn>
      )}
      {!p.text && p.state === "done" && <p class="t3">It ended without an answer.</p>}
      {p.ask && <DecisionRow d={p.ask} sessions={store.sessions} whole />}
    </article>
  );
}
