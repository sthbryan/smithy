import { expect, it } from "vitest";
import { whom } from "./ctx";

it("knows the bot or the session a right click was on", () => {
  const sessions = { "s-1": {}, "s-2": { bot: "luis" } };
  expect(whom("luis", "#/s/s-2", sessions)).toEqual({ id: "s-2", bot: "luis" });
  expect(whom("luis", "#/bots/luis", sessions)).toEqual({ id: undefined, bot: "luis" });
  expect(whom("s-1", "#/s/s-1", sessions)).toEqual({ id: "s-1", bot: undefined });
  expect(whom(undefined, "#/s/s-2?find=x", sessions)).toEqual({ id: "s-2", bot: "luis" });
  expect(whom(undefined, "#/bots/luis/new", sessions)).toEqual({ id: undefined, bot: "luis" });
  expect(whom(undefined, "#/s/gone", sessions)).toEqual({ id: undefined, bot: undefined });
  expect(whom(undefined, "#/settings", sessions)).toEqual({ id: undefined, bot: undefined });
});
