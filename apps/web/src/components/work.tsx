import { useEffect, useState } from "preact/hooks";
import { Badge, Box, I, Menu, Row } from "../kit/kit";
import { safeHref } from "../lib/href";
import { issueHint, loadWork, prHint, prTone, type Work as W } from "../lib/links";
import { useLive, watch } from "../lib/live";
import { href } from "../lib/router";

const TONE: Record<string, "ok" | "fail" | "ember"> = { done: "ok", fail: "fail", run: "ember" };

/** useWork is a project's linked pull requests and issues ("" is every project); the daemon keeps them live. */
export function useWork(dir: string): { w: W | null; err: string } {
  const [w, set] = useState<W | null>(null);
  const [err, setErr] = useState("");
  useEffect(() => {
    let on = true;
    const get = () =>
      loadWork(dir).then(
        (x) => on && (set(x), setErr("")),
        (e) => on && setErr(String((e as Error).message ?? e)),
      );
    get();
    const off = watch("links", get);
    return () => ((on = false), off());
  }, [dir]);
  return { w, err };
}

// Out is a title that opens its page on the web.
const Out = ({ url, t }: { url: string; t: string }) => (
  <a class="wout" href={safeHref(url)} target="_blank" rel="noreferrer" title={t}>
    {t} <I n="out" z={13} />
  </a>
);

export function WorkRows({ w }: { w: W }) {
  const { store } = useLive();
  // One session is a button; several are a menu, so the title keeps its room.
  const chats = (ids: string[]) => {
    const to = (id: string) => href({ name: "session", id });
    if (ids.length === 1)
      return (
        <a class="btn sm" href={to(ids[0])}>
          <I n="chat" z={14} />
          Session
        </a>
      );
    return (
      <>
        <span class="t3">{ids.length} sessions</span>
        <Menu
          i="chat"
          label="Open a session"
          of={ids.map((id) => ["chat", store.sessions[id]?.title || id, () => (location.hash = to(id))])}
        />
      </>
    );
  };
  return (
    <>
      {w.prs.map((p) => (
        <Row
          key={p.url}
          lead={
            <span class="ic">
              <I n="pr" />
            </span>
          }
          t={<Out url={p.url} t={`#${p.number} ${p.title}`} />}
          d={prHint(p)}
          right={
            <>
              <Badge k={TONE[prTone(p)]}>{p.checks || p.state.toLowerCase()}</Badge>
              {chats(p.sessions)}
            </>
          }
        />
      ))}
      {w.issues.map((i) => (
        <Row
          key={i.url}
          lead={
            <span class="ic">
              <I n="hash" />
            </span>
          }
          t={<Out url={i.url} t={`${i.id} ${i.title}`} />}
          d={issueHint(i)}
          right={<>{chats(i.sessions)}</>}
        />
      ))}
    </>
  );
}

// Work is the linked work across the sessions of the page's project.
export function Work({ dir }: { dir: string }) {
  const { w, err } = useWork(dir);
  const none = w && !w.prs.length && !w.issues.length;
  return (
    <Box t="Pull requests and issues" pad={!!(err || none)}>
      {err && <p class="nil">{err}</p>}
      {none && (
        <p class="nil">
          No open PR or linked issue yet. Sessions link the PRs they open and the issues they name, or with{" "}
          <code>/links TK-123</code>.
        </p>
      )}
      {w && <WorkRows w={w} />}
    </Box>
  );
}
