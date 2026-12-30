import { afterEach, describe, expect, it, vi } from "vitest";
import {
  addProject,
  takenBy,
  currentOf,
  groupAgents,
  nestKnown,
  projectOf,
  startDir,
  type Known,
  scratch,
} from "./projects";
import type { Ready } from "./setup";
import type { Sess } from "./store";

const r = (name: string, kind: "cli" | "api", ready: boolean, fix = ""): Ready => ({
  name,
  kind,
  ready,
  detail: "/bin/" + name,
  fix,
});
const s = (id: string, status: Sess["status"], updated: string, dir = "/w/a"): Sess => ({
  id,
  agent: "claude",
  dir,
  title: id,
  status,
  created: updated,
  updated,
});

describe("groupAgents", () => {
  it("splits ready CLIs, ready API agents and missing ones with their fix", () => {
    const g = groupAgents(
      [
        r("claude", "cli", true),
        r("codex", "cli", false, "npm i -g codex"),
        r("api:openai", "api", true),
        r("api:deepseek", "api", false, "smithy auth set deepseek"),
      ],
      [],
    );
    expect(g.clis.map((x) => x.name)).toEqual(["claude"]);
    expect(g.apis.map((x) => x.name)).toEqual(["api:openai"]);
    expect(g.missing.map((x) => [x.name, x.fix])).toEqual([
      ["codex", "npm i -g codex"],
      ["api:deepseek", "smithy auth set deepseek"],
    ]);
  });
  it("puts working sessions first, then the most recent", () => {
    const g = groupAgents(
      [],
      [
        s("old", "done", "2026-01-01"),
        s("run", "working", "2025-01-01"),
        s("new", "done", "2026-02-01"),
        s("ask", "needs_you", "2024-01-01"),
      ],
    );
    expect(g.sessions.map((x) => x.id)).toEqual(["run", "ask", "new", "old"]);
  });
});

describe("projects", () => {
  const l = {
    projects: [
      { dir: "/w/a", name: "a" },
      { dir: "/w/b", name: "b" },
    ],
    default: "/w/b",
  };
  it("names a session's project by its folder, or the folder's base name", () => {
    expect(projectOf(l, "/w/a")).toBe("a");
    expect(projectOf(l, "/x/other")).toBe("other");
  });
  it("starts in the remembered project, else the default, else the first", () => {
    expect(startDir(l, "/w/a")).toBe("/w/a");
    expect(startDir(l, "/gone")).toBe("/w/b");
    expect(startDir({ projects: l.projects }, "")).toBe("/w/a");
    expect(startDir({ projects: [] }, "")).toBe("");
  });
});

describe("known projects", () => {
  const k = (dir: string, extra: Partial<Known> = {}): Known => ({
    dir,
    name: dir.split("/").pop() ?? dir,
    sessions: 0,
    ...extra,
  });
  const l = {
    projects: [],
    known: [k("/c", { repos: ["/c/a"] }), k("/b", { git: true }), k("/c/a", { git: true, parent: "/c" })],
  };
  it("nests each repo under its parent folder", () => {
    expect(nestKnown(l.known).map((r) => [r.k.dir, r.nested])).toEqual([
      ["/c", false],
      ["/c/a", true],
      ["/b", false],
    ]);
  });
  it("starts in a switched-to project even when it is not pinned", () => {
    expect(startDir(l, "/c/a")).toBe("/c/a");
  });
  it("finds the current project of a folder inside it", () => {
    expect(currentOf(l.known, "/c/a/sub")).toBe("/c/a");
    expect(currentOf(l.known, "/elsewhere")).toBe("");
  });
});

describe("scratch", () => {
  it("tells a project from a folder made for a while", () => {
    const made = ["/tmp/bp/x", "/private/tmp/x", "/home/a/.smithy/auto/show/1/tree", "/work/worktrees/app-feat"];
    expect(made.map(scratch)).toEqual([true, true, true, true]);
    expect(["/work/app", "/Users/a/tmp/app", "/Users/a/worktrees-app"].map(scratch)).toEqual([false, false, false]);
  });
});

describe("addProject", () => {
  afterEach(() => void vi.unstubAllGlobals());
  const daemon = (status: number, body: unknown) => {
    const f = vi.fn(async (_: unknown, _i?: RequestInit) => new Response(JSON.stringify(body), { status }));
    vi.stubGlobal("fetch", f);
    return () => JSON.parse(String(f.mock.calls[0][1]?.body));
  };
  it("adds the folder, or makes one inside it", async () => {
    const sent = daemon(200, { projects: [] });
    await addProject("/h/code");
    expect(sent()).toEqual({ dir: "/h/code", default: false });
    const made = daemon(200, { projects: [] });
    // No "dir": a daemon that cannot make folders refuses it, and does not add the one around it.
    await addProject("/h", true, "garden");
    expect(made()).toEqual({ in: "/h", new: "garden", default: true });
  });
  it("says which folder has the name", async () => {
    daemon(409, { error: "There is already a folder named garden here.", field: "name", dir: "/h/garden" });
    const e = await addProject("/h", false, "garden").catch((x) => x);
    expect([e.message, takenBy(e)]).toEqual(["There is already a folder named garden here.", "/h/garden"]);
    daemon(400, { error: "Give the folder a name." });
    expect(takenBy(await addProject("/h", false, "x").catch((y) => y))).toBe("");
  });
});
