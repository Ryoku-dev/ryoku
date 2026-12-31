# Notices: ryoku-dictation

Ryoku dictation is GPL-3.0-or-later. It builds against, and ships, the
following third-party work.

## transcribe.cpp

- Upstream: https://github.com/handy-computer/transcribe.cpp
- Revision: v0.6.0 (pinned in `ryoku/dictation/CMakeLists.txt` with a SHA-256 of
  the release tarball)
- Licence: MIT
- Used as: the speech inference engine, built from source and linked into
  `ryoku-dictate`. It is fetched at build time, never vendored.

## ggml

- Upstream: https://github.com/ggml-org/ggml (as vendored inside transcribe.cpp)
- Licence: MIT
- Used as: the tensor runtime under transcribe.cpp. The engine package includes
  the CPU and Vulkan backend modules.

## TinyASR

- Upstream: https://github.com/dkaraush/tinyasr
- Revision: `c2e03f26442ab2e4b9e14c3919a85eede2f86d84` (pinned in
  `ryoku/dictation/CMakeLists.txt` with a SHA-256 of the source archive)
- Licence: Apache-2.0
- Used as: the multilingual speech inference engine, built from source and
  linked into `ryoku-dictate`. Its language packs are separate downloads from
  Settings, not part of the engine package.

## sherpa-onnx and ONNX Runtime

- Upstream: https://github.com/k2-fsa/sherpa-onnx
- Revision: v2.0.4 (headers pinned in `ryoku/dictation/CMakeLists.txt`; the
  Linux x86-64 runtime release archive and its two extracted libraries are
  pinned by SHA-256 and exact size in `ryoku/hub/backend/dictation.go`)
- Licence: Apache-2.0; its ONNX Runtime 1.28.2 dependency is MIT.
- Used as: the CPU inference runtime for Peel Listen 1. The C API and ONNX
  Runtime shared libraries download with the model only when the user selects
  Peel Listen 1. License texts ship in
  `/usr/share/licenses/ryoku-dictation/`; exact licenses are also in
  `LICENSES/` in this source tree.

## Model: Peel Listen 1

- Upstream: https://huggingface.co/BananaPeelLabs/peel-listen-1
- Revision: `e0b0d515b74bdc63f7ca8dd63a95493038d35392` (pinned in the model
  catalogue with SHA-256 and exact size for each file)
- Licence: Apache-2.0
- Available as: the 46 MB English Zipformer transducer pack, downloaded in
  Settings and run locally by sherpa-onnx.
- Attribution: BananaPeelLabs; fine-tuned from SpeedASR-v1-65M by SpeedAudio.

## Silero VAD and TinyLID

- Upstream: https://github.com/snakers4/silero-vad
- Silero VAD licence: MIT
- TinyLID licence: Apache-2.0; it is part of TinyASR.
- Used as: the first TinyASR model install downloads the shared VAD and spoken
  language identifier data files. They are checked against pinned SHA-256
  hashes and stored with the user's downloaded models.

## Model: Parakeet TDT-CTC 110M

- Weights: NVIDIA Parakeet, converted and quantised by handy-computer
  (https://huggingface.co/handy-computer/parakeet-tdt_ctc-110m-gguf)
- Licence: CC-BY-4.0
- Available as: a separate 135 MB download in Settings, pinned by SHA-256 in
  the model catalogue; weights are not part of the engine package.
- Attribution: NVIDIA Parakeet, via handy-computer's GGUF conversion.

## Optional models

Downloaded by the user from the pinned catalogue in
`ryoku/hub/backend/dictation.go`: Parakeet 0.6B and Parakeet Ultra (NVIDIA,
CC-BY-4.0, via handy-computer), Whisper large-v3-turbo (OpenAI, MIT, via
handy-computer), and 38 TinyASR language packs (Apache-2.0). Each catalogue
entry carries its licence and SHA-256.

## Protocol

`proto/virtual-keyboard-unstable-v1.xml` is the Wayland virtual-keyboard
protocol, © its authors, MIT.
