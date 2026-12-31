// The images: the desktop app carries them in its bundle, and hands each one as bytes. Their sheets are made in a
// worker, or here where there is none.
import type { Look, Sheet } from "../features/chat/homepaint";
import type { Print } from "../features/chat/homeprint";
import { artBytes, ART_COUNT } from "../lib/homeart";

type Shell = { __TAURI__?: { core?: { invoke?: (cmd: string, args?: object) => Promise<unknown> } } };

/** ARTS is the number of every image. */
export const ARTS = Array.from({ length: ART_COUNT }, (_, i) => i);

async function read(n: number) {
  const call = (window as Shell).__TAURI__?.core?.invoke;
  if (!call) throw new Error("the images come with the desktop app");
  return artBytes(await call("home_art", { n }));
}
export const loadArt = async (n: number): Promise<ImageBitmap> =>
  createImageBitmap(new Blob([await read(n)], { type: "image/jpeg" }));

async function make(n: number, vis: number, look: Look): Promise<Sheet> {
  const job: Print = { jpeg: await read(n), vis, n, look };
  try {
    return await new Promise<Sheet>((ok, no) => {
      if (typeof OffscreenCanvas === "undefined") return no();
      const w = new Worker(new URL("../features/chat/homeprint.ts", import.meta.url), { type: "module" });
      const end = (f: () => void) => (clearTimeout(t), w.terminate(), f());
      const t = setTimeout(() => end(no), 4000);
      w.onmessage = (e: MessageEvent<Sheet | null>) => end(() => (e.data ? ok(e.data) : no()));
      w.onerror = () => end(no);
      w.postMessage(job);
    });
  } catch {
    return (await import("../features/chat/homeprint")).print(job);
  }
}

// The last ones, so that going back to the home, or on to the next image, waits for nothing.
const made = new Map<string, Promise<Sheet>>();
/** sheetFor is image n as it stands behind the home, for a page that looks like this. */
export function sheetFor(n: number, vis: number, look: Look, by = make): Promise<Sheet> {
  const { w, h, dark, ink, ember } = look,
    key = [n, vis, w, h, dark, ink, ember].join();
  const s = made.get(key) ?? by(n, vis, look);
  made.delete(key);
  made.set(key, s);
  s.catch(() => made.delete(key));
  if (made.size > 5) made.delete(made.keys().next().value!);
  return s;
}
