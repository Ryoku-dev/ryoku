{ pkgs }:

pkgs.stdenv.mkDerivation rec {
  pname = "obscura-bin";
  version = "0.2.8";

  # The upstream prebuilt release (the default rendering build): obscura embeds
  # V8 and is not built in the Ryoku pipeline. The archive holds two programs and
  # obscura finds obscura-worker beside itself. Bump version and hashes to follow
  # a release.
  src = pkgs.fetchurl {
    url = "https://github.com/h4ckf0r0day/obscura/releases/download/v${version}/obscura-x86_64-linux.tar.gz";
    hash = "sha256-9lGn9Hiv+8OG0rGmS4WDiTt9gXYPsA3nsc51p/jCROw=";
  };

  licenseFile = pkgs.fetchurl {
    url = "https://raw.githubusercontent.com/h4ckf0r0day/obscura/v${version}/LICENSE";
    hash = "sha256-UOZ1F5fFDe3XXvG4oNnkL1+Ecun7zpHzRxjp+XsMeAo=";
  };

  sourceRoot = ".";

  nativeBuildInputs = [ pkgs.autoPatchelfHook ];

  # libgcc_s.so.1 is the only library beyond the C runtime.
  buildInputs = [ pkgs.stdenv.cc.cc.lib ];

  dontConfigure = true;
  dontBuild = true;

  installPhase = ''
    runHook preInstall
    install -Dm755 obscura "$out/bin/obscura"
    install -Dm755 obscura-worker "$out/bin/obscura-worker"
    install -Dm644 ${licenseFile} "$out/share/licenses/obscura-bin/LICENSE"
    runHook postInstall
  '';

  meta = {
    description = "Light headless browser with its own engine that Ryoku Oni drives over stdio";
    homepage = "https://github.com/h4ckf0r0day/obscura";
    license = pkgs.lib.licenses.asl20;
    platforms = [ "x86_64-linux" ];
    sourceProvenance = with pkgs.lib.sourceTypes; [ binaryNativeCode ];
  };
}
