{ pkgs, src, desktopData }:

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
        -o "$TMPDIR/ryoku-shell" \
        .
    )
    (
      cd ryoku/oni
      GOPROXY=off go build \
        -mod=readonly \
        -trimpath \
        -ldflags "-X main.shippedKnowledgeRoot=${desktopData}/share/ryoku/vault" \
        -o "$TMPDIR/ryoku-oni" \
        .
    )

    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall

    mkdir -p "$out/bin"
    install -Dm755 "$TMPDIR/ryoku-shell" "$out/bin/ryoku-shell"
    install -Dm755 "$TMPDIR/ryoku-oni" "$out/bin/ryoku-oni"

    runHook postInstall
  '';

  meta = {
    description = "Ryoku desktop shell IPC daemon and Oni integration service";
    homepage = "https://github.com/Ryoku-dev/ryoku-arch";
    license = pkgs.lib.licenses.gpl3Only;
    platforms = [ "x86_64-linux" ];
  };
}
