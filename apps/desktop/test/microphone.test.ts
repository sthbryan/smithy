import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const tauri = (f: string) => readFileSync(new URL("../src-tauri/" + f, import.meta.url), "utf8");

// Without the first WebKit hides the microphone from the page; without the second macOS refuses it to a hardened app.
it("the Mac app says why it listens and is allowed to", () => {
  expect(tauri("Info.plist")).toMatch(/<key>NSMicrophoneUsageDescription<\/key>\s*<string>[^<]{20,}</);
  // macOS ends an app that asks for this without a reason (src/speech.rs).
  expect(tauri("Info.plist")).toMatch(/<key>NSSpeechRecognitionUsageDescription<\/key>\s*<string>[^<]{20,}</);
  const { entitlements } = JSON.parse(tauri("tauri.conf.json")).bundle.macOS;
  expect(tauri(entitlements)).toMatch(/<key>com\.apple\.security\.device\.audio-input<\/key>\s*<true\/>/);
});
