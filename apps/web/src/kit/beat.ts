// One clock for all that moves without end: the fire, the light, the dots, a face at work. They move
// together, 30 times a second, and 60 what asks for it while the window has the focus. It counts the
// frames of the screen and skips whole ones, so the steps are even at 60, 120 or 144 Hz. A hidden page
// gets no frames, so nothing runs.
type Beat = { f: (t: number) => void; fast?: () => boolean };
const on = new Set<Beat>();
let frame = 0,
  last = 0, // when the last frame was
  late = 0, // grows while more than a third of the frames come too late for 60 a second
  slow = false; // this device cannot hold 60: it stays at 30 for this visit
const gaps = [1000 / 60];
// Frames of the screen since those at 30 moved, and since those at 60 did.
const since = { 30: 9, 60: 9 };

function run(t: number) {
  frame = requestAnimationFrame(run);
  const gap = t - last;
  if (last && gap > 0 && gap < 250) {
    if (gaps.push(gap) > 20) gaps.shift();
  }
  last = t;
  // The screen's own step: the usual short gap, as a busy page only makes them longer.
  const step = [...gaps].sort((a, b) => a - b)[gaps.length >> 2];
  const n = Math.max(1, Math.round(gap / step));
  const turn = (rate: 30 | 60) => {
    since[rate] += n;
    if (since[rate] < Math.round(1000 / step / rate)) return false;
    since[rate] = 0;
    return true;
  };
  const now = { 30: turn(30), 60: turn(60) };
  const focus = !slow && (typeof document === "undefined" || document.hasFocus());
  let fast = false;
  on.forEach((b) => {
    const quick = focus && !!b.fast?.();
    fast ||= quick;
    if (now[quick ? 60 : 30]) b.f(t);
  });
  late = fast && gap > 25 && gap < 250 ? late + 1 : Math.max(0, late - 0.5);
  if (late > 7) slow = true;
}

/** beat calls f on each beat, with the time in milliseconds, until the function it returns is called. fast says
 * whether it is to go at 60 a second now, and not at 30. */
export function beat(f: Beat["f"], fast?: Beat["fast"]): () => void {
  const b: Beat = { f, fast };
  on.add(b);
  if (!frame) frame = requestAnimationFrame(run);
  return () => {
    on.delete(b);
    if (on.size) return;
    cancelAnimationFrame(frame);
    frame = last = late = 0;
  };
}

// The endless animations of the style sheets (kit.css, face.css, pages.css) that go by the beat. What
// turns while something loads stays the browser's: it is short.
const ENDLESS = new Set(["breathe", "look", "drift", "pulse", "shim", "hover", "beat"]);
const held = new Map<Animation, number>();
let stop: (() => void) | undefined;
const move = (t: number) => {
  // One whose element left, or stopped working, is over. All are asked first: a question after a
  // move makes the browser work out the styles again.
  held.forEach((_, a) => a.playState !== "paused" && held.delete(a));
  held.forEach((from, a) => (a.currentTime = t - from));
  if (held.size) return;
  stop?.();
  stop = undefined;
};

/** keepTime takes the endless animations from the browser's clock to the beat, each as it starts. */
export function keepTime(root: Document = document): void {
  root.addEventListener(
    "animationstart",
    (e) => {
      if (!ENDLESS.has(e.animationName)) return;
      for (const a of (e.target as Element).getAnimations({ subtree: !!e.pseudoElement })) {
        if ((a as CSSAnimation).animationName !== e.animationName || held.has(a)) continue;
        held.set(a, performance.now() - Number(a.currentTime ?? 0));
        a.pause();
      }
      if (held.size) stop ??= beat(move);
    },
    true,
  );
}
