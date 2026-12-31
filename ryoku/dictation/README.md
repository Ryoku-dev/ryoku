# dictation

Ryoku's voice typing: a microphone stream, a speech model and a keyboard, in one
process.

```
Super + `  →  ryoku-shell voice  →  ryoku-dictate  →  text in the focused window
```

`ryoku-dictate` captures 16 kHz mono from PipeWire, transcribes locally with
[transcribe.cpp](https://github.com/handy-computer/transcribe.cpp) (Parakeet or
Whisper on ggml) or [TinyASR](https://github.com/dkaraush/tinyasr) (small
multilingual packs with automatic language detection) or Peel Listen 1 via the
[sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) CPU runtime, downloaded
with the model the first time it is selected, then
inserts the result through the Wayland virtual-keyboard protocol. It is the
whole stack: no Voxtype, no Python config editor, no cava process for the
meter, no second capture stream.

## Pieces

| Path | What it does |
|---|---|
| `src/main.cpp` | the daemon: socket, state machine, silence stop, idle unload |
| `src/capture.cpp` | one PipeWire stream; the same buffer feeds the model and the meter |
| `src/engine.cpp` | the GGUF, TinyASR and Peel Listen inference boundary |
| `src/insert.cpp` | seat-layout typing, a Unicode map for other characters, and clipboard paste |
| `src/config.cpp` | `~/.config/ryoku/dictation.conf` |
| `src/wav.cpp` | a WAV reader for `--selftest` |
| `proto/virtual-keyboard-unstable-v1.xml` | the protocol we implement (MIT, wlroots) |

## The socket

`$XDG_RUNTIME_DIR/ryoku-dictate.sock`, one line per message.

- commands: `start`, `start capture [ms] [quiet]` (transcribe without typing;
  give up after `ms` without speech, end after 1 s of quiet; `quiet` is for the shell, which reads that capture's `partial` only to drop talk not meant for it), `stop`, `cancel`, `toggle`, `status`,
  `set <enabled|device|mode|language|model> <value>`, `quit`
- replies: `ok`, `end`, `error <reason>` for a command turned down, and
  `state/model/backend/device/mode/language/gpu/enabled` lines for `status`
- events: `state <loading|recording|transcribing|inserting|idle|error>`,
  `level <rms> <peak>`, `partial <text>` (the words so far, while recording),
  `final <text>` (`\n`, `\r`, `\\` escaped), `took <ms>`,
  `error <text>`, `backend <name>`, `model <path>`, `enabled <true|false>`, `note <text>`

`ryoku-shell` holds one connection open, mirrors it into the `dictation` bus
topic and opens/closes the voice card from it. The Hub talks to the same socket
through `ryoku-hub dictation`.

## Settings

`~/.config/ryoku/dictation.conf`, flat `key=value`:

| Key | Default | Meaning |
|---|---|---|
| `enabled` | `false` | explicit opt-in; turning it off cancels capture or transcription |
| `source` | empty | microphone node; empty or `default` is the session default |
| `model` | empty | explicit GGUF or `.tzf` path, or Peel Listen model directory; otherwise an installed user model or existing system model |
| `device` | `auto` | `auto`, `cpu` or `gpu`. TinyASR and Peel Listen run on CPU; `gpu` refuses to fall back silently |
| `language` | empty | hint for GGUF models; TinyLID chooses among a selected TinyASR pack's languages |
| `mode` | `paste` | `paste` (clipboard + Ctrl+V) or `type` (synthesised keys) |
| `max_duration_secs` | `120` | the card's blade measures against this |
| `stt` | `local` | who writes the words down: `local`, or `openai`, `groq`, `xai`, `elevenlabs` through `ryoku agent speech transcribe`, which holds the key; live text and the wake word stay local |
| `silence_ms` | `1500` | stop after this much quiet once something was said; `0` disables |
| `silence_db` | `-45` | the quietest level that can count as speech; a voice must also stand 8 dB above the room's own floor |
| `type_delay_ms` | `2` | gap between synthesised keys |
| `spoken_punctuation` | `false` | in voice typing, write "comma", "period", "new line" as marks; "scratch that", "backspace three" and "enter" alone act as keys |
| `idle_unload_secs` | `90` | unmap the model when idle; `0` keeps it resident |
| `action` | `type` | what Super+` does: `type` dictates, `control` runs `ryoku agent voice` on what was heard (read by the shell) |
| `ask_ryoni` | `true` | in voice control, send what Ryoku does not know to Ryoni (read by `ryoku agent voice`) |
| `follow_up` | `false` | in voice control, listen once more after an answer (read by the shell) |
| `wake` | `false` | in voice control, keep a quiet capture open and run what follows the wake word (read by the shell) |
| `wake_word` | `computer` | the word that starts a command when `wake` is on |
| `speak` | `false` | in voice control, read the answer aloud with Piper or eSpeak NG (read by the shell) |

