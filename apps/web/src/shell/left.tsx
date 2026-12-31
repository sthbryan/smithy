// Three ways for the bots to stand at the left, to be compared (sides.ts, Look). They share the list and differ in
// what is on the page: a is a bubble like the one at the right that opens as a column, b is only the faces with a
// card for what one of them has, c is a column of the window with no box.
import type { ComponentChildren } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Face, Fold, Harness, I } from "../kit/kit";
import { type BotNow, botAt, newsOf, talkTitle, useBotsNow } from "../lib/bots";
import { unreadBy } from "../lib/inbox";
import { keys } from "../lib/keys";
import { useLive } from "../lib/live";
import { useNews } from "../lib/news";
import { setPref } from "../lib/prefs";
import { ageShort } from "../lib/sesslist";
import { filterSessions, place, type Sess } from "../lib/store";
import { botHref, botLook, word } from "./dock";
import { codes, look as lookOf } from "./list";
import type { Look } from "./sides";
import "./left.css";

const TALKS = 6, // of a bot, before "all"
  SOME = 8; // bots, before "more": the code sessions stay in sight
const to = (s: Sess) => "#/s/" + encodeURIComponent(s.id);
const mood = (st: string) => (st === "work" ? "busy" : st === "off" ? "off" : "");

type P = {
  look: Look;
  loc: string;
  s?: Sess;
  /** open is "" or "all"; in b also "code" or the name of a bot, whose card is open. */
  open: string;
  w: number;
  show: (what: string) => void;
};
export default function Left({ look, loc, s, open, w, show }: P) {
  const r = useRef<HTMLElement>(null);
  const here = s?.bot || botAt(loc);
  const all = open === "all";
  const card = look === "b" && !!open && !all;
  // The card goes out with what it had.
  const last = useRef(open);
  if (card) last.current = open;
  // It stands again when there are more or fewer of them, and not when you unfold one: that would move it under the hand.
  const many = useBotsNow().length * 1000 + codes(useLive().store).length;
  useLayoutEffect(() => stand(r.current!, open), [open, look, many]);
  useEffect(() => {
    const on = () => stand(r.current!, open);
    addEventListener("resize", on);
    return () => removeEventListener("resize", on);
  }, [open, look]);
  // Of b, what opens goes like a menu: a press outside.
  useEffect(() => {
    if (look !== "b" || !open) return;
    const out = (e: PointerEvent) => !r.current?.contains(e.target as Node) && show("");
    addEventListener("pointerdown", out, true);
    return () => removeEventListener("pointerdown", out, true);
  }, [look, open]);
  // Who opened the list by its button goes on with the keyboard from the list, and back.
  const flip = (what: string) => {
    show(what);
    const go = what ? ".lf-full .lf-find input" : ".lf-mini .lf-fold";
    requestAnimationFrame(() => r.current?.querySelector<HTMLElement>(go)?.focus({ preventScroll: true }));
  };
  return (
    <aside
      class={`aside lf lf-${look}`}
      ref={r}
      data-open={open ? (all ? "all" : "card") : undefined}
      style={{ "--w": `${w}px` }}
      aria-label="Bots and sessions"
      onKeyDown={(e) => {
        if (e.key !== "Escape" || !open || look === "c") return;
        e.stopPropagation();
        flip("");
      }}
    >
      {look !== "c" && <Mini look={look} s={s} here={here} open={open} show={show} flip={flip} />}
      <div class="lf-place">
        <div class="lf-full" inert={!all}>
          <Whole look={look} s={s} here={here} on={all} flip={flip} show={show} />
        </div>
      </div>
      {look === "b" && (
        <div class="lf-card" inert={!card}>
          <Card of={last.current} s={s} show={show} />
        </div>
      )}
    </aside>
  );
}

