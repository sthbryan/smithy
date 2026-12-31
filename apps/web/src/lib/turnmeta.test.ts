import { describe, expect, it } from "vitest";
import { clock, failure, liveRate, pace, rateText, running, sessionRate, speed, turnMeta, turnText } from "./turnmeta";
import type { Item } from "./store";

const agent = (text: string, at: string): Item => ({ kind: "agent", at, parts: [{ kind: "text", text }] as never });
const you = (at: string): Item => ({ kind: "you", text: "hi", at });

describe("failure", () => {
  it("says who could not answer and what to do, and keeps what was said", () => {
    const none = (l: string) => "role main: every entry failed: " + l;
    expect(failure(none("opencode (usage limit)"))).toEqual({
      text: "opencode has reached its usage limit. Choose another agent, or try again later.",
      more: none("opencode (usage limit)"),
    });
    expect(failure(none("claude:opus (usage limit), codex:gpt-5 (auth)")).text).toBe(
      "claude has reached its usage limit, and codex is not signed in. Choose another agent, or try again later.",
    );
    expect(failure(none("claude:opus (quota), claude:haiku (quota)")).text).toMatch(/^claude has no credit left\. /);
    expect(failure(none("acp:agy (auth)")).text).toMatch(/^agy is not signed in\. /);
    expect(failure("no network")).toEqual({ text: "no network" });
  });
});

describe("turn meta", () => {
  it("measures a turn to the next item and rates its text at four characters a token", () => {
    const items = [
      you("2026-01-01T10:00:00Z"),
      agent("x".repeat(400), "2026-01-01T10:00:00Z"),
      you("2026-01-01T10:00:04Z"),
    ];
    expect(turnMeta(items, 1, "", false)).toEqual({ took: "4.0s", tps: "~25 tok/s" });
  });
  it("measures the last turn to the session's update, and says nothing while it runs", () => {
    const items = [agent("short", "2026-01-01T10:00:00Z")];
    expect(turnMeta(items, 0, "2026-01-01T10:01:30Z", false)).toEqual({ took: "1m 30s", tps: "" });
    expect(turnMeta(items, 0, "2026-01-01T10:01:30Z", true)).toEqual({ took: "", tps: "" });
  });
  it("joins a turn's prose and dates it", () => {
    expect(turnText(agent("a", "x"))).toBe("a");
    expect(clock(new Date(1000).toISOString(), 30_000)).toBe("Just now");
    expect(clock("nope")).toBe("");
  });
  it("rates a turn whose text came whole by the model's step times", () => {
    const whole: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:04.000Z",
      end: "2026-01-01T10:00:04.005Z",
      out: 600,
      gen: 3000,
      parts: [{ kind: "text", text: "x" }] as never,
    };
    expect(turnMeta([you("2026-01-01T10:00:00Z"), whole], 1, "", false).tps).toBe("200 tok/s");
  });
  it("times a whole-text turn without step times from its prompt, as an estimate", () => {
    const whole: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:04.000Z",
      end: "2026-01-01T10:00:04.005Z",
      parts: [{ kind: "text", text: "x".repeat(1600) }] as never,
    };
    expect(turnMeta([you("2026-01-01T10:00:00Z"), whole], 1, "", false).tps).toBe("~100 tok/s");
    expect(turnMeta([you("2026-01-01T10:00:00Z"), { ...whole, out: 400 }], 1, "", false).tps).toBe("~100 tok/s");
  });
  it("shows no rate for a failed turn, measured or estimated, and leaves it out of the session's", () => {
    const failed: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:04.000Z",
      end: "2026-01-01T10:00:08.000Z",
      out: 600,
      gen: 3000,
      failed: true,
      parts: [{ kind: "text", text: "x".repeat(400) }] as never,
    };
    const items = [you("2026-01-01T10:00:00Z"), failed];
    expect(turnMeta(items, 1, "", false)).toEqual({ took: "8.0s", tps: "" });
    expect(
      turnMeta([you("2026-01-01T10:00:00Z"), { ...failed, out: undefined, gen: undefined }], 1, "", false).tps,
    ).toBe("");
    expect(sessionRate(items, "", false)).toBeNull();
  });
  it("never divides by a near-zero time: under a second the rate is hidden", () => {
    const fast: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:00.000Z",
      end: "2026-01-01T10:00:00.010Z",
      parts: [{ kind: "text", text: "x".repeat(21244) }] as never,
    };
    expect(turnMeta([fast], 0, "", false)).toEqual({ took: "", tps: "" });
    expect(rateText(5000, 0.2, true)).toBe("");
    expect(rateText(5000, 0, false)).toBe("");
    expect(rateText(500000, 10, true)).toBe("");
    expect(rateText(400, 10, false)).toBe("~40 tok/s");
    expect(rateText(1424, 10, true, 1)).toBe("142.4 tok/s");
    expect(rateText(1424, 10, false, 1)).toBe("~142 tok/s");
  });
  it("prefers the daemon's token count and times the stream, counting the prompt wait in took", () => {
    const items: Item[] = [
      you("2026-01-01T10:00:00Z"),
      { kind: "agent", at: "2026-01-01T10:00:02Z", end: "2026-01-01T10:00:12Z", out: 400, parts: [] },
      you("2026-01-01T10:05:00Z"),
    ];
    expect(turnMeta(items, 1, "", false)).toEqual({ took: "12.0s", tps: "40 tok/s" });
  });
  it("averages a session's rate over its timed turns only", () => {
    const items: Item[] = [
      { kind: "agent", at: "2026-01-01T10:00:00Z", end: "2026-01-01T10:00:10Z", out: 300, parts: [] },
      { kind: "agent", at: "2026-01-01T10:01:00Z", end: "2026-01-01T10:01:00.100Z", out: 9000, parts: [] },
      { kind: "agent", at: "2026-01-01T10:02:00Z", end: "2026-01-01T10:02:10Z", out: 100, parts: [] },
    ];
    expect(sessionRate(items, "", false)).toEqual({ rate: 20, real: true });
    expect(sessionRate([], "", false)).toBeNull();
    expect(sessionRate(items.slice(1, 2), "", false)).toBeNull();
  });
});

