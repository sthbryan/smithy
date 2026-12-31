import { describe, expect, it } from "vitest";
import { botNow } from "./bots";
import type { BotInfo } from "./api.gen";
import type { Notice } from "./inbox";
import { again, chatter, lines, partner, QUIET, reply, topicOf } from "./simple";
import { blank, type Dec, type Item, type Sess, type Store } from "./store";

const at = (min: number) => new Date(Date.UTC(2026, 11, 7, 12, 60 - min)).toISOString();
const sess = (id: string, min: number, o: Partial<Sess> = {}) =>
  ({ id, title: id, dir: "/w/api", agent: "claude", status: "done", updated: at(min), channel: "web", ...o }) as Sess;
const dec = (id: string, session: string, min: number) =>
  ({ id, session, question: "Merge it?", options: ["yes", "no"], asked: at(min) }) as Dec;
const news = (id: number, session: string, o: Partial<Notice> = {}) =>
  ({ id, session, time: at(1), kind: "session_done", title: "Session done", ...o }) as Notice;
const bot = (name: string, state = "idle") =>
  ({ name, state, about: "", channels: [], routines: [] }) as unknown as BotInfo;
const you = (text: string, by?: string) => ({ kind: "you", text, at: "", by }) as Item;
const says = (text: string) => ({ kind: "agent", at: "", parts: [{ kind: "text", text }] }) as Item;

function put(ss: Sess[], decisions: Dec[] = [], ns: Notice[] = [], names: string[] = [], off: string[] = []) {
  const st = { ...blank(), sessions: Object.fromEntries(ss.map((s) => [s.id, s])), decisions } as Store;
  const bots = names.map((n) => botNow(bot(n, off.includes(n) ? "off" : "idle"), st));
  const g = lines(
    st,
    bots,
    ss.filter((s) => !s.bot && !s.parent),
    ns,
  );
  const keys = (l: { key: string }[]) => l.map((x) => x.key);
  return { need: keys(g.need), done: keys(g.done), work: keys(g.work), quiet: keys(g.quiet), more: g.more, g };
}

describe("the simple home", () => {
  it("puts bots and coding sessions together, by what they want", () => {
    const r = put(
      [
        sess("n1", 9, { bot: "nova", status: "needs_you" }),
        sess("r1", 5, { bot: "rita" }),
        sess("m1", 4, { bot: "milo", status: "working" }),
        sess("o1", 80, { bot: "otto" }),
        sess("c1", 3, { status: "failed", detail: "No credit" }),
        sess("c2", 2, { status: "working" }),
        sess("c3", 1),
      ],
      [dec("ask:1", "n1", 9)],
      [news(1, "r1"), news(2, "c1", { kind: "session_failed" })],
      ["nova", "rita", "milo", "otto"],
    );
    expect(r).toMatchObject({
      need: ["s:c1", "ask:1"],
      done: ["b:rita"],
      work: ["s:c2", "b:milo"],
      quiet: ["s:c3", "b:otto"],
    });
    expect(r.g.done[0].news).toEqual([1]);
  });
  it("keeps a group as one row, with a question of a bot of it as its own", () => {
    const g = sess("g", 3, { bots: ["nova", "rita"], agent: "" });
    const m = sess("m", 3, { bot: "nova", group: "g", parent: "g" });
    expect(put([g, m], [], [], ["nova"])).toMatchObject({ quiet: ["s:g", "b:nova"] });
    const r = put([{ ...g, status: "needs_you" }, m], [dec("perm:m/1", "m", 1)], [], ["nova"]);
    expect(r).toMatchObject({ need: ["perm:m/1"], quiet: ["b:nova"] });
  });
  it("gives every question a row of its own, also one no session asked", () => {
    const r = put(
      [sess("n1", 9, { bot: "nova" }), sess("n2", 8, { bot: "nova" })],
      [dec("ask:1", "n1", 9), dec("ask:2", "n2", 8), dec("decide:3", "", 2)],
      [],
      ["nova"],
    );
    expect(r.need).toEqual(["decide:3", "ask:2", "ask:1"]);
    expect([...r.done, ...r.work, ...r.quiet]).toEqual([]);
  });
  it("lets a failure rest once you saw it, and leaves what was said in a chat app there", () => {
    const seen = news(1, "c1", { kind: "session_failed", read: true });
    const r = put(
      [sess("c1", 3, { status: "failed" }), sess("r1", 5, { bot: "rita", channel: "discord/1" })],
      [],
      [seen, news(2, "r1")],
      ["rita"],
    );
    expect(r).toMatchObject({ need: [], done: [], quiet: ["s:c1", "b:rita"] });
  });
  it("keeps every bot, also one that is new or paused, and only the last coding sessions", () => {
    const many = Array.from({ length: QUIET + 3 }, (_, i) => sess("c" + i, 10 + i));
    const r = put(many, [], [], ["nova", "otto"], ["otto"]);
    expect(r.quiet).toHaveLength(QUIET + 2);
    expect(r.more).toBe(3);
  });
});

