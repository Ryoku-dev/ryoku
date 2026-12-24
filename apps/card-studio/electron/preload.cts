// The window's whole reach into main: invoke a studio channel and listen to one. The answer of
// invoke is the envelope ipc/context.mts makes; src/shared/bridge.ts unwraps it.
import { contextBridge, ipcRenderer, webUtils, type IpcRendererEvent } from "electron";

const CHANNEL = /^studio:[a-z]+:[a-z0-9-]+$/;
function named(channel: unknown): string {
  if (typeof channel !== "string" || !CHANNEL.test(channel)) throw new Error(`Not a Card Studio channel: ${String(channel)}`);
  return channel;
}

// R5: main serves the studio only when this window gets a real WebGL2 context; it asks once
{
  const gl = document.createElement("canvas").getContext("webgl2");
  ipcRenderer.send("studio:app:webgl", { webgl2: !!gl && !gl.isContextLost() });
  gl?.getExtension("WEBGL_lose_context")?.loseContext();
}

// A dropped file's path goes to main from here, before the page hears of the drop: the page can ask
// what came (studio:files:take) but never name a file of its own. A made-up event has no say.
window.addEventListener("drop", event => {
  if (!event.isTrusted) return;
  ipcRenderer.send("studio:files:drop", Array.from(event.dataTransfer?.files ?? [], file => webUtils.getPathForFile(file)).filter(Boolean));
}, true);

contextBridge.exposeInMainWorld("studio", {
  invoke: (channel: string, payload?: unknown) => ipcRenderer.invoke(named(channel), payload),
  // the returned function stops listening; a function passed back later would arrive as a new proxy
  on(channel: string, receive: (payload: unknown) => void) {
    const name = named(channel);
    const listener = (_event: IpcRendererEvent, payload: unknown) => receive(payload);
    ipcRenderer.on(name, listener);
    return () => { ipcRenderer.removeListener(name, listener); };
  },
});
