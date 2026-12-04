{ pkgs, src }:

pkgs.stdenv.mkDerivation {
  pname = "ryoku-ryomarket";
  version = "unstable";

  # The market module has a local replacement in docs/lithic/library/go.
  src = src;
  nativeBuildInputs = [ pkgs.go pkgs.pkg-config pkgs.makeWrapper ];
  buildInputs = with pkgs; [
    wayland libxkbcommon libx11 libxcb libxcursor libxfixes
    libglvnd libffi vulkan-headers vulkan-loader
  ];

  buildPhase = ''
    runHook preBuild
    export HOME="$TMPDIR"
    export GOCACHE="$TMPDIR/go-cache"
    export GOTOOLCHAIN=local GOPROXY=off
    cd ryoku/apps/ryostore/market
    for program in ryomarket ryomarket-portable ryomarket-nix; do
      go build -mod=vendor -trimpath -o "$TMPDIR/$program" "./cmd/$program"
    done
    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    for program in ryomarket ryomarket-portable ryomarket-nix; do
      install -Dm755 "$TMPDIR/$program" "$out/bin/$program"
    done
    install -Dm644 LICENSE "$out/share/licenses/ryomarket/LICENSE"
    for license in ../../../../docs/lithic/library/go/fonts/*-OFL.txt; do
      install -Dm644 "$license" "$out/share/licenses/ryomarket/$(basename "$license")"
    done
    wrapProgram "$out/bin/ryomarket" \
      --set RYOMARKET_APPS_FLAKE "github:Ryoku-dev/ryomarket/7ca1aa29283c09af0050492c059364c99ccb517b" \
      --prefix LD_LIBRARY_PATH : "${pkgs.lib.makeLibraryPath (with pkgs; [
      wayland libxkbcommon libx11 libxcb libxcursor libxfixes libglvnd vulkan-loader
    ])}"
    runHook postInstall
  '';

  meta = {
    description = "Ryoku application and desktop marketplace";
    homepage = "https://github.com/Ryoku-dev/ryomarket";
    license = [ pkgs.lib.licenses.gpl3Only pkgs.lib.licenses.ofl ];
    platforms = pkgs.lib.platforms.linux;
    mainProgram = "ryomarket";
  };
}
