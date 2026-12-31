// The ones at work, standing at the foot of the calm view: they come up from its edge when they start and go
// down when they finish. Those that need you are always the first (lib/crew).
import { useEffect, useLayoutEffect, useReducer, useRef } from "preact/hooks";
import { Who } from "../kit/kit";
import { moveFrom, still } from "../kit/move";
import { finished } from "../lib/calm";
import { asks, crew, row } from "../lib/crew";
import { sessions, type Store } from "../lib/store";
import { now } from "./burn";
import { botTitle } from "../kit/faces";

const STAY = 3200, // how long who finished is still there
  DOWN = 500;

type P = { store: Store; w: number; small: boolean; close: () => void };
export default function Crew({ store, w, small, close }: P) {
  const box = useRef<HTMLDivElement>(null);
  const [, again] = useReducer((n: number) => n + 1, 0);
  const stay = useRef(new Map<string, number>()).current;
  const was = useRef(store.sessions);
  const t = performance.now();
  if (was.current !== store.sessions) {
    for (const id of finished(was.current, store.sessions)) stay.set(id, t + STAY);
    was.current = store.sessions;
  }
  const all = crew(
    // The bots of a group stand for it.
    sessions(store).filter((s) => !s.bots),
    (id) => (stay.get(id) ?? 0) > t,
  );
  const { fit, cell, z } = row(all.length, w, small);
  const shown = all.slice(0, fit),
    rest = all.slice(fit),
    wait = rest.filter(asks).length;

  // The next moment one of them starts to go down, or is gone.
  useEffect(() => {
    let next = Infinity;
    for (const [id, till] of stay) {
      if (till <= t) stay.delete(id);
      else next = Math.min(next, till - t > DOWN ? till - DOWN : till);
    }
    if (next === Infinity) return;
    const i = setTimeout(() => again(0), next - t + 20);
    return () => clearTimeout(i);
  });

  // Who is new comes up; who changes place slides to it.
  const from = useRef(new Map<string, DOMRect>()).current;
  const ids = shown.map((s) => s.id).join("\n");
  const last = useRef("");
  useLayoutEffect(() => {
    const els = [...box.current!.querySelectorAll<HTMLElement>("a[data-id]")];
    if (last.current !== ids)
      els.forEach((e, i) => {
        const old = from.get(e.dataset.id!);
        if (old) moveFrom(e, old, 480);
        else if (!still())
          e.firstElementChild!.animate([{ transform: `translateY(${z + 110}px)` }, {}], {
            duration: 700,
            delay: last.current ? 0 : i * 35,
            easing: "cubic-bezier(.2,1.05,.3,1)",
            fill: "backwards",
          });
      });
    last.current = ids;
    from.clear();
    for (const e of els)
      from.set(e.dataset.id!, new DOMRect(e.offsetLeft, e.getBoundingClientRect().top, e.offsetWidth, e.offsetHeight));
  }, [ids, cell, w]);

  return (
    <div class="crew" ref={box} style={{ "--cell": cell + "px", "--z": z + "px" }}>
      {shown.map((s) => {
        const busy = asks(s) || s.status === "working";
        const goes = !busy && (stay.get(s.id) ?? 0) - t <= DOWN;
        return (
          <a
            key={s.id}
            data-id={s.id}
            href={"#/s/" + encodeURIComponent(s.id)}
            class={[asks(s) && "ask", goes && "down"].filter(Boolean).join(" ")}
            onClick={close}
          >
            <span class="stands">
              <Who
                bot={s.bot}
                bots={s.bots}
                agent={s.agent}
                z={z}
                state={asks(s) ? "ask" : busy ? "work" : s.status === "failed" ? "fail" : "glad"}
              />
            </span>
            <span class="says">
              <b>{botTitle(s.bot) || s.title || "New session"}</b>
              <span>
                {asks(s) ? "Needs you" : busy ? now(store, s) : s.status === "failed" ? "Failed" : "Finished"}
              </span>
            </span>
          </a>
        );
      })}
      {rest.length > 0 && (
        <a
          class={`rest ${wait ? "ask" : ""}`}
          href={wait ? "#/decisions" : "#/sessions"}
          aria-label={`${rest.length} more${wait ? `, ${wait} need you` : ""}`}
          onClick={close}
        >
          +{rest.length}
        </a>
      )}
    </div>
  );
}
