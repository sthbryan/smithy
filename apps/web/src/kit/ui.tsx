// The basic pieces of the interface (docs/design/web.md): icons, the mark that slides, menus, folds and rows.
import type { ComponentChildren } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { CORE } from "./icons.gen";
import { BRANDS, REST } from "./icons2.gen";
import { OUT, SPRING, still } from "./move";

export type Icon = keyof typeof CORE | keyof typeof REST;
const ICONS = { ...CORE, ...REST } as Record<string, string>;
/** I draws one Lucide icon. */
export const I = ({ n, z = 18 }: { n: Icon; z?: number }) => (
  <svg
    class="i"
    viewBox="0 0 24 24"
    style={{ width: z, height: z }}
    aria-hidden="true"
    dangerouslySetInnerHTML={{ __html: ICONS[n] }}
  />
);
/** Brand is the mark of another product, or a neutral icon when it has none. */
export const Brand = ({ n, z = 18 }: { n: string; z?: number }) => {
  const d = BRANDS[n.toLowerCase().replace(/[^a-z]/g, "")];
  return d ? (
    <svg viewBox="0 0 24 24" width={z} height={z} fill="currentColor" aria-hidden="true">
      <path d={d} />
    </svg>
  ) : (
    <I n="plug" z={z} />
  );
};
// Fold opens and closes what is inside with its height.
type FoldP = { open: boolean; children: ComponentChildren; gone?: () => void };
export function Fold({ open, children, gone }: FoldP) {
  const r = useRef<HTMLDivElement>(null),
    [show, setShow] = useState(open),
    was = useRef(open),
    at = useRef(-1), // how high it was when it was called back half way
    kept = useRef<ComponentChildren>(children);
  if (open) kept.current = children;
  useLayoutEffect(() => {
    if (open && !show) setShow(true);
  }, [open]);
  useLayoutEffect(() => {
    const e = r.current;
    if (!e || was.current === open) return;
    if (open && !show) return;
    was.current = open;
    if (still()) {
      if (!open) (setShow(false), gone?.());
      return;
    }
    const h = e.scrollHeight,
      from = at.current < 0 ? (open ? 0 : h) : at.current,
      a = e.animate(
        open
          ? [
              { height: from + "px", opacity: from / (h || 1) },
              { height: h + "px", opacity: 1 },
            ]
          : [
              { height: from + "px", opacity: from / (h || 1) },
              { height: "0px", opacity: 0 },
            ],
        { duration: open ? 280 : 200, easing: OUT, fill: open ? "none" : "forwards" },
      );
    at.current = -1;
    if (!open) a.finished.then(() => (setShow(false), gone?.())).catch(() => {});
    return () => {
      if (a.playState === "running") at.current = e.offsetHeight;
      a.cancel();
    };
  }, [open, show]);
  return show ? (
    <div class="fold" ref={r}>
      {open ? children : kept.current}
    </div>
  ) : null;
}
type DropP = {
  cls?: string;
  sum: ComponentChildren;
  label?: string;
  open?: boolean;
  set?: (open: boolean) => void;
  children: ComponentChildren;
};
/** Drop is a <details> that opens and closes with its height, which WebKit does not do by itself. It keeps its own
 * state, that open starts and changes, unless set takes it. data-on is what it goes to, open what is on the page. */
export function Drop({ cls, sum, label, open = false, set, children }: DropP) {
  const [own, setOwn] = useState(open),
    [up, setUp] = useState(open),
    on = set ? open : own;
  useLayoutEffect(() => setOwn(open), [open]);
  useLayoutEffect(() => {
    if (on) setUp(true);
  }, [on]);
  return (
    <details class={cls} open={on || up} data-on={on || undefined}>
      <summary aria-label={label} aria-expanded={on} onClick={(e) => (e.preventDefault(), (set ?? setOwn)(!on))}>
        {sum}
      </summary>
      <Fold open={on} gone={() => setUp(false)}>
        {children}
      </Fold>
    </details>
  );
}
/** noTap drops the press that a touch is about to become: what closed a menu must not also press what was under it. */
function noTap() {
  const stop = (e: Event) => (e.preventDefault(), e.stopPropagation());
  const done = () => setTimeout(() => removeEventListener("click", stop, true), 60);
  addEventListener("click", stop, { capture: true, once: true });
  addEventListener("pointerup", done, { capture: true, once: true });
  addEventListener("pointercancel", done, { capture: true, once: true });
}
/** roam moves the focus through a menu's options with the arrows, Home, End and the first letter of one; on its
 * closed button an arrow opens it. */
