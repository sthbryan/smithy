import { describe, expect, it } from "vitest";
import { CHAT, EDGE, sides, SLIM } from "./sides";

const AT = [721, 900, 1000, 1100, 1240, 1371, 1372, 1440, 1920, 2560];
const inner = (room: number) => Math.min(CHAT, room - 24);

describe("the bots at the side", () => {
  it("leaves the middle in the middle and never under a panel", () => {
    for (const win of AT)
      for (const right of ["", "rail", "panel"] as const)
        for (const shut of [false, true]) {
          const s = sides(win, { chat: true, shut, right });
          const from = (win - inner(s.room)) / 2;
          expect(from, `${win} ${right} ${shut}`).toBeGreaterThanOrEqual(EDGE + (s.slim ? SLIM : s.w) + 12);
          if (right === "panel" && win >= 1000) expect(from).toBeGreaterThanOrEqual(EDGE + s.w + 12);
          expect(inner(s.room)).toBeGreaterThan(340);
        }
  });
  it("folds to faces only when there is no room, and keeps a chat whole when there is", () => {
    expect(AT.filter((w) => !sides(w, { chat: true }).slim)).toEqual([1372, 1440, 1920, 2560]);
    expect(inner(sides(1440, { chat: true, right: "panel" }).room)).toBe(CHAT);
    expect(sides(1440, { chat: true, shut: true }).slim).toBe(true);
  });
  it("is a column of faces beside a wider page", () => expect(sides(1920, { chat: false }).slim).toBe(true));
});
