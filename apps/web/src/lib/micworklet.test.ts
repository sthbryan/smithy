import { expect, it, vi } from "vitest";

// The worklet runs in its own world: here it gets a small one.
it.each([48000, 44100, 16000])("brings %i samples a second to 16000 with the tone it had", async (rate) => {
  type Msg = { pcm: Int16Array; peak: number };
  const got: Msg[] = [];
  let made: { process: (x: Float32Array[][]) => boolean } | undefined;
  vi.stubGlobal("sampleRate", rate);
  vi.stubGlobal(
    "AudioWorkletProcessor",
    class {
      port = { postMessage: (m: Msg) => got.push(m) };
    },
  );
  vi.stubGlobal("registerProcessor", (_: string, C: new () => NonNullable<typeof made>) => (made = new C()));
  vi.resetModules();
  // @ts-expect-error plain JavaScript, served as it is
  await import("./micworklet.js");
  const hz = 440;
  for (let i = 0; i < rate; i += 128)
    made!.process([
      [Float32Array.from({ length: 128 }, (_, k) => 0.5 * Math.sin((2 * Math.PI * hz * (i + k)) / rate))],
    ]);
  expect(made!.process([[]])).toBe(true);
  vi.unstubAllGlobals();
  const pcm = got.flatMap((m) => [...m.pcm]);
  expect(pcm.length).toBeGreaterThanOrEqual(15200);
  expect(pcm.length).toBeLessThanOrEqual(16800);
  const off = pcm.map((v, i) => Math.abs(v / 32767 - 0.5 * Math.sin((2 * Math.PI * hz * i) / 16000)));
  expect(Math.max(...off)).toBeLessThan(0.01);
  expect(got[0].peak).toBeCloseTo(0.5, 2);
});
