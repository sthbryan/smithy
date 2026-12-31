# 0024 · Desktop app with Tauri 2, unsigned

- Status: accepted
- Date: 2026-12-04

## Context and Problem Statement

v0.30 adds a desktop app that controls many daemons. It keeps watching them when its windows are
closed and raises native notifications. It should reuse `apps/web/` instead of adding a second UI.
There is no budget for paid code signing (the Apple Developer Program or an Authenticode
certificate). The repo is Go, with a Node toolchain for `apps/web/` (ADR 0010). The research is in
TK-163 (apps, tauri3).

## Decision Outcome

- **Stack.** Rust and Tauri 2 (2.13), in `apps/desktop`. Rust is allowed only under `apps/`.
  - The app bundles the `apps/web/` build, made with a second Vite mode.
  - It talks to daemons through Tauri's native HTTP and WebSocket plugins, so no browser Origin
    or CORS rules apply.
  - One window (amended 2026-12-06 and 2026-12-31, see below).
  - Device tokens (ADR 0022) live in a 0600 file in the app's data folder, as the CLI keeps them
    (amended 2026-12-06, see below).
  - The Rust code stays thin: windows, tray, keychain, the watcher and notifications.
- **Tauri 3.** Stay on 2.x until two things are true: Tauri 3 is stable, and the http,
  websocket, notification and updater plugins have non-alpha 3.x releases. Then migrate with the
  official guide. Tauri 3 is in alpha today, and its guide says to keep production apps on 2.x.
- **No paid signing.**
  - macOS builds are ad-hoc signed (`signingIdentity: "-"`), which Apple Silicon needs to run
    them, and they are not notarized. The install docs give the
    `xattr -dr com.apple.quarantine` command and the Open Anyway steps.
  - Windows builds are unsigned. The docs explain the SmartScreen "Run anyway" step.
  - Linux ships an AppImage and a deb package.
- **Updater.** `tauri-plugin-updater`, signed with smithy's own minisign key from
  `tauri signer generate`. The public key ships in the app. The private key lives in a CI secret
  with an offline backup. If the key is lost, every installed app stops getting updates.
- **Platforms.** Desktop ships in v0.30. Android comes after v0.30, from the same Tauri project.
  iOS is out because it needs a paid Apple account.

### Considered and rejected

- **Wails v3.** It is Go only and could run the daemon inside the app, but:
  - it has no ready fetch and WebSocket replacement for a bundled UI;
  - it has no release action like `tauri-action`;
  - its mobile support is experimental;
  - it would bring CGO and new Go dependencies into the module.
- **Electron.** Every install would ship Chromium.
- **Tauri 3 alpha now.** Its APIs may change, and its plugins lag behind the 2.x ones.
- **A shell that only loads each daemon's own UI from its URL.** It would not work offline and
  could not watch many servers from one place. It stays as the fallback when a daemon is newer
  than the app.

### Amendment (2026-12-06)

- **No OS keychain.** An ad-hoc signed app's signature changes with every build, so the macOS
  keychain asks for the login password on every launch and after every update. Tokens the app
  pairs itself go in `servers.json` (0600) in its data folder on all three OSes; no Keychain,
  Credential Manager or Secret Service.
- **One window, no launcher.** The app opens straight into this machine's daemon (started with
  `smithy daemon --bg` when smithy is installed and none runs) and shows every saved server in
  the web sidebar, switching in place like `smithy web`. Without smithy on the machine it opens
  on the last server it paired itself. A `smithy://pair/...` link adds the server (on the daemon,
  or paired by the app) and switches to it in the same window, after a native yes/no that names
  the server and its addresses: any web page can open such a link.
- **No sidecar; `client.local_daemon`.** The app runs the smithy the user installed (PATH,
  `~/.local/bin`, `/opt/homebrew/bin`, `%LOCALAPPDATA%\smithy\bin`) only while
  `client.local_daemon` is on (default). No binary: remote
  servers only, with a hint to install smithy.
- **Title bar.** macOS: overlay title bar with a hidden title, the traffic lights inside the
  app's top-left corner and the headers as drag regions (double-click zooms). Windows and Linux
  keep native decorations: custom buttons would lose Snap layouts, the system menu and the
  desktop's own look, for little gain. Minimum window 900 x 600.
- **Identifier** `com.justcallmebryan.smithy`.
- **Notifications.** macOS notifications go through `UNUserNotificationCenter` (objc2 crates):
  the notification plugin's macOS path uses `NSUserNotificationCenter`, which current macOS no
  longer shows. Web Push is not used in the app: WKWebView, WebView2 and WebKitGTK give an
  embedded webview no push service, so notifications are native and only while the app runs
  (the tray keeps it running when the window is closed).

## Consequences

- Good: one UI codebase for the daemon-served web UI, the PWA and the desktop app. No signing
  cost. A stable path to Android later.
