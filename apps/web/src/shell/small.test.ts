import { describe, expect, it, vi } from "vitest";
import type { AgentLimits } from "../lib/shellbar";

vi.stubGlobal("window", {});
const { plans, said } = await import("./small");
const { desktopSmall, isKey } = await import("../lib/small");

const agent = (agent: string, windows: string[], more = {}) =>
  ({ agent, turns: 1, windows: windows.map((id) => ({ id, utilization: 10 })), ...more }) as AgentLimits;

describe("the small window", () => {
  it("says in one line what goes on", () => {
    const on = { conn: "connected", synced: true } as const;
    expect(said(on, 0, 0)).toBe("Nobody is working");
    expect(said(on, 2, 0)).toBe("2 working");
    expect(said(on, 2, 1)).toBe("2 working · 1 needs you");
    expect(said(on, 0, 2)).toBe("2 need you");
    expect(said({ conn: "connecting" }, 0, 0)).toBe("Connecting");
    expect(said({ conn: "reconnecting", synced: true }, 2, 0)).toBe("Not connected. Trying again");
  });
  it("shows the 5 hours and the week, and only of who has them", () => {
    const l = plans([
      agent("claude", ["seven_day", "five_hour", "opus"]),
      agent("opencode", []),
      agent("codex", ["month"], { limited_until: 9 }),
    ]);
    expect(l.map((a) => [a.agent, a.two.map((w) => w.id)])).toEqual([
      ["claude", ["five_hour", "seven_day"]],
      ["codex", []],
    ]);
  });
  it("switches with one key, by where the key is", () => {
    const k = { altKey: true, shiftKey: true, ctrlKey: false, metaKey: false, code: "KeyS" };
    expect(isKey(k)).toBe(true);
    expect(isKey({ ...k, shiftKey: false })).toBe(false);
    expect(isKey({ ...k, metaKey: true })).toBe(false);
  });
  it("is not in a browser", () => expect(desktopSmall({})).toBe(null));
});
