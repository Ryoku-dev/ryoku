{ pkgs, src }:

let
  version = "1.0.0";

  # Engine sources are pinned downloads. Fetch them before the sandboxed build
  # and pass their paths into the payload so CMake needs no network.
  engineTar = pkgs.fetchurl {
    url = "https://github.com/handy-computer/transcribe.cpp/archive/refs/tags/v0.6.0.tar.gz";
    hash = "sha256-rhabafJAaHjWFAHCd597oz596TKLZwM2Kt1Kq/yyglM=";
  };
  # The repository carries every speech pack, so its archive is over 1 GB for
  # under 1 MB of code: take the code alone.
  tinyasrSrc = pkgs.fetchgit {
    url = "https://github.com/dkaraush/tinyasr";
    rev = "c2e03f26442ab2e4b9e14c3919a85eede2f86d84";
    sparseCheckout = [ "src" "include" ];
    hash = "sha256-8jUS5RIQDTKAw7uI62+yPXsKlNElJyXKREMPZa+gKt8=";
  };
  sherpaHeaders = pkgs.fetchurl {
    url = "https://github.com/k2-fsa/sherpa-onnx/archive/refs/tags/v2.0.4.tar.gz";
    hash = "sha256-82iOXJfG8r+M/SvPtHQABTc6KBBUZjFixSsCbuvKLeE=";
  };
  # nixpkgs links its own rustc to an older LLVM than the standard library's
  # AVX-512 calls need, which TinyASR uses. The official build brings its own.
  rust = pkgs.rust.packages.prebuilt;

in
pkgs.stdenv.mkDerivation {
  pname = "ryoku-dictation";
  inherit version;

  inherit src;
  dontUnpack = true;
  dontConfigure = true;

  nativeBuildInputs = [ pkgs.cmake pkgs.makeWrapper pkgs.ninja pkgs.pkg-config pkgs.shaderc pkgs.wayland-scanner rust.cargo rust.rustc ];
  buildInputs = [ pkgs.pipewire pkgs.wayland pkgs.libxkbcommon pkgs.stdenv.cc.cc.lib pkgs.vulkan-headers pkgs.vulkan-loader pkgs.spirv-headers ];

  buildPhase = ''
    runHook preBuild
    mkdir -p build-root engine sherpa-src
    tar xzf ${engineTar} -C engine --strip-components=1
    cp -r ${tinyasrSrc} tinyasr
    chmod -R u+w tinyasr
    tar xzf ${sherpaHeaders} -C sherpa-src --strip-components=1
    export CARGO_HOME="$PWD/cargo-home"
    RYOKU_SRC=$src \
    RYOKU_BUILD_DIR="$PWD/build-root" \
    TRANSCRIBE_SRC="$PWD/engine" \
    TINYASR_SRC="$PWD/tinyasr" \
    SHERPA_ONNX_SRC="$PWD/sherpa-src" \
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

  postFixup = ''
    wrapProgram "$out/bin/ryoku-dictate" \
      --prefix LD_LIBRARY_PATH : "${pkgs.lib.makeLibraryPath [ pkgs.stdenv.cc.cc.lib ]}"
  '';

  meta = {
    description = "Ryoku voice typing: local Parakeet, Whisper, TinyASR and Peel Listen speech-to-text";
    homepage = "https://ryoku.dev";
    license = [ pkgs.lib.licenses.gpl3Plus pkgs.lib.licenses.mit pkgs.lib.licenses.apache2 ];
    platforms = [ "x86_64-linux" ];
  };
}
