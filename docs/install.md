# Install and update

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/sthbryan/smithy/main/install.sh | sh                  # latest
curl -fsSL https://raw.githubusercontent.com/sthbryan/smithy/main/install.sh | sh -s 0.29.0        # pinned
curl -fsSL https://raw.githubusercontent.com/sthbryan/smithy/main/install.sh | sh -s -- --no-skills  # binary only
```

One install gets everything: the `smithy` binary (daemon, TUI, web and the CLI the skills call)
and the skills, which it copies into every agent it finds with `smithy skills install` (no Node
needed). `--no-skills` skips that step. `npx skills add sthbryan/smithy -g` still works if you prefer the skills CLI.

On a terminal it asks what to install: the CLI, the skills (they need the CLI) and the desktop app.
`--yes` asks nothing: it installs the CLI and the skills (the desktop app only with `--desktop`) and
adds the command to PATH; `--dry-run` prints the plan and downloads nothing. There
is no role question: `--server`, `--client` and `--both` are accepted and ignored. The daemon
starts when `smithy`, `smithy web` or another command needs it. To keep it always on, `smithy daemon install` runs it as a
service of this user; `install.sh` only suggests that.

```bash
curl -fsSL https://raw.githubusercontent.com/sthbryan/smithy/main/install.sh | sh -s -- --yes
```

## The daemon service

```bash
smithy daemon install            # run the daemon as a service of this user, mode persistent
smithy daemon install --system   # Linux: a system unit run as this user (needs root)
smithy daemon status             # installed or not, the running daemon's mode, when it exits
smithy daemon uninstall
```

macOS gets a launchd user agent (`~/Library/LaunchAgents/dev.smithy.daemon.plist`), Linux a
systemd user unit (`~/.config/systemd/user/smithy.service`; run `loginctl enable-linger $USER` so it
outlives your login), Windows a Task Scheduler task that starts at logon. The service records the
PATH of the shell you install it from, so the daemon finds the same agent CLIs (run install again
after changing PATH), restarts the daemon if it crashes, leaves workers running when it restarts,
and logs to `~/.smithy/daemon.log`. `smithy update` moves an installed service to the new
binary and restarts it; when `api:` sessions work inside the daemon it asks first, since they stop. An idle background daemon is
restarted too.

## From the desktop app

`smithy setup machine` installs the very binary that runs it, with the helpers beside it and no
download: the same folders `install.sh` uses, the PATH line, the daemon and the skills. The desktop app
carries the CLI and runs it for you; you can too, from any unpacked release:

```bash
./smithy setup machine            # --no-skills leaves the skills out
./smithy setup machine --json     # one line of JSON for a program; progress on stderr
```

Run it again any time: it only does what is missing. A newer smithy already installed is kept, and so is
Homebrew's copy: an older one stays where it is and this one goes next to it. A running daemon of an
older version is restarted, but not while sessions work in it. `--force` does it anyway: those sessions
stop where they are, and a message to each goes on. `--replace-newer` puts this one in place of a newer
one too, and refuses when it cannot read the chats or keys the newer one saved. On Windows it does not change PATH and says which
folder to add.

## Desktop app

Each release from v0.30 attaches the desktop app: `smithy-desktop-darwin-aarch64.dmg` (Apple
Silicon), `smithy-desktop-linux-x86_64.AppImage` or `.deb`,
and `smithy-desktop-windows-x86_64.setup.exe`. It carries smithy itself, so nothing else has to be
installed first. With smithy on this machine it opens its daemon (starting it if needed) and lists every
saved server in the menu at the top left. Without it, its first screen offers two things:

- **Use smithy on this computer** installs the smithy the app carries, as `install.sh` would (the command,
  PATH and the skills), starts it and opens it.
- **Connect to another computer** takes the link `smithy remote on` prints there, or an address and a
  device token. The app then does not start smithy here; Settings > Servers changes that.

When smithy on this machine is older than the app, the app does not start it: "Update it for me" brings it to
the app's version, and next to it is the command for doing it yourself (`smithy update`, or `brew upgrade` for
Homebrew's).
Clicking a `smithy://pair/...` link later asks first, then adds the server and switches to it. While it
runs (closing the window keeps it in the tray) it shows a native notification when a session ends or
fails or a decision waits, while its window is not in front. It updates itself from the tray (Check for updates).

