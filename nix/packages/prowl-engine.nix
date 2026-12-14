{ pkgs }:

pkgs.stdenvNoCC.mkDerivation rec {
  pname = "prowl-engine";
  version = "0.19.3";

  # The upstream static release binary. Ryoni carries its own copy, so the desktop
  # bundle leaves this one out. Bump version and hash to follow a release.
  src = pkgs.fetchurl {
    url = "https://github.com/neur0map/prowl-engine/releases/download/v${version}/prowl-linux-amd64";
    hash = "sha256-XPXVb/gBWKsycCFjkqWEaQ1nui3RgebWWqzVch1udgE=";
  };

  dontUnpack = true;

  installPhase = ''
    runHook preInstall
    mkdir -p "$out/bin"
    install -m755 "$src" "$out/bin/prowl"
    runHook postInstall
  '';

  meta = {
    description = "Local code search and navigation for developers and coding agents";
    homepage = "https://github.com/neur0map/prowl-engine";
    mainProgram = "prowl";
    license = pkgs.lib.licenses.mit;
    platforms = [ "x86_64-linux" ];
    sourceProvenance = with pkgs.lib.sourceTypes; [ binaryNativeCode ];
  };
}
