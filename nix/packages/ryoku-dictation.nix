{ pkgs, src }:

let
  version = "1.0.0";

  # Engine sources are pinned downloads. Fetch them before the sandboxed build
  # and pass their paths into the payload so CMake needs no network.
  engineTar = pkgs.fetchurl {
    url = "https://github.com/handy-computer/transcribe.cpp/archive/refs/tags/v0.4.2.tar.gz";
    hash = "sha256-VFU3Thitqg15/0gQSxMQnRXdYALt2pme2hF5qG6gnFs=";
  };
  tinyasrTar = pkgs.fetchurl {
    url = "https://github.com/dkaraush/tinyasr/archive/c2e03f26442ab2e4b9e14c3919a85eede2f86d84.tar.gz";
    hash = "sha256-K9spqm0jJd1Af3XNvXXMGNx4V41xABJCcnrijdtTNLg=";
  };

in
pkgs.stdenv.mkDerivation {
  pname = "ryoku-dictation";
  inherit version;

  inherit src;
  dontUnpack = true;
  dontConfigure = true;

  nativeBuildInputs = [ pkgs.cmake pkgs.ninja pkgs.pkg-config pkgs.shaderc pkgs.cargo pkgs.rustc ];
  buildInputs = [ pkgs.pipewire pkgs.wayland pkgs.libxkbcommon pkgs.vulkan-headers pkgs.vulkan-loader pkgs.spirv-headers ];

  buildPhase = ''
    runHook preBuild
    mkdir -p build-root engine tinyasr
    tar xzf ${engineTar} -C engine --strip-components=1
    tar xzf ${tinyasrTar} -C tinyasr --strip-components=1
    RYOKU_SRC=$src \
    RYOKU_BUILD_DIR="$PWD/build-root" \
    TRANSCRIBE_SRC="$PWD/engine" \
    TINYASR_SRC="$PWD/tinyasr" \
      bash $src/release/packages/ryoku-dictation/payload.sh build
    runHook postBuild
  '';

  # The payload lays out a /usr tree (one recipe for every edition); Nix wants it
  # under $out without the prefix, so stage and move.
  installPhase = ''
    runHook preInstall
    mkdir -p stage "$out"
    RYOKU_SRC=$src \
    RYOKU_BUILD_DIR="$PWD/build-root" \
      bash $src/release/packages/ryoku-dictation/payload.sh install "$PWD/stage" systemd
    cp -r stage/usr/. "$out/"
    runHook postInstall
  '';

  meta = {
    description = "Ryoku voice typing: local Parakeet, Whisper and TinyASR speech-to-text";
    homepage = "https://ryoku.dev";
    license = [ pkgs.lib.licenses.gpl3Plus pkgs.lib.licenses.mit ];
    platforms = [ "x86_64-linux" ];
  };
}
