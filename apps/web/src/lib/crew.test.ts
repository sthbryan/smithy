import { describe, expect, it } from "vitest";
import { crew, row } from "./crew";

const s = (id: string, status: string, at: number) => ({
  id,
  status,
  created: `2026-01-01T00:0${at}`,
  updated: `2026-01-01T01:0${at}`,
});
const ids = (l: { id: string }[]) => l.map((x) => x.id).join("");

describe("crew", () => {
  const none = () => false;
  it("puts those that need you first, the longest wait before", () => {
    const l = [
      s("a", "working", 1),
      s("b", "needs_you", 5),
      s("c", "working", 3),
      s("d", "needs_you", 4),
      s("e", "done", 0),
    ];
    expect(ids(crew(l, none))).toBe("dbac");
  });
  it("keeps the others where they are when one of them has news", () => {
    const l = [s("a", "working", 1), s("b", "working", 2)];
    expect(ids(crew([{ ...l[1], updated: "2027" }, l[0]], none))).toBe("ab");
  });
  it("has the bots of a group, not the group too", () => {
    const l = [{ ...s("g", "working", 1), bots: ["docs", "lead"] }, s("a", "working", 2)];
    expect(ids(crew(l, none))).toBe("a");
  });
  it("holds who finished a moment ago in its place, and leaves out the archived", () => {
    const l = [s("a", "working", 1), s("b", "done", 2), s("c", "working", 3)];
    expect(ids(crew(l, (id) => id === "b"))).toBe("abc");
    expect(ids(crew([{ ...l[0], archived: true }, l[2]], none))).toBe("c");
  });
});

describe("row", () => {
  it("never goes past the window, with room for how many more there are", () => {
    for (const w of [320, 390, 720, 721, 1100, 1440, 2560])
      for (const n of [1, 3, 5, 9, 20, 60]) {
        const r = row(n, w);
        expect(r.fit).toBeGreaterThan(0);
        expect(r.fit * r.cell + (r.fit < n ? (w <= 720 ? 48 : 60) : 0)).toBeLessThanOrEqual(w);
        expect(r.z).toBeLessThan(r.cell);
      }
  });
  it("shows everybody when they fit", () => {
    expect(row(5, 1440).fit).toBe(5);
    expect(row(20, 1440).fit).toBe(12);
    expect(row(20, 390).fit).toBe(4);
  });
});
