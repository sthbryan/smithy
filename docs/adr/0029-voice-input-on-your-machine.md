# 0029 · Voice input: Hex, or a small engine in WebAssembly

- Status: accepted
- Date: 2026-12-31

## Context and Problem Statement

Talking is faster than typing a long request, on a phone most of all. The browsers' own speech recognition sends the
sound to a company, or is missing (the Mac app's WebKit, Firefox). People who speak Spanish at work mix in English:
"corre los tests y haz el deploy". Whatever writes that down has to run on the person's own machines, need no
Python, and add neither cgo nor a new dependency to the binary.

## Decision Outcome

**The page records, the daemon writes it down: with Hex when that machine has it, else with TinyASR, which smithy runs
itself in wazero.**

- The page asks for the microphone only on a press, brings the sound to 16 kHz in an `AudioWorklet` and sends it to
  `POST /v1/dictation`: at most 3 minutes, behind the daemon's own sign-in, never to a picked server. The text goes into the
  box. The person sends it.
- **Hex** (`hex transcribe <file> --json`) hears best and many who dictate have it. It gets a file that smithy names, in a private
  temp folder that is deleted after. An older app with the same name has no command line, so smithy looks at the
  app's identifier first. `SMITHY_HEX` names another program, or `off`.
- **TinyASR** (github.com/dkaraush/tinyasr, Apache-2.0) is one 0.3 MB module in the binary, built from a pinned commit by
  `tools/scripts/tinyasr-wasm.sh`. It imports nothing, so it can compute and do nothing else; a test keeps it so. Its models
  (38 MB: English, Spanish, Italian, Portuguese, a voice detector and a language detector) are downloaded once, after the person
  saw the size and said yes, from one revision on Hugging Face with their sha256 in the code. It leaves memory a minute after it
  was used (at first five, see below).
- `dictation.enabled` and `dictation.language` are read from the user's settings only.

### What was measured

On a Mac mini, without network, the native engines through sherpa-onnx, with 83 clips of synthetic voices: 36 sentences of Mexican Spanish with English words, 27 in
Spanish, 20 in English. Word error rate, lower is better.

| Engine | Spanish with English words | of the English words, wrong | Spanish | English | Download |
|---|---|---|---|---|---|
| Parakeet v3, the model Hex uses | 4.4% | 8.8% | 4.6% | 1.5% | 488 MB, and a runtime for each system |
| **TinyASR in wazero** | 6.9% | 23.5% | 4.6% | 2.5% | 38 MB |
| Whisper small | 10.0% | 20.6% | 5.2% | 7.1% | 374 MB, and a runtime |
| Whisper base | 27.5% | 61.8% | 6.4% | 6.7% | 207 MB, and a runtime |

TinyASR gets half a second of silence before and after the sound, as the daemon gives it; without it it got 10.6%, 26.5%, 4.5% and
5.4%, and lost some sounds of one word. The others were measured without. It writes about 11 times faster than one talks and takes
110 MB of memory. Hex itself was not run: it was tested against a stand-in that follows its source.

### Rejected

- **TinyASR in the page.** It is two to three times faster there and the sound would not leave the phone. But each browser would
  download the 38 MB and hold the 110 MB, and Hex needs the way through the daemon anyway: two paths for one button.
- **Parakeet or Whisper as smithy's own.** A native library for each system and ten times the download.
- **The system's recognizer.** Another helper and permission, on the Mac only.

### In any app (TK-323)

In the Mac app two keys held down anywhere do the same, and the words are typed where the cursor is. It is off until the person
turns it on. The recognizer stays the daemon's; the app only brings the sound, natively, for a page that is hidden cannot listen.

- **Two keys that write nothing**, right Option and right Shift unless changed: the app in front needs none of them, so nothing is
  taken from it, and Smithy hears only of these keys, never of what is typed. Command with Option is not offered: with Escape,
  which gives up, it opens Force Quit.
- **Typed, not pasted.** Pasting would mean to read the clipboard, for which macOS asks, and to put it back in time. The keys carry
  the text themselves and the clipboard is never touched.
- **Two permissions**, the microphone and Accessibility, which covers both the keys and the typing; Input Monitoring is not needed.
  The app is signed ad hoc: for macOS each update is another app, and it asks again. The app says so when that happens.
- **Only the daemon of the same computer** writes it down; without one the setting is not there. Neither is it on Windows and Linux:
  keys, typing and the sign need other code on each, and Wayland keeps apps from both.
- **Memory.** Loading takes half a second (hash 15 ms, module 130 ms, unpacking 230 ms, models 110 ms). It is done while one talks
  (`POST /v1/dictation/warm`), so nobody waits for it and 1 minute in memory is enough. The module's memory comes from the
  system instead of Go: a daemon went from 25 MB to 134 MB with it and back to 36 MB. Before, about 450 MB stayed, for macOS
  counts what Go frees as still used.

## Consequences

- A page has the microphone only on https or on the same computer. Elsewhere there is no button, and Settings says why.
- The Mac app names the microphone in its `Info.plist` and its entitlements. It is not signed by a known developer, so macOS may ask
  again after an update.
- One word alone and names of tools come out wrong more often than sentences do. Who needs better installs Hex.
