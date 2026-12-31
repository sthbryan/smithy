import { describe, expect, it } from "vitest";
import { about, answered, fresh, hushed, link, rows, target, unreadBy, watching, type Notice } from "./inbox";

const now = Date.parse("2026-12-04T12:00:00Z");
const n = (o: Partial<Notice>): Notice => ({
  id: 1,
  time: "2026-12-04T11:58:00Z",
  kind: "decision",
  title: "Decision needed",
  ...o,
});

describe("inbox", () => {
  it("lists notices with tone, unread and an answer", () => {
    const r = rows(
      [n({ id: 2, kind: "ci_red", title: "CI red · x" }), n({ id: 1, read: true, answered: "pg (by ana)" })],
      now,
    );
    expect(r[0]).toMatchObject({ id: "2", tone: "danger", unread: true, title: "CI red · x" });
    expect(r[1]).toMatchObject({ unread: false, description: "Answered: pg (by ana)" });
    expect(String(r[0].time)).not.toContain("·");
  });
  it("names each row's server once any notice comes from a saved server", () => {
    const r = rows([n({ id: 2, server: "box" }), n({ id: 1 })], now);
    expect(String(r[0].time)).toMatch(/^box · /);
    expect(String(r[1].time)).toMatch(/^this machine · /);
  });
  it("opens the session, else the decisions page, on the notice's server", () => {
    expect(target(n({ session: "s1" }), (id) => id === "s1")).toEqual({ server: "", hash: "#/s/s1" });
    expect(target(n({ session: "gone", decision: "ask:k" }), () => false)).toEqual({ server: "", hash: "#/decisions" });
    expect(target(n({ server: "box", session: "s9", decision: "ask:k" }), () => false)).toEqual({
      server: "box",
      hash: "#/s/s9",
    });
    expect(target(n({ kind: "ci_red", decision: undefined }), () => false)).toBeNull();
  });
  it("opens an artifact before the conversation it was made in", () => {
    const id = "a".repeat(26);
    const a = n({ kind: "artifact", session: "s1", url: `/a/${id}/` });
    expect(target(a, () => true)).toEqual({ server: "", hash: "#/artifacts/" + id });
    expect(target({ ...a, url: "/a/../v1/state/" }, () => true)?.hash).toBe("#/s/s1");
    expect([a, { ...a, kind: "artifact_changed" }, { ...a, quiet: true }].map(hushed)).toEqual([false, true, true]);
  });
  it("tells of an artifact beside the answer of its conversation, not in its place", () => {
    const l = [
      n({ id: 1, kind: "artifact", session: "s1" }),
      n({ id: 2, kind: "artifact", session: "s1" }),
      n({ id: 3, kind: "session_done", session: "s1" }),
    ];
    expect(new Set(l.map((x) => about(x))).size).toBe(3);
    expect(about(n({ id: 4, kind: "session_failed", session: "s1" }))).toBe(about(l[2]));
    expect(about(l[2], "r")).toBe(about(n({ id: 5, kind: "session_done", session: "s2" }), "r"));
    expect(about(l[0], "r")).toBe(about(l[0]));
  });
  it("opens a new issue's link, and only an https one", () => {
    expect(link(n({ kind: "pr_ready", url: "https://linear.app/acme/issue/TK-1" }))).toBe(
      "https://linear.app/acme/issue/TK-1",
    );
    expect(link(n({ url: "javascript:alert(1)" }))).toBe("");
    expect(link(n({}))).toBe("");
  });
  it("toasts only unread notices newer than the last one shown, never on first load", () => {
    const ns = [n({ id: 3 }), n({ id: 2, read: true }), n({ id: 1 })];
    expect(fresh(ns, -1)).toEqual([]);
    expect(fresh(ns, 1).map((x) => x.id)).toEqual([3]);
  });
});

describe("watching", () => {
  const n = { id: 1, time: "", kind: "session_done", title: "done", session: "a b" };
  it("is the open session in a focused window only", () => {
    expect(watching(n, "#/s/a%20b", true)).toBe(true);
    expect(watching(n, "#/s/a%20b", false)).toBe(false);
    expect(watching(n, "#/s/other", true)).toBe(false);
    expect(watching({ ...n, server: "box" }, "#/s/a%20b", true)).toBe(false);
  });
  it("is also the page of its round, and the decisions for a question", () => {
    expect(watching(n, "#/together/r1", true, "r1")).toBe(true);
    expect(watching(n, "#/together/r1", true, "r2")).toBe(false);
    expect(watching(n, "#/together/", true)).toBe(false);
    expect(watching({ ...n, decision: "ask:k" }, "#/decisions", true)).toBe(true);
    expect(watching(n, "#/decisions", true)).toBe(false);
  });
});

describe("answered", () => {
  it("names the bots of a round with something new to read, first to last", () => {
    const of = (id: string) => ({ a: { round: "r", bot: "docs" }, b: { round: "r", bot: "reviewer" } })[id];
    const l = [n({ kind: "session_done", session: "b" }), n({ kind: "session_done", session: "a" })];
    expect(answered([...l, n({ session: "a" }), n({ kind: "session_done", session: "x" })], "r", of)).toEqual([
      "docs",
      "reviewer",
    ]);
    expect(answered([{ ...l[0], read: true }], "r", of)).toEqual([]);
  });
});

describe("unreadBy", () => {
  it("counts by session, not what was read nor what another server said", () => {
    const n = (o: Partial<Notice>) =>
      ({ id: 1, time: "", kind: "session_done", title: "", session: "a", ...o }) as Notice;
    expect(
      unreadBy([
        n({}),
        n({}),
        n({ read: true }),
        n({ server: "box" }),
        n({ kind: "decision" }),
        n({ session: undefined }),
      ]),
    ).toEqual({
      a: 2,
    });
  });
});
