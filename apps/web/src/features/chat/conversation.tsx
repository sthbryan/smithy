// One session's turns: your messages on the right, the agent's words, the tools it used folded in one
// line, what was decided, and a line that says what goes on while a turn runs.
import type { ComponentChildren, RefObject } from "preact";
import { lazy, memo, Suspense } from "preact/compat";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "preact/hooks";
import { ArtCard } from "../../components/artcard";
import { Known, Md, Named } from "../../components/md";
import { label, split } from "../../components/ui";
import { Btn, Drop, Empty, Harness, I, Who } from "../../kit/kit";
import { Stay } from "../../kit/settle";
import { enter, still } from "../../kit/move";
import { botTitle } from "../../kit/faces";
import { artifactAt } from "../../lib/artifacts";
import { answers, option } from "../../lib/askview";
import { asked, itself, mute, ownWork, said } from "../../lib/bots";
import { openPage } from "../../lib/chatstate";
import type { Detail } from "../../lib/detail";
import { fallbacks } from "../../lib/fallback";
import { hits } from "../../lib/find";
import { heard, members } from "../../lib/group";
import { imageRefs, splitAttached, toolImages } from "../../lib/images";
import { knownPath, mention, openFiles, sessionPaths } from "../../lib/jump";
import { useLive } from "../../lib/live";
import { localPage } from "../../lib/localpage";
import { verbOf } from "../../lib/loader";
import { knownName } from "../../lib/modelname";
import { notify } from "../../lib/notify";
import { href } from "../../lib/router";
import {
  agentName,
  type Dec,
  type Item,
  prose,
  type Sess,
  sessionModel,
  type Store,
  taken,
  type Tool,
} from "../../lib/store";
import { dur } from "../../lib/timeline";
import { doing, open, talk, toolArg, toolName, wordTo } from "../../lib/toolname";
import { failure, turnMeta, turnText } from "../../lib/turnmeta";
import { at, atBottom, useRows } from "../../lib/virtual";
import { Between } from "./between";
import { MsgBar } from "./msgbar";
import { Shots } from "./shot";
import ShellBlock from "./shellblock";
import "./conversation.css";

const Refined = lazy(() => import("./refined"));

type You = Extract<Item, { kind: "you" }>;
const lastYou = (l: Item[]) => l.filter((x) => x.kind === "you").at(-1);

// codeAt is the inline `path:line` under the pointer, jumpAt a plain-text one Md made a link.
function codeAt(e: Event) {
  const c = (e.target as HTMLElement).closest?.("code");
  const m = c && !c.closest("pre") ? mention(" " + c.textContent) : null;
  return m && c ? { c, m } : null;
}
function jumpAt(e: Event) {
  const j = (e.target as HTMLElement).closest?.<HTMLElement>(".md-jump");
  return j?.dataset.path ? { path: j.dataset.path, line: +(j.dataset.line ?? 0) || undefined } : null;
}

// pageAt is the page a plain press on a link opens beside the chat: one of this machine, or an artifact. With a key
// held, or another button, a link is what it is everywhere.
function pageAt(e: MouseEvent) {
  if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return "";
  const a = (e.target as HTMLElement).closest?.("a");
  if (!a) return "";
  return localPage(a.href) || (a.getAttribute("href")?.startsWith("#") ? artifactAt(a.hash) : "");
}

const Did = ({ d }: { d: Dec }) =>
  d.answer == null ? null : (
    <>
      {answers(d).map(({ q, a }) => (
        <div class="did">
          <I n="check" z={15} />
          <span class="cv-q">
            {split(q).title.split("\n")[0]} <b>{d.options.includes(a) ? option(label(a)).label : option(a).label}</b>
          </span>
        </div>
      ))}
    </>
  );

function ToolRow({ t, open, live }: { t: Tool; open: boolean; live: boolean }) {
  const runs = t.running && live;
  return (
    <Drop
      cls="cv-t"
      open={open}
      sum={
        <>
          <b title={t.name}>{toolName(t.name)}</b>
          <code class="cut">{toolArg(t)}</code>
          <span class="sp" />
          {t.is_error && <span class="bad">failed</span>}
          {runs ? (
            <i class="spin" role="img" aria-label="Running" />
          ) : (
            <span class="t3">{t.running ? "stopped" : t.took === "0.0s" ? "" : t.took}</span>
          )}
          <I n="chev" z={13} />
        </>
      }
    >
      <pre>
        {t.output || (runs ? "It still runs" : t.running ? "It was stopped before it ended" : "It returned nothing")}
      </pre>
    </Drop>
  );
}

