// Ryoku background: bridges the desktop palette into the browser, and relays
// Oni Helper between the page scripts and the desktop.
// MV3 service worker (Chromium) and MV2 background script (Firefox) both run this.
const api = globalThis.browser || globalThis.chrome;
const HOST = "ryoku_theme";
// Firefox lists helper-core.js beside this script; the Chromium worker loads it.
if (typeof RyokuHelperCore === "undefined" && typeof importScripts === "function") importScripts("helper-core.js");
const core = globalThis.RyokuHelperCore;
const call = (obj, name, ...args) => core.call(api, obj, name, ...args);

// M3 role -> Firefox theme.colors mapping (ported from caelestia-firefox).
function themeColors(c) {
  return {
    frame: c.surface_dim || c.surface,
    frame_inactive: c.surface_dim || c.surface,
    toolbar: c.surface_container,
    toolbar_text: c.on_surface,
    toolbar_field: c.surface_bright,
    toolbar_field_text: c.on_surface_variant,
    toolbar_field_focus: c.surface_bright,
    toolbar_field_text_focus: c.on_surface,
    toolbar_field_border: c.surface_bright,
    toolbar_field_border_focus: c.primary,
    toolbar_field_highlight: c.primary,
    toolbar_field_highlight_text: c.on_primary,
    toolbar_top_separator: c.surface_container,
    toolbar_bottom_separator: c.surface,
    tab_selected: c.surface_container,
    tab_line: c.surface_container,
    tab_text: c.on_surface,
    tab_background_text: c.outline,
    tab_loading: c.primary,
    icons: c.secondary,
    icons_attention: c.primary,
    popup: c.surface_container,
    popup_text: c.on_surface,
    popup_border: c.outline_variant,
    popup_highlight: c.primary,
    popup_highlight_text: c.on_primary,
    ntp_background: c.surface,
    ntp_text: c.on_surface,
    ntp_card_background: c.surface_container,
    bookmark_text: c.on_surface,
    button_background_hover: c.surface_container_high,
    button_background_active: c.surface_container_highest,
    sidebar: c.surface_container_high,
    sidebar_text: c.on_surface,
    sidebar_highlight: c.secondary_container,
    sidebar_highlight_text: c.on_secondary_container,
  };
}

// Firefox only: live chrome recolor. Chromium has no theme.update at runtime.
function applyFirefoxTheme(msg) {
  if (!api.theme || !api.theme.update) return;
  const map = themeColors(msg.colors || {});
  const colors = {};
  for (const k in map) if (map[k]) colors[k] = map[k]; // drop roles the host omits
  api.theme.update({
    colors,
    properties: { color_scheme: msg.mode, content_color_scheme: msg.mode },
  });
}

// Keep the last palette so MV3 restarts and content scripts can read it.
function persist(msg) {
  api.storage.local.set({ ryokuPalette: { mode: msg.mode, colors: msg.colors } });
}

// Push the palette to every tab so content scripts recolor live.
function broadcast(pal) {
  if (!pal || !pal.colors) return;
  api.tabs.query({}, (tabs) => {
    for (const t of tabs) {
      if (t.id == null) continue;
      api.tabs.sendMessage(
        t.id,
        { type: "ryoku-palette", mode: pal.mode, colors: pal.colors },
        () => void api.runtime.lastError // swallow "no receiver" on tabs without our script
      );
    }
  });
}

// --- Oni Helper ------------------------------------------------------------
//
// The desktop sends {type:"settings", enabled, disabledSites}. While enabled,
// the helper script is registered for every page except the off sites and
// injected into the tabs already open; while off, nothing is registered and
// the scripts already in pages detach. Content messages are untrusted: each is
// rebuilt by core.fromContent, bound to the sender's tab and frame, checked
// against the off list and rate-limited before it reaches the desktop.

const HELPER_FILES = ["src/helper-core.js", "src/helper.js"];
const HELPER_SCRIPT_ID = "ryoku-helper";
let helper = { enabled: false, disabledSites: [] };
let registered = null; // Firefox contentScripts handle, or true on Chromium
let registering = Promise.resolve();
const selectionFrame = new Map(); // tab id -> frame id holding the selection
const allow = core.limiter(20, 1000);

