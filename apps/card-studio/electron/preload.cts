// The window's whole reach into main: invoke a studio channel and listen to one. The answer of
// invoke is the envelope ipc/context.mts makes; src/shared/bridge.ts unwraps it.
import { contextBridge, ipcRenderer, type IpcRendererEvent } from "electron";

const CHANNEL = /^studio:[a-z]+:[a-z0-9-]+$/;
function named(channel: unknown): string {
  if (typeof channel !== "string" || !CHANNEL.test(channel)) throw new Error(`Not a Card Studio channel: ${String(channel)}`);
  return channel;
}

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
