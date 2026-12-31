import { describe, expect, it } from "vitest";
import { CHAT, EDGE, lay, type Look, panel, sides, SLIM, taken } from "./sides";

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

describe("the three ways at the side", () => {
  const each = (f: (win: number, look: Look, open: string, right: number) => void) => {
    for (const win of AT)
      for (const look of ["a", "b", "c"] as const)
        for (const open of ["", "all", ...(look === "b" ? ["nova"] : [])])
          for (const right of win < 1000 ? [12] : [12, 98, 30 + panel(win)]) f(win, look, open, right);
  };
  it("never covers the chat, at any width", () =>
    each((win, look, open, right) => {
      const left = taken(look, win, open),
        s = lay(win, { left, right, want: CHAT });
      const w = Math.min(CHAT, s.room - 24),
        from = (win - w) / 2 + s.shift;
      expect(from, `${win} ${look} ${open} ${right}`).toBeGreaterThanOrEqual(left - 1);
      expect(from + w).toBeLessThanOrEqual(win - right + 1);
    }));
  it("keeps the page in the middle of the window while it fits there", () =>
    each((win, look, open, right) => {
      const left = taken(look, win, open);
      if (left <= (win - CHAT) / 2 && right <= (win - CHAT) / 2)
        expect(lay(win, { left, right, want: CHAT }).shift, `${win} ${look} ${open}`).toBe(0);
    }));
  it("opens c beside a chat with nothing moving, from 1170px", () => {
    for (const win of [1170, 1280, 1440, 1920])
      expect(lay(win, { left: taken("c", win, "all"), right: 98, want: CHAT })).toMatchObject({ shift: 0 });
  });
  it("does not make a chat narrower for a at 1170px", () =>
    expect(lay(1170, { left: taken("a", 1170, "all"), right: 98, want: CHAT })).toEqual({ room: 806, shift: 81 }));
});
