{ pkgs, src, desktopData }:

let
  # ryoni and ryoni-app trust only the onid beside them, compared by the file
  # the running daemon executes, and onid starts ryoni-app from its own
  # directory. So all of them live in this one $out/bin, and none of the three
  # is wrapped: a wrapper would make the running file a different one.
  atspiPython = pkgs.python3.withPackages (ps: [ ps.pygobject3 ]);
  bwrap = "${pkgs.bubblewrap}/bin/bwrap";
  secretTool = "${pkgs.libsecret}/bin/secret-tool";
  ldflags = pkgs.lib.concatStringsSep " " [
    "-X ryoku/oni/internal/system/knowledge.shippedKnowledgeRoot=${desktopData}/share/ryoku/vault"
    "-X ryoku/oni/internal/system/tools.desktopPython=${placeholder "out"}/libexec/onid/python3"
    "-X ryoku/oni/internal/shield.BwrapPath=${bwrap}"
    "-X ryoku/oni/internal/kura/store.SecretToolPath=${secretTool}"
  ];
in

pkgs.stdenv.mkDerivation {
  pname = "ryoku-oni";
  version = "unstable";

  # The app module has local replacements for ryoku/oni, ryoku-i18n and
  # docs/lithic/library/go, all vendored, so it builds from the whole tree.
  inherit src;

  nativeBuildInputs = [
    pkgs.go
    pkgs.makeWrapper
    pkgs.pkg-config
    pkgs.wayland-scanner
  ];

  buildInputs = with pkgs; [
    wayland libxkbcommon libx11 libxcb libxcursor libxfixes
    libglvnd libffi vulkan-headers vulkan-loader
  ];

  buildPhase = ''
    runHook preBuild

    export HOME="$TMPDIR"
    export GOCACHE="$TMPDIR/go-cache"
    export GOTOOLCHAIN=local GOPROXY=off

    test -x "${bwrap}"
    test -x "${secretTool}"
    mkdir -p "$TMPDIR/oni"

    (
      cd ryoku/oni
      for program in onid ryoni; do
        CGO_ENABLED=0 go build -mod=vendor -trimpath \
          -ldflags "${ldflags}" \
          -o "$TMPDIR/oni/$program" "./cmd/$program"
      done
    )
    ryoku/oni/wayland/build.sh "$TMPDIR/oni"
    (
      cd ryoku/oni/app
      CGO_ENABLED=1 go build -mod=vendor -trimpath \
        -o "$TMPDIR/oni/ryoni-app" ./cmd/ryoni-app
    )

    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall

    for program in onid ryoni onid-pointer onid-keyboard ryoni-app; do
      install -Dm755 "$TMPDIR/oni/$program" "$out/bin/$program"
    done
    install -Dm644 ryoku/oni/app/packaging/dev.ryoku.oni.desktop \
      "$out/share/applications/dev.ryoku.oni.desktop"
    install -Dm644 ryoku/oni/app/packaging/dev.ryoku.oni.svg \
      "$out/share/icons/hicolor/scalable/apps/dev.ryoku.oni.svg"
    install -Dm644 ryoku/oni/wayland/wlr-virtual-pointer-unstable-v1.xml \
      "$out/share/licenses/onid/LICENSE.virtual-pointer.xml"
    install -Dm644 ryoku/dictation/proto/virtual-keyboard-unstable-v1.xml \
      "$out/share/licenses/onid/LICENSE.virtual-keyboard.xml"
    (cd ryoku/oni/vendor && find . -type f \( -name LICENSE -o -name PATENTS \) -printf '%P\n') |
      while IFS= read -r notice; do
        install -Dm644 "ryoku/oni/vendor/$notice" "$out/share/licenses/onid/$notice"
      done
    (cd ryoku/oni/app/vendor && find . -type f \( -name LICENSE -o -name NOTICE -o -name PATENTS \) -printf '%P\n') |
      while IFS= read -r notice; do
        install -Dm644 "ryoku/oni/app/vendor/$notice" "$out/share/licenses/ryoni-app/$notice"
      done
    install -Dm644 docs/lithic/library/go/fonts/Geologica-OFL.txt \
      "$out/share/licenses/ryoni-app/LICENSE.geologica"
    install -Dm644 docs/lithic/library/go/fonts/MartianMono-OFL.txt \
      "$out/share/licenses/ryoni-app/LICENSE.martian-mono"
    install -Dm644 ryoku/oni/app/packaging/THIRD-PARTY-NOTICES \
      "$out/share/licenses/ryoni-app/THIRD-PARTY-NOTICES"
    install -Dm644 ryoku/oni/app/packaging/LICENSE.apache-2.0 \
      "$out/share/licenses/ryoni-app/LICENSE.apache-2.0"

    # The desktop-control program imports Atspi through gobject-introspection.
    # Only the interpreter is wrapped; onid names it at link time.
    makeWrapper "${atspiPython}/bin/python3" "$out/libexec/onid/python3" \
      --prefix GI_TYPELIB_PATH : "${pkgs.lib.makeSearchPath "lib/girepository-1.0" [ pkgs.at-spi2-core pkgs.glib ]}"

    runHook postInstall
  '';

  # Gio opens libGLESv2 and libvulkan at run time, which the linker never
  # records; they go on the app's own search path because a wrapper is not
  # allowed here. After fixup, whose RPATH shrink would drop them again.
  postFixup = ''
    patchelf --add-rpath "${pkgs.lib.makeLibraryPath [ pkgs.libglvnd pkgs.vulkan-loader ]}" \
      "$out/bin/ryoni-app"
  '';

  meta = {
    description = "Oni and Ryoni: the onid daemon, the ryoni command, its input helpers and the Ryoni app";
    homepage = "https://github.com/Ryoku-dev/ryoku-arch";
    license = with pkgs.lib.licenses; [ gpl3Plus mit bsd3 bsd2 asl20 ofl zlib ];
    platforms = [ "x86_64-linux" ];
    mainProgram = "ryoni";
  };
}
