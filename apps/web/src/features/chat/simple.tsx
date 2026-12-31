// The simple home's list: every bot and coding session by what it wants from you, answered where it is. A row
// opens to its last answer, who it talks with and a field to write to it.
import type { ComponentChildren } from "preact";
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { ArtCard } from "../../components/artcard";
import { Md } from "../../components/md";
import { DecisionRow, short, worded } from "../../kit/decision";
import { Btn, Fold, I, Row, Who } from "../../kit/kit";
import { enter, moveFrom } from "../../kit/move";
import { mute, said, useBotsNow } from "../../lib/bots";
import { draftOf, setDraft } from "../../lib/chatstate";
import { groups } from "../../lib/group";
import { lastSaid } from "../../lib/home";
import { decide, sendMessage, useLive } from "../../lib/live";
import { readNews, useNews } from "../../lib/news";
import { fails, notifyError } from "../../lib/notify";
import { withImages } from "../../lib/parity";
import { go } from "../../lib/router";
import { ageShort } from "../../lib/sesslist";
import { again, chatter, type Line, lines, partner, stepNow, whoIs } from "../../lib/simple";
import { agentName, ago, artifactsOf, type Dec, place, type Sess } from "../../lib/store";
import { failure, turnText } from "../../lib/turnmeta";
import { botHref } from "../../shell/dock";
import { codes, look } from "../../shell/list";
import Ask from "./ask";
import "./simple.css";
import { botTitle } from "../../kit/faces";

const MADE = 3; // the last artifacts of a row; the chat has them all
const TILES = 3; // past these, the quiet ones go side by side
const nameOf = (l: Line) => botTitle(l.bot?.name || l.s?.bot) || l.s?.title || "New session";
// A question of a bot in a group is the group's.
const link = (l: Line) =>
  l.s ? "#/s/" + encodeURIComponent(l.s.group || l.s.id) : l.bot ? botHref(l.bot) : "#/decisions";
const seen = (l: Line) => void (l.news.length && readNews(l.news));

export default function Simple() {
  const { store } = useLive();
  const bots = useBotsNow();
  const g = lines(store, bots, [...codes(store), ...groups(store)], useNews());
  const [at, setAt] = useState("");
  const flip = (k: string) => setAt((x) => (x === k ? "" : k));
  const all = [...g.need, ...g.done, ...g.work, ...g.quiet];
  const root = useMoves(all.map((l) => l.kind + l.key).join("\n"));
  if (!all.length) return null;
  const row = (l: Line) => <One key={l.key} l={l} open={at === l.key} flip={() => flip(l.key)} />;
  const part = (t: string, l: Line[], r?: ComponentChildren) =>
    l.length > 0 && (
      <Part t={t} n={l.length} r={r}>
        {t === "Quiet" && l.length > TILES ? <Tiles l={l} at={at} flip={flip} /> : l.map(row)}
      </Part>
    );
  return (
    <div class="tray" ref={root} data-in="2">
      {!g.need.length && all.some((l) => l.s) && (
        <h2 class="h2" data-k="none">
          Nothing needs you
        </h2>
      )}
      {part("Needs you", g.need)}
      {part("Finished", g.done)}
      {part("Working", g.work)}
      {part(
        "Quiet",
        g.quiet,
        g.more > 0 && (
          <button type="button" onClick={() => go({ name: "sessions" })}>
            {g.more} more
          </button>
        ),
      )}
    </div>
  );
}

const Part = ({ t, n, r, children }: { t: string; n: number; r?: ComponentChildren; children: ComponentChildren }) => (
  <section aria-label={t}>
    <h2 class="h2" data-k={"h:" + t}>
      {t}
      <span class="tray-n">{n}</span>
      <span class="sp" />
      {r}
    </h2>
    <div class="tray-box">{children}</div>
  </section>
);

/** useMoves takes each row from where it was to its new place when the list changes, and the keyboard with it:
 * what you answered goes, and the next one in its place has the focus. */
function useMoves(sig: string) {
  const root = useRef<HTMLDivElement>(null);
  const was = useRef(sig);
  const from = useRef<Map<string, DOMRect> | undefined>(undefined);
  const held = useRef(-1);
  const rows = () => [...(root.current?.querySelectorAll<HTMLElement>("[data-k]") ?? [])];
  const stops = () => [...(root.current?.querySelectorAll<HTMLElement>("article .tx, .tray-tile") ?? [])];
  if (was.current !== sig && root.current) {
    // The page still has the old list: this is where everything was.
    from.current = new Map(rows().map((e) => [e.dataset.k!, e.getBoundingClientRect()]));
    const a = document.activeElement?.closest<HTMLElement>("article, .tray-tile");
    held.current = a && root.current.contains(a) ? stops().findIndex((e) => a.contains(e)) : -1;
    was.current = sig;
  }
  useLayoutEffect(() => {
    const old = from.current;
    from.current = undefined;
    if (!old) return;
    const near = (r?: DOMRect) => !!r && r.bottom > -80 && r.top < innerHeight + 80;
    for (const e of rows()) {
      const r = old.get(e.dataset.k!);
      if (!r) enter(e, 0, 8, 0, 260);
      else if (near(r) || near(e.getBoundingClientRect())) moveFrom(e, r, 440);
    }
    const lost = document.activeElement === document.body || !document.activeElement;
    if (held.current >= 0 && lost) {
      const l = stops();
      l[Math.min(held.current, l.length - 1)]?.focus({ preventScroll: true });
    }
  }, [sig]);
  return root;
}

