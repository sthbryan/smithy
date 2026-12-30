### Highlights

- The desktop app is all you need to install. It brings smithy with it: press "Use smithy on this computer" and it is set up, started and open.

### New

- The app's first screen asks where smithy should run: on this computer, or on another one with a pair link or an address.
- When smithy on this computer is older than the app, one button updates it, also when it came from Homebrew. If sessions are working, it asks first.
- Settings > Servers in the app can start smithy on this computer, not only stop it.

### Fixed

- The app told people without smithy to type a command they did not have.
- If smithy is installed but does not start, the app shows why and can try again.
- What the app could not do while setting smithy up, such as adding it to PATH on Windows, is now said.
- An app update that finds nothing or fails says so. It used to keep spinning.
- The app finds smithy on Windows where the installer puts it.

### Details

- `cli/` in the app's resources holds the release's `smithy`, `smithy-md`, `smithy-ai` and `rg`. `apps.yml` takes the archive of the same tag, checks its checksum and attestation, and runs the smithy inside every installer before they are published. `node scripts/cli.mjs local` does it from a checkout.
- The app runs `smithy setup machine --json` from there. `client.local_daemon` is no longer read: the choice is `local` in the app's `servers.json`.
- The macOS disk image grows from 4.7 MB to 33 MB. ADR 0024 has the amendment.
