// Writes name.br (brotli, max quality) next to each compressible file of the build, so the daemon
// serves the bytes as they are. An asset gets name.gz too and loses its original, which the daemon
// unpacks for a client that takes neither (apps/cli/internal/surface/web): the binary weighs less.
import { readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { basename, join } from "node:path";
import { fileURLToPath } from "node:url";
import { brotliCompressSync, constants, gzipSync } from "node:zlib";

const COMPRESSIBLE = /\.(?:js|css|html|svg|json|webmanifest)$/;
const MIN_BYTES = 1024;

export function compress(dir) {
  for (const e of readdirSync(dir, { withFileTypes: true, recursive: true })) {
    if (!e.isFile() || !COMPRESSIBLE.test(e.name)) continue;
    const file = join(e.parentPath, e.name);
    const raw = readFileSync(file);
    if (raw.length < MIN_BYTES) continue;
    const br = brotliCompressSync(raw, {
      params: {
        [constants.BROTLI_PARAM_QUALITY]: constants.BROTLI_MAX_QUALITY,
        [constants.BROTLI_PARAM_SIZE_HINT]: raw.length,
      },
    });
    if (br.length >= raw.length) continue;
    writeFileSync(`${file}.br`, br);
    if (basename(e.parentPath) !== "assets") continue;
    writeFileSync(`${file}.gz`, gzipSync(raw, { level: 9 }));
    rmSync(file);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  compress(fileURLToPath(new URL("../../cli/internal/surface/web/dist/app/", import.meta.url)));
}
