// Stub until the renderer core (WP2): a card view drawn on demand. The window's one renderer
// draws the card and this canvas copies it. Frames run while the clock plays or the scene view
// animates, and once after a change, a resize or a load: never at rest.
import { useEffect, useRef } from "react";
import { useLook } from "../../shell/look.ts";
import card, { designOf, worldShown } from "../card/index.ts";
import { createSceneView } from "../scenes/view.ts";
import { applyLook, blit, createRenderContext, onFrame } from "./context.ts";
import { createPlaneRenderer } from "./planes.ts";
import { tr } from "../../shared/i18n.ts";
import type { CardCanvasProps, CardState, Rect } from "./types.ts";

const CARD: Rect = { x: 0, y: 0, width: 630, height: 880 };
// ponytail: the whole card (or plane) at the zoomed size, capped; WP2 draws only what shows
const CAP = 4096;
const clamp = (value: number) => Math.max(-1, Math.min(1, value));

export function CardCanvas(props: CardCanvasProps) {
  const frame = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const latest = useRef(props);
  latest.current = props;
  const look = useLook();
  useEffect(() => applyLook(createRenderContext(), look), [look]);
  useEffect(() => createRenderContext().invalidate());

  useEffect(() => {
    const ctx = createRenderContext();
    const host = canvas.current!;
    const paint = host.getContext("2d")!;
    const planes = createPlaneRenderer(ctx);
    const renderer = card.create(ctx, planes);
    // the world covers the card, so the scene view works in card units
    const view = createSceneView({ width: CARD.width, height: CARD.height });
    const tilt = { x: 0, y: 0 };
    const place = { left: 0, top: 0, scale: 1 }; // the drawn box's top left and CSS px per unit
    let clock = 0;
    let last = 0;
    let ready = false;

    const stop = onFrame(now => {
      const p = latest.current;
      const project = designOf(p.source);
      const loop = Math.max(1, project?.loop ?? 6);
      const dt = last ? Math.min((now - last) / 1000, 0.1) : 0;
      const running = !!p.playing && !ctx.reducedMotion;
      last = running ? now : 0;
      if (running && p.seconds === undefined) clock = (clock + dt) % loop;
      const seconds = p.seconds ?? clock;
      const world = worldShown(project);
      view.update({ settings: project?.card.scene ?? null, playing: running, interactive: !!p.interactive && world, time: seconds * 6 / loop, reducedMotion: ctx.reducedMotion, scene: renderer.world() });
      view.advance(dt);
      const state: CardState = {
        source: p.source, profile: null, seconds, playing: !!p.playing, scene: world ? view.state() : null,
        tilt: { ...tilt }, turn: p.turn ?? 0, entrance: 1, capturing: false, editingPin: false, previewPin: false,
      };

      // fit the box (the card, or the focus plane's box) or follow the explicit view
      const focus = project && p.source.kind === "design" ? p.focusPlane : null;
      const box = focus ? renderer.planeBox(state, focus) : CARD;
      const dpr = devicePixelRatio;
      const [width, height] = [frame.current!.clientWidth, frame.current!.clientHeight];
      place.scale = p.view ? p.view.zoom : Math.min(width / box.width, height / box.height);
      place.left = p.view ? (box.x - p.view.x) * place.scale : (width - box.width * place.scale) / 2;
      place.top = p.view ? (box.y - p.view.y) * place.scale : (height - box.height * place.scale) / 2;
      const pixels = Math.min(place.scale * dpr, CAP / Math.max(box.width, box.height));
      const [w, h] = [Math.max(1, Math.round(box.width * pixels)), Math.max(1, Math.round(box.height * pixels))];
      if (ctx.renderer.domElement.width !== w || ctx.renderer.domElement.height !== h) ctx.renderer.setSize(w, h, false);
      if (focus && project && p.source.kind === "design") {
        ctx.renderer.setRenderTarget(null);
        ctx.renderer.setClearColor(project.card.palette.plate, 1);
        ctx.renderer.clear();
        const texture = planes.plane(project, p.source.projectId, focus, seconds, w, h);
        if (texture) blit(ctx.renderer, texture);
      } else {
        renderer.render(state, null);
      }
      const [cw, ch] = [Math.round(width * dpr), Math.round(height * dpr)];
      if (host.width !== cw || host.height !== ch) [host.width, host.height] = [cw, ch];
      paint.clearRect(0, 0, cw, ch);
      paint.drawImage(ctx.renderer.domElement, place.left * dpr, place.top * dpr, box.width * place.scale * dpr, box.height * place.scale * dpr);
      host.style.cursor = view.cursor();

      const done = renderer.ready();
      if (done && !ready) p.onReady?.();
      ready = done;
      if ((running && p.seconds === undefined) || view.needsFrames()) ctx.invalidate();
    });

    // the pointer turns the world while pressed and tilts the card while it hovers (R9); the
    // scene view ignores it unless the card is interactive and shows a world
    const at = (event: MouseEvent) => [(event.offsetX - place.left) / place.scale, (event.offsetY - place.top) / place.scale] as const;
    const listeners: [string, (event: never) => void, AddEventListenerOptions?][] = [
      ["pointerdown", (event: PointerEvent) => {
        if (event.button !== 0 || !latest.current.interactive) return;
        host.setPointerCapture(event.pointerId);
        view.press(...at(event));
        tilt.x = tilt.y = 0;
        ctx.invalidate();
      }],
      ["pointermove", (event: PointerEvent) => {
        if (!latest.current.interactive) return;
        const [x, y] = at(event);
        if (event.buttons & 1) view.move(x, y);
        else if (!ctx.reducedMotion) [tilt.x, tilt.y] = [clamp(x / CARD.width * 2 - 1), clamp(y / CARD.height * 2 - 1)];
        ctx.invalidate();
      }],
      ["pointerup", (event: PointerEvent) => {
        view.release(...at(event));
        ctx.invalidate();
      }],
      ["pointercancel", () => view.cancel()],
      ["pointerleave", () => {
        if (!tilt.x && !tilt.y) return;
        tilt.x = tilt.y = 0;
        ctx.invalidate();
      }],
      // a wheel notch is Qt's angleDelta.y 120, about 100 px of deltaY the other way
      ["wheel", (event: WheelEvent) => {
        if (!view.wheel(-event.deltaY * 1.2)) return;
        event.preventDefault();
        ctx.invalidate();
      }, { passive: false }],
      ["dblclick", () => {
        view.doubleClick();
        ctx.invalidate();
      }],
    ];
    for (const [type, listener, options] of listeners) host.addEventListener(type, listener as EventListener, options);
    const resize = new ResizeObserver(() => ctx.invalidate());
    resize.observe(frame.current!);
    return () => {
      for (const [type, listener] of listeners) host.removeEventListener(type, listener as EventListener);
      resize.disconnect();
      stop();
      renderer.dispose();
      planes.dispose();
    };
  }, []);

  // the frame takes its size from className; the canvas fills it, whatever its pixels
  return <div ref={frame} className={props.className} style={{ position: "relative" }}>
    <canvas ref={canvas} role="img" aria-label={designOf(props.source)?.name || tr("Card")} style={{ position: "absolute", inset: 0, width: "100%", height: "100%" }} />
  </div>;
}
