import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

let frames: Map<number, (t: number) => void>, id: number, now: number, focus: boolean;
let beat: typeof import("./beat").beat, keepTime: typeof import("./beat").keepTime;
// One screen frame, if anybody asked for it.
const frame = (t: number) => {
  const all = [...frames.values()];
  frames.clear();
  all.forEach((f) => f(t));
  return all.length;
};
// The screen goes on for some frames at hz; moved says at which of them f was called.
const screen = (hz: number, count: number, moved: number[]) => {
  const at: number[] = [];
  for (let i = 0; i < count; i++) {
    const before = moved.length;
    frame((now += 1000 / hz));
    if (moved.length > before) at.push(i);
  }
  return at.slice(1).map((x, k) => x - at[k]);
};
describe("the beat", () => {
  beforeEach(async () => {
    frames = new Map();
    id = now = 0;
    focus = true;
    vi.stubGlobal("requestAnimationFrame", (f: (t: number) => void) => (frames.set(++id, f), id));
    vi.stubGlobal("cancelAnimationFrame", (n: number) => frames.delete(n));
    vi.stubGlobal("document", { hasFocus: () => focus });
    vi.resetModules();
    ({ beat, keepTime } = await import("./beat"));
  });
  afterEach(() => vi.unstubAllGlobals());

  it("moves everybody in the same frame, and stops when nobody is left", () => {
    const seen: string[] = [];
    const a = beat(() => seen.push("a")),
      b = beat(() => seen.push("b"));
    frame(16);
    expect(seen).toEqual(["a", "b"]);
    a();
    b();
    expect(frame(32)).toBe(0);
  });

  it("skips whole frames of any screen, always the same number", () => {
    for (const [hz, slow, fast] of [
      [60, 2, 1],
      [120, 4, 2],
      [144, 5, 2],
    ]) {
      const s: number[] = [],
        f: number[] = [];
      const stop = [
        beat((t) => s.push(t)),
        beat(
          (t) => f.push(t),
          () => true,
        ),
      ];
      screen(hz, 40, s); // it learns the screen's rate
      expect(new Set(screen(hz, 60, s))).toEqual(new Set([slow]));
      expect(new Set(screen(hz, 60, f))).toEqual(new Set([fast]));
      stop.forEach((x) => x());
    }
  });

  it("goes at 30 without the focus, and back", () => {
    const f: number[] = [];
    beat(
      (t) => f.push(t),
      () => true,
    );
    screen(60, 20, f);
    focus = false;
    expect(new Set(screen(60, 20, f))).toEqual(new Set([2]));
    focus = true;
    expect(new Set(screen(60, 20, f))).toEqual(new Set([1]));
  });

  it("stays at 30 once the device is late again and again, and not after one long frame", () => {
    const f: number[] = [];
    beat(
      (t) => f.push(t),
      () => true,
    );
    screen(60, 20, f);
    screen(8, 1, f);
    expect(new Set(screen(60, 20, f))).toEqual(new Set([1]));
    for (let i = 0; i < 20; i++) (screen(30, 2, f), screen(60, 1, f)); // some frames are still in time
    screen(60, 30, f);
    expect(new Set(screen(60, 20, f))).toEqual(new Set([2]));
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
    frame(performance.now() + 600);
    expect(frame(0)).toBe(0);
  });
});
