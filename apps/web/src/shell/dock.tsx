// The row in the middle of the bar: your bots and the code sessions that move, each a tile with its
// face or its mark. One mark slides to the one you are looking at.
import { useLayoutEffect, useRef } from "preact/hooks";
import { Harness, I, Pop, Who } from "../kit/kit";
import { play } from "../kit/face";
import { still } from "../kit/move";
import { type BotNow, botAt, botChat, botPath, newsOf, sortBots, useBots, useBotsNow } from "../lib/bots";
import { groups, who } from "../lib/group";
import { unreadBy } from "../lib/inbox";
import { keys } from "../lib/keys";
import type { Live } from "../lib/live";
import { useNews } from "../lib/news";
import { setPref } from "../lib/prefs";
import { go } from "../lib/router";
import type { Sess } from "../lib/store";
import { BotRows, codes, List, look } from "./list";
import { botTitle } from "../kit/faces";

const botLook = (b: { state: string }) =>
  b.state === "working" ? "work" : b.state === "needs_you" ? "ask" : b.state === "off" ? "off" : "";
const word = (s: string) => (s === "ask" ? ", needs you" : s === "work" ? ", working" : s === "off" ? ", paused" : "");
/** botHref is where a bot's tile goes: the conversation you have with it, else the page to start one. */
const to = (id: string) => "#/s/" + encodeURIComponent(id);
export const botHref = (b: BotNow) => {
  const c = botChat(b);
  return c ? to(c.id) : "#" + botPath(b.name);
};

/** Seat is a tile of who you write to: a bot, or a group of them. */
export type Seat = {
  name: string;
  t: string;
  about: string;
  state: string;
  last: string;
  href: string;
  n: number;
  b?: BotNow;
  g?: Sess;
};
/** seats is your bots and groups: who needs you first, then who works, then the last one used. */
export function seats(bots: BotNow[], gs: Sess[], unread: Record<string, number>): Seat[] {
  return sortBots([
    ...bots.map((b) => {
      const news = newsOf(b, unread);
      const href = news.at && b.state !== "needs_you" ? to(news.at.id) : botHref(b);
      return {
        name: b.name,
        t: botTitle(b.name),
        about: b.about ?? "",
        state: b.state,
        last: b.last,
        href,
        n: news.n,
        b,
      };
    }),
    ...gs.map((g) => ({
      name: g.id,
      t: g.title,
      about: who(g),
      state: g.status as string,
      last: g.active || g.updated,
      href: to(g.id),
      n: unread[g.id] ?? 0,
      g,
    })),
  ]);
}

