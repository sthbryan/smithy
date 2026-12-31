// The Servers section's calls and helpers: saved servers (this device's list), the devices paired
// with this machine's daemon, and pairing a new one (join string and QR).
import { api } from "./auth";
import { ago } from "./store";

async function call<T = any>(method: string, path: string, body?: unknown): Promise<T> {
  const r = await api(
    path,
    body === undefined
      ? { method }
      : { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) },
  );
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw Object.assign(new Error(j.error || `HTTP ${r.status}`), { status: r.status, body: j });
  return j;
}

export type Device = {
  id: string;
  name: string;
  scope: "rw" | "ro";
  created: string;
  last_seen?: string;
  last_addr?: string;
};
export type Peer = { host: string; url: string; version: string };
export type Pairing = { code: string; expires: string; scope: string; join?: string; qr?: string[] };

const srv = (n: string) => "/v1/servers/" + encodeURIComponent(n);

export const joinServer = (join: string, code = "", name = ""): Promise<{ name: string; url: string }> =>
  call("POST", "/v1/servers", { join, code, name });
export const renameServer = (name: string, to: string) => call("PATCH", srv(name), { name: to });
export const makeDefault = (name: string) => call("PATCH", srv(name), { default: true });
export const removeServer = (name: string) => call("DELETE", srv(name));
export const listPeers = (): Promise<{ peers: Peer[]; error?: string }> => call("GET", "/v1/peers");
export const listDevices = (): Promise<Device[]> => call("GET", "/v1/devices");
export const revokeDevice = (id: string) => call("DELETE", "/v1/devices/" + encodeURIComponent(id));
export const pairDevice = (scope: "rw" | "ro"): Promise<Pairing> => call("POST", "/v1/pair/code", { scope });

// endCode makes a code stop working now. One that is used or over is fine.
export const endCode = (code: string) => call("DELETE", "/v1/pair/code", { code });

// searchFailed is why the machines on the tailnet could not be looked for; a computer without
// Tailscale has none, which is no failure.
export const searchFailed = (e?: string): string => (e && !/not installed|not found/i.test(e) ? e : "");

// codeShown is the pairing code to have on the screen: none once another access is chosen than the
// one it gives, or its time is over.
export const codeShown = (p: Pairing | null, scope: "rw" | "ro", now: number): Pairing | null =>
  p && p.scope === scope && now < Date.parse(p.expires) ? p : null;

// cameIn is the device that paired since the ones known, with the access of the code.
export const cameIn = (ds: Device[], known: string[], scope: string): Device | undefined =>
  ds.find((d) => d.scope === scope && !known.includes(d.id));

// needsCode says a join failed only for want of a pairing code.
export const needsCode = (e: unknown) => (e as { status?: number }).status === 409;

// qrPath is one SVG path over the QR's dark modules (rows of 0 and 1).
export function qrPath(rows: string[]): string {
  let d = "";
  rows.forEach((r, y) => {
    for (let x = 0; x < r.length; x++) if (r[x] === "1") d += `M${x} ${y}h1v1h-1z`;
  });
  return d;
}

export function sortServers<T extends { name: string }>(rows: T[], def: string): T[] {
  return [...rows].sort((a, b) => Number(b.name === def) - Number(a.name === def) || a.name.localeCompare(b.name));
}

// transportOf names how a saved server is reached, from its URL: the sidebar's badge (none for
// one on this machine).
export function transportOf(url: string): string {
  let u: URL;
  try {
    u = new URL(url);
  } catch {
    return "";
  }
  const h = u.hostname;
  if (u.protocol === "ssh:") return "SSH";
  if (h.endsWith(".ts.net") || /^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\./.test(h)) return "tailnet";
  if (h.endsWith(".trycloudflare.com") || h.endsWith(".cfargotunnel.com")) return "cloudflare";
  if (h === "localhost" || h === "127.0.0.1" || h === "[::1]") return "";
  return u.protocol.replace(":", "");
}

export const connectingLabel = (transport: string) => (transport ? `Connecting over ${transport}…` : "Connecting…");

type Invoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;

// desktopShell is the desktop app's command call, null in a browser (the shell sets its transport).
export function desktopShell(w: {
  __SMITHY_TRANSPORT__?: unknown;
  __TAURI__?: { core?: { invoke?: Invoke } };
}): Invoke | null {
  return w.__SMITHY_TRANSPORT__ ? (w.__TAURI__?.core?.invoke ?? null) : null;
}

// desktopNotify is the desktop app's OS-notification switch (on by default), null in a browser.
export function desktopNotify(w: Parameters<typeof desktopShell>[0]) {
  const inv = desktopShell(w);
  return (
    inv && { get: async () => (await inv("os_notify")) !== false, set: (on: boolean) => inv("set_os_notify", { on }) }
  );
}

// LocalState is smithy on the desktop app's own computer: its daemon answers, it is installed, the
// app carries it, the app may start it, and why the last start failed ("" when it did not). older is the
// installed one when the app brings a newer one and did not start it, with the command that updates it;
// starting is on while the app still starts it (an app from before both gives neither).
export type LocalState = {
  running: boolean;
  installed: boolean;
  bundled: boolean;
  on: boolean;
  why: string;
  older?: { installed: string; version: string; update: string } | null;
  starting?: boolean;
};

// localScreen is which first screen the desktop app shows for this computer.
export function localScreen(st: LocalState, err: string, lost = false) {
  if (st.starting) return "starting";
  if (!st.bundled && !st.installed) return "none";
  if (err || st.why) return "failed";
  if (st.older) return "older";
  return lost ? "lost" : "welcome";
}
// SetupAnswer is what `smithy setup machine --json` said; busy counts the sessions it would stop.
export type SetupAnswer = { ok: boolean; error?: string; busy?: number };
// LocalCheck is what the smithy the app carries says of this computer: reads is whether it can read
// the chats and keys saved here, which a newer one may have changed.
export type LocalCheck = { reads?: boolean } | null;

// desktopLocal is what the desktop app does with its own computer's smithy, null in a browser. After use says ok, or
// join, the shell gives the new daemon to whoever asks (lib/target, locate); join answers with the name to pick when
// this computer has a daemon too, "" otherwise.
export function desktopLocal(w: Parameters<typeof desktopShell>[0]) {
  const inv = desktopShell(w);
  return (
    inv && {
      state: () => inv("local_state") as Promise<LocalState>,
      check: () => inv("check_local").catch(() => null) as Promise<LocalCheck>,
      // replace puts the app's own version in place of a newer one too.
      use: (force = false, replace = false) =>
        inv("use_local", { force, replace }).catch((e) => ({ ok: false, error: String(e) })) as Promise<SetupAnswer>,
      // notes is what that setup warned about, given once; an app without the call has none.
      notes: () =>
        inv("setup_notes").then(
          (n) => (Array.isArray(n) ? n.map(String) : []),
          () => [] as string[],
        ),
      stop: () => inv("stop_daemon"),
      starts: (on: boolean) => inv("set_local", { on }),
      join: (link: string) => inv("use_link", { link }),
    }
  );
}

export const lastSeen = (iso?: string) => (iso ? ago(iso) : "never");
