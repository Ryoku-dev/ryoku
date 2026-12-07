{
  pkgs,
  src,
  hyprglassSrc,
  bibataMaterialSrc,
  imgbordersSrc,
  ryomanagerSrc,
  ryotunesSrc,
  ryoportPackage,
  skwdPaper,
  version,
}:

let
  qmlRoot = "lib/qt-6/qml";

  # The shell starts onid by its store path, which the shell's own store path
  # cannot reach as a neighbour; ryoku-oni needs nothing of the shell.
  shell = import ./ryoku-shell.nix {
    inherit pkgs src oni;
  };

  oni = import ./ryoku-oni.nix {
    inherit pkgs src desktopData;
  };

  desktopData = import ./ryoku-desktop-data.nix {
    inherit pkgs src;
  };

  wmHyprland = import ./ryoku-wm-provider.nix {
    inherit pkgs src;
    provider = "hyprland";
  };

  wmNiri = import ./ryoku-wm-provider.nix {
    inherit pkgs src;
    provider = "niri";
  };

  # Niri 26.04 retains layer-shell surfaces when a physical output is
  # removed, so repeated DPMS/hotplug cycles accumulate their buffers.
  # Upstream PR #4485 fixes #1457 by cleaning each output's layer map before
  # removing the output from the layout. Keep the patch vendored and pinned so
  # Ryoku builds remain reproducible while the upstream fix is still open.
  ryokuNiri = pkgs.niri.overrideAttrs (old: {
    patches = (old.patches or [ ]) ++ [
      ../patches/niri-output-layer-cleanup.patch
    ];
  });

  xwaylandSatellite = import ./xwayland-satellite.nix {
    inherit pkgs;
  };

  cli = import ./ryoku-cli.nix {
    inherit
      pkgs
      src
      version
      desktopData
      paletteBridge
      ;
  };

  hub = import ./ryoku-hub.nix {
    inherit pkgs src paletteBridge desktopData;
  };

  paletteBridge = import ./ryoku-palette-bridge.nix {
    inherit pkgs src;
  };

  ryoget = import ./ryoku-ryoget.nix {
    inherit pkgs src;
  };


  ryostore = import ./ryoku-ryostore.nix {
    inherit pkgs src;
  };

  ryomarket = import ./ryoku-ryomarket.nix {
    inherit pkgs src;
  };

  ryomotion = import ./ryoku-ryomotion.nix {
    inherit pkgs;
  };

  livewall = import ./ryoku-livewall.nix {
    inherit pkgs src;
  };

  qmkHid = import ./qmk-hid.nix {
    inherit pkgs;
  };

  waifu2x = import ./waifu2x-ncnn-vulkan.nix {
    inherit pkgs;
  };

  ryogami = import ./ryoku-ryogami.nix {
    inherit
      pkgs
      src
      livewall
      waifu2x
      qmlRoot
      paletteBridge
      ;
  };

  ryotunesUnwrapped = import ./ryotunes-unwrapped.nix {
    inherit pkgs ryotunesSrc;
  };

  ryotunes = import ./ryoku-ryotunes.nix {
    inherit pkgs ryotunesUnwrapped;
    ryokuQml = qml;
  };

  ryomanager = import ./ryomanager.nix {
    inherit pkgs ryomanagerSrc;
  };

  keysounds = import ./ryoku-keysounds.nix {
    inherit pkgs src;
  };

  helpers = import ./ryoku-helpers.nix {
    inherit pkgs src;
  };

  hyprglass = import ./ryoku-hyprglass.nix {
    inherit pkgs;
    src = hyprglassSrc;
  };

  imgborders = pkgs.hyprlandPlugins.imgborders.overrideAttrs (_: {
    pname = "ryoku-imgborders";
    version = "unstable";
    src = imgbordersSrc;
  });

  hyprPlugins = import ./ryoku-hypr-plugins.nix {
    inherit
      pkgs
      hyprglass
      imgborders
      keysounds
      ;
  };

  cursorMaterial = import ./ryoku-cursor-material.nix {
    inherit pkgs;
    ryokuSrc = src;
    bibataSrc = bibataMaterialSrc;
  };

  mapleMonoNF = import ./ryoku-maple-mono-nf.nix {
    inherit pkgs;
  };

  blobs = import ./ryoku-blobs.nix {
    inherit pkgs src qmlRoot;
  };

  dictation = import ./ryoku-dictation.nix {
    inherit pkgs src;
  };


  mkPureQmlModule =
    {
      pname,
      moduleName,
      sourcePath,
      description,
    }:
    pkgs.stdenvNoCC.mkDerivation {
      inherit pname;

      version = "unstable";
      src = src + sourcePath;

      dontBuild = true;

      installPhase = ''
        runHook preInstall

        dest="$out/${qmlRoot}/Ryoku/${moduleName}"

        mkdir -p "$dest"
        cp -a ./. "$dest/"

        rm -f "$dest/install.sh"

        runHook postInstall
      '';

      meta = {
        inherit description;
        homepage = "https://github.com/Ryoku-dev/ryoku-arch";
        license = pkgs.lib.licenses.gpl3Only;
        platforms = [ "x86_64-linux" ];
      };
    };

  ui = import ./ryoku-ui.nix {
    inherit pkgs src qmlRoot;
  };

  lithic = import ./ryoku-lithic.nix {
    inherit pkgs src qmlRoot;
  };

  pluginKit = mkPureQmlModule {
    pname = "ryoku-plugin-kit";
    moduleName = "PluginKit";
    sourcePath = "/ryoku/shell/quickshell/plugins/kit";
    description = "Ryoku shell plugin Qt/QML framework";
  };

  frameBars = mkPureQmlModule {
    pname = "ryoku-framebars";
    moduleName = "FrameBars";
    sourcePath = "/ryoku/shell/framebars";
    description = "Ryoku FrameBars Qt/QML module";
  };

  wmHyprlandQml = mkPureQmlModule {
    pname = "ryoku-wm-hyprland-qml";
    moduleName = "Wm/Hyprland";
    sourcePath = "/ryoku/wm/hyprland/qml";
    description = "Ryoku Hyprland-specific Qt/QML bridge module";
  };

  qml = pkgs.runCommand "ryoku-qml-modules" {
    meta = {
      description = "Combined Ryoku Qt/QML module tree";
      homepage = "https://github.com/Ryoku-dev/ryoku-arch";
      license = [
        pkgs.lib.licenses.gpl3Only
        pkgs.lib.licenses.ofl
      ];
      platforms = [ "x86_64-linux" ];
    };
  } ''
    mkdir -p "$out/${qmlRoot}/Ryoku"

    cp -a \
      ${ui}/${qmlRoot}/Ryoku/Ui \
      "$out/${qmlRoot}/Ryoku/Ui"

    cp -a \
      ${lithic}/${qmlRoot}/Lithic \
      "$out/${qmlRoot}/Lithic"

    cp -a \
      ${pluginKit}/${qmlRoot}/Ryoku/PluginKit \
      "$out/${qmlRoot}/Ryoku/PluginKit"

    cp -a \
      ${frameBars}/${qmlRoot}/Ryoku/FrameBars \
      "$out/${qmlRoot}/Ryoku/FrameBars"

    mkdir -p "$out/${qmlRoot}/Ryoku/Wm"

    cp -a \
      ${wmHyprlandQml}/${qmlRoot}/Ryoku/Wm/Hyprland \
      "$out/${qmlRoot}/Ryoku/Wm/Hyprland"

    cp -a \
      ${blobs}/${qmlRoot}/Ryoku/Blobs \
      ${blobs}/${qmlRoot}/Ryoku/Spatial3D \
      ${blobs}/${qmlRoot}/Ryoku/Bus \
      "$out/${qmlRoot}/Ryoku/"
  '';

  prowl = import ./prowl.nix {
    inherit pkgs;
  };

  # The browsers and chat adapters Oni drives; they ship with it, so nothing is
  # downloaded when a person turns them on.
  obscura = import ./obscura.nix {
    inherit pkgs;
  };

  agentBrowser = import ./agent-browser.nix {
    inherit pkgs;
  };

  claudeAgentAcp = import ./claude-agent-acp.nix {
    inherit pkgs;
  };

  codexAcp = import ./codex-acp.nix {
    inherit pkgs;
  };

  # The engine and default voice Oni Helper reads aloud with; Oni runs the
  # engine only while it reads.
  piperTts = import ./piper-tts.nix {
    inherit pkgs;
  };

  piperVoice = import ./piper-voice.nix {
    inherit pkgs;
  };

  bundle = pkgs.symlinkJoin {
    name = "ryoku-desktop-bundle";

    meta = {
      description = "Complete Ryoku desktop runtime bundle";
      homepage = "https://github.com/Ryoku-dev/ryoku-arch";
      license = pkgs.lib.licenses.gpl3Only;
      platforms = [ "x86_64-linux" ];
    };

    paths = [
      shell
      oni
      cli
      hub
      paletteBridge
      ryoget
      ryostore
      ryomarket
      ryomotion
      ryoportPackage
      livewall
      ryogami
      skwdPaper
      prowl
      obscura
      agentBrowser
      claudeAgentAcp
      codexAcp
      piperTts
      piperVoice
      ryotunes
      ryomanager
      qmkHid
      waifu2x
      desktopData
      wmHyprland
      wmNiri
      helpers
      qml
    ];
  };
in
{
  niri = ryokuNiri;

  ryoport = ryoportPackage;

  inherit
    shell
    oni
    cli
    hub
    paletteBridge
    ryoget
    ryostore
    ryomarket
    ryomotion
    livewall
    ryogami
    skwdPaper
    prowl
    obscura
    agentBrowser
    claudeAgentAcp
    codexAcp
    piperTts
    piperVoice
    ryotunes
    ryomanager
    ryotunesUnwrapped
    keysounds
    qmkHid
    waifu2x
    desktopData
    wmHyprland
    wmNiri
    helpers
    hyprglass
    imgborders
    hyprPlugins
    cursorMaterial
    mapleMonoNF

    ui
    lithic
    pluginKit
    frameBars
    wmHyprlandQml
    blobs
    dictation
    qml

    xwaylandSatellite

    bundle
    ;
}
