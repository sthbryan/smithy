// The bots at the side (Settings, Appearance): each unfolds into its conversations, then the code sessions by
// project. Where there is no room it is a column of faces, and the whole list opens over the page.
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { Badge, Face, Fold, Harness, I, Row, Search } from "../kit/kit";
import { enter } from "../kit/move";
import { type BotNow, botAt, newsOf, talkTitle, useBotsNow } from "../lib/bots";
import { unreadBy } from "../lib/inbox";
import { keys } from "../lib/keys";
import { useLive } from "../lib/live";
import { useNews } from "../lib/news";
import { ageShort } from "../lib/sesslist";
import type { Sess } from "../lib/store";
import { botHref, botLook, word } from "./dock";
import { Codes, codes, look } from "./list";
import "./aside.css";

const TALKS = 6; // of a bot, before "all"
const SOME = 8; // code sessions among the faces
const to = (s: Sess) => "#/s/" + encodeURIComponent(s.id);

type P = {
  loc: string;
  s?: Sess;
  slim: boolean;
  over: boolean;
  fold: () => void;
  close: () => void;
};
export default function Aside({ loc, s, slim, over, fold, close }: P) {
  const r = useRef<HTMLElement>(null);
  const was = useRef(slim);
  useLayoutEffect(() => {
    if (was.current !== slim || over) enter(r.current, slim ? 0 : -18, 0, 0, 240);
    was.current = slim;
    if (over) r.current?.focus({ preventScroll: true });
  }, [slim, over]);
  // Over the page it goes like a menu: a press outside or Escape.
  useEffect(() => {
    if (!over) return;
    const out = (e: PointerEvent) => !r.current?.contains(e.target as Node) && close();
    addEventListener("pointerdown", out, true);
    return () => removeEventListener("pointerdown", out, true);
  }, [over]);
  const here = s?.bot || botAt(loc);
  return (
    <aside
      class={"float left aside" + (slim ? " slim" : "") + (over ? " over" : "")}
      ref={r}
      tabIndex={-1}
      aria-label="Bots and sessions"
      onKeyDown={(e) => over && e.key === "Escape" && (e.stopPropagation(), close())}
    >
      {slim ? <Faces s={s} here={here} fold={fold} /> : <Whole s={s} here={here} fold={fold} />}
    </aside>
  );
}

const useUnread = () => unreadBy(useNews());
const hrefOf = (b: BotNow, unread: Record<string, number>) => {
  const { at } = newsOf(b, unread);
  return at && b.state !== "needs_you" ? to(at) : botHref(b);
};

function Faces({ s, here, fold }: { s?: Sess; here: string; fold: () => void }) {
  const { store } = useLive();
  const bots = useBotsNow();
  const unread = useUnread();
  const all = codes(store);
  const top = all.slice(0, SOME);
  const code = s && !s.bot && all.includes(s) && !top.includes(s) ? [...top.slice(0, -1), s] : top;
  return (
    <>
      <button
        type="button"
        class="ib"
        aria-label="Show the list"
        title={`Show the list (${keys("alt+[")})`}
        onClick={fold}
      >
        <I n="list" />
      </button>
      <nav class="ls" aria-label="Bots and sessions">
        {bots.map((b) => {
          const st = botLook(b);
          const { n } = newsOf(b, unread);
          return (
            <a
              key={b.name}
              data-tile={b.name}
              class={`tile ${st}`}
              href={hrefOf(b, unread)}
              title={b.name}
              aria-current={here === b.name ? "page" : undefined}
              aria-label={b.name + word(st) + (n ? `, ${n} new` : "")}
            >
              <Face n={b.name} z={36} mood={st === "work" ? "busy" : st === "off" ? "off" : ""} />
              {n > 0 && (
                <b class="new" aria-hidden="true">
                  {n > 9 ? "9+" : n}
                </b>
              )}
              <span class="cut">{b.name}</span>
            </a>
          );
        })}
        {bots.length > 0 && code.length > 0 && <hr />}
        {code.map((c) => (
          <a
            key={c.id}
            data-tile={c.id}
            class={`tile ${look(c)}`}
            href={to(c)}
            title={c.title}
            aria-current={s?.id === c.id ? "page" : undefined}
            aria-label={(c.title || "New session") + word(look(c))}
          >
            <Harness a={c.agent} z={36} state={look(c)} />
            <span class="cut">{c.title || "New session"}</span>
          </a>
        ))}
      </nav>
    </>
  );
}

