import { afterEach, describe, expect, it, vi } from "vitest";
import type { Dictation } from "./api.gen";
import {
  base64,
  blocked,
  insert,
  load,
  NoEngine,
  next,
  noMic,
  type Phase,
  RATE,
  refused,
  talk,
  writeDown,
} from "./dictation";

afterEach(() => vi.unstubAllGlobals());
const tick = () => new Promise((ok) => setTimeout(ok));

// world is a talk whose microphone and engine answer when the test says so.
function world(most = 180) {
  const log: string[] = [];
  const w = {
    log,
    closed: 0,
    hear: (_n: number, _peak = 0.5) => {},
    gone: () => {},
    open: (_e?: Error) => {},
    answer: (_t: string | Error) => {},
    sound: 0,
    engine: "",
    aborted: () => false,
  };
  const t = talk(
    {
      most,
      listen: (heard, gone) =>
        new Promise((ok, no) => {
          w.hear = (n, peak = 0.5) => heard(new Int16Array(n), peak);
          w.gone = gone;
          w.open = (e) => (e ? no(e) : ok({ close: () => void w.closed++ }));
        }),
      write: (parts, signal, engine) =>
        new Promise((ok, no) => {
          w.engine = engine ?? "";
          w.sound = parts.reduce((n, p) => n + p.length, 0);
          w.aborted = () => signal.aborted;
          w.answer = (x) => (typeof x === "string" ? ok({ text: x, engine: "TinyASR", note: "", ms: 1 }) : no(x));
        }),
    },
    {
      phase: (p: Phase) => log.push(p || "idle"),
      level: () => {},
      seconds: (n) => log.push(n + "s"),
      text: (x) => log.push("text: " + x.text),
      error: (x) => log.push("error: " + x),
      noEngine: () => log.push("no engine"),
    },
  );
  return { t, w, log };
}

describe("talk", () => {
  it("listens on the first press, writes on the second", async () => {
    const { t, w, log } = world();
    t.press();
    w.open();
    await tick();
    w.hear(RATE);
    t.press();
    expect(w.closed).toBe(1);
    expect(w.sound).toBe(RATE);
    t.press(); // while it writes there is nothing to press
    w.answer("ya hice el merge");
    await tick();
    expect(log).toEqual(["opening", "0s", "listening", "1s", "writing", "idle", "text: ya hice el merge"]);
  });
  it("lets go of a microphone that opens after giving up", async () => {
    const { t, w, log } = world();
    t.press();
    t.cancel();
    w.open();
    await tick();
    expect(w.closed).toBe(1);
    expect(log).toEqual(["opening", "idle"]);
  });
  it("gives nothing after Escape, while listening and while writing", async () => {
    const { t, w, log } = world();
    t.press();
    w.open();
    await tick();
    w.hear(RATE);
    t.cancel();
    expect(w.closed).toBe(1);
    t.press();
    w.open();
    await tick();
    w.hear(800);
    void t.finish();
    t.cancel();
    expect(w.aborted()).toBe(true);
    w.answer("too late");
    await tick();
    expect(log.at(-1)).toBe("idle");
    expect(log.some((x) => /text|error/.test(x))).toBe(false);
  });
  it("keeps what was said when it could not be written, and tries again", async () => {
    const { t, w, log } = world();
    t.press();
    w.open();
    await tick();
    w.hear(800);
    void t.finish();
    w.answer(new NoEngine());
    await tick();
    expect(log.slice(-2)).toEqual(["kept", "no engine"]);
    void t.finish();
    expect(w.sound).toBe(800);
    w.answer(new Error("Hex: busy"));
    await tick();
    expect(log.slice(-2)).toEqual(["kept", "error: Hex: busy"]);
    void t.finish("tinyasr");
    expect(w.engine).toBe("tinyasr");
    w.answer("hola");
    await tick();
    expect(log.at(-1)).toBe("text: hola");
  });
  it("writes by itself at the limit and when the microphone goes", async () => {
    const { t, w } = world(3);
    t.press();
    w.open();
    await tick();
    w.hear(2 * RATE);
    expect(t.phase()).toBe("writing");
    t.cancel();
    t.press();
    w.open();
    await tick();
    w.hear(800);
    w.gone();
    expect(t.phase()).toBe("writing");
  });
  it("says so when no words were heard, and when it may not listen", async () => {
    vi.stubGlobal("window", {});
    const { t, w, log } = world();
    t.press();
    w.open();
    await tick();
    w.hear(800);
    void t.finish();
    w.answer("");
    await tick();
    expect(log.at(-1)).toMatch(/^error: No words/);
    t.press();
    w.open(Object.assign(new Error("Permission denied"), { name: "NotAllowedError" }));
    await tick();
    expect(log.slice(-2)).toEqual(["idle", expect.stringContaining("beside the address")]);
  });
});

