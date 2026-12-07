{ pkgs }:

let
  voice = "en_US-ljspeech-medium";
  rev = "v1.0.0";
  base = "https://huggingface.co/rhasspy/piper-voices/resolve/${rev}/en/en_US/ljspeech/medium";
in
pkgs.stdenvNoCC.mkDerivation {
  pname = "piper-voice-en-us-ljspeech";
  version = "1.0.0";

  # The default English voice Oni Helper reads aloud with: Piper's LJ Speech
  # voice at medium quality, trained on the public domain LJ Speech
  # recordings. Oni finds Piper voices in share/piper-voices under the XDG data
  # directories.
  model = pkgs.fetchurl {
    url = "${base}/${voice}.onnx";
    hash = "sha256-b1KnUeI0mr56dnNesJ3Bh1KYx36iNC/9L+95/4G4fyI=";
  };
  config = pkgs.fetchurl {
    url = "${base}/${voice}.onnx.json";
    hash = "sha256-FB1hLMCpXtfvwcqTa4RcI2SWfy6SF8Xb/PafxNbGWGA=";
  };
  card = pkgs.fetchurl {
    url = "${base}/MODEL_CARD";
    hash = "sha256-++4VKcidNrP+dtfp8/gy3OF/RJAKUtdqm9pzVlR2a00=";
  };

  dontUnpack = true;
  dontConfigure = true;
  dontBuild = true;

  installPhase = ''
    runHook preInstall
    install -Dm644 "$model" "$out/share/piper-voices/${voice}.onnx"
    install -Dm644 "$config" "$out/share/piper-voices/${voice}.onnx.json"
    install -Dm644 "$card" "$out/share/licenses/piper-voice-en-us-ljspeech/MODEL_CARD"
    runHook postInstall
  '';

  meta = {
    description = "Piper LJ Speech voice, the default Ryoku Oni Helper reading voice";
    homepage = "https://huggingface.co/rhasspy/piper-voices";
    license = pkgs.lib.licenses.mit;
    platforms = pkgs.lib.platforms.linux;
  };
}
