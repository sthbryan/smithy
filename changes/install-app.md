### Highlights

- The desktop app is all you need to install. It brings smithy with it: press "Use smithy on this computer" and it is set up, started and open.

### New

- The app's first screen asks where smithy should run: on this computer, or on another one with a pair link or an address.
- When smithy on this computer is older than the app, one button updates it, also when it came from Homebrew. If sessions are working, it asks first. When that older one is not running, the app offers the update instead of starting it, and shows the command for doing it yourself.
- Settings > Servers in the app can start smithy on this computer, not only stop it.

### Fixed

- The app told people without smithy to type a command they did not have.
- The app started an older smithy it found on the computer, which could fail with "smithy did not start" the first time you opened it.
- A slow first start no longer counts as a failure: the app says "Starting smithy" and waits for it while it is alive, instead of giving up after 10 seconds.
- If smithy is installed but does not start, the app shows why and can try again.
- What the app could not do while setting smithy up, such as adding it to PATH on Windows, is now said.
- An app update that finds nothing or fails says so. It used to keep spinning.
- The app finds smithy on Windows where the installer puts it.

### Details

- `smithy` looks for the daemon it started every 10 ms, not every 100 ms.
- `smithy setup machine --check <smithy>` compares another smithy command with this one, in one line of JSON; the app asks it before it runs `daemon --bg`.
- `cli/` in the app's resources holds the release's `smithy`, `smithy-md`, `smithy-ai` and `rg`. `apps.yml` takes the archive of the same tag, checks its checksum and attestation, and runs the smithy inside every installer before they are published. `node scripts/cli.mjs local` does it from a checkout.
- The app runs `smithy setup machine --json` from there. `client.local_daemon` is no longer read: the choice is `local` in the app's `servers.json`.
- The macOS disk image grows from 4.7 MB to 33 MB. ADR 0024 has the amendment.
