// The one kind of window Card Studio opens: sandboxed, no navigation, no popups.
import { BrowserWindow, Menu, screen, type WebFrameMain } from "electron";
import { fileURLToPath } from "node:url";

export const APP_ORIGIN = "studio://app";
export const rendererUrl = `${APP_ORIGIN}/index.html`;

// main answers only the top frame of the app's own page
export const trustedFrame = (frame: WebFrameMain | null | undefined): boolean =>
  !!frame && !frame.parent && frame.url.startsWith(APP_ORIGIN + "/");

export interface WindowOptions {
  route?: string; // "#/harness/..." and the like
  hidden?: boolean; // shots: exact content size, never shown
  width?: number;
  height?: number;
  background?: string;
}

export function openWindow({ route = "", hidden = false, width = 1400, height = 900, background = "#050506" }: WindowOptions = {}): BrowserWindow {
  const area = screen.getPrimaryDisplay().workAreaSize;
  const fit = (size: number, room: number) => (hidden ? size : Math.min(size, room));
  const win = new BrowserWindow({
    title: "Card Studio",
    width: fit(width, area.width),
    height: fit(height, area.height),
    minWidth: hidden ? 0 : Math.min(960, area.width),
    minHeight: hidden ? 0 : Math.min(540, area.height),
    useContentSize: true,
    // main shows it after the WebGL2 check, which waits for ready-to-show (a window that may not
    // paint while hidden never sends it)
    show: false,
    backgroundColor: background,
    webPreferences: {
      preload: fileURLToPath(new URL("./preload.cjs", import.meta.url)),
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false,
      backgroundThrottling: !hidden,
      spellcheck: false,
    },
  });
  // Electron would draw a File, Edit, View bar of its own; the menu stays only for Ctrl+W and Ctrl+Q
  Menu.setApplicationMenu(Menu.buildFromTemplate([{ label: "Card Studio", submenu: [{ role: "close" }, { role: "quit" }] }]));
  win.setMenuBarVisibility(false);
  win.webContents.setWindowOpenHandler(() => ({ action: "deny" }));
  win.webContents.on("will-navigate", event => event.preventDefault());
  void win.loadURL(rendererUrl + route);
  return win;
}