describe("the engine", () => {
  const d = (o: Partial<Dictation>) =>
    ({ engine: "auto", next: "", language: "auto", speaks: "es", hex_why: "", ...o }) as Dictation;
  it("says why a chosen one cannot be asked, and not when a download helps", () => {
    expect(blocked(d({}), false)).toBe("");
    expect(blocked(d({ engine: "tinyasr" }), false)).toBe("");
    expect(blocked(d({ engine: "hex", next: "hex" }), false)).toBe("");
    expect(blocked(d({ engine: "hex" }), false)).toMatch(/not on the computer/);
    expect(blocked(d({ engine: "hex", hex_why: "No model yet." }), false)).toBe("No model yet.");
    expect(blocked(d({ engine: "mac", next: "mac" }), false)).toMatch(/only in Smithy's Mac app/);
    expect(blocked(d({ engine: "mac", next: "mac" }), true)).toBe("");
    expect(next({ hex: false, ready: true } as Dictation)).toBe("tinyasr"); // an older daemon
  });
  it("says what one of one's own still needs", () => {
    const own = (o: object) => blocked(d({ next: "server", ...o }), false);
    expect(own({ engine: "server", server: { url: "" } })).toMatch(/no address yet/);
    expect(own({ engine: "server", server: { url: "https://speech.example/v1" } })).toBe("");
    expect(own({ engine: "command", command: { line: "", why: "it has no command yet" } })).toMatch(/no command yet/);
    expect(own({ engine: "command", command: { line: "x {file}", why: "there is no program x" } })).toBe(
      "You chose a program of your own, and there is no program x.",
    );
    expect(own({ engine: "command", command: { line: "x {file}", why: "" } })).toBe("");
    expect(own({ engine: "whistle", whistle: { ready: false } })).toMatch(/not downloaded yet/);
    expect(own({ engine: "whistle", whistle: { ready: true } })).toBe("");
    expect(own({ engine: "bloodasr", bloodasr: { ready: false } })).toMatch(/not downloaded yet for the language/);
    expect(own({ engine: "bloodasr", bloodasr: { ready: true } })).toBe("");
    expect(own({ engine: "bloodasr" })).toMatch(/not downloaded/); // an older daemon
  });
  it("is the Mac itself in the Mac app, told one language", async () => {
    const invoke = vi.fn(async () => "hola");
    vi.stubGlobal("window", { __SMITHY_TRANSPORT__: {}, __TAURI__: { core: { invoke } } });
    const asked: unknown[] = [];
    vi.stubGlobal("fetch", async (_: string, init?: RequestInit) => {
      if (init?.method !== "POST") return Response.json(d({ engine: "mac", next: "mac" }));
      asked.push(JSON.parse(String(init.body)));
      return Response.json({ text: "hi", engine: "TinyASR" });
    });
    await load();
    const sound = [new Int16Array([1])];
    expect(await writeDown(sound, new AbortController().signal)).toMatchObject({
      text: "hola",
      engine: "The Mac's own recognizer",
    });
    expect(invoke.mock.calls).toEqual([["mac_hear", { sound: "AQA=", lang: "es" }]]);
    expect(await writeDown(sound, new AbortController().signal, "tinyasr")).toMatchObject({ engine: "TinyASR" });
    expect(asked).toEqual([{ sound: "AQA=", engine: "tinyasr" }]);
  });
});

describe("noMic", () => {
  const devices = (...kinds: string[]) => ({
    getUserMedia: () => Promise.reject(new Error("not asked here")),
    enumerateDevices: () => Promise.resolve(kinds.map((kind) => ({ kind, label: "" }) as MediaDeviceInfo)),
  });
  it("is empty only where a page can listen", async () => {
    expect(await noMic({ isSecureContext: true, navigator: { mediaDevices: devices("audioinput") } })).toBe("");
    expect(await noMic({ isSecureContext: true, navigator: { mediaDevices: devices("videoinput") } })).toMatch(
      /connected/,
    );
    expect(await noMic({ isSecureContext: true, navigator: {} })).toMatch(/browser/);
    expect(await noMic({ isSecureContext: false, navigator: {} })).toMatch(/https/);
  });
});

describe("refused", () => {
  const no = (message = "") => Object.assign(new Error(message), { name: "NotAllowedError" });
  it("says where to give the permission back", () => {
    expect(refused(no(), { __SMITHY_SHELL__: {} }, "Macintosh")).toMatch(
      /System Settings > Privacy & Security > Microphone/,
    );
    expect(refused(no("Permission denied by system"), {}, "Macintosh")).toMatch(/System Settings/);
    expect(refused(no("Permission denied"), {}, "Macintosh")).toMatch(/browser's settings/);
    expect(refused(Object.assign(new Error(), { name: "NotReadableError" }), {}, "")).toMatch(/Another app/);
  });
});

it("insert puts words where the cursor is, with the spaces they need", () => {
  expect(insert("", 0, 0, "Hola.")).toEqual({ text: "Hola.", caret: 5 });
  expect(insert("fix it", 6, 6, "now")).toEqual({ text: "fix it now", caret: 10 });
  expect(insert("fix  please", 4, 4, "it")).toEqual({ text: "fix it please", caret: 6 });
  expect(insert("fix (), ok", 5, 5, "it")).toEqual({ text: "fix (it), ok", caret: 7 });
  expect(insert("say this now", 4, 8, "that")).toEqual({ text: "say that now", caret: 8 });
});

it("base64 is 16 bits with the low byte first", () => {
  expect([...atob(base64([new Int16Array([1, -2]), new Int16Array([256])]))].map((c) => c.charCodeAt(0))).toEqual([
    1, 0, 254, 255, 0, 1,
  ]);
});
