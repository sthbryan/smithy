### Highlights

- Settings > Uninstall takes smithy off your computer: the programs, the command, the background service, the skills and the desktop app. Keep your bots, chats and keys for the next time, or remove everything.

### New

- Settings > Uninstall lists what goes, with sizes, and what stays, with the command for what Homebrew or apt installed. It says first when sessions are working, and removing everything asks you to type a word.
- `smithy uninstall` also removes the desktop app, its caches, smithy's block in your agents' instruction files and the tools smithy downloaded. With `--purge` the app's settings go too.
- `smithy uninstall --stop-serve` turns off the `tailscale serve` that leads to smithy. Without it, it only tells you.

### Fixed

- `smithy uninstall` left the background service behind, which tried to start a smithy that was gone.
- A startup file that smithy created only for its PATH line is removed with the line.

### Details

- `GET /v1/uninstall` is the plan `smithy uninstall` prints, and `POST /v1/uninstall` runs it in a process of its own that outlives the daemon. Both are for this computer's own token only, and refuse in a container.
- What that process could not remove is in a `smithy-uninstall-*.log` in the temporary folder; it deletes the file when all went well.
- With a HOME that is not the account's, only what is inside that HOME goes. In tests, removing anything outside the temporary folder panics.
- `uninstall.sh` hands over to the installed `smithy` when it knows all this.