type P = {
  loc: string;
  s?: Sess;
  w: number;
  live: Live;
  pop: string;
  setPop: (p: string) => void;
  pin: boolean;
  setPin: (on: boolean) => void;
};
export function Dock({ loc, s, w, live, pop, setPop, pin, setPin }: P) {
  const ref = useRef<HTMLElement>(null);
  const mark = useRef<HTMLSpanElement>(null);
  const first = useRef(true);
  const was = useRef<string | undefined>(undefined);
  const bots = useBotsNow();
  const { list, error } = useBots();
  const all = seats(bots, groups(live.store), unreadBy(useNews()));
  const here = s?.group || (s?.bots ? s.id : s?.bot) || botAt(loc);
  // How many fit beside the two capsules at each width; the phone has them all, in a row that scrolls.
  const nB = w <= 720 ? 14 : w < 860 ? 1 : w < 960 ? 2 : w < 1080 ? 3 : w < 1240 ? 4 : w < 1640 ? 5 : 6;
  const nC = w <= 720 ? 0 : w < 1240 ? 1 : w < 1640 ? 2 : 3;
  // A bot keeps its place while you look at another: the order is by name past the ones that need you or work.
  const cut = all.slice(0, nB);
  const cur = all.find((b) => b.name === here);
  const bs = cur && !cut.includes(cur) ? [...cut.slice(0, -1), cur] : cut;
  const mine = codes(live.store);
  const top = mine.slice(0, nC);
  const cs = s && !s.bot && !s.bots && nC && !top.some((x) => x.id === s.id) ? [...top.slice(0, -1), s] : top;
  const hid = all.some((b) => !bs.includes(b) && b.state === "needs_you");
  const more = all.length - bs.length;
  useLayoutEffect(() => {
    const p = mark.current!;
    const t = ref.current!.querySelector<HTMLElement>('[aria-current="page"]');
    // On a phone the row scrolls: to who you went to, and back to its start, where those that need you
    // are, when you leave. Only then, or each thing that arrives would pull it from under a finger.
    const at = t?.dataset.tile ?? "";
    if (w <= 720 && at !== was.current) {
      const behavior = still() ? "auto" : "smooth";
      if (t) t.scrollIntoView({ inline: "center", block: "nearest", behavior });
      else ref.current!.scrollTo({ left: 0, behavior });
    }
    was.current = at;
    if (!t) {
      p.style.opacity = "0";
      first.current = true;
      return;
    }
    p.style.transition = first.current ? "opacity .2s" : "";
    first.current = false;
    Object.assign(p.style, {
      opacity: "1",
      width: t.offsetWidth + "px",
      height: t.offsetHeight + "px",
      transform: `translate(${t.offsetLeft}px,${t.offsetTop}px)`,
    });
  });
  const blink = (e: PointerEvent) =>
    play((e.currentTarget as HTMLElement).querySelector(".face:not(.busy)"), "blink", 200);
  return (
    <nav class={list || error ? "dock" : "dock wait"} ref={ref} aria-label="Bots and sessions">
      <span class="sel" ref={mark} />
      {bs.map((b) => {
        const st = botLook(b);
        return (
          <a
            key={"b" + b.name}
            data-tile={b.name}
            class={`tile ${st}`}
            href={b.href}
            aria-current={here === b.name ? "page" : undefined}
            aria-label={b.t + word(st) + (b.n ? `, ${b.n} new` : "")}
            onPointerEnter={blink}
          >
            <Who bot={b.b?.name} bots={b.g?.bots} z={36} state={st} />
            {b.n > 0 && (
              <b class="new" aria-hidden="true">
                {b.n > 9 ? "9+" : b.n}
              </b>
            )}
            <span class="cut">{b.t}</span>
          </a>
        );
      })}
      {more > 0 &&
        (w > 720 ? (
          <span class="an">
            <button
              type="button"
              class={`tile ${hid ? "ask" : ""}`}
              aria-expanded={pop === "bots"}
              aria-current={loc === "/bots" ? "page" : undefined}
              aria-label={`${more} more bots${hid ? ", one needs you" : ""}`}
              onClick={() => setPop(pop === "bots" ? "" : "bots")}
            >
              <span class="more">+{more}</span> <span>bots</span>
            </button>
            <Pop open={pop === "bots"} close={() => setPop("")} at="center" w={380}>
              <BotRows of={all} cur={here} />
            </Pop>
          </span>
        ) : (
          <a class={`tile ${hid ? "ask" : ""}`} href="#/bots" aria-label={`${more} more bots`}>
            <span class="more">+{more}</span> <span>all bots</span>
          </a>
        ))}
      {w > 720 && (
        <>
          {all.length > 0 && <hr />}
          {cs.map((c) => (
            <a
              key={c.id}
              data-tile={c.id}
              class={`tile ${look(c)}`}
              href={to(c.id)}
              aria-current={s?.id === c.id ? "page" : undefined}
              aria-label={(c.title || "New session") + word(look(c))}
            >
              <Harness a={c.agent} z={36} state={look(c)} />
              <span class="cut">{c.title || "New session"}</span>
            </a>
          ))}
          <span class="an">
            <button
              type="button"
              class="tile"
              aria-expanded={pop === "code"}
              onClick={() => (pin ? setPin(false) : setPop(pop === "code" ? "" : "code"))}
            >
              <span class="more sq">
                <I n="terminal" />
              </span>
              <span>code {mine.length}</span>
            </button>
            <Pop open={pop === "code"} close={() => setPop("")} at="center" w={380}>
              <List
                cur={s?.id ?? ""}
                head={
                  <>
                    {w >= 1240 && (
                      <button
                        type="button"
                        class="btn g"
                        onClick={() => {
                          setPop("");
                          setPin(true);
                        }}
                      >
                        <I n="pin" z={15} />
                        Keep open
                      </button>
                    )}
                    <button
                      type="button"
                      class="ib"
                      aria-label="New session"
                      title={keys("alt+N")}
                      onClick={() => {
                        setPref("to", "code");
                        go({ name: "new" });
                      }}
                    >
                      <I n="plus" />
                    </button>
                  </>
                }
              />
            </Pop>
          </span>
        </>
      )}
    </nav>
  );
}
