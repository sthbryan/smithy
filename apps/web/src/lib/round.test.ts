import { describe, expect, it } from "vitest";
import { common, failures, gather, names, parts, roundAt, roundPath, who } from "./round";
import { blank, type Dec, type Item, type Sess, type Store } from "./store";

const sess = (id: string, bot: string, o: Partial<Sess> = {}) =>
  ({
    id,
    bot,
    round: "r-1",
    title: id,
    dir: "/w",
    agent: "claude",
    status: "done",
    created: id,
    updated: id,
    ...o,
  }) as Sess;
const you = (text: string, by = "local") => ({ kind: "you", text, by, at: "" }) as Item;
const says = (text: string) => ({ kind: "agent", at: "", parts: [{ kind: "text", text }] }) as Item;
const put = (ss: Sess[], convo: Record<string, Item[]>, decisions: Dec[] = []) =>
  ({ ...blank(), sessions: Object.fromEntries(ss.map((s) => [s.id, s])), convo, decisions }) as Store;

describe("a round", () => {
  it("has each bot's answer to its last message, in the order they were asked", () => {
    const st = put(
      [
        sess("s-3", "docs", { status: "working" }),
        sess("s-1", "rita"),
        sess("s-2", "milo", { status: "failed" }),
        sess("s-4", "gone", { archived: true }),
        sess("s-5", "other", { round: "r-2" }),
      ],
      {
        "s-1": [you("Ready?"), says("Yes."), you("Why?"), says("The tests pass.\nNO_REPLY")],
        "s-2": [you("Ready?"), says("NO_REPLY")],
        "s-3": [you("Ready?"), says("Look"), you("From a bot", "session:s-9"), says("It is.")],
      },
    );
    expect(parts(st, "r-1").map((p) => [p.s.bot, p.asked, p.text, p.state])).toEqual([
      ["rita", "Why?", "The tests pass.", "done"],
      ["milo", "Ready?", "", "failed"],
      ["docs", "Ready?", "It is.", "work"],
    ]);
    expect(common(st, "r-1")).toBe("Ready?");
    expect(parts(st, "")).toEqual([]);
  });
  it("gathers only the answers there are", () => {
    const st = put([sess("s-1", "smithy"), sess("s-2", "milo")], {
      "s-1": [you("Q"), says("Yes.")],
      "s-2": [you("Q")],
    });
    const t = gather("Q", parts(st, "r-1"));
    expect(t).toContain("## Smithy\n\nYes.");
    expect(t).not.toContain("milo");
  });
  it("has an address and reads as a list", () => {
    expect(roundAt("#" + roundPath("r-1"))).toBe("r-1");
    expect(roundAt("#/together")).toBe("");
    expect(roundAt("#/s/r-1")).toBe("");
    expect([names([]), names(["A"]), names(["A", "B", "C"])]).toEqual(["", "A", "A, B and C"]);
    expect([who(["smithy", "b"]), who(["a", "b", "c", "d"])]).toEqual(["Smithy and b", "4 bots"]);
    expect(failures({ id: "r-1", sessions: [], failed: { smithy: "no agent" } })).toBe("Smithy: no agent");
  });
});
