import { describe, expect, it } from "vitest";
import type { BotInfo } from "./api.gen";
import { botNow } from "./bots";
import { atWork, groupNow, groups, heard, members, next, talkOf } from "./group";
import { lastSaid } from "./home";
import { blank, type Ev, fold, type Store } from "./store";

let seq = 0;
const ev = (kind: string, session: string, data: unknown): Ev => ({
  seq: ++seq,
  time: new Date(Date.UTC(2026, 11, 7, 12, 0, seq)).toISOString(),
  kind,
  session,
  data,
});
const start = (id: string, o: object) =>
  ev("session_started", id, { id, agent: "", dir: "/w", title: id, status: "done", ...o });
const says = (by: string, text: string, to = "") =>
  ev("session_message", "g", { role: by.startsWith("bot:") ? "agent" : "user", text, by, to });
const run = (...es: Ev[]): Store => es.reduce(fold, blank());
const base = () => [
  start("g", { bots: ["lead", "docs", "rev"] }),
  start("m1", { bot: "lead", group: "g", parent: "g", agent: "claude" }),
  start("m2", { bot: "docs", group: "g", parent: "g", agent: "codex" }),
];
const bot = (name: string) => ({ name, state: "idle", channels: [], routines: [] }) as unknown as BotInfo;

describe("a group", () => {
  it("keeps what each bot says apart, and no message of yours waits for a turn", () => {
    const st = run(
      ...base(),
      says("local", "@everyone hi", "lead,docs,rev"),
      ev("session_status", "g", { status: "working" }),
      says("bot:docs", "one"),
      says("bot:docs", "two"),
      says("bot:lead", "three"),
      says("local", "and now?", "lead"),
    );
    expect(st.convo.g.map((x) => (x.kind === "agent" ? [x.bot, x.parts] : x.kind === "you" ? x.wait : 0))).toEqual([
      undefined,
      ["docs", [{ kind: "text", text: "one" }]],
      ["docs", [{ kind: "text", text: "two" }]],
      ["lead", [{ kind: "text", text: "three" }]],
      undefined,
    ]);
    expect(lastSaid(st, st.sessions.g)).toBe("lead: three");
  });
  it("says who answers when you name nobody", () => {
    const st = run(...base());
    const after = (...es: Ev[]) => next(es.reduce(fold, st).sessions.g);
    expect(after()).toBe("lead");
    expect(after(says("local", "@docs x", "docs"))).toBe("docs");
    expect(after(says("local", "@docs @rev x", "docs,rev"), says("bot:docs", "@lead y", "lead"))).toBe("docs");
    expect(after(says("local", "@docs x", "docs"), says("local", "@everyone x", "lead,docs,rev"))).toBe("docs");
    // One that left does not answer any more.
    expect(after(says("local", "@docs x", "docs"), ev("session_group", "g", { bots: ["rev", "lead"] }))).toBe("rev");
  });
  it("shows a question of a bot in the group, with whose it is", () => {
    const st = run(...base(), ev("decision_asked", "m2", { id: "perm:m2/1", question: "Push it?" }));
    expect(st.convo.g).toMatchObject([{ kind: "agent", bot: "docs", parts: [{ kind: "decision", id: "perm:m2/1" }] }]);
    expect(talkOf(st.sessions, st.sessions.m2).id).toBe("g");
    // The group says that it needs you, so the bot's own tile does not.
    expect(botNow(bot("docs"), st)).toMatchObject({ state: "idle", asks: [], talks: [] });
  });
  it("knows who works, in the order of its bots", () => {
    const st = run(
      ...base(),
      ev("session_status", "m2", { status: "working" }),
      ev("session_status", "m1", { status: "needs_you" }),
    );
    expect(members(st, st.sessions.g).map((s) => s.id)).toEqual(["m1", "m2"]);
    expect(atWork(st, st.sessions.g)).toHaveLength(2);
    expect(groupNow(st, st.sessions.g)).toBe("lead and docs are working");
    expect(botNow(bot("docs"), st).state).toBe("working");
    expect(groups(st).map((s) => s.id)).toEqual(["g"]);
  });
  it("reads what a bot was given as who said what", () => {
    const t =
      'You are docs in the group "T", with the person and lead. This was said there since your last turn.\n' +
      '<said by="the person">\nLook\nhere\n</said>\n<said by="lead">\nuse <\\/said> well\n</said>\n\nThe person wrote this for you. Answer in the group.';
    expect(heard(t)).toBe("You: Look\nhere\n\nlead: use </said> well");
    expect(heard("plain")).toBe("plain");
  });
});