describe("live rate", () => {
  const it0 = agent("", "2026-01-01T10:00:00Z");
  it("is the reported tokens over the time the model took, not over the time of its tools", () => {
    expect(liveRate({ ...it0, out: 120, gen: 3000 } as Item)).toBe("40 tok/s");
    expect(liveRate({ ...it0, out: 120 } as Item)).toBe("");
  });
  it("is the pace of the text while nothing is reported", () => {
    expect(liveRate({ ...it0, wrote: { n: 320, ms: 2000, at: 0 } } as Item)).toBe("~40 tok/s");
    expect(liveRate({ ...it0, wrote: { n: 320, ms: 900, at: 0 } } as Item)).toBe("");
    expect(liveRate(you("2026-01-01T10:00:00Z"))).toBe("");
    expect(liveRate(undefined)).toBe("");
  });
  it("leaves the time of the tools out of an answer with no times of the model", () => {
    const tool = (at: string, took: string) => ({ name: "Bash", at, took });
    const it: Item = {
      kind: "agent",
      at: "2026-01-01T10:00:00Z",
      end: "2026-01-01T10:01:00Z",
      out: 500,
      // Two at once, from second 10 to 60 and from 20 to 40.
      parts: [{ kind: "tools", tools: [tool("2026-01-01T10:01:00Z", "50.0s"), tool("2026-01-01T10:00:40Z", "20.0s")] }],
    };
    expect(turnMeta([you("2026-01-01T10:00:00Z"), it], 1, "", false)).toEqual({ took: "1m 0s", tps: "50 tok/s" });
  });
  it("finds the running turn only while the session works", () => {
    const items = [you("2026-01-01T10:00:00Z"), agent("hi", "2026-01-01T10:00:00Z")];
    expect(running(items, true)).toBe(items[1]);
    expect(running(items, false)).toBeUndefined();
  });
});

describe("speed", () => {
  it("is the last turn's rate and the session average", () => {
    const items = [
      you("2026-01-01T10:00:00Z"),
      agent("x".repeat(400), "2026-01-01T10:00:00Z"),
      you("2026-01-01T10:00:04Z"),
      agent("x".repeat(80), "2026-01-01T10:00:04Z"),
      you("2026-01-01T10:00:06Z"),
    ];
    expect(speed(items, "", false)).toBe("~10 tok/s last · ~20 avg");
    expect(speed([], "", false)).toBe("");
    expect(pace(items, "", false)).toBe("~10 tok/s");
    // An answer too short to measure leaves the one before it.
    expect(pace([...items, agent("ok", "2026-01-01T10:00:06Z"), you("2026-01-01T10:00:06Z")], "", false)).toBe(
      "~10 tok/s",
    );
    expect(pace(undefined, "", false)).toBe("");
  });
});
