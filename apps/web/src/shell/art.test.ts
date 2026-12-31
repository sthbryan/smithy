import { describe, expect, it, vi } from "vitest";
import type { Look, Sheet } from "../features/chat/homepaint";
import { sheetFor } from "./art";

const look: Look = { w: 1440, h: 900, dpr: 2, dark: true, ink: [1, 2, 3], ember: [4, 5, 6] };
const by = () => vi.fn(async (n: number) => ({ n }) as Sheet);

describe("sheetFor", () => {
  it("makes an image once, also when it is asked for again before it is there", async () => {
    const f = by();
    const [a, b] = await Promise.all([sheetFor(0, 0.6, look, f), sheetFor(0, 0.6, look, f)]);
    expect(a).toBe(b);
    expect(f).toHaveBeenCalledTimes(1);
  });
  it("makes another for another size, mode, colour or strength", async () => {
    const f = by();
    await sheetFor(1, 0.6, look, f);
    await sheetFor(1, 0.7, look, f);
    for (const x of [{ w: 1000 }, { dark: false }, { ember: [9, 9, 9] }]) await sheetFor(1, 0.6, { ...look, ...x }, f);
    expect(f).toHaveBeenCalledTimes(5);
  });
  it("keeps the last five", async () => {
    const f = by();
    for (const n of [0, 1, 2, 3, 4, 5]) await sheetFor(n, 0.5, look, f);
    await sheetFor(5, 0.5, look, f);
    expect(f).toHaveBeenCalledTimes(6);
    await sheetFor(0, 0.5, look, f);
    expect(f).toHaveBeenCalledTimes(7);
  });
  it("tries again after one that could not be read", async () => {
    const no = vi.fn(async () => Promise.reject(new Error("gone")));
    await expect(sheetFor(9, 0.6, look, no)).rejects.toThrow("gone");
    await expect(sheetFor(9, 0.6, look, by())).resolves.toEqual({ n: 9 });
  });
});
