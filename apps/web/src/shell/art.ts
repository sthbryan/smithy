// The images: the desktop app carries them in its bundle, and hands each one as bytes. They are printed in a
// worker, or here where there is none.
import type { Look } from "../features/chat/homepaint";
import type { Print } from "../features/chat/homeprint";
import { artBytes, ART_COUNT } from "../lib/homeart";

type Shell = { __TAURI__?: { core?: { invoke?: (cmd: string, args?: object) => Promise<unknown> } } };

/** ARTS is the number of every image. */
export const ARTS = Array.from({ length: ART_COUNT }, (_, i) => i);

export async function loadArt(n: number): Promise<ImageBitmap> {
  const call = (window as Shell).__TAURI__?.core?.invoke;
  if (!call) throw new Error("the images come with the desktop app");
  return createImageBitmap(new Blob([artBytes(await call("home_art", { n }))], { type: "image/jpeg" }));
}

/** printArt is image n as it stands behind the home. */
export async function printArt(n: number, vis: number, look: Look): Promise<ImageBitmap | HTMLCanvasElement> {
  const img = await loadArt(n);
  try {
    return await new Promise<ImageBitmap>((ok, no) => {
      if (typeof OffscreenCanvas === "undefined") return no();
      const w = new Worker(new URL("../features/chat/homeprint.ts", import.meta.url), { type: "module" });
      const end = (f: () => void) => (clearTimeout(t), w.terminate(), f());
      const t = setTimeout(() => end(no), 4000);
      w.onmessage = (e: MessageEvent<ImageBitmap>) => end(() => ok(e.data));
      w.onerror = () => end(no);
      w.postMessage({ img, vis, art: n, look } satisfies Print);
    });
  } catch {
    const cv = document.createElement("canvas");
    (await import("../features/chat/homepaint")).paint(cv, img, vis, n, look);
    return cv;
  }
}