it("shows what agents told each other as one conversation, in order", () => {
  const say = (text: string, by: string, min: number) =>
    ({ ...you(`x\n<answer from="b">\n${text}\n</answer>`, "session:" + by), at: at(min) }) as Item;
  const ss = [
    sess("n1", 1, { bot: "luis" }),
    sess("k1", 2, { bot: "lucio", parent: "n1", status: "working" }),
    sess("k2", 3, { bot: "margarita", parent: "n1" }),
    sess("other", 4, { bot: "otto" }),
  ];
  const st = {
    ...blank(),
    sessions: Object.fromEntries(ss.map((s) => [s.id, s])),
    convo: {
      n1: [you("Let them talk"), say("Two", "k1", 40)],
      k1: [say("One", "n1", 50), says("Two")],
      k2: [say("Three", "k1", 30)],
      other: [say("Not this", "gone", 20)],
    },
  } as unknown as Store;
  for (const id of ["n1", "k1", "k2"]) {
    const c = chatter(st, st.sessions[id]);
    expect(c.words.map((w) => [w.who.bot, w.to.bot, w.text])).toEqual([
      ["luis", "lucio", "One"],
      ["lucio", "luis", "Two"],
      ["lucio", "margarita", "Three"],
    ]);
    expect([c.of, c.on.map((x) => x.id)]).toEqual([3, ["k1"]]);
  }
  expect(chatter(st, st.sessions.other).words).toEqual([]);
  expect(partner(st, st.sessions.n1)).toMatchObject({ who: { id: "k1" }, out: true });
  expect(partner(st, st.sessions.k1)).toMatchObject({ who: { id: "n1" }, out: false });
  expect(partner(st, st.sessions.k2)).toBeUndefined();
});

it("tries again with the last thing a person wrote", () => {
  expect(again([you("Fix it"), says("No"), you("Come back", "wake")])).toBe("Fix it");
  expect(again([])).toBe("");
});

it("says how a message to another agent goes, and its conversation when the title tells more", () => {
  const ask = sess("a", 1, { bot: "nova" });
  const x = (status: Sess["status"]) => sess("b", 1, { bot: "rita", status, title: "Is **it** ready? Look at…" });
  const st = (...items: Item[]) => ({ ...blank(), convo: { a: items } }) as Store;
  expect(reply(st(), ask, x("working"), at(5))).toBe("working");
  expect(reply(st(), ask, x("done"), at(5))).toBe("");
  const said = (min: number) => ({ kind: "you", text: "Yes", at: at(min), by: "session:b" }) as Item;
  expect(reply(st(said(2)), ask, x("working"), at(5))).toBe("answered");
  expect(reply(st(said(9)), ask, x("working"), at(5))).toBe("working");
  expect(topicOf(x("done"), "Is it ready?\nLook at the tests")).toBe("");
  expect(topicOf(x("done"), "Yes")).toBe("Is it ready? Look at…");
  expect(topicOf(sess("c", 1), "Yes")).toBe("");
});
