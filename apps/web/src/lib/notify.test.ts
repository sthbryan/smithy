import { beforeEach, describe, expect, it, vi } from "vitest";
import { toast, toasts, untoast, untoastAbout } from "../kit/notices";
import { toneOf, why } from "./notify";

describe("notices", () => {
  beforeEach(() => [...toasts].forEach((t) => untoast(t.id)));
  it("picks the kind from the message", () => {
    expect(toneOf("Copied.")).toBe("ok");
    expect(toneOf("error: HTTP 500")).toBe("fail");
    expect(toneOf("Could not copy.")).toBe("fail");
    expect(toneOf("Warning: low disk")).toBe("warn");
    expect(toneOf("Syncing the board…")).toBe("load");
  });
  it("reads an error's cause", () => expect(why(new Error("boom"))).toBe("boom"));
  it("keeps the newest first, one of each, six at most", () => {
    for (const t of "abcdefg") toast({ k: "ok", t });
    toast({ k: "ok", t: "c" });
    expect(toasts.map((t) => t.t)).toEqual(["c", "g", "f", "e", "d", "b"]);
  });
  it("offers Undo", async () => {
    const { notifyUndo } = await import("./notify");
    const undo = vi.fn();
    await notifyUndo("Archived", undo);
    toasts[0].act![1]();
    expect(undo).toHaveBeenCalledOnce();
  });
  it("keeps one notice about each thing, and takes it away when it is over", () => {
    toast({ k: "news", t: "docs answered", about: "a" });
    toast({ k: "news", t: "reviewer asks you", about: "b" });
    toast({ k: "news", t: "docs answered", d: "again", about: "a" });
    expect(toasts.map((t) => t.about + (t.d ?? ""))).toEqual(["aagain", "b"]);
    untoastAbout("a");
    expect(toasts.map((t) => t.about)).toEqual(["b"]);
  });
});