export function roam(e: KeyboardEvent, open: () => void) {
  const box = e.currentTarget as HTMLElement;
  // One that is closing is still there for a moment.
  const shut = box.querySelector(":scope > [aria-expanded=false]");
  const l = shut ? [] : [...box.querySelectorAll<HTMLElement>(".opt")];
  const n = l.indexOf(document.activeElement as HTMLElement);
  const at = n < 0 ? l.findIndex((x) => x.getAttribute("aria-selected") === "true") : n;
  const letter = e.key.length === 1 && e.key !== " ";
  const field = (e.target as Element).matches("input,textarea");
  if (e.altKey || e.ctrlKey || e.metaKey || (field && !/^Arrow(Up|Down)$/.test(e.key))) return;
  if (letter && l.length) {
    const starts = (x: HTMLElement) => x.innerText.trim().toLowerCase().startsWith(e.key.toLowerCase());
    [...l.slice(n + 1), ...l.slice(0, n + 1)].find(starts)?.focus();
    return;
  }
  const to = { ArrowDown: n < 0 && at >= 0 ? at : at + 1, ArrowUp: at > 0 ? at - 1 : l.length - 1, Home: 0, End: -1 }[
    e.key
  ];
  if (to === undefined) return;
  if (!l.length && !/^Arrow/.test(e.key)) return;
  e.preventDefault();
  if (l.length) l.at(to % l.length)?.focus();
  else open();
}
/** fit is where a menu of height h opens from a button between top and bottom, inside from..to: under it, or
 * over it when it does not fit there and there is more room above. max is the height left when it fits nowhere. */
