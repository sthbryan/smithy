import { describe, expect, it, vi } from "vitest";
import { meetAgain, STEPS, stepsOf, takeAgain } from "../../lib/you";

vi.mock("../../lib/router", () => ({ go: () => {} }));

describe("the welcome", () => {
  it("asks only what the daemon says is left, in order", () => {
    expect(stepsOf({ welcome: true, welcome_steps: [...STEPS].reverse() })).toEqual(STEPS);
    expect(stepsOf({ welcome: true, welcome_steps: ["you", "a newer step"] })).toEqual(["you"]);
    expect(stepsOf({ welcome: false, welcome_steps: [...STEPS] })).toEqual([]);
    expect(stepsOf({})).toEqual([]);
  });
  it("asks an older daemon's person who they are", () => {
    expect(stepsOf({ welcome: true })).toEqual(["you"]);
  });
  it("opens again once when asked", () => {
    meetAgain();
    expect(takeAgain()).toBe(true);
    expect(takeAgain()).toBe(false);
  });
});
