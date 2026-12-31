import { describe, expect, it } from "vitest";
import { calmAt, COVER, inks, lights, STEP, toneOf } from "./homepaint";

const W = 160,
  H = 100;
const grid = (f: (x: number, y: number) => number) =>
  Float32Array.from({ length: W * H }, (_, i) => f(i % W, Math.floor(i / W)));
const mean = (a: Float32Array) => a.reduce((s, v) => s + v, 0) / a.length;

describe("toneOf", () => {
  // A dark night scene with one lit shape, and a bright busy one: the kinds that turned to a grey wall.
  const night = grid((x, y) => (Math.hypot(x - 120, y - 30) < 12 ? 0.95 : 0.08 + 0.04 * Math.sin(x / 7)));
  const busy = grid((x, y) => 0.55 + 0.4 * Math.sin(x / 3) * Math.cos(y / 4));
  it("brings every painting near its mode's cover", () => {
    for (const g of [night, busy]) {
      expect(Math.abs(mean(toneOf(g, W, H, true)) - COVER.dark)).toBeLessThan(0.05);
      expect(Math.abs(mean(toneOf(g, W, H, false)) - COVER.light)).toBeLessThan(0.05);
    }
  });
  it("never inks a dark mass solid on a light sheet", () => {
    const t = toneOf(night, W, H, false);
    expect(t.filter((v) => v > 0.6).length / t.length).toBeLessThan(0.1);
  });
});

describe("calmAt", () => {
  it("thins the painting under the panel and keeps the edges", () => {
    expect(calmAt(0.5, 0.5, 1.6)).toBeCloseTo(0.35);
    expect(calmAt(0.02, 0.05, 1.6)).toBe(1);
  });
});

describe("the sheet of an image", () => {
  // Every grey from black to white, and one row of fire.
  const lum = grid((x) => x / (W - 1)),
    rgb = Array.from({ length: W * H * 4 }, (_, i) =>
      i >= W * (H - 1) * 4 ? [255, 120, 40, 255][i % 4] : lum[i >> 2] * 255,
    ),
    look = { w: 400, h: 250, ink: [240, 240, 240], ember: [255, 120, 40] };
  it("says in dark how many of the sixteen steps light each dot", () => {
    const px = lights({ rgb, lum }, W, H, 0.6, look);
    const steps = Array.from(lum, (_, i) => px[i * 4 + 3] / STEP);
    expect(steps.every((n) => Number.isInteger(n) && n >= 0 && n <= 16)).toBe(true);
    expect(steps[0]).toBe(0);
    expect(steps[W - 2]).toBeGreaterThan(steps[W / 2]);
    // The fire is dense, 0.85 of the dots, and keeps the accent.
    const i = W * H - 1;
    expect(steps[i]).toBe(14);
    expect([px[i * 4], px[i * 4 + 1], px[i * 4 + 2]]).toEqual([255, 115, 15]);
  });
  it("shows less of it when it is fainter", () => {
    const all = (vis: number) =>
      lights({ rgb, lum }, W, H, vis, look).reduce((n, v, i) => n + (i % 4 === 3 ? v : 0), 0);
    expect(all(0.1)).toBeLessThan(all(0.6));
    expect(all(0.6)).toBeLessThan(all(1));
  });
  it("lays ink in light where it is dark, and warm where it is warm", () => {
    const px = inks({ rgb, lum: lum.slice() }, W, H);
    expect(px[3]).toBeGreaterThan(px[(W - 2) * 4 + 3]);
    expect([px[0], px[1], px[2]]).toEqual([30, 44, 54]);
    expect(px[(W * H - W) * 4]).toBeGreaterThan(150);
  });
});
