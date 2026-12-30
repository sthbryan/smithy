import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { beat, keepTime, rush } from "./beat";

let frames: Map<number, (t: number) => void>, id: number;
// One screen frame, if anybody asked for it.
const frame = (t: number) => {
  const all = [...frames.values()];
  frames.clear();
  all.forEach((f) => f(t));
  return all.length;
};
describe("the beat", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    frames = new Map();
    id = 0;
    vi.stubGlobal("requestAnimationFrame", (f: (t: number) => void) => (frames.set(++id, f), id));
    vi.stubGlobal("cancelAnimationFrame", (n: number) => frames.delete(n));
  });
  afterEach(() => (vi.useRealTimers(), vi.unstubAllGlobals()));

  it("moves everybody in the same frame, and asks for no frame in between", () => {
    const seen: string[] = [];
    const a = beat(() => seen.push("a")),
      b = beat(() => seen.push("b"));
    expect(frame(0)).toBe(1);
    expect(seen).toEqual(["a", "b"]);
    vi.advanceTimersByTime(16);
    expect(frame(16)).toBe(0);
    vi.advanceTimersByTime(20);
    expect(frame(41)).toBe(1);
    expect(seen.length).toBe(4);
    a();
    b();
    vi.advanceTimersByTime(1000);
    expect(frame(1000)).toBe(0);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("goes at the rate of the screen while something arrives, and back to the beat after", () => {
    const stop = beat(() => {});
    rush(100);
    const t = performance.now();
    expect(frame(t)).toBe(1);
    expect(frame(t + 16)).toBe(1);
    expect(frame(t + 120)).toBe(1);
    expect(frame(t + 136)).toBe(0);
    stop();
  });

  it("takes an endless animation from the browser's clock, and lets it go when it is over", () => {
    let started: (e: unknown) => void = () => {};
    keepTime({ addEventListener: (_: string, f: (e: unknown) => void) => (started = f) } as unknown as Document);
    const make = (animationName: string) => {
      const a = { animationName, playState: "running", currentTime: 0, pause: () => void (a.playState = "paused") };
      started({ animationName, pseudoElement: "", target: { getAnimations: () => [a] } });
      return a;
    };
    const face = make("breathe"),
      once = make("fade-in");
    expect([face.playState, once.playState]).toEqual(["paused", "running"]);
    frame(performance.now() + 500);
    expect(face.currentTime).toBeCloseTo(500, -1);
    face.playState = "idle";
    vi.advanceTimersByTime(100);
    frame(performance.now());
    vi.advanceTimersByTime(100);
    expect(frame(0)).toBe(0);
  });
});