// A run of tools is one line; it opens by itself while it runs, or always in the verbose detail.
function Tools({
  tools,
  detail,
  live,
  busy,
  sid,
  dir,
}: {
  tools: Tool[];
  detail: Detail;
  live: boolean;
  busy: boolean;
  sid: string;
  dir: string;
}) {
  const [set, setSet] = useState<boolean>();
  const bad = tools.filter((t) => t.is_error).length;
  const names = [...new Set(tools.map((t) => toolName(t.name)))].join(", ");
  const open = set ?? (detail === "verbose" || (detail === "expandable" && live));
  return (
    <>
      <Drop
        cls="tools"
        open={open}
        set={setSet}
        sum={
          <>
            <I n="chev" z={14} />
            {tools.length === 1 ? "1 step" : `${tools.length} steps`}
            <span class="t3 cut">{names}</span>
            {!!bad && <span class="cv-bad">{bad} failed</span>}
          </>
        }
      >
        {open && tools.map((t) => <ToolRow key={t.id} t={t} open={detail === "verbose"} live={busy} />)}
      </Drop>
      <Shots sid={sid} images={[...new Set(tools.flatMap((t) => toolImages(t, dir)))]} quiet />
    </>
  );
}

// Its name may change after the turn that made it, which is not drawn again.
const Made = ({ id }: { id: string }) => <ArtCard id={id} store={useLive().store} />;

const GOAL = /^\s*goal (.+)$/s;
const goalText = (g: string) =>
  g === "cleared" ? "The goal was removed" : g.startsWith("set: ") ? "Goal: " + g.slice(5) : `Goal ${g}`;

type RowProps = {
  it: Item;
  last: boolean;
  took: string;
  tps: string;
  s: Sess;
  detail: Detail;
  decisions: Record<string, Dec>;
  from: string;
  /** it answers another agent, not you */
  back?: boolean;
  /** in a group: who says it, when it is not who spoke before, and the session it works in */
  by?: string;
  seat?: Sess;
};

// Your message, and why it has no answer yet when it was sent while a turn ran.
function Mine({ it, sid, box, why }: { it: You; sid: string; box?: RefObject<HTMLDivElement | null>; why?: string }) {
  const a = splitAttached(it.text);
  return (
    <>
      <div class={why ? "me wait" : "me"} ref={box}>
        <Shots sid={sid} images={a.images} />
        {a.text}
      </div>
      {why && <p class="cv-wait">{why}</p>}
    </>
  );
}
const LOST = "It did not read this. The session was stopped first";

// Memoised on its own props: a streamed token changes the last item only, and renders only that one.
// answered is who gave an answer, by the model when it was named.
const answered = ({ agent, model }: { agent: string; model?: string }) => {
  const id = sessionModel(agent, model);
  return (id && knownName(agent.replace(/^acp:|\/.*$/g, ""), id)) || agentName(agent);
};

