import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { previews } from "./previews";

const box = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};

describe("previews", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("loads one at a time, and not one that is not wanted any more", () => {
    const turn = previews(box());
    const said: string[] = [];
    const ask = (k: string) => turn(k, (on) => said.push(k + on));
    const a = ask("a");
    const b = ask("b");
    ask("c");
    expect(said).toEqual(["atrue"]);
    b();
    a();
    a();
    expect(said).toEqual(["atrue", "ctrue"]);
  });
  it("goes on without a page that takes too long, and tries it again another time", () => {
    const s = box();
    const said: string[] = [];
    const turn = previews(s);
    turn("slow", (on) => said.push("slow" + on));
    turn("b", (on) => said.push("b" + on))();
    vi.advanceTimersByTime(5000);
    expect(said).toEqual(["slowtrue", "slowfalse"]);
    previews(s)("slow", (on) => said.push("again" + on));
    expect(said.at(-1)).toBe("againtrue");
  });
  it("does not show again the page that stopped the app, until it changes", () => {
    const s = box();
    previews(s)("bad@1", () => {}); // and nothing else ever ran
    const said: string[] = [];
    const turn = previews(s);
    turn("bad@1", (on) => said.push("bad@1" + on));
    turn("good@1", (on) => said.push("good@1" + on))();
    turn("bad@2", (on) => said.push("bad@2" + on))();
    previews(s)("bad@1", (on) => said.push("later" + on));
    expect(said).toEqual(["bad@1false", "good@1true", "bad@2true", "laterfalse"]);
  });
});
