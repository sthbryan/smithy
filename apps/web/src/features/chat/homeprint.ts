// Prints an image away from the page: in light mode it takes a quarter of a second, and nothing may wait for it.
import { type Look, paint } from "./homepaint";

export type Print = { img: ImageBitmap; vis: number; art: number; look: Look };
self.onmessage = (e: MessageEvent<Print>) => {
  const { img, vis, art, look } = e.data;
  const cv = new OffscreenCanvas(1, 1);
  paint(cv, img, vis, art, look);
  const out = cv.transferToImageBitmap();
  (self as unknown as Worker).postMessage(out, [out]);
};
