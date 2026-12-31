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
