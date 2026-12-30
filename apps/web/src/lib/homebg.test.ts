import { describe, expect, it } from "vitest";
import { DOTS_KINDS, DOTS_NAMES, dotsOf, homeBgOf, homeBgs, nextDots } from "./homebg";

describe("what stands behind the home", () => {
  it("is the images in the desktop app and the dots in a browser, until somebody chooses", () => {
    expect(homeBgOf("", true)).toBe("painting");
    expect(homeBgOf("", false)).toBe("glow");
  });
  it("keeps a choice, and off stays off", () => {
    for (const app of [true, false]) {
      expect(homeBgOf("none", app)).toBe("none");
      expect(homeBgOf("glow", app)).toBe("glow");
    }
    expect(homeBgOf("painting", true)).toBe("painting");
  });
  it("gives the dots to who had chosen lines, or a painting in a browser", () => {
    expect(homeBgOf("lines", true)).toBe("glow");
    expect(homeBgOf("lines", false)).toBe("glow");
    expect(homeBgOf("painting", false)).toBe("glow");
  });
  it("offers the images only where they are", () => {
    expect(homeBgs(false).map((x) => x.label)).toEqual(["Dots", "Off"]);
    expect(homeBgs(true).map((x) => x.label)).toEqual(["Images", "Dots", "Off"]);
  });
});

describe("the drawings of the dots", () => {
  it("are eight, each with one word for a name", () => {
    expect(DOTS_KINDS).toHaveLength(8);
    expect(Object.values(DOTS_NAMES).every((x) => /^[A-Z][a-z]+$/.test(x))).toBe(true);
  });
  it("reads the one kept, and nothing when it is none of them", () => {
    expect(dotsOf("tide")).toBe("tide");
    expect(dotsOf("")).toBeUndefined();
    expect(dotsOf("lines")).toBeUndefined();
  });
  it("shows every one before the first comes again", () => {
    const seen = new Set<string>();
    let k = DOTS_KINDS[0] as (typeof DOTS_KINDS)[number];
    for (let i = 0; i < DOTS_KINDS.length; i++) seen.add((k = nextDots(k)));
    expect(seen.size).toBe(DOTS_KINDS.length);
    expect(k).toBe(DOTS_KINDS[0]);
  });
});
