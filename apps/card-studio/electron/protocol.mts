// studio:// is the only way the window reaches the disk: the built renderer, a project's
// pictures and the Hub's library, templates and posters, each by the names Go gives them.
import { protocol } from "electron";
import { appDistDir, cardsDir, faceDir, projectsDir, readContained, route, studioAppDir } from "./paths.mts";

export const registerScheme = () => protocol.registerSchemesAsPrivileged([{
  scheme: "studio", privileges: { standard: true, secure: true, supportFetchAPI: true, corsEnabled: true },
}]);

let studio: string | null = null;

export function serveScheme(): void {
  protocol.handle("studio", async request => {
    if (request.method !== "GET") return new Response(null, { status: 405 });
    if (["cards", "pack", "hero"].includes(new URL(request.url).host)) return (await import("./card-protocol.mts")).cardResponse(request.url);
    if (new URL(request.url).host === "share") return (await import("./ipc/share.mts")).shareResponse(request.url);
    if (new URL(request.url).host === "music") return (await import("./music-protocol.mts")).musicResponse(request);
    if (new URL(request.url).host === "video") return (await import("./video-protocol.mts")).videoResponse(request);
    // the Hub's folder appears after `ryoku update`; look again until it does
    studio ??= studioAppDir();
    const found = route(request.url, { app: appDistDir(), projects: projectsDir(), cards: cardsDir(), studio, face: faceDir() });
    const body = found && await readContained(found.root, found.file);
    if (!found || !body) return new Response(null, { status: 404 });
    const headers: Record<string, string> = { "content-type": found.type, "x-content-type-options": "nosniff" };
    if (!found.app) {
      // pictures are fetched and used as WebGL textures by the app's own origin only;
      // an SVG opened by itself runs nothing
      headers["access-control-allow-origin"] = "studio://app";
      headers["content-security-policy"] = "default-src 'none'; style-src 'unsafe-inline'; sandbox";
    }
    // a face's name holds its revision, so one URL is one picture for good
    if (new URL(request.url).host === "face") headers["cache-control"] = "public, max-age=31536000, immutable";
    return new Response(new Uint8Array(body), { headers });
  });
}