function Whole({ s, here, fold }: { s?: Sess; here: string; fold: () => void }) {
  const bots = useBotsNow();
  const unread = useUnread();
  const [q, setQ] = useState("");
  // The bot on screen is unfolded; what you fold or unfold yourself stays so.
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const t = q.trim().toLowerCase();
  const has = (x: string) => x.toLowerCase().includes(t);
  const l = bots.filter((b) => has(b.name) || b.talks.some((x) => has(talkTitle(x))));
  return (
    <>
      <div class="ph">
        <b>Bots</b>
        <span class="sp" />
        <a class="ib" href="#/newbot" aria-label="New bot" title="New bot">
          <I n="plus" />
        </a>
        <button
          type="button"
          class="ib"
          aria-label="Fold the list"
          title={`Fold the list (${keys("alt+[")})`}
          onClick={fold}
        >
          <I n="back" />
        </button>
      </div>
      <Search v={q} set={setQ} />
      <div class="ls">
        {l.map((b) => (
          <Bot
            key={b.name}
            b={b}
            cur={here === b.name}
            at={s?.id ?? ""}
            href={hrefOf(b, unread)}
            news={newsOf(b, unread).n}
            open={open[b.name] ?? (here === b.name || (!!t && !has(b.name)))}
            flip={(on) => setOpen({ ...open, [b.name]: on })}
          />
        ))}
        {!l.length && <p class="nil">{t ? "No bot matches." : "No bots yet."}</p>}
        <div class="as-h">
          <b>Code sessions</b>
          <span class="sp" />
          <a class="ib" href="#/new" aria-label="New session" title={keys("alt+N")}>
            <I n="plus" />
          </a>
        </div>
        <Codes cur={s?.id ?? ""} q={q} />
      </div>
    </>
  );
}

type B = {
  b: BotNow;
  cur: boolean;
  at: string;
  href: string;
  news: number;
  open: boolean;
  flip: (on: boolean) => void;
};
function Bot({ b, cur, at, href, news, open, flip }: B) {
  const st = botLook(b);
  const asks = (x: Sess) => b.asks.some((d) => d.session === x.id);
  return (
    <div class="as-b">
      <div data-tile={b.name}>
        <Row
          cls={cur ? "cur" : ""}
          lead={
            <>
              <button
                type="button"
                class="as-tw"
                aria-label={`Conversations of ${b.name}`}
                aria-expanded={open}
                disabled={!b.talks.length}
                onClick={() => flip(!open)}
              >
                <I n="chev" z={14} />
              </button>
              <Face n={b.name} z={34} mood={st === "work" ? "busy" : st === "off" ? "off" : ""} />
            </>
          }
          t={b.name}
          d={st === "work" ? "Working" : st === "off" ? "Paused" : b.about}
          href={href}
          right={
            st === "ask" ? (
              <Badge k="wait">needs you</Badge>
            ) : news ? (
              <Badge k="ok">{news} new</Badge>
            ) : (
              <span class="t3">{b.last && ageShort(b.last)}</span>
            )
          }
        />
      </div>
      <Fold open={open}>
        <div class="as-k">
          {b.talks.slice(0, TALKS).map((x) => (
            <a key={x.id} href={to(x)} aria-current={x.id === at ? "page" : undefined}>
              <span class="cut">{talkTitle(x) || "New topic"}</span>
              <span class={asks(x) ? "as-w" : "t3"}>
                {asks(x) ? "needs you" : x.status === "working" ? "now" : ageShort(x.active || x.updated)}
              </span>
            </a>
          ))}
          {b.talks.length > TALKS && (
            <a href={"#/bots/" + encodeURIComponent(b.name)}>
              <span class="cut">All {b.talks.length} conversations</span>
            </a>
          )}
        </div>
      </Fold>
    </div>
  );
}
