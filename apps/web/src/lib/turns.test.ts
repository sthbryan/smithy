import { describe, expect, it } from "vitest";
import { due, EVERY, everyOf, left } from "./turns";

const at = new Date(2026, 2, 10, 23, 50).getTime(),
  MIN = 60_000;

describe("when what stands behind the home changes", () => {
  it("is each time the home opens until somebody chooses, as it always was", () => {
    expect(everyOf("")).toBe("open");
    expect(everyOf("weekly")).toBe("open");
    for (const x of EVERY) expect(everyOf(x.v)).toBe(x.v);
  });
  it("with each opening, changes then and never while you are there", () => {
    expect(due("open", at, at, true)).toBe(true);
    expect(due("open", at, at + 1e9, false)).toBe(false);
    expect(left("open", at, at)).toBe(Infinity);
  });
  it("counts ten minutes and an hour from the last change, also across openings", () => {
    expect(due("10m", at, at + 9 * MIN, true)).toBe(false);
    expect(due("10m", at, at + 10 * MIN, false)).toBe(true);
    expect(due("hour", at, at + 59 * MIN, true)).toBe(false);
    expect(due("hour", at, at + 60 * MIN, true)).toBe(true);
    expect(left("hour", at, at + 15 * MIN)).toBe(45 * MIN);
  });
  it("a day ends at midnight, not a day later", () => {
    expect(left("day", at, at)).toBe(10 * MIN);
    expect(due("day", at, at + 9 * MIN, true)).toBe(false);
    expect(due("day", at, at + 10 * MIN, false)).toBe(true);
  });
  it("changes at once when it never did, or the clock was set back", () => {
    for (const e of ["10m", "hour", "day"] as const) {
      expect(due(e, 0, at, true)).toBe(true);
      expect(due(e, at + 1, at, false)).toBe(true);
    }
  });
});
