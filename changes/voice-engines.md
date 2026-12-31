### New

- Choose what writes down your voice in Settings, Appearance, Voice input: Automatic, Hex, TinyASR or the Mac's own recognizer. Each says what it needs. TinyASR can be downloaded and removed there with Hex installed too.
- The Mac app can use the Mac's own recognizer, on the Mac only: nothing is sent to Apple. It needs Dictation turned on in System Settings.
- Try it, in the same place, shows what was heard, by which engine and how long it took, or what went wrong.

### Fixed

- Voice input works with Hex 4. It said "Hex gave no answer: exit status 2".
- When an engine fails, Smithy says which one and why, and offers TinyASR. In Automatic, TinyASR steps in by itself when it is downloaded.

### Details

- New setting `dictation.engine` (`auto`, `hex`, `tinyasr`, `mac`), read from the user settings only. `GET /v1/dictation` has `engine`, `next`, `speaks`, `hex_version` and `hex_why`; `POST /v1/dictation` takes `engine` for one sound and answers `engine` and `note`.
- Hex is told apart by its version without opening it. For Hex 4 Smithy names a model that knows the language, for its command line would take one that only knows English. A version Smithy does not know is not run (ADR 0029).
