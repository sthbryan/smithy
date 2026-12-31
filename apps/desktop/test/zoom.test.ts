import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const src = readFileSync(new URL("../zoom.js", import.meta.url), "utf8");

function setup(kept: Record<string, string> = {}, platform = "MacIntel") {
  const sizes: number[] = [];
  const on: Record<string, (e: unknown) => void> = {};
  const w = {
    navigator: { platform },
    localStorage: { getItem: (k: string) => kept[k] ?? null, setItem: (k: string, v: string) => (kept[k] = v) },
    addEventListener: (n: string, f: (e: unknown) => void) => (on[n] = f),
    __TAURI_INTERNALS__: { invoke: (_: string, a: { value: number }) => (sizes.push(a.value), Promise.resolve()) },
  };
  new Function("window", src)(w);
  let stopped = 0;
  const key = (key: string, o: object = { metaKey: true }) => on.keydown({ key, ...o, preventDefault: () => stopped++ });
  const wheel = (deltaY: number, timeStamp: number, ctrlKey = true) => on.wheel({ deltaY, timeStamp, ctrlKey, preventDefault: () => stopped++ });
  return { sizes, kept, key, wheel, stopped: () => stopped };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("zoom", () => {
  it("does nothing outside the shell", () => {
    expect(() => new Function("window", src)({})).not.toThrow();
  });

  it("stops at 70% and at 200%", async () => {
    const z = setup();
    for (let i = 0; i < 30; i++) await (z.key("-"), tick());
    expect(z.sizes).toEqual([0.9, 0.8, 0.7]);
    for (let i = 0; i < 30; i++) await (z.key("+"), tick());
    expect(z.sizes.slice(3)).toEqual([0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2]);
    await (z.key("0"), tick());
    expect(z.sizes.at(-1)).toBe(1);
  });

  it("asks for one size at a time, and ends on the last", async () => {
    const z = setup();
    for (let i = 0; i < 30; i++) z.key("+");
    expect(z.sizes).toEqual([1.1]);
    await tick();
    expect(z.sizes).toEqual([1.1, 2]);
  });

  it("keeps the size for the next window, and leaves out one it does not know", () => {
    const kept = {};
    setup(kept).key("=");
    expect(setup(kept).sizes).toEqual([1.1]);
    expect(setup({ "smithy.zoom": "0.2" }).sizes).toEqual([]);
  });

  it("answers to its own key only", () => {
    const z = setup();
    z.key("-", {});
    z.key("-", { ctrlKey: true });
    z.key("a");
    expect([z.sizes, z.stopped()]).toEqual([[], 0]);
    const win = setup({}, "Win32");
    win.key("-", { ctrlKey: true });
    expect([win.sizes, win.stopped()]).toEqual([[0.9], 1]);
  });

  it("takes one step for a turn of the wheel", async () => {
    const z = setup();
    for (const t of [1000, 1010, 1020, 1200]) await (z.wheel(-3, t), tick());
    z.wheel(5, 2000, false);
    expect(z.sizes).toEqual([1.1, 1.25]);
  });
});
