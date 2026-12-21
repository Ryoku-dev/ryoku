// DesignImage.qml and CardMotion.qml at 1f47947a0. Captures seek the
// ten-fps frame. Live pictures follow the decoder's own frame durations.
import * as THREE from "three";
import type { RenderContext } from "../core/types.ts";

// base: design, worn, preview (the Badge tab's), or the id of a received card whose design it is
export function packUrl(base: string, path: string, revision?: string) {
  if (!/^(design|worn|preview|[0-9a-f]{16})$/.test(base)) return "";
  const file = path.split("/").pop();
  return "studio://pack/" + base + "/" + file + (revision ? "?v=" + revision : "");
}

// The sourceSize the Hub decodes at: a print or face fits in it, and a figure
// drawn with PreserveAspectCrop covers it (cap[2]), as Qt sizes it for cropping
type Cap = [number, number, boolean?];
export const FACE: Cap = [1260, 1760], FIGURE: Cap = [1600, 1600], COVER: Cap = [1600, 1600, true];

type Asset = {
  texture?: THREE.Texture; loading: boolean; error?: boolean; cap?: Cap;
  decoder?: ImageDecoder; frame?: number; next?: number; video?: HTMLVideoElement; bitmap?: ImageBitmap;
};

// flipped and premultiplied here, as WebGL ignores both for a bitmap, and no larger than cap
function bitmap(source: ImageBitmapSource, width: number, height: number, cap?: Cap) {
  const fit = cap ? Math.min(1, (cap[2] ? Math.max : Math.min)(cap[0] / width, cap[1] / height)) : 1;
  return createImageBitmap(source, { imageOrientation: "flipY", premultiplyAlpha: "premultiply",
    ...fit < 1 && { resizeWidth: Math.round(width * fit), resizeHeight: Math.round(height * fit), resizeQuality: "high" } });
}

export function images(ctx: RenderContext) {
  const files = new Map<string, Asset>();
  const active = new Set<string>();
  function discard(asset: Asset) {
    asset.texture?.dispose();
    asset.decoder?.close(); asset.bitmap?.close();
    if (asset.video) { asset.video.pause(); asset.video.removeAttribute("src"); asset.video.load(); }
  }
  function changed(url: string, asset: Asset) {
    asset.loading = false;
    if (files.get(url) !== asset) discard(asset);
    else ctx.invalidate();
  }
  function seek(url: string, asset: Asset, frame: number) {
    asset.loading = true;
    void asset.decoder!.decode({ frameIndex: frame }).then(async ({ image }) => {
      try {
        const next = await bitmap(image, image.displayWidth, image.displayHeight, asset.cap);
        asset.bitmap?.close();
        asset.bitmap = next;
        asset.frame = frame;
        asset.next = performance.now() + (image.duration || 100_000) / 1000;
        asset.texture ??= new THREE.Texture();
        asset.texture.image = next;
        asset.texture.needsUpdate = true;
      } finally { image.close(); }
    }).catch(() => { asset.error = true; }).finally(() => changed(url, asset));
  }
  async function load(url: string, asset: Asset, at: number) {
    if (/\.webm(\?|#|$)/.test(url)) {
      const video = asset.video = document.createElement("video");
      video.crossOrigin = "anonymous"; video.muted = true; video.loop = true;
      await new Promise<void>((resolve, reject) => {
        video.onloadeddata = () => resolve();
        video.onerror = reject;
        video.src = url;
      });
      asset.texture = new THREE.VideoTexture(video);
      void video.play().catch(() => {});
    } else if (/\.(webp|gif)(\?|$)/.test(url)) {
      const response = await fetch(url);
      if (!response.ok) throw new Error("image");
      const decoder = asset.decoder = new ImageDecoder({ data: await response.arrayBuffer(), type: response.headers.get("content-type")! });
      await decoder.tracks.ready;
      seek(url, asset, Math.floor(Math.max(0, at) * 10) % decoder.tracks.selectedTrack!.frameCount);
      return;
    } else {
      const img = new Image();
      img.crossOrigin = "anonymous"; img.src = url;
      await img.decode();
      asset.bitmap = await bitmap(img, img.naturalWidth, img.naturalHeight, asset.cap);
      asset.texture = new THREE.Texture(asset.bitmap);
    }
    asset.texture.premultiplyAlpha = true;
    asset.texture.needsUpdate = true;
    changed(url, asset);
  }

  function get(url: string, at = -1, cap?: Cap) {
    if (!url) return null;
    active.add(url);
    const asset = files.get(url);
    if (!asset) {
      const entry: Asset = { loading: true, cap };
      files.set(url, entry);
      void load(url, entry, at).catch(() => { entry.error = true; changed(url, entry); });
      return null;
    }
    if (asset.error) return null;
    if (asset.decoder && !asset.loading) {
      const count = asset.decoder.tracks.selectedTrack!.frameCount;
      const frame = at >= 0 ? Math.floor(at * 10) % count
        : performance.now() >= asset.next! ? (asset.frame! + 1) % count : asset.frame;
      if (frame !== undefined && frame !== asset.frame) seek(url, asset, frame);
    }
    return asset.texture ?? null;
  }
  function end() {
    for (const [url, asset] of files) {
      if (active.has(url)) continue;
      files.delete(url);
      discard(asset);
    }
    active.clear();
  }
  return {
    get, end, ready: () => [...files.values()].every(file => !file.loading),
    dispose() { active.clear(); end(); },
  };
}
export type Images = ReturnType<typeof images>;
