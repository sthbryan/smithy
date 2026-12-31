// The small window of the desktop app (apps/desktop small.rs): it floats over the other apps in place of the full one.
import { keys } from "./keys";
import { desktopShell } from "./servers";

/** The page the shell opened as the small window. */
export const isSmall = (w: object): boolean => "__SMITHY_SMALL__" in w;

/** desktopSmall switches between the two windows, null in a browser. */
export function desktopSmall(w: Parameters<typeof desktopShell>[0]) {
  const inv = desktopShell(w);
  return (
    inv && {
      /** shrink opens it on the server this page is on. */
      shrink: (server: string) => inv("shrink", { server }),
      /** grow goes back to the full window, on path when it is given. */
      grow: (path = "") => inv("grow", { path }),
      /** fit makes it as high as what it shows. */
      fit: (height: number, zoom: number) => inv("fit", { height, zoom }),
    }
  );
}

export const KEY = keys("alt+shift+S");
export const isKey = (e: Pick<KeyboardEvent, "altKey" | "shiftKey" | "ctrlKey" | "metaKey" | "code">): boolean =>
  e.altKey && e.shiftKey && !e.ctrlKey && !e.metaKey && e.code === "KeyS";