function postHost(msg) {
  if (!port) return;
  try {
    port.postMessage(msg);
  } catch (e) {
    // port closed under us; onDisconnect reconnects
  }
}

function sendTab(tab, message, frame) {
  const args = typeof frame === "number" ? [tab, message, { frameId: frame }] : [tab, message];
  call(api.tabs, "sendMessage", ...args).catch(() => {}); // no receiver: script not in that tab
}

function eachTab(fn) {
  call(api.tabs, "query", {}).then(
    (tabs) => {
      for (const t of tabs || []) if (t.id != null && core.pageAllowed(t.url || "")) fn(t);
    },
    () => {}
  );
}

async function unregisterHelper() {
  const handle = registered;
  registered = null;
  try {
    if (handle && handle !== true) await handle.unregister();
    // Chromium keeps registrations across worker restarts: drop ours by id
    // whatever this worker remembers.
    else if (api.scripting && api.scripting.unregisterContentScripts) {
      await call(api.scripting, "unregisterContentScripts", { ids: [HELPER_SCRIPT_ID] });
    }
  } catch (e) {
    // already gone
  }
}

async function registerHelper() {
  await unregisterHelper();
  const spec = {
    matches: ["<all_urls>"],
    excludeMatches: core.excludeMatches(helper.disabledSites),
    allFrames: true,
    runAt: "document_idle",
  };
  try {
    if (api.contentScripts && api.contentScripts.register) {
      registered = await api.contentScripts.register(Object.assign({ js: HELPER_FILES.map((file) => ({ file })) }, spec));
    } else if (api.scripting && api.scripting.registerContentScripts) {
      await call(api.scripting, "registerContentScripts", [Object.assign({ id: HELPER_SCRIPT_ID, js: HELPER_FILES, persistAcrossSessions: false }, spec)]);
      registered = true;
    }
  } catch (e) {
    registered = null;
  }
}

function injectOpenTabs() {
  eachTab((t) => {
    if (t.incognito || core.siteOff(core.hostOf(t.url), helper.disabledSites)) return;
    if (api.scripting && api.scripting.executeScript) {
      call(api.scripting, "executeScript", { target: { tabId: t.id, allFrames: true }, files: HELPER_FILES }).catch(() => {});
    } else if (api.tabs.executeScript) {
      // Firefox MV2: one file per call, in order.
      HELPER_FILES.reduce(
        (prev, file) => prev.then(() => call(api.tabs, "executeScript", t.id, { file: "/" + file, allFrames: true, runAt: "document_idle" })),
        Promise.resolve()
      ).catch(() => {});
    }
  });
}

function applyHelperSettings(next) {
  const was = helper;
  helper = next;
  api.storage.local.set({ ryokuHelper: helper });
  const changed = was.enabled !== helper.enabled || was.disabledSites.join(",") !== helper.disabledSites.join(",");
  if (!changed) return;
  registering = registering.then(async () => {
    if (helper.enabled) {
      await registerHelper();
      if (!was.enabled) injectOpenTabs();
    } else {
      await unregisterHelper();
      selectionFrame.clear();
    }
  });
  // Scripts already in pages follow the new settings at once.
  eachTab((t) => sendTab(t.id, Object.assign({ type: "ryoku-helper-settings" }, helper)));
}

// fromHostHelper forwards a desktop message to the tab (and frame) it names.
function fromHostHelper(m) {
  if (!helper.enabled || typeof m.tab !== "number") return;
  const msg = core.fromHost(m);
  if (!msg) return;
  const frame = msg.type === "dismiss" ? undefined : selectionFrame.get(m.tab);
  if (msg.type === "collect") sendTab(m.tab, { type: "ryoku-helper", msg }, 0);
  else sendTab(m.tab, { type: "ryoku-helper", msg }, frame);
  if (msg.type === "dismiss") selectionFrame.delete(m.tab);
}

