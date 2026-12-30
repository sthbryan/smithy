import { describe, expect, it, vi } from "vitest";
import { forgetHere, goneIn, linesOf, sizeOf, stops, type Uninstall, where } from "./uninstall";

const plan: Uninstall = {
  items: [
    { what: "The running daemon (pid 1)", path: "", size: 0, yours: false },
    { what: "Skills", path: "/Users/ana/.claude/skills/a", size: 10, yours: false },
    { what: "Skills", path: "/Users/ana/.codex/skills/a", size: 5, yours: false },
    { what: "Your bots", path: "/Users/ana/.smithy", size: 100, yours: true },
  ],
  stays: [],
  home: "/Users/ana/.smithy",
  home_kept: "",
  serve: "",
  refused: "",
  working: 0,
  busy: false,
};

describe("uninstall", () => {
  it("adds up what is alike and keeps the order", () => {
    expect(linesOf(plan.items).map((l) => [l.what, l.paths.length, l.size, l.yours])).toEqual([
      ["The running daemon (pid 1)", 0, 0, false],
      ["Skills", 2, 15, false],
      ["Your bots", 1, 100, true],
    ]);
    expect([sizeOf(plan, false), sizeOf(plan, true)]).toEqual([15, 115]);
  });
  it("says where, short", () => {
    expect(where(linesOf(plan.items)[1].paths, plan.home)).toBe("~/.claude/skills/a and 1 more");
    expect(where(["/Applications/smithy.app"], plan.home)).toBe("/Applications/smithy.app");
    expect(where([], plan.home)).toBe("");
    expect(where(["/data/smithy/x"], "/data/smithy")).toBe("/data/smithy/x");
  });
  it("says what stops", () => {
    expect(stops(plan)).toBe("");
    expect(stops({ ...plan, busy: true, working: 1 })).toMatch(/^1 session is/);
    expect(stops({ ...plan, busy: true, working: 3 })).toMatch(/^3 sessions are/);
    expect(stops({ ...plan, busy: true })).toMatch(/background job/);
  });
  it("asks the daemon until it is gone, and then no more", async () => {
    const ask = vi.fn().mockResolvedValueOnce(200).mockResolvedValueOnce(200).mockRejectedValue(new Error("refused"));
    expect(await goneIn(9, 0, ask)).toBe(true);
    expect(ask).toHaveBeenCalledTimes(3);
    expect(await goneIn(2, 0, async () => 200)).toBe(false);
  });
  it("forgets what the browser kept, where it can", async () => {
    const clear = vi.fn();
    const unregister = vi.fn();
    const drop = vi.fn();
    await forgetHere({
      localStorage: { clear },
      sessionStorage: { clear },
      navigator: { serviceWorker: { getRegistrations: async () => [{ unregister }] } },
      caches: { keys: async () => ["a"], delete: drop },
    } as never);
    expect([clear.mock.calls.length, unregister.mock.calls.length, drop.mock.calls]).toEqual([2, 1, [["a"]]]);
    await forgetHere({ navigator: {} } as never);
  });
});