// stand says where the open list starts, so that it is in the middle as the faces are, and from where each face comes.
function stand(r: HTMLElement, open: string) {
  const box = r.querySelector<HTMLElement>(".lf-place")!,
    full = r.querySelector<HTMLElement>(".lf-full")!,
    mini = r.querySelector<HTMLElement>(".lf-mini");
  const ls = full.querySelector<HTMLElement>(".lf-ls")!;
  const need = full.offsetHeight - ls.offsetHeight + ls.scrollHeight;
  const top = mini ? Math.max(0, Math.round((box.offsetHeight - need) / 2)) : 0;
  full.style.marginTop = `${top}px`;
  full.style.maxHeight = `calc(100% - ${top}px)`;
  const at = (e: HTMLElement) => {
    let x = e.offsetWidth / 2,
      y = e.offsetHeight / 2;
    for (let n: HTMLElement | null = e; n && n !== r; n = n.offsetParent as HTMLElement | null)
      ((x += n.offsetLeft), (y += n.offsetTop - (n === e ? 0 : n.scrollTop)));
    return [x, y];
  };
  for (const e of mini ? full.querySelectorAll<HTMLElement>("[data-who]") : []) {
    const from = mini!.querySelector<HTMLElement>(`[data-who="${CSS.escape(e.dataset.who!)}"] :is(.f, .hx)`);
    const pic = e.querySelector<HTMLElement>(".lf-pic")!;
    const [x, y] = from ? at(from) : [0, 0],
      [X, Y] = at(pic);
    pic.style.setProperty("--from", from ? `translate(${x - X}px,${y - Y}px) scale(${from.offsetWidth / 28})` : "none");
  }
  const by = open && r.querySelector<HTMLElement>(`.lf-mini [data-who="${CSS.escape(open)}"]`),
    card = r.querySelector<HTMLElement>(".lf-card");
  if (!by || !card) return;
  const h = Math.min(card.scrollHeight, box.offsetHeight);
  card.style.top = `${Math.max(66, Math.min(at(by)[1] - 34, innerHeight - 66 - h))}px`;
}

const useUnread = () => unreadBy(useNews());
const hrefOf = (b: BotNow, unread: Record<string, number>) => {
  const { at } = newsOf(b, unread);
  return at && b.state !== "needs_you" ? to(at) : botHref(b);
};
function useHeight() {
  const [h, set] = useState(innerHeight);
  useEffect(() => {
    const on = () => set(innerHeight);
    addEventListener("resize", on);
    return () => removeEventListener("resize", on);
  }, []);
  return h;
}

type M = {
  look: Look;
  s?: Sess;
  here: string;
  open: string;
  show: (what: string) => void;
  flip: (what: string) => void;
};
// Mini is what stands on the page while nothing is open: as many as fit without filling the side, the rest under one.
function Mini({ look, s, here, open, show, flip }: M) {
  const { store } = useLive();
  const all = useBotsNow();
  const unread = useUnread();
  const mine = codes(store);
  const code = s && !s.bot ? s : mine.find((x) => lookOf(x) === "ask");
  const step = look === "a" ? 74 : 62;
  const fit = Math.floor((useHeight() - 132 - 130 - (code ? step : 0)) / step);
  const n = Math.max(1, Math.min((look === "a" ? 5 : 6) - (code ? 1 : 0), fit));
  const cut = all.length > n ? all.slice(0, Math.max(1, n - 1)) : all;
  const cur = all.find((b) => b.name === here);
  const bots = cur && !cut.includes(cur) ? [...cut.slice(0, -1), cur] : cut;
  const rest = all.length - bots.length;
  const hid = all.some((b) => !bots.includes(b) && b.state === "needs_you");
  const off = open === "all"; // the list has their places now
  const tile = (id: string) => (off ? {} : { "data-tile": id });

  const box = useRef<HTMLElement>(null);
  const mark = useRef<HTMLSpanElement>(null);
  const first = useRef(true);
  useLayoutEffect(() => {
    const m = mark.current!,
      t = box.current!.querySelector<HTMLElement>('.tile[aria-current="page"]');
    if (!t) {
      m.style.opacity = "0";
      first.current = true;
      return;
    }
    m.style.transition = first.current ? "none" : "";
    first.current = false;
    Object.assign(m.style, {
      opacity: "1",
      width: `${t.offsetWidth}px`,
      height: `${t.offsetHeight}px`,
      transform: `translate(${t.offsetLeft}px,${t.offsetTop}px)`,
    });
  });
  return (
    <div class="lf-hold">
      <nav class="lf-mini" ref={box} inert={off} aria-label="Bots and sessions">
        <span class="lf-mark" ref={mark} />
        <button
          type="button"
          class="lf-fold"
          aria-label="Show the list"
          title={`Show the list (${keys("alt+[")})`}
          aria-expanded={off}
          onClick={() => flip("all")}
        >
          <I n="side" />
        </button>
        {bots.map((b) => {
          const st = botLook(b);
          const { n } = newsOf(b, unread);
          const me = here === b.name;
          return (
            <a
              key={b.name}
              {...tile(b.name)}
              data-who={b.name}
              class={`tile ${st}`}
              href={hrefOf(b, unread)}
              title={look === "a" ? b.name : undefined}
              aria-current={me ? "page" : undefined}
              aria-expanded={look === "b" && me ? open === b.name : undefined}
              aria-label={b.name + word(st) + (n ? `, ${n} new` : "")}
              onClick={(e) => {
                // In b, the one you are with opens what it has.
                if (look !== "b" || !s || !me) return open && open !== "all" && show("");
                e.preventDefault();
                show(open === b.name ? "" : b.name);
              }}
            >
              <Face n={b.name} z={34} mood={mood(st)} />
              {n > 0 && (
                <b class="new" aria-hidden="true">
                  {n > 9 ? "9+" : n}
                </b>
              )}
              <span class="cut">{b.name}</span>
            </a>
          );
        })}
        {rest > 0 && (
          <button
            type="button"
            class={`tile ${hid ? "ask" : ""}`}
            aria-label={`${rest} more bots${hid ? ", one needs you" : ""}`}
            onClick={() => flip("all")}
          >
            <span class="more">+{rest}</span>
            <span class="cut">more</span>
          </button>
        )}
        {all.length > 0 && <hr />}
        {code && (
          <a
            {...tile(code.id)}
            data-who={code.id}
            class={`tile ${lookOf(code)}`}
            href={to(code)}
            title={code.title}
            aria-current={s?.id === code.id ? "page" : undefined}
            aria-label={(code.title || "New session") + word(lookOf(code))}
          >
            <Harness a={code.agent} z={34} state={lookOf(code)} />
            <span class="cut">{code.title || "New session"}</span>
          </a>
        )}
        <button
          type="button"
          class="tile"
          data-who="code"
          aria-label={`Code sessions, ${mine.length}`}
          aria-expanded={look === "b" ? open === "code" : undefined}
          onClick={() => (look === "b" ? show(open === "code" ? "" : "code") : flip("all"))}
        >
          <span class="more sq">
            <I n="terminal" />
          </span>
          <span class="cut">code {mine.length}</span>
        </button>
      </nav>
    </div>
  );
}

