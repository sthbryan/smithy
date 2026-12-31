import { describe, expect, it } from "vitest";
import { Mix } from "./homedots";

const sum = (l: [string, number][]) => l.reduce((n, x) => n + x[1], 0);
describe("Mix", () => {
  it("shows the first thing whole", () => expect(new Mix<string>().toward("a", 0)).toEqual([["a", 1]]));
  it("goes from one to the other and forgets the first", () => {
    const m = new Mix<string>();
    m.toward("a", 0);
    expect(m.toward("b", 0.5).map((x) => x[0])).toEqual(["a", "b"]);
    expect(m.toward("b", 0.6)).toEqual([["b", 1]]);
  });
  it("is always one thing's worth, moves in small steps and ends on the last one asked for", () => {
    const m = new Mix<string>();
    let was = new Map(m.toward("a", 0));
    // Asked for another every 70 ms, and for the first again.
    for (const k of ["b", "c", "d", "a", "e", "c"])
      for (let i = 0; i < 4; i++) {
        const l = m.toward(k, 0.017 / 0.6);
        expect(sum(l)).toBeCloseTo(1);
        for (const [o, v] of l) expect(Math.abs(v - (was.get(o) ?? 0))).toBeLessThan(0.12);
        was = new Map(l);
      }
    let l = m.toward("c", 0);
    for (let i = 0; i < 40; i++) l = m.toward("c", 0.017 / 0.6);
    expect(l).toEqual([["c", 1]]);
  });
  it("jumps when nothing moves", () => {
    const m = new Mix<string>();
    m.toward("a", 1);
    expect(m.toward("b", 1)).toEqual([["b", 1]]);
  });
});
