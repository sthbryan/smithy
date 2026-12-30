### Highlights

- Installing smithy and its skills needs no network once you have the app or the archive: the skills come with it.

### New

- When smithy on your computer is newer than the desktop app and no newer app is out, the app says so and gives you a way on: open smithy in the browser, or put the app's own version back on this computer. It offers the second only when that version can read your chats and keys.

### Fixed

- The skills were not installed on a computer without a connection to GitHub, or behind a proxy.
- "Update the app" ended in "No newer version of the app is out" and nothing else to do.
- "Update it for me" could bring back the same screen without a word when a development build was installed, or when the older smithy kept running. When it fails it now also shows the command to do it yourself.
- Updating smithy from the browser to a version newer than the page waited three minutes and called it a failure.

### Details

- Each platform archive and the desktop app hold `smithy-skills.tar.gz`; `smithy setup machine` and `install.sh` keep it beside the binary. `smithy skills install` downloads only when that file is missing or broken. The separate release asset stays for older versions.
- `smithy setup machine --replace-newer` replaces a newer smithy, and changes nothing when a newer one changed the database or the format of the saved keys. `--check` has `reads`, which says that beforehand.
- The Go tests no longer leave `smithy-test-home-*` and `daemon-smithy-ai-*` folders in the temp dir.