type W = {
  look: Look;
  s?: Sess;
  here: string;
  on: boolean;
  flip: (what: string) => void;
  show: (what: string) => void;
};
function Whole({ look, s, here, on, flip, show }: W) {
  const bots = useBotsNow();
  const unread = useUnread();
  const [q, setQ] = useState("");
  // The bot on screen is unfolded; what you fold or unfold yourself stays so.
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const t = q.trim().toLowerCase();
  const has = (x: string) => x.toLowerCase().includes(t);
  const found = bots.filter((b) => has(b.name) || b.talks.some((x) => has(talkTitle(x))));
  const [every, setEvery] = useState(false);
  const short = !t && !every && found.length > SOME + 1;
  const l = short ? found.filter((b, i) => i < SOME || b.name === here) : found;
  const z = look === "c" ? 24 : 28;
  // What b opened has done its work once you choose.
  const chose = (e: MouseEvent) => look === "b" && (e.target as HTMLElement).closest("a") && show("");
  return (
    <>
      <div class="lf-top">
        <label class="lf-find">
          <I n="search" z={16} />
          <input
            type="search"
            placeholder="Search"
            aria-label="Search bots and sessions"
            value={q}
            onInput={(e) => setQ(e.currentTarget.value)}
          />
        </label>
        {look !== "c" && (
          <button
            type="button"
            class="ib"
            aria-label="Fold the list"
            title={`Fold the list (${keys("alt+[")})`}
            onClick={() => flip("")}
          >
            <I n="side" />
          </button>
        )}
      </div>
      <div class="lf-ls fades" onClick={chose}>
        <Head t="Bots" href="#/newbot" add="New bot" />
        {l.map((b) => {
          const st = botLook(b);
          const cur = here === b.name;
          // With one conversation the bot is that conversation: there is nothing to unfold.
          const more = b.talks.length > 1;
          const un = (more && (open[b.name] ?? cur)) || (!!t && !has(b.name));
          const inside = cur && un && b.talks.some((x) => x.id === s?.id);
          return (
            <div key={b.name}>
              <div class={"lf-row" + (cur ? (inside ? " on" : " on fill") : "")} data-who={b.name}>
                <a
                  href={hrefOf(b, unread)}
                  title={b.about || b.name}
                  aria-current={cur && !inside ? "page" : undefined}
                  {...(on ? { "data-tile": b.name } : {})}
                >
                  <span class="lf-pic">
                    <Face n={b.name} z={z} mood={mood(st)} />
                  </span>
                  <span class="cut">{b.name}</span>
                </a>
                {more && (
                  <button
                    type="button"
                    class="lf-tw"
                    aria-label={`Conversations of ${b.name}`}
                    aria-expanded={un}
                    onClick={() => setOpen({ ...open, [b.name]: !un })}
                  >
                    <I n="chev" z={14} />
                  </button>
                )}
                <Right st={st} n={newsOf(b, unread).n} age={b.last} />
              </div>
              <Fold open={un && b.talks.length > 0}>
                <Talks b={b} at={s?.id ?? ""} />
              </Fold>
            </div>
          );
        })}
        {(short || (every && !t)) && (
          <button type="button" class="lf-more" aria-expanded={every} onClick={() => setEvery(!every)}>
            {every ? "Fewer bots" : `${found.length - l.length} more bots`}
          </button>
        )}
        {!l.length && <p class="nil">{t ? "No bot matches." : "No bots yet."}</p>}
        <Head t="Code" href="#/new" add="New session" onClick={() => setPref("to", "code")} />
        <Sessions cur={s?.id ?? ""} q={q} z={z} on={on} />
      </div>
    </>
  );
}

