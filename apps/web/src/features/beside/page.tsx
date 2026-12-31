// A page beside the chat, to look at and use while you talk about it: one that the session serves on this machine, or an
// artifact. It is code an agent or a package wrote, so it runs in a sandboxed frame (ADR 0028, 0030), and nothing opens by
// itself: you press.
import type { ComponentChildren } from "preact";
import { useEffect, useMemo, useRef, useState } from "preact/hooks";
import { Btn, Empty, Grp, I, Row, Seg } from "../../kit/kit";
import { artifactHref, askText, cameFrom, pageUrl, SANDBOX as ARTIFACT } from "../../lib/artifacts";
import { currentServer } from "../../lib/auth";
import { closeBeside, closePage, draftOf, openPage, pageOf, writeIn } from "../../lib/chatstate";
import { openExternal } from "../../lib/href";
import { fence, isHere, look, pagesOf, rights, SANDBOX, short, typedPage } from "../../lib/localpage";
import { pref, setPref } from "../../lib/prefs";
import { clampSize } from "../../lib/split";
import type { Sess, Store } from "../../lib/store";
import { place } from "../../lib/where";
import { Pic } from "./about";
import "./page.css";

/** Grip changes how much of the window the page takes, as the one between two chats does. */
export function Grip() {
  const now = () => clampSize(pref("page", "55"));
  const put = (n: number) => setPref("page", String(Math.round(Math.min(75, Math.max(25, n)))));
  return (
    <div
      class="tk-grip"
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      aria-label="Width of the page"
      aria-valuemin={25}
      aria-valuemax={75}
      aria-valuenow={now()}
      onDblClick={() => put(55)}
      onKeyDown={(e) => {
        const d = e.key === "ArrowLeft" ? 2 : e.key === "ArrowRight" ? -2 : 0;
        if (d) (e.preventDefault(), put(now() + d));
      }}
      onPointerDown={(e) => {
        e.preventDefault();
        e.currentTarget.setPointerCapture(e.pointerId);
      }}
      onPointerMove={(e) =>
        e.currentTarget.hasPointerCapture(e.pointerId) && put(((innerWidth - 18 - e.clientX) / innerWidth) * 100)
      }
    />
  );
}

export function PageTab({ store, s, over }: { store: Store; s: Sess; over: boolean }) {
  const open = pageOf(s.id);
  const pages = useMemo(() => pagesOf(store.convo[s.id] ?? []), [store.convo[s.id]]);
  if (open) return <Open key={open} store={store} s={s} at={open} over={over} />;
  return (
    <>
      <Grp t="Served by this session">
        {pages.map((u) => (
          <Row key={u} lead={<Pic n="globe" />} t={short(u)} on={() => openPage(s.id, u)} />
        ))}
      </Grp>
      <Address s={s} at="" />
    </>
  );
}

/** Address is where you are, and where you can write another one. */
function Address({ s, at }: { s: Sess; at: string }) {
  const [text, setText] = useState(short(at));
  const [bad, setBad] = useState(false);
  return (
    <form
      class="pg-at"
      onSubmit={(e) => {
        e.preventDefault();
        const u = typedPage(text);
        setBad(!u);
        if (u) openPage(s.id, u);
      }}
    >
      <input
        class="inp"
        aria-label="Address of the page"
        placeholder={at ? "localhost:5173" : "Another one, like localhost:5173"}
        inputMode="url"
        autocomplete="off"
        autocapitalize="off"
        spellcheck={false}
        value={text}
        aria-invalid={bad}
        onFocus={(e) => at && e.currentTarget.select()}
        onInput={(e) => (setText(e.currentTarget.value), setBad(false))}
      />
      {bad && <small role="alert">Only pages of this computer open here: localhost or 127.0.0.1</small>}
    </form>
  );
}

/** useBack is the way back in what the frame shows. The browser keeps one history for the app and its frames, and says only
 * how long it is: what it grew by since the page opened is the page's own. */
function useBack(close: () => void) {
  const base = useRef(0);
  const seen = useRef(0);
  const went = useRef(0);
  const start = () => ((base.current = seen.current = history.length), (went.current = 0));
  // A frame in WebKit can press Back for the whole app, and nothing tells that from you. So while a page is open Back only
  // closes it: the app goes and comes back to this chat. Stopping it half way (preventDefault) is worse: WebKit then
  // loses count of its history, and a later Back opens the page in place of the app.
  useEffect(() => {
    const n = (window as { navigation?: Navigation }).navigation;
    const here = n?.currentEntry?.key;
    if (!n || !here) return;
    const on = (e: NavigateEvent) => {
      if (e.navigationType !== "traverse") return;
      close();
      addEventListener("popstate", () => void n.traverseTo(here).finished?.catch(() => {}), { once: true });
    };
    n.addEventListener("navigate", on);
    return () => n.removeEventListener("navigate", on);
  }, []);
  const back = () => {
    if (history.length !== seen.current) ((seen.current = history.length), (went.current = 0));
    if (history.length - base.current <= went.current) return close();
    went.current++;
    history.back();
  };
  return { start, back };
}

