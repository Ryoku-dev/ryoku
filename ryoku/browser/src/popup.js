// Ryoku Theme popup: single toggle for the optional global recolor.
const api = globalThis.browser || globalThis.chrome;
const box = document.getElementById("recolor");

api.storage.local.get("recolorSites", (d) => {
  box.checked = !!(d && d.recolorSites);
});

box.addEventListener("change", () => {
  api.storage.local.set({ recolorSites: box.checked }, () => {
    api.runtime.sendMessage({ type: "ryoku-rebroadcast" }); // refresh open tabs now
  });
});

// Oni Helper: say whether it is on, and offer "off on this site". The list
// lives on the desktop, so the change reaches every browser.
const state = document.getElementById("helper-state");
const offButton = document.getElementById("helper-off");

function call(obj, name, ...args) {
  if (typeof globalThis.browser !== "undefined") return Promise.resolve().then(() => obj[name](...args));
  return new Promise((resolve) => obj[name](...args, (v) => resolve(api.runtime.lastError ? undefined : v)));
}

Promise.all([
  call(api.runtime, "sendMessage", { type: "ryoku-helper-state" }),
  call(api.tabs, "query", { active: true, currentWindow: true }),
]).then(([s, tabs]) => {
  const tab = tabs && tabs[0];
  let host = "";
  try {
    const u = new URL((tab && tab.url) || "");
    if (u.protocol === "http:" || u.protocol === "https:") host = u.hostname;
  } catch (e) {
    host = "";
  }
  if (!s || !s.connected) {
    state.textContent = "Oni Helper: the Ryoku desktop is not reachable.";
    return;
  }
  if (!s.enabled) {
    state.textContent = "Oni Helper is off. Turn it on in Ryoni.";
    return;
  }
  const off = host && (s.disabledSites || []).some((d) => host === d || host.endsWith("." + d));
  if (!host) state.textContent = "Oni Helper does not run on this page.";
  else if (off) state.textContent = "Oni Helper is off on " + host + ". Turn it back on in Ryoni.";
  else {
    state.textContent = "Oni Helper is on.";
    offButton.textContent = "Turn off Oni Helper on " + host;
    offButton.hidden = false;
    offButton.addEventListener("click", () => {
      call(api.runtime, "sendMessage", { type: "ryoku-helper-site-off", host }).then(() => {
        offButton.hidden = true;
        state.textContent = "Oni Helper is off on " + host + ".";
      });
    });
  }
});
