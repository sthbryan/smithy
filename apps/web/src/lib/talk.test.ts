import { describe, expect, it, vi } from "vitest";
import { blockedBy, desktopTalk, MODES, seenLine, type TalkSeen, type TalkState, talkState } from "./talk";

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
    await d.set(true, "right-option", "double", false);
    await d.permit();
    await d.record();
    await d.leave();
    await d.seen();
    expect(invoke.mock.calls).toEqual([
      ["set_talk", { on: true, keys: "right-option", mode: "double", rest: false }],
      ["permit_talk"],
      ["record_talk"],
      ["leave_talk"],
      ["talk_seen"],
    ]);
  });
  const on = { ...here, on: true, name: "right Option", mode: "hold" } as TalkState;
  it("says first what keeps it from working", () => {
    expect(blockedBy(on)).toBe(null);
    expect(blockedBy({ ...on, on: false, missing: "accessibility" })).toBe(null);
    const of = (s: Partial<TalkState>) => blockedBy({ ...on, ...s })!;
    expect(of({ missing: "microphone" }).act).toBe("Allow the microphone");
    expect(of({ missing: "accessibility", forgot: true }).t).toContain("forgot its permission with the update");
    expect(of({ missing: "accessibility" }).t).toContain("Not working yet");
    // Once macOS asked, only its settings help.
    expect(of({ missing: "accessibility", forgot: true, asked: true }).act).toBe("Open System Settings");
  });
  it("shows that the keys are seen", () => {
    const v = (x: Partial<TalkSeen>): TalkSeen => ({ down: false, times: 3, doing: "", ...x });
    expect(seenLine(on, null, 0)).toMatchObject({ ok: false, t: expect.stringContaining("Hold right Option now") });
    expect(seenLine(on, v({}), 3).ok).toBe(false);
    expect(seenLine(on, v({ down: true, times: 4 }), 3).t).toBe("Smithy sees right Option.");
    expect(seenLine(on, v({ times: 4, doing: "listening" }), 3).t).toContain("listens");
    expect(seenLine(on, v({ times: 4 }), 3).t).toContain("every app");
    const no = seenLine({ ...on, missing: "accessibility" }, v({ times: 4 }), 3);
    expect(no.ok).toBe(false);
    expect(no.t).toContain("not in other apps");
    for (const [mode, , line] of MODES) expect(line("Fn"), mode).toContain("Fn");
  });
});
