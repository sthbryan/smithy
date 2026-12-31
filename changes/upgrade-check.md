### Fixed

- Updating from v0.32.0 or older with the daemon as a service (on Linux, any daemon) starts the new version. It said it had restarted, and the old one went on; after the next login it could fail to start at all.
- A service set up from Homebrew comes back after `brew upgrade`, the next time you open `smithy` or the desktop app.
- A page left open while smithy is updated loads again by itself when you use it. It went blank.
- Agents that talk straight to a provider's API start on a Mac when smithy runs from the command on your PATH. They said "smithy-ai not found".

### Details

- After `smithy update` from v0.32.0, run `smithy` once: that brings the new daemon in. Sessions at work stop when it restarts, so it asks first.
- v0.32.0 does not open the database of this version. To be able to go back, stop smithy and copy `~/.smithy/smithy.db` before you update.
- `install.sh`: the `smithy` in the folder of the version it replaces (v0.28 to v0.32.0) becomes a link to the new one, since the updater of those versions starts the daemon from there.
- The daemon answers a request for a script of another build with one that reloads the page, at most once every 10 seconds.
