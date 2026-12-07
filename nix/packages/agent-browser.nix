{ pkgs }:

pkgs.stdenvNoCC.mkDerivation rec {
  pname = "agent-browser-bin";
  version = "0.45.0";

  # The upstream static (musl) release binary, which needs no runtime libraries.
  # Bump version and hashes to follow a release.
  src = pkgs.fetchurl {
    url = "https://github.com/vercel-labs/agent-browser/releases/download/v${version}/agent-browser-linux-musl-x64";
    hash = "sha256-L1RtZNz1+sqUuLmO/6eCM//iXeHXt4yDkqxETm6YWLM=";
  };

  licenseFile = pkgs.fetchurl {
    url = "https://raw.githubusercontent.com/vercel-labs/agent-browser/v${version}/LICENSE";
    hash = "sha256-AUuzHoPVwudq6hzG6CIXNGq0E2LzLLNVrQ9cEKoK6v8=";
  };

  dontUnpack = true;
  dontStrip = true;

  installPhase = ''
    runHook preInstall
    install -Dm755 "$src" "$out/bin/agent-browser"
    install -Dm644 ${licenseFile} "$out/share/licenses/agent-browser-bin/LICENSE"
    runHook postInstall
  '';

  meta = {
    description = "Browser automation command line that Ryoku Oni drives for full pages";
    homepage = "https://github.com/vercel-labs/agent-browser";
    license = pkgs.lib.licenses.asl20;
    platforms = [ "x86_64-linux" ];
    sourceProvenance = with pkgs.lib.sourceTypes; [ binaryNativeCode ];
  };
}
