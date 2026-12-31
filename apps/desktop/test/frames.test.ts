import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const dir = new URL("../src-tauri/", import.meta.url);

// A page beside a chat runs in a frame of the window (ADR 0030). Tauri refuses a command from any other address than the
// app's own unless a capability names it under "remote".
describe("a page in a frame of the window", () => {
  it("has no command: no capability names a remote address", () => {
    for (const f of readdirSync(new URL("capabilities/", dir)).filter((f) => f.endsWith(".json")))
      expect(JSON.parse(readFileSync(new URL("capabilities/" + f, dir), "utf8")), f).not.toHaveProperty("remote");
  });
  it("gets neither the token nor the bridge: the script of the window runs in the top page alone", () => {
    expect(readFileSync(new URL("src/lib.rs", dir), "utf8")).toContain('"if (window === window.top) {{');
  });
});
