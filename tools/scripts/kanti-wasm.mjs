// Takes the voice smithy embeds (ADR 0029), Kanti Tiny as WebAssembly, out of its makers' npm package, into
// apps/cli/internal/surface/speech/kanti.wasm.gz, with its licenses beside it. Nothing of the package is run.
// Usage: node tools/scripts/kanti-wasm.mjs (needs tar). The module's sha256 is
// 3cc0ec89919f34b0c931c867379850e14a517df19ead7635250d8c91af57e258.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { gunzipSync, gzipSync } from "node:zlib";

const version = "1.0.4";
const want = "48815d6b9981d0c16c323744a3dbc314aa09e24e5d7eb12c20708b8d89a8b595";
const out = new URL("../../apps/cli/internal/surface/speech/", import.meta.url);
const sum = (b) => createHash("sha256").update(b).digest("hex");

const res = await fetch(`https://registry.npmjs.org/kanti-tts/-/kanti-tts-${version}.tgz`);
const pack = Buffer.from(await res.arrayBuffer());
if (sum(pack) !== want) throw new Error("the package is not the pinned one: " + sum(pack));
const tmp = mkdtempSync(join(tmpdir(), "kanti-"));
try {
  writeFileSync(join(tmp, "k.tgz"), pack);
  execFileSync("tar", ["xzf", "k.tgz"], { cwd: tmp });
  const text = (f) => readFileSync(join(tmp, "package", f), "utf8");
  // voice.js is one string of code that holds the builds in base64: the code of each, and the weights that go at `at` in all.
  const code = JSON.parse(text("voice.js").match(/^export default ("(?:[^"\\]|\\.)*")/m)[1]);
  const build = JSON.parse(code.match(/= (\{"scalar".*?\}\})\[/)[1]).simd128;
  const open = (b64) => gunzipSync(Buffer.from(b64, "base64"));
  const body = open(build.data);
  const weights = open(code.match(/inflate\("([^"]+)"\)/)[1]);
  const wasm = Buffer.concat([body.subarray(0, build.at), weights, body.subarray(build.at)]);
  writeFileSync(new URL("kanti.wasm.gz", out), gzipSync(wasm, { level: 9 }));
  writeFileSync(
    new URL("LICENSE-kanti.txt", out),
    [`The voice Kanti Tiny ${version}, https://github.com/kantiai/kanti-tts, is part of smithy.`, text("NOTICE"), text("CMUDICT-LICENSE"), text("LICENSE")]
      .map((t) => t.trim() + "\n")
      .join("\n" + "-".repeat(80) + "\n\n"),
  );
  console.log(sum(wasm));
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
