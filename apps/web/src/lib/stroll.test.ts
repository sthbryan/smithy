import { describe, expect, it } from "vitest";
import { type Box, fit, grid, room, SIZES, Stroll, talks } from "./stroll";

// A fixed die, so a failure comes back.
const die = (n: number) => () => ((n = (n * 16807) % 2147483647) - 1) / 2147483646;
const mid = (w: number, h: number, bw: number, bh: number): Box => ({ x: (w - bw) / 2, y: (h - bh) / 2, w: bw, h: bh });
const names = (n: number) => Array.from({ length: n }, (_, i) => "s" + i);
const WINDOWS: [string, number, number, Box[]][] = [
  ["a small window", 1100, 690, [mid(1100, 690, 380, 190), { x: 1000, y: 18, w: 82, h: 34 }]],
  ["a big one", 1600, 1000, [mid(1600, 1000, 480, 230)]],
  ["a phone", 390, 844, [mid(390, 844, 250, 130), { x: 290, y: 18, w: 82, h: 44 }]],
  ["one with a question", 1100, 690, [{ x: 250, y: 60, w: 600, h: 460 }]],
];
const boxes = (s: Stroll, size: number) =>
  [...s.walkers.values()].map((w) => {
    const z = SIZES[size];
    return { id: w.id, x: w.x - (z.w * w.scale) / 2, y: w.y - (z.h * w.scale) / 2, w: z.w * w.scale, h: z.h * w.scale };
  });
const over = (a: Box, b: Box) =>
  Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x) > 0.5 &&
  Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y) > 0.5;

describe("the walk", () => {
  for (const [name, w, h, walls] of WINDOWS)
    for (const n of [1, 5, 20])
      it(`${n} in ${name} cover nothing and stay in it`, () => {
        const g = fit(w, h, walls, n);
        expect(room(g)).toBeGreaterThanOrEqual(n);
        const s = new Stroll(() => {}, die(n + w));
        s.set(g, names(n), n > 1 ? ["s1"] : []);
        const went = new Map<string, number>();
        for (let i = 0; i < 60 * 60; i++) {
          if (n > 2 && i % 1500 === 0) s.say("s0", "s" + (2 + ((i / 1500) % (n - 2))));
          s.step(1 / 60);
          for (const k of s.walkers.values()) went.set(k.id, (went.get(k.id) ?? 0) + Math.hypot(k.vx, k.vy) / 60);
          const l = boxes(s, g.size);
          for (const [k, a] of l.entries()) {
            if (a.x < -0.5 || a.y < -0.5 || a.x + a.w > w + 0.5 || a.y + a.h > h + 0.5) throw new Error(a.id + " left");
            for (const b of walls) if (over(a, b)) throw new Error(a.id + " covers a card");
            for (const b of l.slice(k + 1)) if (over(a, b)) throw new Error(`${a.id} covers ${b.id} at ${i}`);
          }
        }
        // Nobody stands there all the time, but the one that waits for you.
        for (const [id, far] of went) if (id !== "s1") expect(far).toBeGreaterThan(60);
      });

  it("brings two that talk together, and then the spark goes", () => {
    const landed: string[] = [];
    const s = new Stroll((id) => landed.push(id), die(7));
    s.set(grid(1600, 1000, [], 2), ["a", "b"]);
    const [a, b] = [s.walkers.get("a")!, s.walkers.get("b")!];
    const apart = () => Math.hypot(a.x - b.x, a.y - b.y);
    s.say("a", "b");
    let at = 0;
    for (let i = 0; i < 60 * 8 && !landed.length; i++) {
      s.step(1 / 60);
      if (s.sparks.length && !at) at = apart();
    }
    expect(landed).toEqual(["b"]);
    expect(at).toBeLessThan(400);
    expect(s.sparks).toEqual([]);
  });

  it("does not send the same word twice", () => {
    const landed: string[] = [];
    const s = new Stroll((id) => landed.push(id), die(3));
    s.set(grid(800, 600, [], 2), ["a", "b"]);
    s.say("a", "b");
    s.say("a", "b");
    for (let i = 0; i < 60 * 12; i++) s.step(1 / 60);
    expect(landed).toEqual(["b"]);
  });

  it("takes the one that needs you to the middle, and larger", () => {
    const s = new Stroll(() => {}, die(11));
    const g = grid(1600, 1000, [mid(1600, 1000, 400, 200)], 2);
    s.set(g, names(12));
    s.set(g, names(12), ["s4"]);
    for (let i = 0; i < 60 * 25; i++) s.step(1 / 60);
    const far = (id: string) => Math.hypot(s.walkers.get(id)!.x - 800, s.walkers.get(id)!.y - 500);
    expect(names(12).filter((id) => far(id) < far("s4") - 60)).toEqual([]);
    expect(s.walkers.get("s4")!.scale).toBeGreaterThan(1.05);
  });

  it("clears the way when a card opens on them, and one you point at stays", () => {
    const s = new Stroll(() => {}, die(5));
    s.set(grid(1100, 690, [], 3), names(10));
    const card = mid(1100, 690, 600, 400);
    const g = grid(1100, 690, [card], 3);
    s.set(g, names(10));
    for (let i = 0; i < 60 * 4; i++) s.step(1 / 60);
    expect(boxes(s, 3).filter((b) => over(b, card))).toEqual([]);
    s.held = "s2";
    const { x, y } = s.walkers.get("s2")!;
    for (let i = 0; i < 60 * 20; i++) s.step(1 / 60);
    expect([s.walkers.get("s2")!.x, s.walkers.get("s2")!.y]).toEqual([x, y]);
  });

  it("draws them smaller only when they do not fit", () => {
    expect(fit(1600, 1000, [], 1).size).toBe(0);
    expect(fit(390, 844, [], 20).size).toBeGreaterThan(fit(390, 844, [], 3).size);
    expect(room(fit(390, 200, [{ x: 0, y: 0, w: 390, h: 200 }], 4))).toBe(0);
  });
});

describe("who spoke to whom", () => {
  const bot = (status: string, parent = "") => ({ status, parent, bot: "ada" });
  it("is a bot that was asked, one that answers, and mail", () => {
    const was = { sessions: { a: bot("working"), c: bot("working", "a") }, mail: [{ n: 3, from: "a", to: "c" }] };
    const now = {
      sessions: { a: bot("working"), c: bot("done", "a"), d: bot("working", "a") },
      mail: [...was.mail, { n: 5, from: "c", to: "a" }, { n: 6, from: "a", to: "gone" }, { n: 7, from: "d", to: "c" }],
    };
    expect(talks(was, now)).toEqual([
      ["a", "d"],
      ["c", "a"],
      ["d", "c"],
    ]);
    expect(talks(now, now)).toEqual([]);
  });
});