- Bad: the app needs a Rust toolchain and CI on three operating systems. Every new macOS user
  meets Gatekeeper, and every new Windows user meets SmartScreen. The bundled UI talks to daemons
  of other versions, so it needs a supported version range and a contract test. The updater key
  is a single point of failure.
- CI notes: release builds run no tests (the pull request check runs them) and restore a per-target
  Rust cache warmed on `main`, with a 45-minute limit. A failed desktop build is redone with a
  `desktop-vX.Y.Z` tag that uploads to the existing `vX.Y.Z` release, without re-tagging the CLI.

## Amendment (2026-12-11): no installer client role

The installer no longer has a client role, so it no longer sets `client.local_daemon` off (see [install.md](../install.md)).

## Amendment (2026-12-13): one version, no range

The bundled UI no longer supports a range of daemon versions. The web app, the desktop app and the
TUI run exactly the daemon's version (major.minor.patch; a dev build on either side is not checked).
On connect a client reads `GET /v1/hello` and, on a mismatch, blocks with "This app is vX, the daemon
is vY. Update to continue." and a one-click update: the desktop app's Tauri updater when the daemon
is newer, `POST /v1/update` (this machine's daemon runs `smithy update` and restarts) when it is
older. Clients send `X-Smithy-Version`, and the daemon answers any other version with
426 Upgrade Required. The contract test the range needed is not written.

## Amendment (2026-12-29): the app carries the CLI

This replaces "No sidecar; `client.local_daemon`". A person who installs only the app had no smithy to
run and was told to type a command that was not there.

- **In the bundle.** The app's resources hold `cli/`: `smithy`, `smithy-md`, `smithy-ai`, `rg`, the
  skills and the licenses of its own version (on macOS `Smithy.app/Contents/Resources/cli/smithy`, a path Homebrew's
  cask links to). The release build takes the archive of its own tag, checks it against `checksums.txt`
  and its attestation, and runs the smithy inside every finished installer. In a checkout
  `node scripts/cli.mjs local` builds it. An app built without it works and says so on its first screen.
- **The CLI installs itself.** The app runs `cli/smithy setup machine --json` and shows what it answers.
  Where files go, PATH, skills, Homebrew's copy and restarting the daemon are the CLI's business; the
  app has no second installer.
- **First screen.** With a daemon running, or smithy installed, the window opens on it without asking. An
  installed one that is older than the app's is not started: the screen offers the update
  (`smithy setup machine --check` compares them).
  Else it asks once: this computer, or another one (a pair link, or an address and a token). The choice
  is `local` in the app's `servers.json` and can be changed in Settings > Servers.
- **`client.local_daemon` is gone.** Nothing reads it, and a config that still has it is ignored: an
  `off` left by an old installer kept a machine from ever starting its daemon. Bare `smithy` and
  `smithy web` use the server you pick or saved as default, else this machine, and start its daemon.
- **Another version.** Bare `smithy` restarts an older daemon of this computer on itself, and asks first when
  work would stop. In the app an older daemon on this computer is updated with one button, from the bundle. If
  sessions are working it asks before it stops them. It is a button and not done at the start: it changes
  the `smithy` of the person's terminal too. A newer daemon still means the app's own updater.
  When no newer app is out, or it cannot be reached, the app says so and offers the daemon's own page in the
  browser. On this computer it also offers its own version (`smithy setup machine --replace-newer`), if that
  one can read the database and the keys saved here: an older smithy refuses a database a newer one changed.
  `POST /v1/update` answers with an error at once when `smithy update` refuses that copy (Homebrew's, the
  app's own).
- **The CLI removes the app too.** Settings > Uninstall, in the app and in the browser, starts
  `smithy uninstall` in its own process: one plan, one list, and it outlives both the daemon and the app. The
  app only gets a button to close itself.
- **Not Tauri's `externalBin`.** It wants one file per target triple beside the app's own binary; this is
  a folder of files that has to stay together, and a resource keeps it.
- **Cost.** The macOS disk image goes from 4.7 MB to 33 MB, and the app on disk from 8 MB to 88 MB.

## Amendment (2026-12-31): a small window

- **Two windows, one at a time** (TK-189). The small window is a second page of the same web build, always on top,
  and the full window is only hidden, so it keeps what was open and written in it. Making the one window small instead
  would lay the whole page out again and lose where you were.
- **It does not read the history.** It asks for the sessions and the open questions, then hears what happens, without
  the words. It closes when the full window comes back, so it costs nothing the rest of the time.
- **Its key.** ⌥⇧S in Smithy; on macOS also from any app, but only while the small window floats (a Carbon hot key,
  which needs no permission).
- **Its place** is kept for each display in the app's `servers.json`, as the distance to the two nearest sides, so it
  grows away from its corner.

## Sources

- Tauri updater (the signature cannot be disabled; `signer generate`): https://v2.tauri.app/plugin/updater/
- Tauri macOS ad-hoc signing: https://v2.tauri.app/distribute/sign/macos/
- Tauri 3 migration guide (alpha; keep production apps on 2.x): https://v3.tauri.app/start/migrate/from-tauri-2/
