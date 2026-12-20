// One scene, pass or card at a fixed time for shots and parity:
//   #/harness/<scene|fx|card>/<name>?t=<seconds>&w=&h=&night=1&yaw=&pitch=&project=
// It renders once on a canvas with the shared WebGLRenderer and sets window.__harnessReady (or
// __harnessError); scripts/shot.mjs captures the page. Kinds that other packages add get a branch here.
import { useEffect, useRef } from "react";
import * as THREE from "three";
import type { RenderContext } from "../render/core/types.ts";
import { passes } from "../render/fx/registry.ts";
import { scenes } from "../render/scenes/registry.ts";
import type { CardScene } from "../shared/project.ts";

const BLIT = new THREE.ShaderMaterial({
  uniforms: { map: { value: null } },
  vertexShader: "varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }",
  fragmentShader: "uniform sampler2D map; varying vec2 at; void main() { gl_FragColor = texture2D(map, at); }",
  // textures are premultiplied, and so is the canvas
  blending: THREE.CustomBlending, blendSrc: THREE.OneFactor, blendDst: THREE.OneMinusSrcAlphaFactor,
  transparent: true, depthTest: false,
});

function blit(renderer: THREE.WebGLRenderer, texture: THREE.Texture) {
  BLIT.uniforms.map.value = texture;
  const scene = new THREE.Scene();
  scene.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), BLIT));
  renderer.setRenderTarget(null);
  renderer.render(scene, new THREE.Camera());
}

// a grey checker for a pass to work on
function pattern(): THREE.Texture {
  const size = 64;
  const data = new Uint8Array(size * size * 4);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const grey = ((x >> 3) ^ (y >> 3)) & 1 ? 200 : 90;
      data.set([grey, grey, grey, 255], (y * size + x) * 4);
    }
  }
  const texture = new THREE.DataTexture(data, size, size);
  texture.needsUpdate = true;
  return texture;
}

async function draw(canvas: HTMLCanvasElement, kind: string, name: string, query: URLSearchParams) {
  const renderer = new THREE.WebGLRenderer({ canvas, alpha: true, premultipliedAlpha: true, preserveDrawingBuffer: true });
  renderer.setPixelRatio(1);
  renderer.setSize(canvas.width, canvas.height, false);
  const gl = renderer.getContext();
  const debug = gl.getExtension("WEBGL_debug_renderer_info");
  window.__harnessInfo = { webgl2: gl instanceof WebGL2RenderingContext, renderer: debug ? gl.getParameter(debug.UNMASKED_RENDERER_WEBGL) : gl.getParameter(gl.RENDERER) };
  const ctx: RenderContext = {
    renderer, dpr: 1, reducedMotion: false,
    assetUrl: asset => `studio://project/${query.get("project") ?? ""}/asset/${asset}`,
    libraryUrl: id => `studio://library/${id}.svg`,
    appUrl: path => `studio://app/${path}`,
  };
  const number = (key: string) => Number(query.get(key)) || 0;
  const seconds = number("t");
  if (kind === "scene") {
    const module = scenes[name];
    if (!module) throw new Error(`There is no scene ${name}.`);
    const settings: CardScene = {
      preset: name as CardScene["preset"], night: query.get("night") === "1", yaw: number("yaw"), pitch: number("pitch"),
      zoom: 0, wind: 0, amount: 0, finish: "", filter: "", grain: 0, strength: 0, reveal: "",
    };
    const scene = module.create(ctx, settings);
    await scene.ready;
    scene.resize(canvas.width, canvas.height);
    blit(renderer, scene.render(seconds, { yaw: settings.yaw, pitch: settings.pitch, zoom: 1, pointer: null, taps: 0 }));
  } else if (kind === "fx") {
    const module = passes[name];
    if (!module) throw new Error(`There is no pass ${name}.`);
    module.create(ctx).render(pattern(), seconds, Object.fromEntries(query), null);
  } else if (kind === "card") {
    throw new Error("The card harness arrives with the card renderer.");
  } else {
    throw new Error(`There is no harness kind ${kind}.`);
  }
  gl.finish();
}

export function Harness({ route }: { route: string }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const [path, search = ""] = route.slice("#/harness/".length).split("?");
  const [kind, ...rest] = path.split("/");
  const query = new URLSearchParams(search);
  const width = Number(query.get("w")) || 630;
  const height = Number(query.get("h")) || 880;
  useEffect(() => {
    draw(canvas.current!, kind, rest.join("/"), query).then(
      () => requestAnimationFrame(() => { window.__harnessReady = true; }),
      error => { window.__harnessError = String(error?.message ?? error); },
    );
  }, []);
  return <canvas ref={canvas} width={width} height={height} className="harness" style={{ width, height }} />;
}
