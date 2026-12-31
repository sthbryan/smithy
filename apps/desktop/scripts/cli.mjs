// The smithy CLI the desktop app carries (src-tauri/resources/cli):
//   node scripts/cli.mjs local                             build it from this checkout, for this computer
//   node scripts/cli.mjs unpack <platform> <dir> <version> take the archive in <dir>, checked against its checksums.txt
//   node scripts/cli.mjs check <platform> <dir> <version>  open the finished installers in <dir> and run the one inside
import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { assetName } from "./release.mjs";

// ARCHIVES is the CLI's release archive for each desktop platform (tools/scripts/release-build.sh).
export const ARCHIVES = {
  "darwin-aarch64": "smithy-darwin-arm64.tar.gz",
  "darwin-x86_64": "smithy-darwin-amd64.tar.gz",
  "linux-aarch64": "smithy-linux-arm64.tar.gz",
  "linux-x86_64": "smithy-linux-amd64.tar.gz",
  "windows-x86_64": "smithy-windows-amd64.zip",
};
const PROGRAMS = ["smithy", "smithy-md", "smithy-ai", "rg"];
const FILES = ["LICENSE", "ripgrep-LICENSE.txt", "smithy-skills.tar.gz"];
const KEPT = "README.md";
const HERE = fileURLToPath(new URL("../src-tauri/resources/cli", import.meta.url));

const exe = (platform) => (platform.startsWith("windows") ? ".exe" : "");

// sumOf is a file's sum in a checksums.txt, "" when it has none.
export const sumOf = (sums, name) =>
  sums
    .split("\n")
    .map((l) => l.trim().split(/\s+/))
    .find((f) => f[1]?.replace(/^\*/, "") === name)?.[0] ?? "";

// untar unpacks a .tar.gz or, with Windows' own tar, a .zip (Git Bash's tar reads neither C: nor zip).
function untar(file, to) {
  const tar = process.platform === "win32" ? join(process.env.SystemRoot, "System32", "tar.exe") : "tar";
  execFileSync(tar, ["-xf", file, "-C", to]);
}

// unpack replaces what is in to with the archive's files, and refuses one that is not the release's.
export function unpack(platform, dir, to = HERE) {
  const name = ARCHIVES[platform];
  if (!name) throw new Error(`no smithy for ${platform}`);
  const want = sumOf(readFileSync(join(dir, "checksums.txt"), "utf8"), name);
  const got = createHash("sha256").update(readFileSync(join(dir, name))).digest("hex");
  if (!want || want !== got) throw new Error(`${name} does not match checksums.txt`);
  mkdirSync(to, { recursive: true });
  for (const f of readdirSync(to)) if (f !== KEPT) rmSync(join(to, f), { recursive: true });
  untar(join(dir, name), to);
  for (const p of PROGRAMS) chmodSync(join(to, p + exe(platform)), 0o755);
  for (const f of FILES) if (!existsSync(join(to, f))) throw new Error(`${name} has no ${f}`);
}

// runs asks a smithy for its version, which must be the app's.
export function runs(bin, version) {
  const said = execFileSync(bin, ["version"], { encoding: "utf8", timeout: 60_000 }).trim();
  if (!said.split(/\s+/).some((w) => w.replace(/^v/, "") === version)) throw new Error(`${bin} is "${said}", not ${version}`);
  return said;
}

// starts is whether a program runs at all (smithy-md and smithy-ai have no version to say).
export function starts(bin) {
  const r = spawnSync(bin, ["--version"], { input: "", stdio: ["pipe", "ignore", "ignore"], timeout: 60_000 });
  if (r.error || r.signal) throw new Error(`${bin} does not run: ${r.error?.message ?? r.signal}`);
}

function find(dir, name) {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) {
      const f = find(p, name);
      if (f) return f;
    } else if (e.name === name && dir.endsWith("cli")) return p;
  }
  return "";
}

// OPEN puts what an installer holds in a folder; the function it may return undoes it.
const OPEN = {
  "app.tar.gz": untar,
  dmg: (f, to) => {
    execFileSync("hdiutil", ["attach", "-nobrowse", "-readonly", "-quiet", "-mountpoint", to, f]);
    return () => execFileSync("hdiutil", ["detach", "-quiet", to]);
  },
  AppImage: (f, to) => {
    chmodSync(f, 0o755);
    execFileSync(f, ["--appimage-extract"], { cwd: to, stdio: "ignore" });
  },
  deb: (f, to) => void execFileSync("dpkg-deb", ["-x", f, to]),
  "setup.exe": (f, to) => void execFileSync(f, ["/S", `/D=${to}`], { windowsVerbatimArguments: true }),
};

// check runs the smithy inside every installer: its bits and its signature have to survive the packing.
export function check(platform, dir, version) {
  let seen = 0;
  for (const [ext, open] of Object.entries(OPEN)) {
    const f = resolve(dir, assetName(platform, ext)); // an AppImage unpacks into the folder it runs in
    if (!existsSync(f)) continue;
    const to = mkdtempSync(join(tmpdir(), "smithy-check-"));
    const undo = open(f, to);
    try {
      const bin = find(to, "smithy" + exe(platform));
      if (!bin) throw new Error(`${f} carries no smithy`);
      for (const p of PROGRAMS) starts(join(bin, "..", p + exe(platform)));
      for (const n of FILES) if (!existsSync(join(bin, "..", n))) throw new Error(`${f} carries no ${n}`);
      console.log(`${assetName(platform, ext)}: ${runs(bin, version)}`);
      seen++;
    } finally {
      undo?.();
      rmSync(to, { recursive: true, force: true });
    }
  }
  if (!seen) throw new Error(`no installer for ${platform} in ${dir}`);
}

function local() {
  const root = fileURLToPath(new URL("../../..", import.meta.url));
  const version = readFileSync(join(root, "tools/launcher/VERSION"), "utf8").trim();
  const os = { darwin: "darwin", linux: "linux", win32: "windows" }[process.platform];
  const arch = { arm64: "arm64", x64: "amd64" }[process.arch];
  const out = mkdtempSync(join(tmpdir(), "smithy-cli-"));
  try {
    execFileSync("sh", ["tools/scripts/release-build.sh", version, out], {
      cwd: root,
      env: { ...process.env, SMITHY_TARGETS: `${os}/${arch}` },
      stdio: "inherit",
    });
    const platform = `${os}-${{ arm64: "aarch64", x64: "x86_64" }[process.arch]}`;
    unpack(platform, out);
    console.log(runs(join(HERE, "smithy" + exe(platform)), version));
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [cmd, platform, dir, version] = process.argv.slice(2);
  if (cmd === "local") local();
  else if (cmd === "unpack" && version) {
    unpack(platform, dir);
    console.log(runs(join(HERE, "smithy" + exe(platform)), version));
  } else if (cmd === "check" && version) check(platform, dir, version);
  else {
    console.error("usage: cli.mjs local | unpack <platform> <dir> <version> | check <platform> <dir> <version>");
    process.exit(2);
  }
}
