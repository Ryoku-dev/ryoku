{ pkgs }:

pkgs.stdenvNoCC.mkDerivation rec {
  pname = "codex-acp-bin";
  version = "2.13.0";

  # The upstream npm release of agentclientprotocol/codex-acp. Its dist/index.js
  # is one bundled file, so only Node.js is needed. The adapter runs the Codex CLI
  # the person already has, named by CODEX_PATH, which Oni sets when it starts the
  # adapter; the Codex CLI that npm would bundle is not installed. Bump version
  # and hash to follow a release.
  src = pkgs.fetchurl {
    url = "https://registry.npmjs.org/@agentclientprotocol/codex-acp/-/codex-acp-${version}.tgz";
    hash = "sha256-5aeNicBJcI6NOKoSHk29rzDxLoyqCrhcZcwxwa2rbZg=";
  };

  nativeBuildInputs = [ pkgs.makeWrapper ];

  sourceRoot = "package";

  installPhase = ''
    runHook preInstall
    install -Dm644 dist/index.js "$out/lib/codex-acp/index.js"
    install -Dm644 package.json "$out/lib/codex-acp/package.json"
    makeWrapper ${pkgs.nodejs}/bin/node "$out/bin/codex-acp" \
      --add-flags "$out/lib/codex-acp/index.js"
    install -Dm644 LICENSE "$out/share/licenses/codex-acp-bin/LICENSE"
    runHook postInstall
  '';

  meta = {
    description = "Agent Client Protocol adapter for Codex that Ryoku Oni runs";
    homepage = "https://github.com/agentclientprotocol/codex-acp";
    # Apache-2.0 for the adapter; its bundle also carries MIT, ISC and BSD-3-Clause libraries.
    license = with pkgs.lib.licenses; [ asl20 mit isc bsd3 ];
    platforms = [ "x86_64-linux" ];
  };
}
