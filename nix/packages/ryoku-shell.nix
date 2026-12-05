{ pkgs, src, desktopData }:

let
  # polkit is a multi-output package:
  #   bin -> pkexec and CLI tools
  #   out -> daemon, systemd units and polkit-agent-helper-1
  polkitOut = pkgs.lib.getOutput "out" pkgs.polkit;
  oniPython = pkgs.python3.withPackages (ps: [ ps.pygobject3 ]);
in

pkgs.stdenv.mkDerivation {
  pname = "ryoku-shell";
  version = "unstable";

  inherit src;

  nativeBuildInputs = [
    pkgs.go
    pkgs.makeWrapper
    pkgs.pkg-config
    pkgs.wayland-scanner
  ];

  buildInputs = [ pkgs.wayland pkgs.libxkbcommon ];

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
        -ldflags "-X main.shippedKnowledgeRoot=${desktopData}/share/ryoku/vault -X main.desktopPython=${oniPython}/bin/python3" \
        -o "$TMPDIR/ryoku-oni" \
        .
    )
    ryoku/oni/wayland/build.sh "$TMPDIR/ryoku-oni-pointer" "$TMPDIR/ryoku-oni-keyboard"

    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall

    mkdir -p "$out/bin"
    install -Dm755 "$TMPDIR/ryoku-shell" "$out/bin/ryoku-shell"
    install -Dm755 "$TMPDIR/ryoku-oni" "$out/bin/ryoku-oni"
    install -Dm755 "$TMPDIR/ryoku-oni-pointer" "$out/bin/ryoku-oni-pointer"
    install -Dm755 "$TMPDIR/ryoku-oni-keyboard" "$out/bin/ryoku-oni-keyboard"
    install -Dm644 ryoku/oni/wayland/wlr-virtual-pointer-unstable-v1.xml \
      "$out/share/licenses/ryoku-shell/LICENSE.virtual-pointer.xml"
    install -Dm644 ryoku/dictation/proto/virtual-keyboard-unstable-v1.xml \
      "$out/share/licenses/ryoku-shell/LICENSE.virtual-keyboard.xml"
    wrapProgram "$out/bin/ryoku-oni" \
      --prefix GI_TYPELIB_PATH : "${pkgs.lib.makeSearchPath "lib/girepository-1.0" [ pkgs.at-spi2-core pkgs.glib ]}" \
      --prefix PATH : "$out/bin:${pkgs.lib.makeBinPath [ pkgs.grim ]}"

    runHook postInstall
  '';

  meta = {
    description = "Ryoku desktop shell IPC daemon and Oni integration service";
    homepage = "https://github.com/Ryoku-dev/ryoku-arch";
    license = with pkgs.lib.licenses; [ gpl3Only mit ];
    platforms = [ "x86_64-linux" ];
  };
}
