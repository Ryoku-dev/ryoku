{ pkgs, src, oni }:

let
  # polkit is a multi-output package:
  #   bin -> pkexec and CLI tools
  #   out -> daemon, systemd units and polkit-agent-helper-1
  polkitOut = pkgs.lib.getOutput "out" pkgs.polkit;
in

pkgs.stdenv.mkDerivation {
  pname = "ryoku-shell";
  version = "unstable";

  inherit src;

  nativeBuildInputs = [
    pkgs.go
    pkgs.pkg-config
  ];

  postPatch = ''
    # Fail the Nix build immediately if nixpkgs ever moves this helper.
    test -x \
      "${polkitOut}/lib/polkit-1/polkit-agent-helper-1"

    # Upstream targets the normal Arch/FHS location. NixOS keeps the
    # helper inside polkit's immutable `out` output instead.
    substituteInPlace ryoku/shell/ipc/polkit.go \
      --replace-fail \
        'var polkitHelperPath = "/usr/lib/polkit-1/polkit-agent-helper-1"' \
        'var polkitHelperPath = "${polkitOut}/lib/polkit-1/polkit-agent-helper-1"'
  '';

  buildPhase = ''
    runHook preBuild

    export HOME="$TMPDIR"
    export GOCACHE="$TMPDIR/go-cache"
    export GOTOOLCHAIN=local

    (
      cd ryoku/shell/ipc
      go build \
        -mod=vendor \
        -trimpath \
        -ldflags "-X main.onidPath=${oni}/bin/onid" \
        -o "$TMPDIR/ryoku-shell" \
        .
    )

    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall

    mkdir -p "$out/bin"
    install -Dm755 "$TMPDIR/ryoku-shell" "$out/bin/ryoku-shell"

    runHook postInstall
  '';

  meta = {
    description = "Ryoku desktop shell IPC daemon";
    homepage = "https://github.com/Ryoku-dev/ryoku-arch";
    license = with pkgs.lib.licenses; [ gpl3Only mit ];
    platforms = [ "x86_64-linux" ];
  };
}
