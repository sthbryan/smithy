// What the version gate offers (components/gate): which side is behind and its one-click update.
// Loaded with the gate only.
import { postJSON } from "./client";
import { transport } from "./transport";
import type { VersionSkew } from "./version";

export const vtag = (v: string) => (v ? "v" + v.trim().replace(/^v/, "") : "an older version");

// older reports whether version a comes before b; an empty a (a daemon too old to say) is older.
export function older(a: string, b: string): boolean {
  if (!a) return true;
  const pa = a.replace(/^v/, "").split(".").map(Number);
  const pb = b.replace(/^v/, "").split(".").map(Number);
  for (let i = 0; i < Math.min(pa.length, pb.length); i++) if (pa[i] !== pb[i]) return (pa[i] || 0) < (pb[i] || 0);
  return pa.length < pb.length;
}

// Where the page runs: served by the daemon (not the app build), in the desktop shell, and whether
// the daemon is on this machine (its host is loopback).
export type Where = { appBuild: boolean; desktop: boolean; local: boolean; host: string };

// reload: the daemon serves its own matching build; desktop: the app's own updater; daemon: this
// machine's daemon, updated from the desktop app's own copy or by itself (POST /v1/update); command:
// a daemon elsewhere is updated there. command is what a person can type instead.
export type UpdatePlan = {
  title: string;
  text: string;
  action: "reload" | "desktop" | "daemon" | "command";
  label: string;
  command?: string;
};

export function updatePlan(s: VersionSkew, w: Where): UpdatePlan {
  const here = w.local ? "this computer" : w.host;
  const both = `This app is ${vtag(s.app)} and smithy on ${here} is ${vtag(s.daemon)}. They work together only when both are the same.`;
  if (!w.appBuild)
    return {
      title: "This page is not up to date",
      text: `${both} Load it again to get the right one.`,
      action: "reload",
      label: "Reload",
    };
  if (!older(s.daemon, s.app))
    return w.desktop
      ? {
          title: "This app needs an update",
          text: `${both} The app installs the new version and opens again.`,
          action: "desktop",
          label: "Update the app",
        }
      : {
          title: "This app needs an update",
          text: `${both} Load it again to get the new version.`,
          action: "reload",
          label: "Reload",
        };
  if (w.local)
    return {
      title: "smithy on this computer needs an update",
      text: both,
      action: "daemon",
      label: "Update it for me",
      command: "smithy update",
    };
  return {
    title: `smithy on ${w.host} needs an update`,
    text: `${both} Type this on ${w.host}, then reload.`,
    action: "command",
    label: "Reload",
    command: "smithy update",
  };
}

// StuckPlan is what the desktop app offers when it did not get a newer version of itself: the browser,
// where the daemon's own page always fits, and, where the smithy is on this computer and the app's copy
// can read what is saved there (reads), that copy in its place.
export type StuckPlan = { title: string; text: string; put?: { text: string; label: string }; cannot?: string };

export function stuckPlan(s: VersionSkew, w: Where, err: string, reads?: boolean): StuckPlan {
  const [app, daemon] = [vtag(s.app), vtag(s.daemon)];
  return {
    title: err ? "The app was not updated" : "No newer app is out yet",
    text: `This app is ${app} and smithy on ${w.local ? "this computer" : w.host} is ${daemon}. Until the app is ${daemon} too, use smithy in your browser.`,
    ...(w.local &&
      reads === true && {
        put: {
          text: `Or go back to ${app} on this computer. Your bots, chats and keys stay, but settings that only ${daemon} has may be lost.`,
          label: `Put ${app} on this computer`,
        },
      }),
    ...(w.local &&
      reads === false && { cannot: `This computer cannot go back to ${app}: it cannot read what ${daemon} saved.` }),
  };
}

export const isLoopback = (host: string) => host === "localhost" || host === "127.0.0.1" || host === "[::1]";

// updateDaemon asks this machine's daemon to update (POST /v1/update) and waits, up to three
// minutes, until hello answers with this build's version, or a newer one (the page then says that the
// app is behind); "" when it does, else why not.
export async function updateDaemon(base: string, app: string, host: string, every = 2000): Promise<string> {
  try {
    await postJSON("/v1/update");
  } catch (e) {
    // 409: that copy cannot update itself, and the daemon says what to do instead.
    const why = (e as Error).message;
    return (e as { status?: number }).status === 409 ? why : `${why}. Run smithy update on ${host}, then reload.`;
  }
  let last = "";
  for (let i = 0; i < 180_000 / every; i++) {
    await new Promise((r) => setTimeout(r, every));
    const r = await transport()
      .fetch(base + "/v1/hello")
      .catch(() => null);
    const v = r?.ok ? ((await r.json().catch(() => ({}))) as { version?: string }).version : undefined;
    if (v && !older(v, app)) return "";
    last = v ?? "";
  }
  return `smithy ${last ? "is still " + vtag(last) : "did not come back after the update"}. ~/.smithy/update.log on ${host} says why.`;
}
