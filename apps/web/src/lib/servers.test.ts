import { describe, expect, it, vi } from "vitest";
import {
  searchFailed,
  cameIn,
  codeShown,
  connectingLabel,
  desktopNotify,
  desktopLocal,
  desktopShell,
  lastSeen,
  localScreen,
  qrPath,
  sortServers,
  transportOf,
} from "./servers";

describe("local daemon (desktop only)", () => {
  it("finds the desktop shell only when it set its transport and offers invoke", () => {
    expect(desktopShell({})).toBe(null);
    expect(desktopShell({ __SMITHY_TRANSPORT__: {} })).toBe(null);
    const invoke = () => Promise.resolve();
    expect(desktopShell({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } })).toBe(invoke);
  });
  it("asks the shell about this computer, and turns a broken call into an answer", async () => {
    expect(desktopLocal({})).toBe(null);
    const calls: unknown[] = [];
    const invoke = async (cmd: string, args?: unknown) => {
      calls.push([cmd, args]);
      if (cmd === "use_local") throw "no such command";
      if (cmd === "setup_notes") return ["add it to your PATH"];
    };
    const local = desktopLocal({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } })!;
    expect(await local.use()).toEqual({ ok: false, error: "no such command" });
    await local.use(true, true);
    expect(await local.check()).toBe(undefined);
    expect(await local.notes()).toEqual(["add it to your PATH"]);
    await local.starts(false);
    await local.join("smithy://pair/x");
    expect(calls).toEqual([
      ["use_local", { force: false, replace: false }],
      ["use_local", { force: true, replace: true }],
      ["check_local", undefined],
      ["setup_notes", undefined],
      ["set_local", { on: false }],
      ["use_link", { link: "smithy://pair/x" }],
    ]);
  });
});

describe("localScreen", () => {
  const st = { running: false, installed: true, bundled: true, on: true, why: "" };
  const older = { installed: "0.31.0", version: "0.33.0", update: "smithy update" };
  it("offers the update before anything is started, and an error only for a start that failed", () => {
    expect(localScreen({ ...st, older }, "")).toBe("older");
    expect(localScreen({ ...st, older }, "no room")).toBe("failed");
    expect(localScreen({ ...st, why: "port 1 is taken" }, "")).toBe("failed");
  });
  it("waits for a start that goes on", () => expect(localScreen({ ...st, starting: true }, "")).toBe("starting"));
  it("says the rest as before", () => {
    expect(localScreen(st, "")).toBe("welcome");
    expect(localScreen(st, "", true)).toBe("lost");
    expect(localScreen({ ...st, installed: false }, "")).toBe("welcome");
    expect(localScreen({ ...st, installed: false, bundled: false }, "")).toBe("none");
  });
});

describe("servers", () => {
  it("tells a search that failed from a computer without Tailscale", () => {
    expect(searchFailed(undefined)).toBe("");
    expect(searchFailed("tailscale status: tailscale is not installed")).toBe("");
    expect(searchFailed('tailscale status: exec: "tailscale": executable file not found in $PATH')).toBe("");
    expect(searchFailed("tailscale status: signal: killed")).toBe("tailscale status: signal: killed");
  });
  it("draws each dark module once", () => {
    expect(qrPath(["10", "01"])).toBe("M0 0h1v1h-1zM1 1h1v1h-1z");
    expect(qrPath([])).toBe("");
  });
  it("puts the default first, then by name", () => {
    expect(sortServers([{ name: "b" }, { name: "c" }, { name: "a" }], "c").map((r) => r.name)).toEqual(["c", "a", "b"]);
  });
  it("says never for a device not seen yet", () => {
    expect(lastSeen(undefined)).toBe("never");
    expect(lastSeen(new Date(Date.now() - 120_000).toISOString())).toBe("2 min ago");
  });
});

describe("a pairing code on the screen", () => {
  const code = { code: "ABCD-EFGH", expires: "2026-12-31T10:05:00Z", scope: "rw" };
  const at = Date.parse("2026-12-31T10:00:00Z");
  it("goes when you choose another access than the one it gives", () => {
    expect(codeShown(code, "rw", at)).toBe(code);
    expect(codeShown(code, "ro", at)).toBeNull();
    expect(codeShown({ ...code, scope: "ro" }, "rw", at)).toBeNull();
  });
  it("goes when its time is over", () => {
    expect(codeShown(code, "rw", at + 5 * 60_000)).toBeNull();
    expect(codeShown(null, "rw", at)).toBeNull();
  });
  it("knows the device that came in with it", () => {
    const d = (id: string, scope: "rw" | "ro") => ({ id, name: id, scope, created: "" });
    const now = [d("old", "ro"), d("new", "ro")];
    expect(cameIn(now, ["old"], "ro")?.id).toBe("new");
    expect(cameIn(now, ["old"], "rw")).toBeUndefined();
    expect(cameIn(now, ["old", "new"], "ro")).toBeUndefined();
  });
});

describe("transportOf", () => {
  it("names how a server is reached from its URL", () => {
    expect(transportOf("ssh://me@box")).toBe("SSH");
    expect(transportOf("https://box.tail1234.ts.net")).toBe("tailnet");
    expect(transportOf("http://100.101.2.3:7478")).toBe("tailnet");
    expect(transportOf("https://odd-words.trycloudflare.com")).toBe("cloudflare");
    expect(transportOf("http://127.0.0.1:7480")).toBe("");
    expect(transportOf("https://smithy.example.com")).toBe("https");
    expect(transportOf("http://192.168.1.4:7478")).toBe("http");
    expect(transportOf("not a url")).toBe("");
  });
  it("says what a connecting row waits on", () => {
    expect(connectingLabel("SSH")).toBe("Connecting over SSH…");
    expect(connectingLabel("")).toBe("Connecting…");
  });
});

describe("desktop notifications switch", () => {
  it("exists only in the desktop app and calls its shell", async () => {
    expect(desktopNotify({})).toBeNull();
    const invoke = vi.fn(async (c: string) => (c === "os_notify" ? true : undefined));
    const d = desktopNotify({ __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } })!;
    expect(await d.get()).toBe(true);
    await d.set(false);
    expect(invoke).toHaveBeenLastCalledWith("set_os_notify", { on: false });
  });
});
