{ pkgs }:

pkgs.stdenv.mkDerivation rec {
  pname = "piper-tts-bin";
  version = "2023.11.14-2";

  # The last upstream prebuilt release of the C++ program, the engine Oni Helper
  # reads aloud with. The archive carries its private onnxruntime, espeak-ng and
  # piper-phonemize libraries and the espeak-ng data it reads from beside
  # itself, so it stays whole in lib/piper-tts and is reached as piper-tts (the
  # name Oni looks for on every edition). Bump version and hashes to follow a
  # release.
  src = pkgs.fetchurl {
    url = "https://github.com/rhasspy/piper/releases/download/${version}/piper_linux_x86_64.tar.gz";
    hash = "sha256-pQy0XzVbevH211jBs2BxeHe6CjmMyMvm0qejom4iWZI=";
  };

  licenseFile = pkgs.fetchurl {
    url = "https://raw.githubusercontent.com/rhasspy/piper/${version}/LICENSE.md";
    hash = "sha256-TNcd7OcDfx1tk8znVwxXq3XqmsVm/UmQvi86sI0VtH8=";
  };

  nativeBuildInputs = [ pkgs.autoPatchelfHook ];

  # libstdc++ and libgcc_s for the bundled onnxruntime.
  buildInputs = [ pkgs.stdenv.cc.cc.lib ];

  dontConfigure = true;
  dontBuild = true;

  installPhase = ''
    runHook preInstall
    mkdir -p "$out/lib/piper-tts" "$out/bin"
    cp -a . "$out/lib/piper-tts/"
    rm -rf "$out/lib/piper-tts/pkgconfig"
    ln -s ../lib/piper-tts/piper "$out/bin/piper-tts"
    install -Dm644 ${licenseFile} "$out/share/licenses/piper-tts-bin/LICENSE"
    runHook postInstall
  '';

  meta = {
    description = "Fast local text to speech that Ryoku Oni Helper reads aloud with";
    homepage = "https://github.com/rhasspy/piper";
    license = pkgs.lib.licenses.mit;
    platforms = [ "x86_64-linux" ];
    sourceProvenance = with pkgs.lib.sourceTypes; [ binaryNativeCode ];
    mainProgram = "piper-tts";
  };
}
