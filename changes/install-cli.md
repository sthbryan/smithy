### Highlights

- Installing smithy needs nothing else and asks for nothing: no `gh`, no variable to set, and `smithy` works in the next terminal you open.

### New

- `smithy setup machine` installs the smithy you run it from, with no download: the command, PATH, the daemon and the skills. The desktop app uses it.
- `smithy web`, `smithy pair`, `smithy attach`, `smithy run` and `smithy cron run` start the daemon when none runs.
- The installer adds `smithy` to your PATH (on a terminal it asks, and Enter means yes) and ends by saying what to do next.

### Fixed

- A machine whose old installer had turned `client.local_daemon` off could not open smithy. The setting is gone and ignored where it is still written.
- `smithy update` on a Homebrew copy says the `brew` command to run, and on the copy inside the desktop app, where the app updates itself. The web's "Update the daemon" says the same at once instead of waiting three minutes.
- After updating with `curl` or `brew upgrade`, `smithy` said "Update to continue: smithy stop, then smithy". It now restarts the daemon on the new version by itself, and asks first when work would stop.
- After an update, a daemon service, and on Linux a background daemon too, kept running the old version.
- A daemon started by the desktop app finds the agents your terminal finds.
- The installer no longer stops when `SHELL` is not set, when `gh` is signed out, or when a slow connection needs more than two minutes.

### Details

- `install.sh` downloads with curl only. The checksum is always required; the build attestation is checked when `gh` is installed, recent and has a stored sign-in, and then a missing, wrong or unanswered one refuses. `SMITHY_ALLOW_UNATTESTED` is accepted and ignored.
- `smithy setup machine --json` prints one line, `{"ok":true,"version","bin","path","skills","daemon","brew","warnings"}` or `{"ok":false,"error","busy"}`. It never replaces a newer version, and restarts a daemon with working sessions only with `--force`.
- A service now records the command on PATH, not the version folder; an update rewrites that one path in an installed service. A daemon started outside a shell (no `SHLVL`) reads PATH from the login shell.
- `POST /v1/update` answers 409 with the reason when `smithy update` ends at once.
- `deploy/docker` builds a release without a GitHub token too, on the checksum alone.
