import { describe, expect, it, vi } from "vitest";
import { botName } from "../../lib/bots";
import { meetAgain, STEPS, stepsAgain, stepsOf, takeAgain } from "../../lib/you";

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
  it("asks for a first bot only while there is none", () => {
    expect(stepsAgain({})).toEqual(STEPS.filter((x) => x !== "bot"));
    expect(stepsAgain({ welcome_steps: ["bot"] })).toEqual(STEPS);
  });
  it("makes a bot's name of what was typed", () => {
    for (const [typed, name] of [
      ["José Luis", "jose-luis"],
      ["  Atlas!", "atlas"],
      ["__x_1", "x_1"],
      ["猫", ""],
      ["a".repeat(40), "a".repeat(32)],
      ["My bot -", "my-bot"],
    ])
      expect(botName(typed)).toBe(name);
  });
  it("opens again once when asked", () => {
    meetAgain();
    expect(takeAgain()).toBe(true);
    expect(takeAgain()).toBe(false);
  });
});
