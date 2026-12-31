### Fixed

- A bot's answer in Discord, Slack or Telegram could end with the word `NO_REPLY`, which is meant for Smithy.
- The terminal's settings can choose the notices for an answer, a failure and a changed artifact, as the web app does.
- A bot that leads always hears how the work it gave ended: also when the session was busy with you, sent a note on the
  way, was stopped, failed, or waited for another one that had nothing to say. No result goes to the wrong session after a stop.
- An answer to you while a bot has other work going on gives its notice right away.
- A bot gives the same session at most twelve pieces of work before a person, a routine or its own wake-up writes. The next one is refused with a reason; before, its report was lost without a word.