function One({ l, open, flip }: { l: Line; open: boolean; flip: () => void }) {
  const { store } = useLive();
  const { s, d } = l;
  const [busy, setBusy] = useState(false);
  const retry = async () => {
    const text = s && again(store.convo[s.id]);
    if (!text) return void (location.hash = link(l));
    setBusy(true);
    await sendMessage(s.id, text).then(() => seen(l), fails("Could not send it"));
    setBusy(false);
  };
  const c = s && store.changes?.[s.id];
  const talk = l.kind === "work" && s ? partner(store, s) : undefined;
  return (
    <article data-k={l.key} class={open ? "on" : ""} onKeyDown={(e) => open && e.key === "Escape" && back(e, flip)}>
      {d ? (
        <DecisionRow d={d} sessions={store.sessions} whole open={open} onOpen={flip} />
      ) : (
        <Row
          lead={<Pic l={l} z={40} />}
          t={
            <>
              {nameOf(l)}
              {talk && (
                <span class="tray-with">
                  {talk.out ? "asked" : "for"} <Who bot={talk.who.bot} agent={talk.who.agent} z={18} />{" "}
                  {whoIs(talk.who)}
                </span>
              )}
            </>
          }
          d={<Now l={l} />}
          on={flip}
          open={open}
          cls={l.kind === "fail" ? "two" : ""}
          right={
            <>
              {l.kind === "new" && c?.pr && <span class="chip">#{c.pr.number}</span>}
              {l.kind === "fail" && (
                <Btn i="turn" load={busy} on={() => void retry()}>
                  Try again
                </Btn>
              )}
              {l.kind === "new" && (
                <Btn i="check" label="Seen" on={() => seen(l)}>
                  <span class="tray-w">Seen</span>
                </Btn>
              )}
              {s && (
                <span class="t3 tray-t" title={ago(s.active || s.updated)}>
                  {ageShort(s.active || s.updated)}
                </span>
              )}
            </>
          }
        />
      )}
      {d && worded(d) && s && (
        <div class="tray-in">
          <Write l={l} d={d} s={s} />
        </div>
      )}
      <Fold open={open}>
        <More l={l} />
      </Fold>
    </article>
  );
}
// Escape folds a row and leaves the keyboard on it.
const back = (e: KeyboardEvent, flip: () => void) => {
  e.preventDefault();
  (e.currentTarget as HTMLElement).querySelector<HTMLElement>(".tx")?.focus();
  flip();
};

const Pic = ({ l, z }: { l: Line; z: number }) => (
  <Who
    bot={l.bot?.name || l.s?.bot}
    bots={l.s?.bots}
    agent={l.s?.agent}
    z={z}
    state={l.bot?.state === "off" ? "off" : l.s ? look(l.s) : ""}
  />
);

/** Now is the line under a name: what it does, why it stopped, or the last thing it said. */
function Now({ l }: { l: Line }) {
  const { store } = useLive();
  const { s, bot } = l;
  const at = s && !s.bot && !s.bots ? place(s) + " · " : "";
  if (l.kind === "work" && s)
    return (
      <>
        {at}
        <span class="shim">{stepNow(store, s)}</span>
      </>
    );
  if (l.kind === "fail" && s)
    return <>{at + (failure(s.detail).text || "It failed").replace(/^./, (c) => c.toUpperCase())}</>;
  return <>{(bot?.state === "off" ? "Paused · " : at) + ((s && lastSaid(store, s)) || bot?.about || "")}</>;
}

function Tiles({ l, at, flip }: { l: Line[]; at: string; flip: (k: string) => void }) {
  const cur = l.find((x) => x.key === at);
  const box = useRef<HTMLDivElement>(null);
  return (
    <div
      ref={box}
      onKeyDown={(e) =>
        cur &&
        e.key === "Escape" &&
        (e.preventDefault(), box.current?.querySelector<HTMLElement>('[aria-expanded="true"]')?.focus(), flip(at))
      }
    >
      <div class="tray-tiles">
        {l.map((x) => (
          <button
            type="button"
            key={x.key}
            class="tray-tile"
            data-k={x.key}
            aria-expanded={x === cur}
            onClick={() => flip(x.key)}
          >
            <Pic l={x} z={34} />
            <span class="tx">
              <b class="cut">{nameOf(x)}</b>
              <span class="d cut">
                <Now l={x} />
              </span>
            </span>
          </button>
        ))}
      </div>
      <Fold open={!!cur}>{cur && <More key={cur.key} l={cur} />}</Fold>
    </div>
  );
}

function More({ l }: { l: Line }) {
  const { store } = useLive();
  const { s, d, bot } = l;
  const last = s && store.convo[s.id]?.filter((x) => x.kind === "agent" && turnText(x) && !mute(turnText(x))).at(-1);
  const c = s && chatter(store, s);
  // What it said to another agent is in what they said to each other already.
  const told = last && c?.words.some((w) => w.who.id === s.id && w.text.trim() === turnText(last).trim());
  const text = last && !told ? said(turnText(last)) : "";
  // A question with more to read brings its own field.
  const panel = d && !short(d) && !worded(d);
  const field = s && !panel && (!d || (!worded(d) && (d.other || d.id.startsWith("ask:"))));
  return (
    <div class="tray-more">
      {text ? <Said text={text} s={s!} /> : !d && !told && <p class="tray-said">{bot?.about || "Nothing said yet."}</p>}
      {s &&
        artifactsOf(store, s.id)
          .filter((id) => !store.artifacts?.[id]?.gone)
          .slice(-MADE)
          .map((id) => <ArtCard key={id} id={id} store={store} />)}
      {panel && <Ask d={d} solo later={() => {}} />}
      {c && c.words.length > 0 && <Talk {...c} />}
      <div class="tray-foot">
        {field && <Write l={l} s={s} d={d} focus />}
        {!field && <span class="sp" />}
        {l.kind === "fail" && (
          <Btn k="g" i="check" on={() => seen(l)}>
            Seen
          </Btn>
        )}
        <a class="btn g" href={link(l)}>
          <I n="chat" z={16} />
          {s || bot ? "Open chat" : "Open decisions"}
        </a>
      </div>
    </div>
  );
}

/** Said is the last answer; a long one is cut, and the chat has the rest. */
function Said({ text, s }: { text: string; s: Sess }) {
  const r = useRef<HTMLDivElement>(null);
  const [long, setLong] = useState(false);
  useLayoutEffect(() => setLong(r.current!.scrollHeight > r.current!.clientHeight + 4), [text]);
  return (
    <div class={"tray-said" + (long ? " long" : "")} ref={r}>
      <Md text={text} sid={s.id} />
    </div>
  );
}

const FEW = 4;
/** Talk is what the agents told each other, the last of it first on the page until you ask for the rest. */
function Talk({ words, of, on }: ReturnType<typeof chatter>) {
  const [all, setAll] = useState(false);
  return (
    <div class="tray-talk" role="group" aria-label="What they said to each other">
      {words.length > FEW && (
        <button type="button" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? "Show the last ones" : `Show all ${words.length} messages`}
        </button>
      )}
      {(all ? words : words.slice(-FEW)).map((w) => (
        <p key={w.at + w.who.id}>
          <Who bot={w.who.bot} agent={w.who.agent} z={22} />
          <span>
            <b>{whoIs(w.who)}</b>
            {of > 2 && <span class="t3"> to {whoIs(w.to)}</span>}
            <span class={all ? "tray-all" : "tray-cut"}>{w.text}</span>
          </span>
        </p>
      ))}
      {on.map((x) => (
        <p key={x.id}>
          <Who bot={x.bot} bots={x.bots} agent={x.agent} z={22} state="work" />
          <span>
            <b>{whoIs(x)}</b> <span class="shim">is thinking</span>
          </span>
        </p>
      ))}
    </div>
  );
}

