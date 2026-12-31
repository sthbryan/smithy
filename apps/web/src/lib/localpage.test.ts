import { describe, expect, it } from "vitest";
import { localPage, pagesIn, pagesOf, rights, SANDBOX, short, typedPage } from "./localpage";
import type { Item } from "./store";

const APP = "http://127.0.0.1:7477";

describe("a page of this machine", () => {
  it("is on localhost or 127.0.0.1, over http or https", () => {
    expect(localPage("http://localhost:5173", APP)).toBe("http://localhost:5173/");
    expect(localPage("https://127.0.0.1:8443/a?b#c", APP)).toBe("https://127.0.0.1:8443/a?b#c");
    for (const u of [
      "https://example.com/",
      "http://localhost.evil.dev/",
      "http://127.0.0.1.evil.dev/",
      "http://me:pw@localhost:3000/",
      "http://192.168.1.4:3000/",
      "javascript:alert(1)//localhost",
      "file:///etc/passwd",
      "tauri://localhost/",
      "",
    ])
      expect(localPage(u, APP), u).toBe("");
  });
  it("opens where a server that listens everywhere can be reached", () => {
    for (const h of ["0.0.0.0", "[::]", "[::1]"])
      expect(localPage(`http://${h}:8000/x`, APP)).toBe("http://localhost:8000/x");
  });
  it("is never Smithy itself, by any of its names: with its own origin the frame could reach the token", () => {
    for (const h of ["localhost", "127.0.0.1", "0.0.0.0", "[::1]"])
      expect(localPage(`http://${h}:7477/a/x/`, APP)).toBe("");
    expect(localPage("http://localhost/", "http://127.0.0.1")).toBe("");
    expect(localPage("http://localhost:7477/", "https://box.ts.net")).not.toBe("");
  });
  it("can be written the short way", () => {
    for (const [t, u] of [
      ["5173", "http://localhost:5173/"],
      [":5173/about", "http://localhost:5173/about"],
      ["localhost:5173", "http://localhost:5173/"],
      [" 127.0.0.1:80/x ", "http://127.0.0.1/x"],
      ["https://localhost:1/", "https://localhost:1/"],
      ["example.com", ""],
      ["https://example.com", ""],
      ["", ""],
    ])
      expect(typedPage(t, APP), t).toBe(u);
    expect(short("http://localhost:5173/")).toBe("localhost:5173");
  });
  it("runs with no way to the window it is in", () => {
    const l = SANDBOX.split(" ");
    for (const x of ["allow-top-navigation", "allow-top-navigation-by-user-activation", "allow-modals"])
      expect(l).not.toContain(x);
  });

  it("opens no window from the desktop app, which would hand it to the browser unpressed", () => {
    expect(rights(SANDBOX, {})).toBe(SANDBOX);
    const l = rights(SANDBOX, { __SMITHY_SHELL__: {} });
    expect(l).not.toContain("popups");
    expect(l).toContain("allow-scripts allow-same-origin allow-forms allow-downloads");
  });
});

describe("the pages a chat names", () => {
  it("are read out of a sentence, and out of what a terminal prints", () => {
    expect(pagesIn("Open http://localhost:5173/a. Or (http://127.0.0.1:3000), or **http://localhost:4000**!")).toEqual([
      "http://localhost:5173/a",
      "http://127.0.0.1:3000/",
      "http://localhost:4000/",
    ]);
    expect(pagesIn("  \x1b[32m➜\x1b[39m  Local: \x1b[36mhttp://localhost:\x1b[1m5173\x1b[22m/\x1b[39m\n")).toEqual([
      "http://localhost:5173/",
    ]);
    expect(pagesIn("http://localhost.evil.dev http://localhost@evil.dev http://localhost:80@evil.dev")).toEqual([]);
  });
  it("are one for each server: what the agent wrote last, before what a command printed", () => {
    const tool = (output: string) => ({ kind: "tools" as const, tools: [{ name: "Bash", output }] });
    const text = (t: string) => ({ kind: "text" as const, text: t });
    const items: Item[] = [
      { kind: "you", text: "http://localhost:9999", at: "" },
      { kind: "agent", at: "", parts: [tool("http://localhost:5173/\nGET http://localhost:5173/api"), text("hi")] },
      { kind: "shell", at: "", x: { cmd: "x", code: 0, lines: [{ text: "on http://0.0.0.0:8000/" }] } },
    ];
    expect(pagesOf(items)).toEqual(["http://localhost:8000/", "http://localhost:5173/"]);
    items.push({
      kind: "agent",
      at: "",
      parts: [text("See http://localhost:5173/new"), tool("http://localhost:5173/")],
    });
    expect(pagesOf(items)).toEqual(["http://localhost:5173/new", "http://localhost:8000/"]);
  });
});
