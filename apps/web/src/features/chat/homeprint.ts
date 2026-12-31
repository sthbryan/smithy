// Reads an image and makes its sheet away from the page, which waits for none of it.
import { type Look, type Sheet, sheetOf } from "./homepaint";

export type Print = { jpeg: Uint8Array<ArrayBuffer>; vis: number; n: number; look: Look };
export const print = async ({ jpeg, vis, n, look }: Print): Promise<Sheet> => {
  const img = await createImageBitmap(new Blob([jpeg], { type: "image/jpeg" }));
  const s = sheetOf(img, vis, n, look);
  img.close();
  return s;
};
if (typeof document === "undefined")
  self.onmessage = (e: MessageEvent<Print>) =>
    void print(e.data).then(
      (s) => (self as unknown as Worker).postMessage(s, [s.px.buffer]),
      () => (self as unknown as Worker).postMessage(null),
    );
