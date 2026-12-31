// Where the two panels stand when the bots are at the side (Settings, Appearance). Both have one width, and
// what is between them keeps its middle on the middle of the window: it gets narrower, it never moves.
/** CHAT is the width of a chat with its box; EDGE is from the window to a panel; SLIM is the column of faces. */
export const CHAT = 752,
  EDGE = 18,
  SLIM = 84;
const RAIL = 84, // the icons at the right of a chat, with their edge
  AIR = 12,
  LEAST = 280,
  MOST = 340;

export type Sides = {
  /** slim says the list is a column of faces. */
  slim: boolean;
  /** fits says there is room for the whole list beside a chat. */
  fits: boolean;
  /** w is the width of both panels. */
  w: number;
  /** room is what is left in the middle, the same at both sides of it. */
  room: number;
};

/** sides is the place of both at a window's width. chat is for the pages as wide as one; shut is that you folded
 * the list; right is what stands at the other side. */
export function sides(win: number, o: { chat: boolean; shut?: boolean; right?: "panel" | "rail" | "" }): Sides {
  const free = Math.floor((win - CHAT) / 2) - EDGE - AIR;
  const fits = o.chat && free >= LEAST;
  const w = Math.max(LEAST, Math.min(MOST, free));
  const slim = !fits || !!o.shut;
  const left = EDGE + (slim ? SLIM : w);
  // Under 1000px the panel comes from the bottom.
  const right = win < 1000 ? 0 : o.right === "panel" ? EDGE + w : o.right === "rail" ? RAIL : 0;
  return { slim, fits, w, room: win - 2 * Math.max(left, right) };
}

/** The three ways to stand at the side that are being compared: ?side=a, b or c, kept on this device. ?side=now is the
 * one of today and ?side=top puts the bots back on top. */
export type Look = "a" | "b" | "c";
export const LOOKS = ["a", "b", "c"];

/** lay puts a page of that width in what is free between left and right: in the middle of the window while it fits
 * there, else as near to it as it can, and narrower only when there is no other way. */
export function lay(win: number, o: { left: number; right: number; want: number }) {
  const free = win - o.left - o.right,
    half = Math.min(o.want, free) / 2;
  const mid = Math.min(Math.max(win / 2, o.left + half), win - o.right - half);
  return { room: free + 24, shift: Math.round(mid - win / 2) };
}

const GAP = 14; // from the side to the page
/** column is the width of the open list: c takes what is free beside a chat, so that nothing moves for it. */
export const column = (look: Look, win: number) =>
  look === "a" ? 264 : look === "b" ? 256 : Math.max(176, Math.min(232, Math.floor((win - CHAT) / 2) - EDGE - GAP));
/** taken is where the page can start. open is what is unfolded: the list, or in b what one face or the code has. */
export function taken(look: Look, win: number, open: string): number {
  if (look === "c") return open ? EDGE + column(look, win) + GAP : 12;
  if (open === "all") return 12 + column(look, win) + GAP;
  return look === "a" ? 12 + 72 + GAP : open ? 72 + 236 + 10 : 12 + 56 + GAP;
}
/** panel is the width of what opens at the right, beside one of these. */
export const panel = (win: number) => Math.max(288, Math.min(440, Math.floor((win - CHAT) / 2) - 44));
