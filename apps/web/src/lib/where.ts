// How to say where smithy runs, as seen from this page: what it finds, installs and opens is there, which
// is not always the computer somebody sits at.
import { currentServer, getTarget } from "./auth";
import { isLoopback } from "./update";

export const HERE = "this computer";

/** placeOf names it: a saved server by its name, another host by its first label, a container as one. */
export function placeOf(o: { server: string; host: string; container?: boolean }): string {
  if (o.server) return o.server;
  if (!isLoopback(o.host)) return /^[\d.]+$|:/.test(o.host) ? o.host : o.host.split(".")[0];
  return o.container ? "Smithy's container" : HERE;
}

export const place = (container?: boolean): string =>
  placeOf({ server: currentServer(), host: new URL(getTarget().base || location.href).hostname, container });
