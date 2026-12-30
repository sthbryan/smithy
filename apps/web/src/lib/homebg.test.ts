import { describe, expect, it } from "vitest";
import { homeBgOf, homeBgs } from "./homebg";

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