/** Write sends a message, or the answer to d. What is half written is the chat's own draft, so it is there too. */
function Write({ l, s, d, focus }: { l: Line; s: Sess; d?: Dec; focus?: boolean }) {
  const [text, put] = useState(() => draftOf(s.id).text);
  const [busy, setBusy] = useState(false);
  const r = useRef<HTMLTextAreaElement>(null);
  const set = (t: string) => (put(t), setDraft(s.id, { text: t }));
  useLayoutEffect(() => {
    const e = r.current!;
    e.style.height = "0";
    e.style.height = Math.min(140, e.scrollHeight) + "px";
  }, [text]);
  useLayoutEffect(() => {
    if (focus && !matchMedia("(pointer: coarse)").matches) r.current?.focus({ preventScroll: true });
  }, []);
  const send = async () => {
    const t = text.trim();
    if (!t || busy) return;
    setBusy(true);
    const { imgs } = draftOf(s.id);
    const err = await (d ? decide(d.id, t) : sendMessage(s.id, withImages(t, imgs)).then(() => "")).catch(String);
    setBusy(false);
    if (err) return notifyError("Could not send it", err);
    put("");
    setDraft(s.id, d ? { text: "" } : { text: "", imgs: [] });
    seen(l);
  };
  const name = botTitle(s.bot) || (s.bots ? s.title : agentName(s.agent));
  return (
    <form class="tray-write" onSubmit={(e) => (e.preventDefault(), void send())}>
      <textarea
        ref={r}
        rows={1}
        value={text}
        aria-label={(d ? "Answer " : "Write to ") + name}
        placeholder={d ? (worded(d) ? "Your answer" : "Or answer in your own words") : `Write to ${name}`}
        onInput={(e) => set(e.currentTarget.value)}
        onKeyDown={(e) => {
          if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
          e.preventDefault();
          void send();
        }}
      />
      <button type="submit" class="send" aria-label="Send" disabled={!text.trim() || busy}>
        <I n="up" z={16} />
      </button>
    </form>
  );
}
