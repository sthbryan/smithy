### Highlights

- **Ask any agent about Smithy.** A new skill, `about-smithy`, teaches your agents what Smithy is and how to set it up: a bot, a
  chat app, a routine, a key, your phone, or why something failed. It also works in an agent that Smithy did not start.

### Fixed

- `uninstall.sh`, used where Smithy itself does not run, also removes the skill `pages`.
- An agent in a session always finds the command `smithy`, also when only the desktop app brought it.

### Details

- `use-smithy` keeps to work on code and to its own setup; bots and routines moved from its `SETUP.md` to `about-smithy`.
- `tests/about-smithy` fails when a command, flag, setting, tool, slash command or page that the skill names is not in the code.
- `smithy setup block add` writes a block that names the new skill; run it again to refresh yours.
