// Who stands at the foot of the calm view, in which order, and how many fit.
type S = { id: string; status: string; created?: string; updated: string; archived?: boolean; bots?: string[] };

export const asks = (s: { status: string }) => s.status === "needs_you";

/** crew is those that need you first, the one that has waited longest before, then those at work by when they
 * began, so that nobody changes place unless somebody needs you. A group's bots stand for it. stay is who finished a moment
 * ago. */
export function crew<T extends S>(all: T[], stay: (id: string) => boolean): T[] {
  const began = (s: S) => s.created || s.updated;
  return all
    .filter((s) => !s.archived && !s.bots && (asks(s) || s.status === "working" || stay(s.id)))
    .sort(
      (a, b) =>
        Number(asks(b)) - Number(asks(a)) ||
        (asks(a) ? a.updated.localeCompare(b.updated) : began(a).localeCompare(began(b))) ||
        a.id.localeCompare(b.id),
    );
}

/** row is how many of n fit in w pixels, how wide each one is and how large its face. With small there is a
 * question on the screen, and they leave it the room. */
export function row(n: number, w: number, small = false): { fit: number; cell: number; z: number } {
  const phone = w <= 720;
  const room = w - (phone ? 20 : 80),
    least = phone ? 80 : 104,
    more = phone ? 48 : 60;
  const all = Math.max(1, Math.floor(room / least));
  const fit = n <= all ? n : Math.max(1, Math.floor((room - more) / least));
  const cell = Math.min(phone ? 130 : 190, Math.floor((n <= all ? room : room - more) / Math.max(1, fit)));
  const most = small ? (phone ? 40 : 56) : phone ? 60 : 92;
  return { fit, cell, z: Math.round(Math.min(most, Math.max(40, cell * 0.6))) };
}
