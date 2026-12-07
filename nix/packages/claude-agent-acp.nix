{ pkgs }:

pkgs.stdenvNoCC.mkDerivation rec {
  pname = "claude-agent-acp-bin";
  version = "0.115.0";

  # The upstream standalone release (no Node.js). The archive also holds a second
  # copy of the Claude CLI several times the adapter's size; only the adapter is
  # installed. It runs the Claude Code CLI the person already has, named by
  # CLAUDE_CODE_EXECUTABLE, which Oni sets when it starts the adapter. The
  # adapter is a compiled JavaScript runtime whose program text
  # follows the ELF image, so it is neither stripped nor patched; it runs where
  # the system loader exists (nix-ld on NixOS). Bump version and hashes to follow
  # a release.
  src = pkgs.fetchurl {
    url = "https://github.com/agentclientprotocol/claude-agent-acp/releases/download/v${version}/claude-agent-acp-linux-x64.tar.gz";
    hash = "sha256-FUiojkZt92s9tCnD2gy2j9ORSK1VpejYV6IKuAkHaoE=";
  };

  licenseFile = pkgs.fetchurl {
    url = "https://raw.githubusercontent.com/agentclientprotocol/claude-agent-acp/v${version}/LICENSE";
    hash = "sha256-btTwSczlngUZfVhb34o5mAtF1UbW6nGO40RVXzqGfDo=";
  };

  dontUnpack = true;
  dontStrip = true;
  dontPatchELF = true;

  installPhase = ''
    runHook preInstall
    tar -xzf "$src" claude-agent-acp
    install -Dm755 claude-agent-acp "$out/bin/claude-agent-acp"
    install -Dm644 ${licenseFile} "$out/share/licenses/claude-agent-acp-bin/LICENSE"
    runHook postInstall
  '';

  meta = {
    description = "Agent Client Protocol adapter for Claude Code that Ryoku Oni runs";
    homepage = "https://github.com/agentclientprotocol/claude-agent-acp";
    license = pkgs.lib.licenses.asl20;
    platforms = [ "x86_64-linux" ];
    sourceProvenance = with pkgs.lib.sourceTypes; [ binaryNativeCode ];
  };
}
