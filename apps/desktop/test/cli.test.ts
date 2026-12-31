import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
// @ts-expect-error a plain script, no types
import { ARCHIVES, check, runs, starts, sumOf, unpack } from "../scripts/cli.mjs";

const workflow = readFileSync(new URL("../../../.github/workflows/apps.yml", import.meta.url), "utf8");
let dir = "";
beforeEach(() => (dir = mkdtempSync(join(tmpdir(), "smithy-cli-test-"))));
afterEach(() => rmSync(dir, { recursive: true, force: true }));

// release writes a release's archive and checksums.txt, with scripts for programs.
function release(platform: string, sum = "") {
  const from = join(dir, "from");
  mkdirSync(from);
  for (const p of ["smithy", "smithy-md", "smithy-ai", "rg"]) {
    writeFileSync(join(from, p), "#!/bin/sh\necho 0.33.0\n");
    chmodSync(join(from, p), 0o755);
  }
  writeFileSync(join(from, "LICENSE"), "");
  writeFileSync(join(from, "ripgrep-LICENSE.txt"), "");
  writeFileSync(join(from, "smithy-skills.tar.gz"), "");
  const name = ARCHIVES[platform];
  execFileSync("tar", ["-czf", join(dir, name), "-C", from, "."]);
  const got = createHash("sha256").update(readFileSync(join(dir, name))).digest("hex");
  writeFileSync(join(dir, "checksums.txt"), `${"0".repeat(64)}  other.tar.gz\n${sum || got}  ${name}\n`);
}

describe("the CLI the app carries", () => {
  it("is the archive the release workflow builds for that platform", () => {
    const built = readFileSync(new URL("../../../tools/scripts/release-build.sh", import.meta.url), "utf8");
    for (const m of workflow.matchAll(/platform: (\S+), cli: (\S+) }/g)) {
      expect(ARCHIVES[m[1]]).toBe(m[2]);
      const [, os, arch] = /^smithy-(\w+)-(\w+)\./.exec(m[2])!;
      expect(built).toContain(`${os}/${arch}`);
    }
    expect([...workflow.matchAll(/, cli: /g)]).toHaveLength(3);
  });

  it("replaces an older one, keeps the README and can run", () => {
    release("darwin-aarch64");
    const to = join(dir, "cli");
    mkdirSync(to);
    writeFileSync(join(to, "README.md"), "kept");
    writeFileSync(join(to, "old"), "");
    unpack("darwin-aarch64", dir, to);
    expect(readdirSync(to).sort()).toEqual(["LICENSE", "README.md", "rg", "ripgrep-LICENSE.txt", "smithy", "smithy-ai", "smithy-md", "smithy-skills.tar.gz"]);
    expect(statSync(join(to, "smithy")).mode & 0o111).toBe(0o111);
    expect(runs(join(to, "smithy"), "0.33.0")).toBe("0.33.0");
    expect(() => runs(join(to, "smithy"), "0.34.0")).toThrow("not 0.34.0");
    starts(join(to, "rg"));
    chmodSync(join(to, "rg"), 0o644);
    expect(() => starts(join(to, "rg"))).toThrow("does not run");
  });

  it("refuses an archive that is not the release's", () => {
    release("linux-x86_64", "1".repeat(64));
    expect(() => unpack("linux-x86_64", dir, join(dir, "cli"))).toThrow("does not match checksums.txt");
    expect(sumOf("ab  x.zip\ncd *y.zip\n", "y.zip")).toBe("cd");
    expect(sumOf("ab  x.zip", "z.zip")).toBe("");
  });

  it("is looked for inside the finished installers", () => {
    release("darwin-aarch64");
    const app = join(dir, "app/smithy.app/Contents/Resources");
    mkdirSync(app, { recursive: true });
    const pack = () => execFileSync("tar", ["-czf", join(dir, "smithy-desktop-darwin-aarch64.app.tar.gz"), "-C", join(dir, "app"), "smithy.app"]);
    expect(() => check("darwin-aarch64", dir, "0.33.0")).toThrow("no installer");
    pack();
    expect(() => check("darwin-aarch64", dir, "0.33.0")).toThrow("carries no smithy");
    unpack("darwin-aarch64", dir, join(app, "cli"));
    pack();
    check("darwin-aarch64", dir, "0.33.0");
    rmSync(join(app, "cli/smithy-skills.tar.gz"));
    pack();
    expect(() => check("darwin-aarch64", dir, "0.33.0")).toThrow("carries no smithy-skills.tar.gz");
  });

  it.skipIf(process.platform === "win32")("is not touched by the packer of the AppImage", () => {
    expect(workflow).toContain("PATCHELF: ${{ github.workspace }}/apps/desktop/scripts/patchelf.sh");
    release("linux-x86_64");
    unpack("linux-x86_64", dir, join(dir, "cli"));
    const was = readFileSync(join(dir, "cli/rg"));
    execFileSync(fileURLToPath(new URL("../scripts/patchelf.sh", import.meta.url)), ["--set-rpath", "$ORIGIN/../..", join(dir, "cli/rg")]);
    expect(readFileSync(join(dir, "cli/rg"))).toEqual(was);
  });

  it.skipIf(process.platform === "win32")("is found in an AppImage, which unpacks itself where it runs, in a folder given as the workflow does", () => {
    release("linux-x86_64");
    unpack("linux-x86_64", dir, join(dir, "root/usr/lib/Smithy/cli"));
    writeFileSync(join(dir, "smithy-desktop-linux-x86_64.AppImage"), `#!/bin/sh\n[ "$1" = --appimage-extract ] && cp -R "${dir}/root" squashfs-root\n`);
    const was = process.cwd();
    process.chdir(join(dir, ".."));
    try {
      check("linux-x86_64", basename(dir), "0.33.0");
    } finally {
      process.chdir(was);
    }
  });
});
