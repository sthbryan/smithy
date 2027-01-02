### New

- Kanti Tiny, a small English voice that comes with Smithy: Settings > Voice > Read-aloud voice. There is nothing to download, and it also reads where the device has no voice of its own. Answers in other languages keep a voice of your device.

### Fixed

- "Read aloud" speaks the language of the answer, with the best voice your device has for it, and leaves out code and links. An answer in Spanish was read by an English voice.

### Details

- `ui.voice` also takes `Kanti Tiny`. `POST /v1/speech` `{"text"}` gives the sound of a few English sentences. The voice ([kanti-tts](https://github.com/kantiai/kanti-tts) 1.0.4, Apache-2.0) is a WebAssembly module of 360 KB that only computes, and takes some 3 MB of memory while it reads (ADR 0029). Its licenses are in the `LICENSE` of each release archive.
