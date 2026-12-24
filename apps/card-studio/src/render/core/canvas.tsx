// A card view, drawn on demand: while it plays, while the scene view animates, and once after a
// change, a resize or a load; never at rest. Every view shares the window's one renderer: a view
// draws the card into its own target, puts that in the top left corner of the shared canvas and
// copies the corner into its own 2D canvas. The shared canvas only grows, so views of different
// sizes never reallocate it (three views: under 1 ms a frame this way, 6 to 26 ms resizing it
// for each view; README.md).
import * as Studio from "@hub/studio/editor/Studio.js";
import { useEffect, useRef } from "react";
import * as THREE from "three";
import { tr } from "../../shared/i18n.ts";
import { useLook } from "../../shell/look.ts";
import card, { designOf, sceneOf, worldOf } from "../card/index.ts";
import { entranceScale } from "../card/geometry.ts";
import { createSceneView } from "../scenes/view.ts";
import { applyLook, blit, clock, createRenderContext, onFrame, redraw, target } from "./context.ts";
import { createPlaneRenderer } from "./planes.ts";
import type { CardCanvasProps } from "./types.ts";
import { cardState, fit, sceneKeysOn } from "./view.ts";

const CARD = Studio.CARD;
const clamp = (value: number) => Math.max(-1, Math.min(1, value));
// three.js clears a target in its linear working space; these numbers go in as they are
const raw = (hex: string) => {
  const n = parseInt(/^#([0-9a-fA-F]{6})$/.exec(hex)?.[1] ?? "000000", 16);
  return new THREE.Color().setRGB((n >> 16 & 255) / 255, (n >> 8 & 255) / 255, (n & 255) / 255, THREE.LinearSRGBColorSpace);
};

export function CardCanvas(props: CardCanvasProps) {
  const frame = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const latest = useRef(props);
  latest.current = props;
  const drawn = useRef<((now: number) => void) | null>(null);
  const look = useLook();
  useEffect(() => applyLook(createRenderContext(), look), [look]);
  // a new prop draws this view again, and only this one
  useEffect(() => { if (drawn.current) redraw(drawn.current); });
  useEffect(() => props.follow?.(() => { if (drawn.current) redraw(drawn.current); }), [props.follow]);

  useEffect(() => {
    const ctx = createRenderContext();
    const { renderer } = ctx;
    const host = canvas.current!, box = frame.current!;
    const paint = host.getContext("2d")!;
    const planes = createPlaneRenderer(ctx);
    const cardRenderer = card.create(ctx, planes);
    // the world covers the card, so the scene view works in card units
    const view = createSceneView({ width: CARD.width, height: CARD.height });
    const tilt = { x: 0, y: 0 };
    const place = { left: 0, top: 0, scale: 1, bx: 0, by: 0 }; // what is drawn: its top left, CSS px per unit, and the margin px the canvas reaches past the frame
    let out: THREE.WebGLRenderTarget | null = null;
    let shown = 0; // the clock's time when this view last played
    let last = 0;
    let ready = false;
    let replayed = latest.current.replay; // the counter this view has played
    let entranceAt = replayed === undefined ? -Infinity : performance.now();
    // a view that mounts or replays with a counter starts its clock at zero, so the scene's first frame is frame zero
    let origin = 0, begin = replayed !== undefined;

    const draw = (now: number) => {
      const p = latest.current;
      const project = designOf(p.source);
      const loop = Math.max(1, project?.loop ?? 6);
      const running = !!p.playing && !ctx.reducedMotion;
      const moving = running || view.needsFrames();
      const dt = last ? Math.min((now - last) / 1000, 0.1) : 0;
      last = moving ? now : 0;
      if (begin || p.replay !== replayed) { origin = clock(now); begin = false; shown = 0; }
      // one clock for every view that plays; a paused view keeps the moment it stopped on
      if (running && p.seconds === undefined && !p.at) shown = (clock(now) - origin) % loop;
      const seconds = p.at?.() ?? p.seconds ?? shown;
      const world = worldOf(p.source);
      // focused, the plane is drawn alone and the pointer is in its units: no world to turn
      const focus = project && p.source.kind === "design" ? p.focusPlane ?? null : null;
      view.update({ settings: project?.card.scene ?? sceneOf(p.source), playing: running, interactive: !!p.interactive && world && !focus, time: seconds * 6 / loop, reducedMotion: ctx.reducedMotion, scene: cardRenderer.world() });
      view.advance(dt);
      const state = cardState(p, seconds, world ? view.state() : null, tilt);
      if (p.replay !== replayed) {
        replayed = p.replay;
        entranceAt = performance.now();
        view.replay();
      }
      const arriving = !ctx.reducedMotion && now - entranceAt < 900 * ctx.motionScale;
      if (arriving) state.entrance = entranceScale(project?.card.scene ?? null, now - entranceAt, ctx.motionScale);

      // fit the card or the focus plane, or follow the explicit view
      const dpr = devicePixelRatio;
      const [width, height] = [frame.current!.clientWidth, frame.current!.clientHeight];
      const at = fit(focus, p.view, width, height, dpr, p.bleed);
      // the margin of a turning card is drawn, not clipped: the canvas reaches past the frame by it
      [place.bx, place.by] = [at.margin.x * at.scale, at.margin.y * at.scale];
      [place.left, place.top, place.scale] = [at.left, at.top, at.scale];
      const { w, h } = at;
      out ??= target(w, h);
      if (out.width !== w || out.height !== h) out.setSize(w, h);
      if (focus && project && p.source.kind === "design") {
        // the plane alone over the plate, as the editor's stage shows it (Canvas.qml)
        const texture = planes.plane(project, p.source.projectId, focus, seconds, w, h);
        renderer.setRenderTarget(out);
        renderer.setClearColor(raw(project.card.palette.plate), 1);
        renderer.clear();
        if (texture) blit(renderer, texture, out);
      } else {
        cardRenderer.render(state, out);
      }

      // the corner of the shared canvas, then this view's own canvas
      const shared = renderer.domElement;
      if (shared.width < w || shared.height < h) renderer.setSize(Math.max(shared.width, w), Math.max(shared.height, h), false);
      renderer.setViewport(0, shared.height - h, w, h);
      // cleared a little past the corner: the copy below samples there, and a larger view may have left its pixels
      renderer.setScissor(0, shared.height - h - 2, w + 2, h + 2);
      renderer.setScissorTest(true);
      renderer.setRenderTarget(null);
      renderer.setClearColor(0x000000, 0);
      renderer.clear();
      blit(renderer, out.texture);
      renderer.setScissorTest(false);
      renderer.setViewport(0, 0, shared.width, shared.height);
      const [cw, ch] = [Math.round((width + 2 * place.bx) * dpr), Math.round((height + 2 * place.by) * dpr)];
      if (host.width !== cw || host.height !== ch) [host.width, host.height] = [cw, ch];
      Object.assign(host.style, place.bx || place.by
        ? { left: `${-place.bx}px`, top: `${-place.by}px`, width: `${width + 2 * place.bx}px`, height: `${height + 2 * place.by}px` }
        : { left: "0", top: "0", width: "100%", height: "100%" });
      paint.clearRect(0, 0, cw, ch);
      paint.drawImage(shared, 0, 0, w, h, place.left * dpr, place.top * dpr, at.extent.width * place.scale * dpr, at.extent.height * place.scale * dpr);
      box.style.cursor = view.cursor();

      const done = cardRenderer.ready();
      if (done && !ready) p.onReady?.();
      ready = done;
      if ((running && (p.at || p.seconds === undefined)) || view.needsFrames() || arriving) redraw(draw);
    };
    drawn.current = draw;
    const stop = onFrame(draw);

    // the pointer turns the world while pressed and tilts the card while it hovers (R9); the
    // scene view ignores it unless the card is interactive and shows a world. The frame takes the
    // pointer, not the canvas: a bleeding canvas reaches 200 card units past it, over the controls.
    const at = (event: MouseEvent) => {
      const r = box.getBoundingClientRect();
      return [(event.clientX - r.left - place.left) / place.scale, (event.clientY - r.top - place.top) / place.scale] as const;
    };
    const listeners: [string, (event: never) => void, AddEventListenerOptions?][] = [
      ["pointerdown", (event: PointerEvent) => {
        if (event.button !== 0 || !latest.current.interactive) return;
        box.setPointerCapture(event.pointerId);
        view.press(...at(event));
        tilt.x = tilt.y = 0;
        redraw(draw);
      }],
      ["pointermove", (event: PointerEvent) => {
        if (!latest.current.interactive) return;
        const [x, y] = at(event);
        if (event.buttons & 1) view.move(x, y);
        else if (!ctx.reducedMotion) [tilt.x, tilt.y] = [clamp(x / CARD.width * 2 - 1), clamp(y / CARD.height * 2 - 1)];
        redraw(draw);
      }],
      ["pointerup", (event: PointerEvent) => {
        view.release(...at(event));
        redraw(draw);
      }],
      ["pointercancel", () => {
        view.cancel();
        redraw(draw);
      }],
      ["pointerleave", () => {
        if (!tilt.x && !tilt.y) return;
        tilt.x = tilt.y = 0;
        redraw(draw);
      }],
      // a wheel notch is Qt's angleDelta.y 120, about 100 px of deltaY the other way
      ["wheel", (event: WheelEvent) => {
        if (!view.wheel(-event.deltaY * 1.2)) return;
        event.preventDefault();
        redraw(draw);
      }, { passive: false }],
      ["dblclick", () => {
        view.doubleClick();
        redraw(draw);
      }],
    ];
    // arrows and Space turn and tap the world, ahead of the page's own keys; a field keeps its own
    const key = (event: KeyboardEvent) => {
      const p = latest.current;
      // Space on a focused button presses it
      const field = event.target instanceof HTMLElement && (event.target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(event.target.tagName)
        || (event.key === " " && event.target.tagName === "BUTTON"));
      if (!sceneKeysOn(p, worldOf(p.source)) || field || event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return;
      if (!view.key(event.key)) return;
      event.preventDefault();
      event.stopPropagation();
      redraw(draw);
    };
    window.addEventListener("keydown", key, true);
    for (const [type, listener, options] of listeners) box.addEventListener(type, listener as EventListener, options);
    const resize = new ResizeObserver(() => redraw(draw));
    resize.observe(frame.current!);
    return () => {
      for (const [type, listener] of listeners) box.removeEventListener(type, listener as EventListener);
      window.removeEventListener("keydown", key, true);
      resize.disconnect();
      stop();
      drawn.current = null;
      out?.dispose();
      cardRenderer.dispose();
      planes.dispose();
    };
  }, []);

  // the frame takes its size from className; the canvas fills it, whatever its pixels
  return <div ref={frame} className={props.className} style={{ position: "relative" }}>
    <canvas ref={canvas} role="img" aria-label={designOf(props.source)?.name || tr("Card")} style={{ position: "absolute", left: 0, top: 0, width: "100%", height: "100%", pointerEvents: "none" }} />
  </div>;
}