function fromContentHelper(m, sender) {
  if (!helper.enabled || !sender || sender.id !== api.runtime.id || !sender.tab || sender.tab.id == null) return;
  if (sender.tab.incognito) return;
  const url = sender.url || sender.tab.url || "";
  if (!core.pageAllowed(url) || core.siteOff(core.hostOf(url), helper.disabledSites)) return;
  const msg = core.fromContent(m);
  if (!msg) return;
  const tab = sender.tab.id;
  const frame = typeof sender.frameId === "number" ? sender.frameId : 0;
  if (msg.type === "selection" && !allow(tab)) return;
  msg.tab = tab;
  msg.frame = frame;
  if (msg.type === "selection") {
    selectionFrame.set(tab, frame);
    call(api.tabs, "getZoom", tab)
      .catch(() => 1)
      .then((zoom) => {
        msg.zoom = typeof zoom === "number" && isFinite(zoom) && zoom > 0 ? zoom : 1;
        postHost(msg);
      });
    return;
  }
  if (msg.type === "clear" && selectionFrame.get(tab) !== frame) return;
  if (msg.type === "clear") selectionFrame.delete(tab);
  postHost(msg);
}

// The popup's "off on this site" goes to the desktop, which owns the list, so
// every browser agrees; the new list comes back as settings.
function siteOffFromPopup(m) {
  const host = core.normHost(m.host);
  if (host) postHost({ type: "site", origin: host, off: true });
}

if (api.tabs.onRemoved) api.tabs.onRemoved.addListener((tab) => selectionFrame.delete(tab));

// --- Native host ------------------------------------------------------------

function handleMessage(msg) {
  if (!msg || typeof msg !== "object") return;
  if (msg.colors) {
    applyFirefoxTheme(msg);
    persist(msg);
    broadcast(msg);
    return;
  }
  if (msg.type === "settings") {
    applyHelperSettings(core.settings(msg));
    return;
  }
  fromHostHelper(msg);
}

let port = null;
let retry = 0;
function connect() {
  try {
    port = api.runtime.connectNative(HOST);
  } catch (e) {
    port = null;
    return;
  }
  port.onMessage.addListener((m) => {
    retry = 0;
    handleMessage(m);
  });
  port.onDisconnect.addListener(() => {
    port = null;
    // The desktop is unreachable: the helper cannot work, so stand down.
    applyHelperSettings({ enabled: false, disabledSites: helper.disabledSites });
    // Back off: 5 s, then up to 5 minutes, so a missing host costs nothing.
    retry = Math.min(retry + 1, 7);
    setTimeout(connect, Math.min(5000 * 2 ** (retry - 1), 300000));
  });
  try {
    port.postMessage({ type: "hello", ext: api.runtime.getManifest().version, features: ["palette", "helper"] });
  } catch (e) {
    // host may not expect input; harmless
  }
}
function ensureConnected() {
  if (!port) connect();
}

api.runtime.onMessage.addListener((m, sender, reply) => {
  if (!m || typeof m !== "object") return;
  if (m.type === "ryoku-helper") {
    fromContentHelper(m.msg, sender);
    return;
  }
  // The popup is an extension page: no tab, and its url is ours.
  const fromPopup = sender && sender.id === api.runtime.id && !sender.tab;
  if (!fromPopup) return;
  if (m.type === "ryoku-rebroadcast") {
    // Popup toggled the recolor: rebroadcast the stored palette to refresh tabs.
    api.storage.local.get("ryokuPalette", (d) => {
      if (d && d.ryokuPalette) broadcast(d.ryokuPalette);
    });
  } else if (m.type === "ryoku-helper-site-off") {
    siteOffFromPopup(m);
  } else if (m.type === "ryoku-helper-state") {
    reply({ enabled: helper.enabled, connected: !!port, disabledSites: helper.disabledSites });
  }
});

if (api.runtime.onStartup) api.runtime.onStartup.addListener(ensureConnected);
if (api.runtime.onInstalled) api.runtime.onInstalled.addListener(ensureConnected);
// A restarted worker starts dormant; registered scripts from a previous run
// are dropped so nothing runs before the desktop says the helper is on.
registering = registering.then(unregisterHelper);
connect();
