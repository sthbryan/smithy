The smithy command-line tool goes here before the app is built, so that the app carries it:
`node scripts/cli.mjs local` in `apps/desktop` builds it from this checkout; a release takes the one of
its own tag. Only this file is committed. An app built without it works, and says on its first screen
that it has no smithy inside.
