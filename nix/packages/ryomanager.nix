{
  pkgs,
  ryomanagerSrc,
}:

pkgs.buildGoModule rec {
  pname = "ryomanager";
  version = "0.5.0";

  src = ryomanagerSrc;

  vendorHash = "sha256-9BRjMQZUhkbsdco+jlldWKav+4FwVUu9W2KZM4ufmcs=";

  npmRoot = "frontend";
  npmDeps = pkgs.fetchNpmDeps {
    src = "${src}/frontend";
    hash = "sha256-7S7jIwlAKGwuu/Yl+AKxliN48rarP2O9Xv2uutgBmBU=";
  };

  nativeBuildInputs = [
    pkgs.nodejs
    pkgs.npmHooks.npmConfigHook
    pkgs.pkg-config
    pkgs.wrapGAppsHook3
  ];

  buildInputs = [
    pkgs.gtk3
    pkgs.webkitgtk_4_1
  ];

  tags = [ "desktop" "production" "webkit2_41" ];

  overrideModAttrs = oldAttrs: {
    nativeBuildInputs = pkgs.lib.filter (drv: drv != pkgs.npmHooks.npmConfigHook) oldAttrs.nativeBuildInputs;
    preBuild = "";
  };

  preBuild = ''
    export HOME="$TMPDIR"
    pushd frontend >/dev/null
    npm run build
    popd >/dev/null
    test -f frontend/dist/index.html
  '';

  doCheck = false;

  postInstall = ''
    ln -s ryomanager "$out/bin/ryoku-manager"
    install -Dm644 build/appicon.png "$out/share/icons/hicolor/512x512/apps/ryomanager.png"
    install -Dm644 packaging/ryomanager.desktop "$out/share/applications/ryomanager.desktop"
  '';

  meta = {
    description = "Ryoku-native system task manager";
    homepage = "https://github.com/Ryoku-dev/ryomanager";
    license = pkgs.lib.licenses.gpl3Plus;
    platforms = [ "x86_64-linux" ];
    mainProgram = "ryomanager";
  };
}
