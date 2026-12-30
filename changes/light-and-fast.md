### New

- smithy starts faster and its program takes 14 % less disk. Commands that read your settings in a repo take half the time.
- A long chat in the web stays smooth while an answer streams in: it no longer holds the page, on a slow computer either.
- Long chats in the terminal draw faster.

### Details

- TUI: the chat's text areas live behind a pointer (`boxed`), so the chat model Bubble Tea copies at each message is under 5 KB, not 42 KB: 6 MB less code and `BenchmarkChatFrame1k` 437 to 241 µs, `BenchmarkChatFrame10k` 671 to 475. `TestChatViewStaysSmall` keeps it so; recorded frames (`testdata/inputs.golden`) prove the screens did not change.
- Web assets are embedded as `.br` and `.gz` only; a client that takes neither gets the `.gz` unpacked. `index.html` and `sw.js` keep their originals.
- Package-level regexps compile on first use (`x/lazyre`): a start allocates 1 MB, not 4.5, and runs no garbage collection. `TestStartupAllocatesLittle` guards it.
- The repo's settings are found with one git call, not three, and with none outside a checkout. `GET /v1/setup` asks git once, not once per skill (45 to 6 ms).
- Web: the tabs beside a chat count the steps instead of building the timeline at each streamed word (its cost was the square of the steps). In a chat of 1500 turns with the CPU slowed 4 times, 600 streamed parts take 0.4 to 0.7 s of script, from 6.6, with at most 2 long tasks, from 60.
- The web's first load has one budget for both builds, 24 KB gzip (it was 36 and 40; ADR 0010).
- The page that lists the agents no longer waits for npm and pnpm to answer, which could take seconds on a slow computer.
