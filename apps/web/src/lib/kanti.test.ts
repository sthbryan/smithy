import { afterEach, describe, expect, it, vi } from "vitest";
import { english, pieces, read } from "./kanti";

describe("Smithy's own voice", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("is for English, and for what is too short to tell only where the device is in English", () => {
    expect(english("The build is green and it is ready for you.", ["es-MX"])).toBe(true);
    expect(english("Listo, ya hice el merge y el build pasó sin errores.", ["en-US"])).toBe(false);
    expect(english("Done.", ["en-US", "es"])).toBe(true);
    expect(english("Done.", ["es-MX", "en"])).toBe(false);
    expect(english("完了しました", ["en-US"])).toBe(false);
  });
  it("gets long paragraphs in pieces, cut where a sentence ends", () => {
    const one = "This is a sentence of some length, as they come. ";
    const p = pieces(["Short.", one.repeat(12).trim(), "word ".repeat(100).trim(), "x".repeat(600)]);
    expect(p[0]).toBe("Short.");
    expect(p[1].endsWith("come.")).toBe(true);
    expect(p.every((x) => x && x.length <= 280)).toBe(true);
    expect(p.join("").replace(/\s/g, "")).toBe(
      ("Short." + one.repeat(12) + "word ".repeat(100) + "x".repeat(600)).replace(/\s/g, ""),
    );
  });

  const ctx = () => {
    const heard: number[] = [];
    const c = {
      state: "running",
      destination: {},
      clock: 0,
      get currentTime() {
        return (c.clock += 1);
      },
      createBuffer: (_: number, n: number, rate: number) => ({ duration: n / rate, copyToChannel: () => {} }),
      createBufferSource: () => ({ buffer: null, connect: () => {}, start: (at: number) => void heard.push(at) }),
      close: async () => void (c.state = "closed"),
    };
    return { c: c as unknown as AudioContext, heard };
  };
  const answers = (...of: [number, object][]) =>
    vi.stubGlobal("fetch", async () => {
      const [status, body] = of.shift() as [number, object];
      return Response.json(body, { status });
    });
  const sound = btoa("\0".repeat(4800));

  it("plays the pieces in turn, and one without words does not end the rest", async () => {
    answers([200, { sound, rate: 24000 }], [422, { error: "nothing" }], [200, { sound, rate: 24000 }]);
    const { c, heard } = ctx();
    await read(c, ["One.", "…", "Two."]);
    expect(heard.length).toBe(2);
    expect(heard[1]).toBeGreaterThan(heard[0]);
    expect(c.state).toBe("closed");
  });
  it("says why when nothing could be read, and stops when it is closed", async () => {
    answers([500, { error: "the voice gave up" }]);
    await expect(read(ctx().c, ["One."])).rejects.toThrow(/gave up/);
    answers([200, { sound, rate: 24000 }]);
    const { c, heard } = ctx();
    void c.close();
    await read(c, ["One.", "Two."]);
    expect(heard).toEqual([]);
  });
});