const Turn = memo(function Turn({ it, last, took, tps, s, detail, decisions, from, back, by, seat }: RowProps) {
  const ref = useRef<HTMLDivElement>(null);
  // Only what has just been said comes in moving: your message out of the composer, the rest from below.
  useLayoutEffect(() => {
    if (!last || Date.now() - Date.parse(it.at) > 4000) return;
    enter(ref.current, it.kind === "you" ? -20 : 0, it.kind === "you" ? 60 : 8, 0, it.kind === "you" ? 420 : 260);
  }, []);
  if (it.kind === "you") {
    const other = /^session:(.+)/.exec(it.by ?? "")?.[1];
    if (other) return <Between way="From" who={other} s={s} text={asked(it.by, it.text)} at={it.at} />;
    if (from)
      return (
        <Drop
          cls="when cv-w"
          sum={
            <>
              <I n={s.group ? "chat" : "clock"} z={15} />
              {from}
              {it.by === "wake" ? (/^- (.+)$/m.exec(it.text)?.[1] ?? "").replace(/^(?=.)/, ": ") : ""}
              <I n="chev" z={13} />
            </>
          }
        >
          <pre>{s.group ? heard(it.text) : asked(it.by, it.text)}</pre>
        </Drop>
      );
    return <Mine it={it} sid={s.id} box={ref} why={it.wait === "lost" ? LOST : ""} />;
  }
  if (it.kind === "note")
    return (
      <div class="did" ref={ref} role="note">
        <I n="info" z={15} />
        {it.text}
      </div>
    );
  if (it.kind === "shell") return <ShellBlock x={it.x} />;
  const busy = last && s.status === "working";
  const text = turnText(it);
  const seq = it.seq;
  const sent = it.parts.some((p) => p.kind === "tools" && p.tools.some(wordTo));
  return (
    <div class="cv-turn" ref={ref}>
      {by && <Says bot={by} seat={seat} />}
      {it.parts.map((p, i) => {
        if (p.kind === "tools")
          return talk(p.tools).map((x, k, l) =>
            Array.isArray(x) ? (
              <Tools
                tools={x}
                detail={detail}
                live={busy && i === it.parts.length - 1 && k === l.length - 1}
                busy={busy}
                sid={s.id}
                dir={s.dir}
              />
            ) : (
              <Between way="To" who={x.to} in={x.at} s={s} text={x.text} at={it.at} />
            ),
          );
        if (p.kind === "artifact") return <Made id={p.id} />;
        if (p.kind !== "text") return decisions[p.id] ? <Did d={decisions[p.id]} /> : null;
        const goal = GOAL.exec(p.text);
        if (goal && p.text.startsWith("\n\ngoal "))
          return (
            <div class="did">
              <I n="flag" z={15} />
              {goalText(goal[1].trim())}
            </div>
          );
        // It had nothing to tell you: with another agent in it, their messages are what the turn was.
        if (s.bot && mute(p.text)) return sent || back ? null : <p class="cv-mute">Nothing to tell.</p>;
        const raw = prose(s.bot ? said(p.text) : p.text);
        return raw.trim() ? (
          <div class={it.parts[i - 1]?.kind === "text" ? "say more" : "say"}>
            <Md text={raw.trim()} sid={s.id} />
            <Shots sid={s.id} images={imageRefs(raw, s.dir)} quiet />
          </div>
        ) : null;
      })}
      {!busy && text && !(s.bot && mute(text)) && (
        <MsgBar
          id={s.id + "@" + it.at}
          text={text}
          who={s.bots ? (seat ? answered(seat) : "") : answered(it.who ?? s)}
          took={took}
          tps={tps}
          at={it.at}
          onFork={seq && !s.bots && !s.group ? () => void import("./fork").then((f) => f.fork(s.id, seq)) : undefined}
        />
      )}
    </div>
  );
});

// Who a message of a group is from. What it did for it is in the session it works in.
const Says = ({ bot, seat }: { bot: string; seat?: Sess }) => {
  const who = (
    <>
      <Who bot={bot} z={24} />
      <b class="cut">{botTitle(bot)}</b>
    </>
  );
  return seat ? (
    <a class="cv-by" href={href({ name: "session", id: seat.id })} title={"See how " + botTitle(bot) + " works"}>
      {who}
    </a>
  ) : (
    <span class="cv-by">{who}</span>
  );
};

// A call that ends at once is followed by the next one: its name stays a moment, so the line does not blink.
const HOLD = 700;
function useHeld(text: string): string {
  const [was, setWas] = useState(text);
  useEffect(() => {
    if (text) return setWas(text);
    const t = setTimeout(() => setWas(""), HOLD);
    return () => clearTimeout(t);
  }, [text]);
  return text || was;
}

// What goes on now: the call that runs and for how long, else the turn's word and its speed, or why
// nothing moves yet.
function Busy({ s, store, items }: { s: Sess; store: Store; items: Item[] }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const sum = !!store.compacting?.[s.id];
  const wait = s.status === "working" && /^queued:/.test(s.detail ?? "");
  const call = useHeld(doing(items));
  const since = Date.parse(open(items).at(-1)?.at ?? "");
  const long = now - since >= 3000 ? dur(Math.floor((now - since) / 1000) * 1000).replace(".0s", "s") : "";
  const rate = sum || wait || !call ? "" : long;
  const verb = verbOf(s.id, lastYou(items)?.at ?? s.updated);
  const text =
    s.status === "needs_you"
      ? "Waits for your answer"
      : sum
        ? "Summing up the start of this chat to free space"
        : wait
          ? "Waiting for a free place. It starts when another session ends"
          : call || verb.replace(/^./, (c) => c.toUpperCase());
  return (
    <div class="busyline" role="status" data-busy={sum ? "sum" : wait ? "wait" : "turn"}>
      {s.group ? (
        <a class="cv-by" href={href({ name: "session", id: s.id })} title={"See how " + botTitle(s.bot) + " works"}>
          <Who bot={s.bot} z={30} state={s.status === "working" ? "work" : ""} />
          <b class="cut">{botTitle(s.bot)}</b>
        </a>
      ) : s.bot ? (
        <span data-fly="work">
          <Who bot={s.bot} z={30} state="work" />
        </span>
      ) : (
        <span data-fly="work">
          <Harness a={s.agent} z={30} state="work" />
        </span>
      )}
      <span class="shim cut">{text}</span>
      {rate && <span class="t3">{rate}</span>}
    </div>
  );
}

