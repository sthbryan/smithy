import { describe, expect, it, vi } from "vitest";
import { desktopTalk, talkState } from "./talk";

const here = { supported: true, on: false, keys: "a", pairs: [["a", "Two keys"]], missing: "" };

describe("talking to type in other apps", () => {
  it("is not in a browser, an older app or another system", async () => {
    expect(desktopTalk({})).toBe(null);
    const app = (invoke: () => Promise<unknown>) =>
      desktopTalk({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } })!;
    expect(await app(() => Promise.reject(new Error("no command talk_state"))).get()).toBe(null);
    expect(await app(async () => ({ ...here, supported: false })).get()).toBe(null);
    expect(await app(async () => here).get()).toEqual(here);
    expect(talkState(null)).toBe(null);
  });
  it("tells the shell the choice", async () => {
    const invoke = vi.fn(async () => null);
    const d = desktopTalk({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } })!;
    await d.set(true, "shifts");
    await d.permit();
    expect(invoke.mock.calls).toEqual([["set_talk", { on: true, keys: "shifts" }], ["permit_talk"]]);
  });
});