**Small window** in the tray, or ⌥⇧S (Alt+Shift+S), puts a small one in place of the full window. It stays over your
other apps and shows who works, who needs you, how much of the 5 hours and the week is used and what today cost. Press
a line to open that session in the full window. On macOS the same key brings the full window back from any app; it is
only taken while the small one floats. Each display keeps its own place for it.

Easiest: pick 3 when `install.sh` asks what to install (or pass `--desktop`; `--no-cli` installs the app alone). It downloads the installer for
your platform, checks it the same way as the CLI (`desktop-checksums.txt`, and its build attestation where `gh` can),
and installs it: `Smithy.app` in `/Applications` (`~/Applications` if that is not writable) on
macOS, `~/.local/bin/smithy-desktop` (an AppImage) on Linux x64, the setup on Windows. There is no
build for Intel macOS or Linux arm64 yet. With Homebrew: `brew install --cask sthbryan/tap/smithy-desktop`.

The app is not notarized or code signed, so a manual download warns once:

- **macOS**: move it to Applications, then run `xattr -dr com.apple.quarantine /Applications/Smithy.app`
  (or open it, then System Settings > Privacy & Security > Open Anyway). The installer and the
  cask do this for you.
- **Windows**: SmartScreen says it protected your PC: More info > Run anyway.
- **Linux**: `chmod +x` the AppImage, or install the `.deb`.

Tokens for servers the app paired itself are in `servers.json` (mode 0600) in its data folder
(`com.justcallmebryan.smithy`), never in the OS keychain.

## Update

```bash
smithy update            # binary + skills to the latest release
smithy update 0.29.0     # pin a version
smithy update --check    # print the current and latest version, change nothing
```

`smithy update` downloads `install.sh` from `main` and runs it with `--update`, so the same
checks apply. `curl ... | sh -s -- --update` and `brew upgrade` leave the daemon running: the next `smithy`
restarts it on the new version, and asks first when work would stop. It refuses a
binary that is not `~/.local/bin/smithy` (a dev build) unless you pass `--force`. A copy from Homebrew is
updated with `brew upgrade sthbryan/tap/smithy-cli`, and the one inside the desktop app by the app (tray
menu, Check for updates): `smithy update` says so.