const spots = new Map<string, { row: number; top: number }>();
/** mark keeps which row is at the top of the view, and how far into it you are. */
function mark(b: HTMLElement, id: string) {
  const y = b.getBoundingClientRect().top;
  for (const e of b.querySelectorAll<HTMLElement>(".cv-r[data-index]")) {
    const r = e.getBoundingClientRect();
    if (r.bottom > y) return spots.set(id, { row: Number(e.dataset.index), top: r.top - y });
  }
}

// The line folds when the turn ends, so what you read comes down with it and does not jump.
const FOLD = [
  { height: "32px", minHeight: "0", marginTop: "20px", opacity: 1, overflow: "clip" },
  { height: "0px", minHeight: "0", marginTop: "0px", opacity: 0, overflow: "clip" },
];

type P = {
  s: Sess;
  store: Store;
  items: Item[];
  detail?: Detail;
  // hello is what an empty chat shows.
  hello: ComponentChildren;
  retry: (text: string) => void;
  // swap opens the choice of another agent, for when this one cannot go on.
  swap: () => void;
  // sent counts the messages that left from here.
  sent?: number;
  find?: { q: string; n: number; found: (n: number) => void };
};

export function Conversation({ s, store, items: all, detail = "expandable", hello, retry, swap, find, sent = 0 }: P) {
  const n = taken(all);
  const items = useMemo(() => (n < all.length ? all.slice(0, n) : all), [all]);
  const waits = all.slice(n) as You[];
  const [since] = useState(Date.now);
  const synced = !!useLive().synced;
  const decisions = useMemo(() => Object.fromEntries(store.decisions.map((d) => [d.id, d])), [store.decisions]);
  const shown = useRef(0);
  useEffect(() => {
    const f = fallbacks(items, since);
    f.slice(shown.current).forEach((t) => void notify(t));
    shown.current = f.length;
  }, [items]);

  const box = useRef<HTMLDivElement>(null);
  const stick = useRef(true);
  const [away, setAway] = useState(false);
  const top = useRef(0);
  // Where you were reading is kept while you look at another chat.
  const spot = useRef(spots.get(s.id));
  const down = () => {
    const b = box.current;
    if (!b) return;
    b.scrollTop = b.scrollHeight;
    top.current = b.scrollTop;
  };
  // The way back to the newest shows once it is out of sight, also when it went there by itself.
  const see = () => {
    const b = box.current;
    if (b) setAway(!stick.current && b.scrollHeight - b.scrollTop - b.clientHeight > 260);
  };
  // What you send is what you look at next.
  const was = useRef(sent);
  if (was.current !== sent) {
    was.current = sent;
    stick.current = true;
  }
  useLayoutEffect(() => void (stick.current && down()));
  // What grows without a render here (a card or an image loading, a measured row) keeps the end in view,
  // and so does the composer when it takes room.
  useEffect(() => {
    const b = box.current!;
    const o = new ResizeObserver(() => (stick.current ? down() : see()));
    o.observe(b);
    o.observe(b.firstElementChild!);
    return () => o.disconnect();
  }, []);

  // A long chat renders the turns in view; a turn's measured height replaces the guess.
  const list = useRef<HTMLDivElement>(null);
  const rows = useRows({
    count: items.length,
    scroller: box,
    list,
    estimate: (i) => (items[i]?.kind === "agent" ? 120 : 60),
    end: true,
  });
  const paths = useMemo(() => sessionPaths(items), [items]);
  // It keeps its identity while the paths are the same, so a token renders none of the rows for it.
  // The same for the titles: they are read when a row is drawn.
  const others = useRef(store.sessions);
  others.current = store.sessions;
  const named = useCallback((id: string) => {
    const x = others.current[id];
    return x && (x.bot ? `${botTitle(x.bot)}: ${x.title}` : x.title);
  }, []);
  const known = useMemo(() => (p: string) => knownPath(paths, p), [[...paths].sort().join("\n")]);

  // Rows take their real height as they come in, so the place is looked for until it stays.
  useLayoutEffect(() => {
    const to = spot.current;
    if (!to || !items.length) return;
    spot.current = undefined;
    stick.current = false;
    if (rows.on) rows.v.scrollToIndex(to.row, { align: "start" });
    // Until then, or until you move it.
    const until = performance.now() + 500;
    let frame = 0;
    const put = () => {
      const b = box.current;
      const e = b?.querySelector(`[data-index="${to.row}"]`);
      const off = b && e ? e.getBoundingClientRect().top - b.getBoundingClientRect().top - to.top : 0;
      if (b && Math.abs(off) > 1) b.scrollTop += off;
      if (performance.now() < until) frame = requestAnimationFrame(put);
    };
    put();
    const free = () => cancelAnimationFrame(frame);
    const by = ["wheel", "touchstart", "pointerdown", "keydown"];
    by.forEach((k) => addEventListener(k, free, { once: true, passive: true }));
    return () => (free(), by.forEach((k) => removeEventListener(k, free)));
  }, [!items.length]);

  const got = useMemo(() => (find ? hits(items, find.q) : []), [items, find?.q]);
  const target = got.length ? got[(((find?.n ?? 0) % got.length) + got.length) % got.length] : -1;
  useEffect(() => find?.found(got.length), [got.length]);
  useEffect(() => {
    if (target < 0) return;
    stick.current = false;
    if (rows.on) rows.v.scrollToIndex(target, { align: "center" });
    const t = setTimeout(() => {
      const e = box.current?.querySelector<HTMLElement>(`[data-index="${target}"]`);
      e?.scrollIntoView({ block: "center", behavior: rows.on || still() ? "auto" : "smooth" });
    }, 60);
    return () => clearTimeout(t);
  }, [target, find?.q]);

  const seats = s.bots ? members(store, s) : [];
  // A question nobody answered yet stands over the box you write in, not here.
  const seen = (it: Item) =>
    it.kind !== "agent" || it.parts.some((p) => p.kind !== "decision" || decisions[p.id]?.answer != null);
  const row = (it: Item, k: number) => {
    const last = k === items.length - 1;
    const m =
      it.kind === "agent" && !s.bots ? turnMeta(items, k, s.updated, s.status === "working") : { took: "", tps: "" };
    // For a bot of a group each message is one the group gave it.
    const by = it.kind === "you" && (ownWork(it.by) || s.group) ? it.by || "local" : undefined;
    const says = it.kind === "agent" && s.bots && seen(it) ? it.bot : undefined;
    const before = says && items.slice(0, k).filter(seen).at(-1);
    const prev = items[k - 1];
    return (
      <Turn
        it={it}
        last={last}
        took={m.took}
        tps={m.tps}
        s={s}
        detail={detail}
        decisions={decisions}
        from={by ? itself(by, store.sessions, s.bot) || "You asked it in the group" : ""}
        by={before && before.kind === "agent" && before.bot === says ? undefined : says}
        seat={it.kind === "agent" && it.bot ? seats.find((m) => m.bot === it.bot) : undefined}
        back={it.kind === "agent" && prev?.kind === "you" && !!prev.by?.startsWith("session:")}
      />
    );
  };
  // A long chat has only some rows on the page, so what a row looks like cannot depend on the one over it.
  const cls = (k: number) =>
    "cv-r" +
    (k === target ? " hit" : "") +
    (items[k - 1]?.kind === "agent" && items[k].kind !== "agent" ? " clear" : "") +
    (k === items.length - 1 && items[k].kind === "agent" && s.status === "done" ? " end" : "");
  const failed = s.status === "failed" && !!s.detail;
  const why = failure(s.detail);
  const end = items.at(-1);
  // The answer over it may have said the reason already.
  const told = failed && !!end && turnText(end).includes(why.text);
  const mine = lastYou(items);
  return (
    <div class="cv">
      <div
        class="scroll talk"
        data-scroll={"t" + s.id}
        ref={box}
        onScroll={(e) => {
          // Only going up lets go of the end: a question that opens below moves it too, and is not you.
          const y = e.currentTarget.scrollTop;
          if (atBottom(e.currentTarget)) stick.current = true;
          else if (y < top.current) stick.current = false;
          top.current = y;
          if (stick.current) spots.delete(s.id);
          else mark(e.currentTarget, s.id);
          see();
        }}
        onMouseOver={(e) => {
          const h = codeAt(e);
          if (!h || h.c.dataset.jump) return;
          h.c.dataset.jump = "1";
          h.c.title = "Open the file";
        }}
        onClick={(e) => {
          const p = pageAt(e);
          if (p) return (e.preventDefault(), openPage(s.id, p));
          const h = codeAt(e),
            j = jumpAt(e);
          if (h) openFiles(s.id, h.m.path, h.m.line);
          else if (j) openFiles(s.id, j.path, j.line);
        }}
        onKeyDown={(e) => {
          const j = e.key === "Enter" ? jumpAt(e) : null;
          if (j) openFiles(s.id, j.path, j.line);
        }}
        role="log"
        aria-label="Conversation"
        aria-live="polite"
        tabIndex={0}
      >
        <Named.Provider value={named}>
          <Known.Provider value={known}>
            <div class="col" data-in="1">
              {!items.length && (synced ? hello : <Loading />)}
              {rows.on ? (
                <div ref={list} style={`position:relative;height:${rows.size}px;flex:none`}>
                  {rows.items.map((r) => (
                    <div
                      key={r.key}
                      class={cls(r.index)}
                      data-index={r.index}
                      ref={rows.v.measureElement}
                      style={at(r, rows.v.options.scrollMargin)}
                    >
                      {row(items[r.index], r.index)}
                    </div>
                  ))}
                </div>
              ) : (
                items.map((it, k) => (
                  <div key={k} class={cls(k)} data-index={k}>
                    {row(it, k)}
                  </div>
                ))
              )}
              {!!items.length && !s.bots && (
                <Suspense fallback={null}>
                  <Refined s={s} items={items} />
                </Suspense>
              )}
              {seats.map((m) => (
                <Stay key={m.id} on={m.status === "working" || m.status === "needs_you"} ms={200} out={FOLD}>
                  <Busy s={m} store={store} items={store.convo[m.id] ?? []} />
                </Stay>
              ))}
              <Stay on={(!s.bots && s.status === "working") || !!store.compacting?.[s.id]} ms={200} out={FOLD}>
                <Busy s={s} store={store} items={items} />
              </Stay>
              {waits.map((it) => (
                <Mine
                  key={it.seq}
                  it={it}
                  sid={s.id}
                  why={s.status === "working" || s.status === "needs_you" ? "It reads this when it finishes" : LOST}
                />
              ))}
              {s.status === "done" && s.detail === "stopped" && end?.kind === "you" && !end.wait && !waits.length && (
                <div class="did">
                  <I n="stop" z={15} />
                  It was stopped before it answered
                </div>
              )}
              {failed && (
                <div class="did bad" role="alert">
                  <I n="warn" z={15} />
                  <span class="cv-q">
                    {why.more ? why.text : told ? "The turn failed" : `The turn failed: ${why.text}`}
                    {why.more && (
                      <Drop
                        cls="cv-why"
                        sum={
                          <>
                            What it said
                            <I n="chev" z={13} />
                          </>
                        }
                      >
                        {why.more}
                      </Drop>
                    )}
                  </span>
                  <Btn s k="g" on={swap}>
                    Change agent
                  </Btn>
                  {mine?.kind === "you" && (
                    <Btn s i="turn" on={() => retry(mine.text)}>
                      Try again
                    </Btn>
                  )}
                </div>
              )}
            </div>
          </Known.Provider>
        </Named.Provider>
      </div>
      {away && (
        <button
          type="button"
          class="cv-down"
          aria-label="Go to the newest message"
          title="Go to the newest message"
          onClick={() => {
            stick.current = true;
            box.current?.scrollTo({ top: box.current.scrollHeight, behavior: rows.on || still() ? "auto" : "smooth" });
          }}
        >
          <I n="dn" z={17} />
        </button>
      )}
    </div>
  );
}

const Loading = () => (
  <div class="cv-load" role="status" aria-label="Reading the conversation">
    <i />
    <i />
    <i />
  </div>
);

/** Gone is a link to a session that is not here. */
export const Gone = ({ loaded }: { loaded: boolean }) =>
  loaded ? (
    <div class="cv-gone">
      <Empty i="chat" t="This session is not here" d="It was removed, or it is on another machine.">
        <a class="btn p" href="#/new">
          <I n="plus" z={16} />
          New session
        </a>
      </Empty>
    </div>
  ) : (
    <div class="col">
      <Loading />
    </div>
  );