const Head = ({ t, href, add, onClick }: { t: string; href: string; add: string; onClick?: () => void }) => (
  <div class="lf-h">
    <b>{t}</b>
    <a class="ib" href={href} aria-label={add} title={add} onClick={onClick}>
      <I n="plus" z={16} />
    </a>
  </div>
);

// One word at the end of a row: what it needs, or how old it is.
const Right = ({ st, n = 0, age }: { st: string; n?: number; age?: string }) =>
  st === "ask" ? (
    <span class="lf-end ask">needs you</span>
  ) : st === "work" ? (
    <span class="lf-end work">working</span>
  ) : st === "fail" ? (
    <span class="lf-end fail">failed</span>
  ) : n ? (
    <span class="lf-end new">{n} new</span>
  ) : (
    <span class="lf-end">{st === "off" ? "paused" : age && ageShort(age)}</span>
  );

function Talks({ b, at }: { b: BotNow; at: string }) {
  return (
    <div class="lf-talks">
      {b.talks.slice(0, TALKS).map((x) => (
        <a key={x.id} href={to(x)} aria-current={x.id === at ? "page" : undefined} title={talkTitle(x)}>
          <span class="cut">{talkTitle(x) || "New topic"}</span>
          <Right st={b.asks.some((d) => d.session === x.id) ? "ask" : lookOf(x)} age={x.active || x.updated} />
        </a>
      ))}
      {b.talks.length > TALKS && (
        <a href={"#/bots/" + encodeURIComponent(b.name)}>
          <span class="cut">All {b.talks.length} conversations</span>
        </a>
      )}
    </div>
  );
}

function Sessions({ cur, q, z, on }: { cur: string; q: string; z: number; on: boolean }) {
  const { store } = useLive();
  const l = filterSessions(codes(store), q).slice(0, 80);
  const run = l.filter((s) => ["ask", "work"].includes(lookOf(s)));
  const rest = l.filter((s) => !run.includes(s));
  const at = [...new Set(rest.map(place))];
  const group = (t: string, x: Sess[]): ComponentChildren => (
    <>
      {t && <h3>{t}</h3>}
      {x.map((s) => (
        <div key={s.id} class={"lf-row code" + (cur === s.id ? " on fill" : "")} data-who={s.id}>
          <a
            href={to(s)}
            title={s.title}
            aria-current={cur === s.id ? "page" : undefined}
            {...(on ? { "data-tile": s.id } : {})}
          >
            <span class="lf-pic">
              <Harness a={s.agent} z={z} state={lookOf(s)} />
            </span>
            <span class="cut">{s.title || "New session"}</span>
          </a>
          <Right st={lookOf(s)} age={s.active || s.updated} />
        </div>
      ))}
    </>
  );
  return (
    <>
      {group("", run)}
      {at.map((p) =>
        group(
          at.length > 1 ? p || "No folder" : "",
          rest.filter((s) => place(s) === p),
        ),
      )}
      {!l.length && <p class="nil">{q ? "No session matches." : "No sessions yet."}</p>}
    </>
  );
}

// Card is what one face has, or the code: beside it, and only that.
function Card({ of, s, show }: { of: string; s?: Sess; show: (what: string) => void }) {
  const bots = useBotsNow();
  const b = bots.find((x) => x.name === of);
  const { store } = useLive();
  return (
    <div
      onClick={(e) => (e.target as HTMLElement).closest("a") && show("")}
      class="lf-in"
      key={of}
      role="group"
      aria-label={b ? `Conversations of ${b.name}` : "Code sessions"}
    >
      {b ? (
        <>
          <Head t={b.name} href={"#/bots/" + encodeURIComponent(b.name)} add={`New conversation with ${b.name}`} />
          {b.about && <p class="lf-about">{b.about}</p>}
          <Talks b={b} at={s?.id ?? ""} />
        </>
      ) : (
        <>
          <Head t="Code" href="#/new" add="New session" onClick={() => setPref("to", "code")} />
          <Sessions cur={s?.id ?? ""} q="" z={24} on={false} key={codes(store).length} />
        </>
      )}
    </div>
  );
}