Versions before v0.28 can't be installed or pinned: their releases have no archive, and both
`install.sh` and `smithy update` refuse them with a message. To upgrade from before v0.28, stop at
v0.28 first (`smithy update 0.28.0`), then update to the latest. From v0.31 or older, stop at v0.32 and
run `smithy roster` once to keep your model settings, or set them again afterwards
([why](roster.md#settings-from-before-the-roster)).

[`install.sh`](../install.sh) downloads one archive for your platform from the GitHub release
(`smithy-<os>-<arch>.tar.gz`, `smithy-windows-amd64.zip` on Windows) and unpacks smithy, its
helpers and their licenses into `~/.local/share/smithy/versions/<version>/` (`$XDG_DATA_HOME`), then links `~/.local/bin/smithy`
(`$XDG_BIN_HOME`) to it; on Windows `%LOCALAPPDATA%\smithy\versions\<version>\` and
`%LOCALAPPDATA%\Programs\smithy\smithy.exe`. Keys, the db, config and plans stay in `~/.smithy`.
It keeps the new version and the one it replaced, nothing older (a folder there not named like a
version stays). The skills never download: with no binary they print the install line, with
another version they name `smithy update <version>`. It needs no `gh`. Before installing it checks:

- **Checksum**, always: a mismatch refuses.
- **GitHub build attestation**, when `gh` is there, knows `gh attestation` and is signed in: a missing or
  wrong one refuses, and so does a check that got no answer (try again). Without such a `gh` the checksum
  alone counts, and the installer says so in one line.

`SMITHY_ALLOW_UNATTESTED`, which older instructions mention, is accepted and does nothing.

The archive also holds the skills (`smithy-skills.tar.gz`), so `smithy skills install` works without a
network; it downloads that release's only when the file is missing or broken. It holds two optional helpers that land next to the binary: ripgrep (`rg`, for
`smithy search --code`) and `smithy-md` (renders markdown in the TUI Plans view). A missing
helper is skipped with one line; smithy falls back (git ls-files, plain markdown). `SMITHY_RG` and `SMITHY_MD` point at another copy, or `off`.

Each skill ships a small launcher that runs the binary and never downloads anything. If the
installed version doesn't match the skills, the agent asks whether to run `install.sh` for you.

If `~/.local/bin` is not on your PATH, `install.sh` adds it in your shell's startup file (zsh, bash or
fish; `~/.profile` for others). On a terminal it asks first, and Enter means yes; `--update` never touches
that file. `smithy uninstall` takes the line out again. On
Windows, add `%LOCALAPPDATA%\Programs\smithy` to your user PATH. `smithy doctor` shows the binary
version and whether `~/.local/bin` is on PATH.

## Uninstall

```bash
smithy uninstall                            # keeps ~/.smithy: bots, chats, plans and keys
smithy uninstall --purge                    # everything, as if smithy had never been here
```

**Settings > Uninstall** does the same, from the browser or the desktop app, on the computer where smithy
runs (not from a paired device). `uninstall.sh` hands over to the installed `smithy`; when there is none
that runs, it removes the basics by itself:

```bash
curl -fsSL https://raw.githubusercontent.com/sthbryan/smithy/main/uninstall.sh | sh
```

It lists everything it would remove, with sizes, then asks (without a terminal it needs `--yes`):

- the daemon and its background service (launchd, systemd or Task Scheduler);
- the desktop app. On macOS it goes to the Trash, from where it really is; the setup's uninstaller runs on
  Windows; an AppImage is deleted. If the app is open, it closes;
- the installed versions, the `smithy` and `smt` commands, and the PATH line smithy added;
- the skill folders `smithy skills install` wrote (only those), and smithy's block in your agents'
  instruction files;
- `cloudflared` and what else smithy downloaded for itself, the `smithy-*` container images older versions
  left, and the `smithy-internal`/`smithy-egress` networks.

`--purge` also removes `~/.smithy` and the app's settings, after you type `remove` (without a terminal:
`--purge --confirm-purge`). There is no way back.

It never touches your projects, or your coding agents and their logins. What another program installed, it
leaves and names the command: `brew uninstall smithy-cli`, `brew uninstall --cask smithy-desktop`,
`sudo apt remove smithy`. A service installed with `--system` has to be removed by an administrator first.
If `tailscale serve` sends an address to smithy it says so, and `--stop-serve` turns that off. Skills
installed with `npx skills` are removed with `npx skills remove`.

## Building from source

`go build ./apps/cli/cmd/smithy` builds smithy; the release adds the tags in `tools/scripts/release-tags.txt`: `grpcnotrace` and the `ts_omit_*` tags for tailscale features smithy does not use (ADR 0020).

## GitHub access

| You have | smithy uses |
|---|---|
| `gh` signed in | the GitHub CLI (recommended) |
| `GH_TOKEN` or `GITHUB_TOKEN` | the GitHub API |
| neither | pushes the branch and prints a compare URL |

## Keys

API keys live in `~/.smithy/auth.json` (mode 0600, AES-GCM encrypted with `~/.smithy/auth.key`, kept next to it), never in a config file. A plaintext `auth.json` from before v0.22 is refused: update through v0.27 first. Back up `auth.key` with `auth.json`: without it the keys cannot be read (delete both and set the keys again). Set them with
`smithy auth set <name>`, for example `smithy auth set linear < keyfile`.

Under `--profile auto` the allow-lists for claude and opencode deny reading both files, but any
process running as you can read `auth.json` and `auth.key`, agents included, unless the optional
OS sandbox (`auto.sandbox`, off by default) is on. Use test or least-privilege keys.
