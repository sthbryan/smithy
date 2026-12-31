import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { from, take } from "./glance";
import { setTransport } from "./transport";
import type { Ev, Sess } from "./store";

const ev = (seq: number, kind: string, session: string, data: unknown): Ev => ({
  seq,
  time: "2026-01-01T00:00:00Z",
  kind,
  session,
  data,
});
const sess = (id: string, status: string) =>
  ({ id, agent: "x", dir: "/p", title: id, status, created: "2026", updated: "2026" }) as Sess;

describe("what the small window keeps of an event", () => {
  it("drops the words, and what a tool was given and gave back", () => {
    expect(take(ev(1, "session_text", "a", { text: "hello" }))).toBeUndefined();
    expect(take(ev(1, "session_message", "a", { text: "hello" }))).toBeUndefined();
    expect(take(ev(1, "session_diff", "a", { patch: "+" }))).toBeUndefined();
    expect(take(ev(1, "session_tool", "a", { id: "t", name: "Read", args: "{}", output: "long" }))?.data).toEqual({
      id: "t",
      name: "Read",
    });
    const status = ev(1, "session_status", "a", { status: "done" });
    expect(take(status)).toBe(status);
  });
  it("starts from the sessions there are and the questions that are open", () => {
    const s = from([sess("a", "needs_you")], [{ id: "a:1", question: "Go on?" }]);
    expect(s.order).toEqual(["a"]);
    expect(s.decisions.map((d) => d.question)).toEqual(["Go on?"]);
  });
});

// The page itself: the connection is asked for what happens from now on, never for the history.
class Fake {
  static all: Fake[] = [];
  onopen?: () => void;
  onmessage?: (e: { data: string }) => void;
  onclose?: () => void;
  readyState = 0;
  sent: { id: number; method: string; params: { topics: string[]; since: Record<string, number> } }[] = [];
  constructor() {
    Fake.all.push(this);
  }
  send(s: string) {
    this.sent.push(JSON.parse(s));
  }
  close() {}
  up() {
    this.readyState = 1;
    this.onopen?.();
  }
  down() {
    this.readyState = 3;
    this.onclose?.();
  }
  say(m: unknown) {
    this.onmessage?.({ data: JSON.stringify(m) });
  }
  event(e: Ev) {
    this.say({ topic: "events", seq: e.seq, epoch: "e", data: e });
  }
  agree() {
    for (const m of this.sent.splice(0)) this.say({ id: m.id, result: {} });
  }
}

describe("the small window's page", () => {
  let list: Sess[] = [];
  let give: (() => void)[] = [];
  beforeEach(() => {
    Fake.all = [];
    list = [sess("a", "working"), sess("b", "done")];
    give = [];
    vi.stubGlobal("location", { href: "http://x/" });
  });
  afterEach(() => (setTransport(null), vi.unstubAllGlobals()));
  async function page(slow = false) {
    vi.resetModules();
    const l = await import("./live");
    const { glance } = await import("./glance");
    (await import("./transport")).setTransport({
      WebSocket: Fake as unknown as typeof WebSocket,
      fetch: (async (url: string) => {
        const body = String(url).includes("/v1/sessions") ? JSON.stringify({ sessions: list }) : '{"pending":[]}';
        if (slow) await new Promise<void>((ok) => give.push(ok));
        return new Response(body);
      }) as typeof fetch,
    });
    l.start(glance);
    await vi.waitFor(() => expect(Fake.all.length).toBe(1));
    return l;
  }
  const state = (l: { live: () => { store: { sessions: Record<string, Sess> } } }) =>
    Object.fromEntries(Object.values(l.live().store.sessions).map((s) => [s.id, s.status]));

  it("asks for no history and starts from the list", async () => {
    const l = await page();
    const ws = Fake.all[0];
    ws.up();
    const sub = ws.sent.find((m) => m.params.topics.includes("events"));
    expect(sub?.params.since).toEqual({});
    ws.agree();
    await vi.waitFor(() => expect(l.live().synced).toBe(true));
    expect(state(l)).toEqual({ a: "working", b: "done" });
    ws.event(ev(9, "session_status", "b", { status: "needs_you" }));
    await vi.waitFor(() => expect(state(l).b).toBe("needs_you"));
  });
  it("keeps what happened while the list was on its way", async () => {
    const l = await page(true);
    const ws = Fake.all[0];
    ws.up();
    ws.agree();
    await vi.waitFor(() => expect(give.length).toBe(2));
    ws.event(ev(9, "session_status", "a", { status: "done" }));
    await new Promise((r) => setTimeout(r, 40));
    expect(l.live().synced).toBeFalsy();
    give.forEach((f) => f());
    await vi.waitFor(() => expect(l.live().synced).toBe(true));
    expect(state(l).a).toBe("done");
  });
  it("reads the list again when the connection comes back", async () => {
    const l = await page();
    Fake.all[0].up();
    Fake.all[0].agree();
    await vi.waitFor(() => expect(l.live().synced).toBe(true));
    list = [sess("c", "working")];
    Fake.all[0].down();
    await vi.waitFor(() => expect(Fake.all.length).toBe(2), 3000);
    Fake.all[1].up();
    Fake.all[1].agree();
    await vi.waitFor(() => expect(state(l)).toEqual({ c: "working" }));
  });
});
