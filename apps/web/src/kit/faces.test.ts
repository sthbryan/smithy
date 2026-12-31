import { describe, expect, it } from "vitest";
import { flat } from "./dots";
import { colorsOf, COLORS, draw, facesOf, faceText, isSmith, KEYS, parse, pick } from "./faces";

const names = Array.from({ length: 30 }, (_, i) => "bot" + i);

describe("faces", () => {
  it("differ in shape and in colour while there are any left", () => {
    const l = Object.values(facesOf(names));
    expect(new Set(l.map((p) => p.color)).size).toBe(30);
    expect(new Set(l.map((p) => p.shape)).size).toBe(30);
    expect(facesOf([...names, "more"]).more).toBeTruthy();
  });
  it("keep the one a file names", () => {
    const own = parse("round-iris-crown-wink-smile-blush", "a");
    const l = facesOf(["a", "b"], { a: own });
    expect(l.a).toEqual(own);
    expect(l.b.color).not.toBe("iris");
  });
  it("read back as they are written, for any name", () => {
    for (const n of names) expect(parse(faceText(pick(n)), "other")).toEqual(pick(n));
    expect(Object.values(KEYS).flat().join("")).not.toContain("-");
  });
  it("keep the smith of the house for who calls a bot smithy, and out of every list", () => {
    const p = pick("smithy");
    expect(isSmith(p)).toBe(true);
    expect(parse(faceText(p), "other")).toEqual(p);
    expect(facesOf(["ana", "smithy"]).smithy).toEqual(p);
    expect(draw(p, 96, "", "x")).toContain("spark");
    expect(Object.values(KEYS).flat()).not.toContain("smithy");
    expect(names.some((n) => isSmith(pick(n)))).toBe(false);
  });
  it("give the light four colours each, also those with three", () => {
    for (const color of Object.keys(COLORS))
      expect(
        flat(colorsOf({ ...pick("a"), color }).map((c) => [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16)))),
      ).toHaveLength(12);
  });
  it("take an old name for its expression and the rest from the bot's name", () => {
    expect(parse("wink", "a")).toEqual({ ...pick("a"), eyes: "wink", mouth: "smile" });
    expect(parse("round-nothing", "a")).toEqual({ ...pick("a"), shape: "round" });
  });
});