const WHY: Record<string, [string, string, string]> = {
  down: ["Nothing answers there", "Its server may have stopped. Ask for it to be started again, then reload.", "turn"],
  refuses: ["This page cannot be shown here", "It does not let another page show it.", "out"],
  leaves: ["This page goes to another site", "Only pages of this computer open here.", "out"],
  cert: [
    "This page is not trusted yet",
    "Its certificate was made on this computer, and your browser has to accept it.",
    "out",
  ],
};

type OpenP = { store: Store; s: Sess; at: string; over: boolean };
function Open({ store, s, at, over }: OpenP) {
  const local = at.includes("://");
  const art = store.artifacts?.[at];
  const title = local
    ? at.replace(/\/$/, "")
    : (art?.title ?? store.links?.[s.id]?.artifacts?.find((a) => a.id === at)?.title ?? "Artifact");
  const url = local ? at : pageUrl({ path: `/a/${at}/` });
  const away = local ? !isHere() : !!currentServer();
  const [size, setSize] = useState("Wide");
  // How it stands: "wait" until this machine has looked at it, "ok" while it shows, "left" once a link in it led away.
  const first = local ? "wait" : "ok";
  const [state, setState] = useState(first);
  const [n, setN] = useState(0);
  const f = useRef<HTMLIFrameElement>(null);
  const shows = !away && !art?.gone && state === "ok";
  const { start, back } = useBack(() => closePage(s.id));

  useEffect(() => {
    if (away) return;
    fence();
    if (!local) return;
    let old = false;
    void look(at).then((x) => old || setState(x || "ok"));
    return () => void (old = true);
  }, [n]);
  useEffect(() => {
    if (shows) start();
  }, [shows, n]);
  const anew = () => (setState(first), setN((x) => x + 1));
  // In place, so that the way back in it stays. An address with a # would only move in the page.
  const again = async () => {
    const e = f.current;
    if (!e || url.includes("#")) return anew();
    const x = local ? await look(at) : "";
    if (x && x !== "ok") return setState(x);
    if (f.current === e) e.contentWindow?.location.replace(url);
  };
  // An artifact that was published again shows as it is now.
  const was = useRef(art);
  useEffect(() => {
    if (was.current && art && was.current !== art) void again();
    was.current = art;
  }, [art]);
  // A link in it to another site is stopped by the app's own policy, which leaves an empty frame.
  useEffect(() => {
    const on = (e: SecurityPolicyViolationEvent) => e.effectiveDirective === "frame-src" && setState("left");
    addEventListener("securitypolicyviolation", on);
    return () => removeEventListener("securitypolicyviolation", on);
  }, []);

  const ask = () => {
    if (over || innerWidth < 1000) closeBeside(over);
    writeIn(s.id, askText(draftOf(s.id).text, title));
  };
  let body: ComponentChildren;
  if (away)
    body = (
      <Empty
        i="globe"
        t="It is on another machine"
        d={
          local
            ? `This page is served on ${place()}, and only that computer can open it. Use Smithy there to see it.`
            : `Open Smithy on ${currentServer()} to see it.`
        }
      />
    );
  else if (art?.gone) body = <Empty i="panel" t="This artifact is gone" d="It was deleted." />;
  else if (state === "wait")
    body = (
      <div class="pg-wait" role="status" aria-label="Opening the page">
        <i class="spin" />
      </div>
    );
  else if (state !== "ok") {
    const [t, d, i] = WHY[state] ?? WHY.leaves;
    body = (
      <Empty i={state === "down" ? "off" : "globe"} t={t} d={d}>
        {i === "out" ? (
          <Btn i="out" on={() => openExternal(url)}>
            Open in the browser
          </Btn>
        ) : (
          <Btn i="turn" on={anew}>
            Reload
          </Btn>
        )}
      </Empty>
    );
  } else
    body = (
      <iframe
        class={size === "Phone" ? "pg-f thin" : "pg-f"}
        key={n}
        ref={f}
        title={local ? short(at) : title}
        src={url}
        sandbox={rights(local ? SANDBOX : ARTIFACT)}
        referrerpolicy="no-referrer"
      />
    );
  return (
    <div class="pg-o">
      <div class="pg-bar">
        <Btn s k="g" i="back" label="Back" on={state === "left" ? anew : back} />
        <Btn s k="g" i="turn" label="Reload" off={away} on={() => void again()} />
        {local ? (
          <Address s={s} at={at} />
        ) : (
          <a class="pg-t cut" href={artifactHref(at)} title={title} onClick={() => (cameFrom.hash = location.hash)}>
            {title}
          </a>
        )}
        {!away && <Seg v={size} of={["Wide", "Phone"]} set={setSize} label="Width of the page" />}
        <Btn s k="g" i="chat" label="Ask for a change" on={ask}>
          <span class="pg-w">Ask for a change</span>
        </Btn>
        {!away && <Btn s k="g" i="out" label="Open in the browser" on={() => openExternal(url)} />}
        <button type="button" class="ib s pg-x" aria-label="Close" onClick={() => closeBeside(over)}>
          <I n="x" z={16} />
        </button>
      </div>
      {body}
    </div>
  );
}
