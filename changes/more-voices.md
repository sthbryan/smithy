### New

- Bring your own speech engine in Settings > Voice: a server that works as OpenAI's does (whisper.cpp's, one on your network, or a company's), or a program that gets a sound file and prints the text. **Try it** is right below.
- Whistle, a small engine of 18 MB that also knows German, French, Dutch and Polish. It hears worse than TinyASR.
- BloodASR, marked beta: TinyASR's models in a third of the memory, with one download for each language. It is slower, and a new project.
- Each engine says where the sound goes: it stays on your computer or your network, or goes to the server you named.

### Fixed

- The speech engine takes less memory while it is loaded, and gives it back sooner.

### Details

- `dictation.engine` also takes `whistle`, `bloodasr`, `server` and `command`; new settings `dictation.server`, `dictation.server_model` and `dictation.command`, and the key `smithy auth set dictation`. They are read from the user settings only, and only the machine's own token changes them. Neither of the two is part of the automatic choice.
- `GET /v1/dictation` has `choices`, `whistle`, `bloodasr`, `server`, `command` and `editable`; `GET /v1/dictation/models` lists what the server has; `/v1/dictation/engine` takes `?engine=whistle` and `?engine=bloodasr`.
- Whistle's module runs in wazero without files, network or a real clock (ADR 0029); BloodASR's opens only the files of its own languages. wazero is at the commit that fixes a wrong division on arm64, until its next release.
