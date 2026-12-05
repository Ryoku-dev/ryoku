{ pkgs }:

pkgs.stdenvNoCC.mkDerivation rec {
  pname = "prowl-bin";
  version = "0.17.3";

  # The upstream prebuilt release binary: prowl needs CGO and sqlite-vec, so it
  # is not built in the Ryoku pipeline. Bump version and hash to follow a release.
  src = pkgs.fetchurl {
    url = "https://github.com/neur0map/prowl/releases/download/v${version}/prowl-linux-amd64";
    hash = "sha256-+tVrQYKImlXQctALrS/yOPvEoj/5wTVGvkP+fRGY5rg=";
  };

  dontUnpack = true;

  installPhase = ''
    runHook preInstall
    mkdir -p "$out/bin"
    install -m755 "$src" "$out/bin/prowl"
    runHook postInstall
  '';

  meta = {
    description = "Local code-intelligence engine that Ryoku Oni drives for project indexing";
    homepage = "https://github.com/neur0map/prowl";
    license = pkgs.lib.licenses.mit;
    platforms = [ "x86_64-linux" ];
    sourceProvenance = with pkgs.lib.sourceTypes; [ binaryNativeCode ];
  };
}