`start capture <ms>` gives up and goes back to idle when nobody speaks for
`<ms>`; plain `start capture` waits for the key.

## Models

The engine package contains no speech model and updates never fetch one.
Settings downloads models into `$XDG_DATA_HOME/ryoku/dictation/models` only
when the user chooses Download: Parakeet 110M (135 MB, English, 2.43% WER),
Parakeet 0.6B (1.69%, English), Parakeet Ultra (1.80%, 25 European languages),
Whisper large-v3-turbo (2.01%, about 100 languages), Peel Listen 1 (46 MB
model, 2.55% WER; its CPU runtime downloads as an 11 MB archive on first
selection and uses 35 MB installed; English) and TinyASR
language packs. Downloads are staged and selected only after all pinned SHA-256
checks pass. Existing user and system models remain discoverable.

## Compute: the CPU and GPU switch

The engine library and every ggml backend module live in one directory,
`/usr/lib/ryoku/dictation`, which is also where the daemon looks at startup.
The engine package includes both `libggml-cpu.so` and `libggml-vulkan.so`.
GPU availability is probed on the machine using it and still requires a working
Vulkan driver. `device=gpu` requests it explicitly; Automatic can use the CPU
when no usable GPU is available.

| Model (11 s clip) | CPU | Vulkan |
|---|---|---|
| parakeet-tdt_ctc-110m | 117 ms | 42 ms |
| parakeet-tdt-0.6b-v2 | 485 ms | 113 ms |

A GPU backend compiles its shaders on the first real run, which measured 11 s on
a cold box, so `Engine::load` runs a half-second of silence before reporting the
model ready: the cost lands in the card's "Preparing" state instead of the first
dictation.

The daemon finds its own directory first, so a build tree, a package staging
root and an installed system all work with no setup. Two overrides exist for
packaging checks, never for users: `RYOKU_DICTATION_BACKENDS` (a backend
directory) and `RYOKU_DICTATION_PREFIX` (a staging root, so `makepkg`, `nix` and
`xbps-src` output can be proved before it is installed).

## Build and test

```bash
./build.sh                     # builds build/ryoku-dictate and build/dictate-test
./build/dictate-test           # config, UTF-8, keymap (xkbcommon compiles it), WAV
./build/ryoku-dictate --selftest clip.wav --model model.gguf
```

The engine is fetched at a pinned tag and hash by CMake; point `TRANSCRIBE_SRC`
at a checkout to build offline.

Every shell source deploy calls `./deploy.sh`, including machines without an
existing engine. It installs missing native development tools, builds the
model-free package payload and installs the executable, private CPU/Vulkan
libraries and on-demand service. It refreshes the user manager's unit metadata
and restarts only an active service; `--no-reload` leaves the process alone.
`DESTDIR` stages the same payload without changing services.

A dictation can be proved end to end without a microphone: make a loopback pair,
play a clip into it, record from the other end.

```bash
pw-loopback --capture-props='media.class=Audio/Sink node.name=ryoku-test-sink' \
            --playback-props='media.class=Audio/Source node.name=ryoku-test-mic' &
config=$(mktemp -d)
mkdir -p "$config/ryoku"
printf 'enabled=true\nsource=ryoku-test-mic\nsilence_ms=0\n' > "$config/ryoku/dictation.conf"
XDG_CONFIG_HOME="$config" RYOKU_DICTATE_NO_INSERT=1 ryoku-dictate --serve &
# start → pw-play --target ryoku-test-sink clip.wav → stop → read `final`
```

`RYOKU_DICTATE_NO_INSERT=1` keeps the text out of the focused window while
testing; `--print-config` reports the resolved model and built backends.
