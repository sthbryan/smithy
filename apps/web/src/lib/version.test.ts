import { afterEach, describe, expect, it, vi } from "vitest";
import { setTransport } from "./transport";
import { older, stuckPlan, updateDaemon, updatePlan, vtag, type Where } from "./update";
import { APP_VERSION, checkVersion, sameVersion } from "./version";

const hello = (body: unknown, status = 200) =>
  setTransport({
    fetch: (async (u: string) => {
      expect(String(u)).toBe("https://box.example/v1/hello");
      return new Response(JSON.stringify(body), { status });
    }) as typeof fetch,
  });

afterEach(() => setTransport(null));

describe("version rule", () => {
  it("matches the exact version and skips dev builds", () => {
    expect(sameVersion("0.32.0", "0.32.0")).toBe(true);
    expect(sameVersion("v0.32.0", "0.32.0")).toBe(true);
    expect(sameVersion("0.32.0", "0.32.1")).toBe(false);
    expect(sameVersion("dev", "0.32.0")).toBe(true);
    expect(sameVersion("0.32.0", "dev")).toBe(true);
    expect(APP_VERSION).toBe("dev");
  });

  it("orders versions numerically", () => {
    expect(older("0.9.0", "0.10.0")).toBe(true);
    expect(older("0.10.0", "0.9.0")).toBe(false);
    expect(older("", "0.1.0")).toBe(true);
    expect(vtag("0.32.0")).toBe("v0.32.0");
  });

  it("reads the daemon's version from hello on connect", async () => {
    hello({ smithy: true, version: "0.32.0" });
    expect(await checkVersion("https://box.example", "0.32.0")).toBeNull();
    hello({ smithy: true, version: "0.33.0" });
    expect(await checkVersion("https://box.example", "0.32.0")).toEqual({
      state: "version",
      app: "0.32.0",
      daemon: "0.33.0",
    });
    hello({ smithy: true, version: "dev" });
    expect(await checkVersion("https://box.example", "0.32.0")).toBeNull();
    hello({}, 500);
    expect(await checkVersion("https://box.example", "0.32.0")).toBeNull();
  });
});

describe("the blocking screen", () => {
  const app = (w: Partial<Where>): Where => ({ appBuild: true, desktop: false, local: true, host: "127.0.0.1", ...w });
  const newer = { state: "version" as const, app: "0.32.0", daemon: "0.33.0" };
  const behind = { state: "version" as const, app: "0.32.0", daemon: "0.31.0" };

  it("says which side is behind, and both versions", () => {
    expect(updatePlan(newer, app({})).title).toBe("This app needs an update");
    expect(updatePlan(newer, app({})).text).toContain("This app is v0.32.0 and smithy on this computer is v0.33.0.");
    expect(updatePlan(behind, app({})).title).toBe("smithy on this computer needs an update");
    expect(updatePlan({ ...behind, daemon: "" }, app({})).text).toContain("is an older version.");
  });

  it("reloads the page the daemon serves, in both directions", () => {
    for (const s of [newer, behind]) expect(updatePlan(s, app({ appBuild: false })).action).toBe("reload");
  });

  it("updates the desktop app when the daemon is newer", () => {
    const p = updatePlan(newer, app({ desktop: true }));
    expect([p.action, p.label]).toEqual(["desktop", "Update the app"]);
    expect(updatePlan(newer, app({})).action).toBe("reload");
  });

  it("updates an older daemon on this machine, and shows the command for one elsewhere", () => {
    const p = updatePlan(behind, app({ desktop: true }));
    expect([p.action, p.label, p.command]).toEqual(["daemon", "Update it for me", "smithy update"]);
    const far = updatePlan(behind, app({ local: false, host: "box.tailnet.ts.net" }));
    expect([far.action, far.command]).toEqual(["command", "smithy update"]);
    expect(far.title).toBe("smithy on box.tailnet.ts.net needs an update");
  });
});

describe("an app that got no newer version of itself", () => {
  const skew = { state: "version" as const, app: "0.32.0", daemon: "0.33.0" };
  const w = { appBuild: true, desktop: true, local: true, host: "127.0.0.1" };
  it("says that none is out, or that it did not work", () => {
    expect(stuckPlan(skew, w, "").title).toBe("No newer app is out yet");
    expect(stuckPlan(skew, w, "no network").title).toBe("The app was not updated");
    expect(stuckPlan(skew, w, "").text).toContain("smithy on this computer is v0.33.0");
  });
  it("offers its own version only on this computer, and only when it can read what is saved there", () => {
    expect(stuckPlan(skew, w, "", true).put?.label).toBe("Put v0.32.0 on this computer");
    expect(stuckPlan(skew, w, "", false)).toMatchObject({ cannot: expect.stringContaining("v0.33.0 saved") });
    expect(stuckPlan(skew, w, "", false).put).toBe(undefined);
    expect(stuckPlan(skew, w, "").put ?? stuckPlan(skew, w, "").cannot).toBe(undefined);
    const far = stuckPlan(skew, { ...w, local: false, host: "box" }, "", true);
    expect([far.put, far.cannot]).toEqual([undefined, undefined]);
    expect(far.text).toContain("smithy on box is v0.33.0");
  });
});

describe("the daemon's one-click update", () => {
  it("posts /v1/update and waits for hello to answer with this build's version", async () => {
    const calls: string[] = [];
    const versions = ["0.31.0", "", "0.32.0"];
    setTransport({
      fetch: (async (u: string, init?: RequestInit) => {
        calls.push(`${init?.method ?? "GET"} ${u}`);
        if (String(u).endsWith("/v1/update")) return new Response('{"started":"smithy update"}', { status: 202 });
        const v = versions.shift();
        return v ? new Response(JSON.stringify({ smithy: true, version: v })) : new Response("", { status: 502 });
      }) as typeof fetch,
    });
    expect(await updateDaemon("", "0.32.0", "127.0.0.1", 1)).toBe("");
    expect(calls).toEqual(["POST /v1/update", "GET /v1/hello", "GET /v1/hello", "GET /v1/hello"]);
  });

  it("ends on a newer version too, and says which one stayed", async () => {
    const on = (version: string) =>
      setTransport({
        fetch: (async (u: string) =>
          new Response(JSON.stringify(String(u).endsWith("/v1/update") ? {} : { version }))) as typeof fetch,
      });
    on("0.34.0");
    expect(await updateDaemon("", "0.32.0", "box", 1)).toBe("");
    on("0.31.0");
    vi.useFakeTimers();
    const said = updateDaemon("", "0.32.0", "box", 90_000);
    await vi.runAllTimersAsync();
    vi.useRealTimers();
    expect(await said).toContain("is still v0.31.0");
  });

  it("shows only the daemon's sentence when that copy cannot update itself", async () => {
    const error = "Homebrew installed this smithy: run brew upgrade sthbryan/tap/smithy-cli.";
    setTransport({
      fetch: (async () => new Response(JSON.stringify({ error }), { status: 409 })) as typeof fetch,
    });
    expect(await updateDaemon("", "0.32.0", "box", 1)).toBe(error);
  });

  it("says what to run when the daemon refuses", async () => {
    setTransport({
      fetch: (async () =>
        new Response('{"error":"this needs this machine\'s daemon token"}', { status: 403 })) as typeof fetch,
    });
    expect(await updateDaemon("", "0.32.0", "box", 1)).toBe(
      "this needs this machine's daemon token. Run smithy update on box, then reload.",
    );
  });
});