export function fit(h: number, top: number, bottom: number, from: number, to: number): { up: boolean; max?: number } {
  const under = to - bottom - 20;
  const over = top - from - 20;
  const up = h > under && over > under;
  const room = up ? over : under;
  return h > room ? { up, max: Math.max(160, room) } : { up };
}
// The part of the window where e can be seen: what scrolls or cuts around it ends it sooner.
function seen(e: HTMLElement): [number, number] {
  let [a, z] = [0, innerHeight];
  for (let x = e.parentElement; x && x !== document.body; x = x.parentElement) {
    if (getComputedStyle(x).overflowY === "visible") continue;
    const r = x.getBoundingClientRect();
    [a, z] = [Math.max(a, r.top), Math.min(z, r.bottom)];
  }
  return [a, z];
}
// What opened e names it. Opened with the keyboard, a menu or a list takes the focus: to what is chosen, or its first.
function meet(e: HTMLElement, options: boolean) {
  const by = e.parentElement?.querySelector<HTMLElement>('[aria-expanded="true"]');
  if (by && !e.contains(by) && !e.hasAttribute("aria-label")) {
    by.id ||= `by-${++named}`;
    e.setAttribute("aria-labelledby", by.id);
  }
  const keys = document.activeElement?.matches(":focus-visible") && !e.contains(document.activeElement);
  if (options && keys)
    (e.querySelector<HTMLElement>('.opt[aria-selected="true"]') ?? e.querySelector<HTMLElement>(".opt"))?.focus();
}
let named = 0;
// A list opens with what is chosen in sight.
function reveal(e: HTMLElement) {
  const o = e.querySelector<HTMLElement>('[aria-selected="true"]');
  if (o) e.scrollTop = o.offsetTop - (e.clientHeight - o.offsetHeight) / 2;
}
// A window cuts what goes past its edge, so a menu in one is drawn over it, lined up with what opened it.
function over(e: HTMLElement, box: Element, at: "start" | "center" | "end") {
  const b = e.parentElement!.getBoundingClientRect();
  const w = e.offsetWidth;
  const end = at === "end" && b.right - w >= box.getBoundingClientRect().left + 12;
  const f = fit(e.offsetHeight, b.top, b.bottom, 0, innerHeight);
  if (f.max) e.style.maxHeight = `${f.max}px`;
  e.popover = "manual";
  e.showPopover();
  const h = e.offsetHeight;
  Object.assign(e.style, {
    position: "fixed",
    inset: "auto",
    margin: "0",
    left: `${Math.max(12, Math.min(end ? b.right - w : b.left, innerWidth - 12 - w))}px`,
    top: `${f.up ? b.top - 8 - h : b.bottom + 8}px`,
    transformOrigin: f.up ? "20% 100%" : "20% 0",
  });
  if (!still())
    e.animate({ opacity: [0, 1], scale: [0.92, 1], translate: ["0 -8px", "0 0"] }, { duration: 340, easing: SPRING });
}
export function Pop({
  open,
  close,
  at,
  children,
  w = 320,
  cls = "",
  list,
  menu,
}: {
  open: boolean;
  close: () => void;
  at: "start" | "center" | "end";
  children: ComponentChildren;
  w?: number;
  cls?: string;
  /** list names it as a list of options to choose one from. */
  list?: string;
  /** menu says that all in it are Options: things to do. */
  menu?: boolean;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [show, setShow] = useState(open);
  useEffect(() => {
    if (open) setShow(true);
    else if (show) {
      const e = ref.current;
      if (!e || still()) return setShow(false);
      const a = e.animate(
        { opacity: [1, 0], scale: [1, 0.96], translate: ["0 0", "0 -4px"] },
        { duration: 120, easing: "ease-in", fill: "forwards" },
      );
      a.finished.then(() => setShow(false)).catch(() => {});
      return () => a.cancel();
    }
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const from = document.activeElement as HTMLElement | null;
    const inside = (e: EventTarget | null) => !!ref.current?.parentElement?.contains(e as Node);
    const d = (e: PointerEvent) => {
        const t = e.target as Element;
        if (inside(t)) return;
        close();
        // Another menu's button, a notice or a window over it still answers the same touch.
        if (e.pointerType === "touch" && !t.closest?.("[aria-expanded],.toasts,dialog:not(:has(.pop))")) noTap();
      },
      k = (e: KeyboardEvent) => {
        // Tab past its end closes it, or it would stay over what has the focus now.
        if (e.key === "Tab")
          requestAnimationFrame(() => {
            const a = document.activeElement;
            if (a && a !== document.body && !inside(a)) close();
          });
        if (e.key !== "Escape") return;
        e.stopPropagation();
        e.preventDefault(); // or a window around it would close too
        close();
        // A field inside may have taken the focus already, and Safari gives none to a button you click.
        const box = ref.current;
        const lost = !from?.isConnected || from === document.body || box?.contains(from);
        (lost ? box?.parentElement?.querySelector<HTMLElement>("button") : from)?.focus();
      };
    addEventListener("pointerdown", d, true);
    addEventListener("keydown", k, true);
    return () => {
      removeEventListener("pointerdown", d, true);
      removeEventListener("keydown", k, true);
    };
  }, [open]);
  useLayoutEffect(() => {
    const e = ref.current;
    if (!show || !e) return;
    const box = e.closest(".dlg");
    if (box && getComputedStyle(e).position === "absolute") {
      over(e, box, at);
      if (list) reveal(e);
      // It does not follow what it opened from.
      const gone = (ev: Event) => !e.contains(ev.target as Node) && close();
      addEventListener("scroll", gone, true);
      return () => removeEventListener("scroll", gone, true);
    }
    const r = e.getBoundingClientRect(),
      off = r.right > innerWidth - 12 ? innerWidth - 12 - r.right : r.left < 12 ? 12 - r.left : 0;
    if (off) e.style.marginLeft = `${off}px`;
    const b = e.parentElement!.getBoundingClientRect();
    // A sheet on a phone, and a menu whose page opens it upwards, have their place already.
    if (getComputedStyle(e).position === "absolute" && r.top >= b.bottom) {
      // A menu its page keeps under the box has only the room left there.
      const f = e.matches(".up")
        ? { up: false, max: Math.max(160, innerHeight - 12 - r.top) }
        : fit(r.height, b.top, b.bottom, ...seen(e));
      if (f.up) e.dataset.up = "1";
      if (f.max && f.max < r.height) e.style.maxHeight = `${f.max}px`;
    }
    if (list) reveal(e);
    if (!still())
      e.animate({ opacity: [0, 1], scale: [0.92, 1], translate: ["0 -8px", "0 0"] }, { duration: 340, easing: SPRING });
  }, [show]);
  // After it has its place: the focus must not scroll the page to where it was drawn first.
  useEffect(() => void (open && show && ref.current && meet(ref.current, !!list || !!menu)), [open, show]);
  return show ? (
    <div
      ref={ref}
      class={`pop ${at} ${cls}`}
      style={{ width: w }}
      role={list ? "listbox" : menu ? "menu" : "group"}
      aria-label={list}
    >
      {children}
    </div>
  ) : null;
}
// Glide is a group with one mark behind the chosen item; the mark slides there instead of jumping. But for links (nav),
// it is one stop of the keyboard, and the arrows choose in it.
export function Glide({
  cls = "",
  label,
  children,
  nav,
}: {
  cls?: string;
  label?: string;
  children: ComponentChildren;
  nav?: boolean;
}) {
  const box = useRef<HTMLElement>(null),
    mark = useRef<HTMLElement>(null),
    seen = useRef(false);
  const place = (jump: boolean) => {
    const m = mark.current,
      a = box.current?.querySelector<HTMLElement>(
        ":scope>[aria-checked=true],:scope>[aria-current=true],:scope>[aria-current=page]",
      );
    if (!m) return;
    if (!a) {
      m.style.opacity = "0";
      seen.current = false;
      return;
    }
    if (jump || !seen.current) m.style.transition = "none";
    m.style.opacity = "1";
    m.style.width = a.offsetWidth + "px";
    m.style.height = a.offsetHeight + "px";
    m.style.transform = `translate(${a.offsetLeft}px,${a.offsetTop}px)`;
    void m.offsetWidth;
    m.style.transition = "";
    seen.current = true;
  };
  useLayoutEffect(() => {
    place(false);
    if (nav) return;
    const l = radios();
    const on = l.find((x) => x.getAttribute("aria-checked") === "true") ?? l[0];
    for (const x of l) x.tabIndex = x === on ? 0 : -1;
  });
  const radios = () => [...box.current!.querySelectorAll<HTMLElement>(":scope>[role=radio]")];
  const choose = (e: KeyboardEvent) => {
    const by = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
    if (!by || nav || e.altKey || e.ctrlKey || e.metaKey) return;
    const l = radios();
    const to = l.at((l.indexOf(e.target as HTMLElement) + by) % l.length);
    e.preventDefault();
    e.stopPropagation();
    to?.focus();
    to?.click();
  };
  useEffect(() => {
    let first = true;
    const q = new ResizeObserver(() => {
      if (first) return void (first = false);
      place(true);
    });
    q.observe(box.current!);
    return () => q.disconnect();
  }, []);
  const T = (nav ? "nav" : "span") as "span";
  return (
    <T class={`glide ${cls}`} role={nav ? undefined : "radiogroup"} aria-label={label} ref={box} onKeyDown={choose}>
      <i class="mk" ref={mark} />
      {children}
    </T>
  );
}
export const Seg = ({ v, of, set, label }: { v: string; of: string[]; set?: (x: string) => void; label?: string }) => {
  const [s, x] = useState(v);
  const cur = set ? v : s;
  return (
    <Glide cls="seg" label={label}>
      {of.map((o) => (
        <button type="button" role="radio" aria-checked={o === cur} onClick={() => (set ?? x)(o)}>
          {o}
        </button>
      ))}
    </Glide>
  );
};
export const Switch = ({ on, set, label }: { on: boolean; set?: (x: boolean) => void; label: string }) => {
  const [s, x] = useState(on);
  const cur = set ? on : s;
  return (
    <button
      type="button"
      class="sw"
      role="switch"
      aria-checked={cur}
      aria-label={label}
      onClick={() => (set ?? x)(!cur)}
    >
      <i />
    </button>
  );
};

/** Row is one line of a list: a picture, a name with a line under it, and its values at the right. href or on make it open something. */
export const Row = ({
  lead,
  t,
  d,
  right,
  on,
  href,
  open,
  cls = "",
}: {
  lead?: ComponentChildren;
  t: ComponentChildren;
  d?: ComponentChildren;
  right?: ComponentChildren;
  on?: () => void;
  href?: string;
  /** open says whether what on unfolds is open. */
  open?: boolean;
  cls?: string;
}) => {
  const b = (
    <>
      <b class="cut">{t}</b>
      {d && <span class="d cut">{d}</span>}
    </>
  );
  return (
    <div class={`row ${on || href ? "go" : ""} ${cls}`}>
      {lead}
      {href ? (
        <a class="tx" href={href} onClick={on}>
          {b}
        </a>
      ) : on ? (
        <button type="button" class="tx" aria-expanded={open} onClick={on}>
          {b}
        </button>
      ) : (
        <div class="tx">{b}</div>
      )}
      {right && <span class="rt">{right}</span>}
    </div>
  );
};
