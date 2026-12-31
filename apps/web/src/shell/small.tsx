// The small window of the desktop app (lib/small): who works, who needs you, how full the plans are and what today
// cost. It only shows; a press on a line opens that session in the full window.
import { useEffect, useLayoutEffect, useRef } from "preact/hooks";
import { Mark } from "../components/mark";
import { botTitle } from "../kit/faces";
import { I, Row, Who } from "../kit/kit";
import { api } from "../lib/auth";
import { asks, crew } from "../lib/crew";
import { glance } from "../lib/glance";
import { type Live, start, useLive } from "../lib/live";
import type { AgentLimits, LimitWindow } from "../lib/shellbar";
import { desktopSmall, isKey, KEY } from "../lib/small";
import { agentName, open, sessions } from "../lib/store";
import { loadAccent } from "../lib/theme";
import { when } from "../components/limits";
import { now } from "./burn";
import { heat, Spent, useLimits } from "./limits";
import "./small.css";

const shell = desktopSmall(window as never);
const grow = (path = "") => void shell?.grow(path).catch(() => {});
const never = () => false;

/** said is the window in one line. */
export function said(l: Pick<Live, "conn" | "synced">, working: number, wait: number): string {
  if (l.conn === "reconnecting") return "Not connected. Trying again";
  if (!l.synced) return "Connecting";
  return (
    [working && `${working} working`, wait && `${wait} ${wait === 1 ? "needs" : "need"} you`]
      .filter(Boolean)
      .join(" · ") || "Nobody is working"
  );
}

/** plans is the agents whose 5 hours or week is known, with those windows. */
export const plans = (l: AgentLimits[]): (AgentLimits & { two: LimitWindow[] })[] =>
  l
    .map((a) => ({
      ...a,
      two: ["five_hour", "seven_day"].flatMap((id) => a.windows.find((w) => w.id === id) ?? []),
    }))
    .filter((a) => a.two.length > 0 || a.limited_until);

const NAME: Record<string, string> = { five_hour: "5 hours", seven_day: "Week" };

export default function Small() {
  const live = useLive();
  const { store } = live;
  const all = crew(sessions(store), never);
  const loose = open(store).filter((d) => !store.sessions[d.session]).length;
  const wait = all.filter(asks).length + loose;
  const lim = plans(useLimits(live));
  const box = useRef<HTMLDivElement>(null);
  const was = useRef("");

  useEffect(() => {
    start(glance);
    loadAccent(api).catch(() => {});
    const key = (e: KeyboardEvent) => isKey(e) && (e.preventDefault(), grow());
    addEventListener("keydown", key);
    return () => removeEventListener("keydown", key);
  }, []);

  // The window is as high as what is in it, whatever the page's size (zoom.js).
  useLayoutEffect(() => {
    const fit = () => {
      const zoom = Number(localStorage.getItem("smithy.zoom")) || 1;
      const to = [box.current!.offsetHeight, zoom] as const;
      if (was.current === to.join()) return;
      was.current = to.join();
      void shell?.fit(...to).catch(() => {});
    };
    fit();
    addEventListener("resize", fit);
    return () => removeEventListener("resize", fit);
  });

  return (
    <div class="app small" data-tauri-drag-region>
      <div ref={box}>
        <header data-tauri-drag-region>
          <Mark />
          <h1 class="cut">
            <span role="status">{said(live, all.length - all.filter(asks).length, wait)}</span>
          </h1>
          <button
            type="button"
            class="ib"
            aria-label="Full window"
            title={`Full window (${KEY})`}
            onClick={() => grow()}
          >
            <I n="full" z={16} />
          </button>
        </header>
        {all.length + loose > 0 && (
          <div class="ls">
            {loose > 0 && (
              <Row
                cls="needs"
                lead={
                  <span class="ic">
                    <I n="inbox" z={16} />
                  </span>
                }
                t={loose === 1 ? "A question" : `${loose} questions`}
                d="Needs you"
                on={() => grow("#/decisions")}
              />
            )}
            {all.map((s) => (
              <Row
                key={s.id}
                cls={asks(s) ? "needs" : ""}
                lead={<Who bot={s.bot} agent={s.agent} z={30} state={asks(s) ? "ask" : "work"} />}
                t={botTitle(s.bot) || s.title || "New session"}
                d={asks(s) ? "Needs you" : now(store, s)}
                on={() => grow("#/s/" + encodeURIComponent(s.id))}
              />
            ))}
          </div>
        )}
        <footer data-tauri-drag-region>
          {lim.map((a) => (
            <div class="plan" key={a.agent}>
              <span title={agentName(a.agent)}>
                <Who agent={a.agent} z={24} />
              </span>
              {a.limited_until ? (
                <span class="s13">Limited until {when(a.limited_until)}</span>
              ) : (
                a.two.map((w) => (
                  <div class={`win ${heat(w.utilization)}`} key={w.id}>
                    <span>
                      {NAME[w.id]}
                      <b>{Math.round(w.utilization)}%</b>
                    </span>
                    <i>
                      <u style={{ width: Math.min(100, w.utilization) + "%" }} />
                    </i>
                  </div>
                ))
              )}
            </div>
          ))}
          <Spent now={store.limits} />
        </footer>
      </div>
    </div>
  );
}
