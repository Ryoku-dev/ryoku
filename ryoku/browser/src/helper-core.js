// Oni Helper core: the pure rules behind the helper content script and the
// background relay. No DOM and no extension API here, so node tests load it.
// In the extension it is a plain script: content scripts and the background
// read it as the global RyokuHelperCore (isolated world, never the page's).
(function (root) {
  "use strict";

  // Caps on what crosses into the desktop. The host and daemon cap again.
  const MAX_SELECTION = 64 * 1024;
  const MAX_PAGE = 200 * 1024;
  const MAX_TITLE = 512;
  const MAX_WRITE = 512 * 1024;
  const ANCHOR_CONTEXT = 32;
  const MAX_HIGHLIGHTS = 100;

  // Autocomplete tokens that name a secret; a field carrying any of them is
  // never read, measured or written.
  const SECRET_AUTOCOMPLETE = new Set([
    "current-password",
    "new-password",
    "one-time-code",
    "cc-number",
    "cc-csc",
    "cc-exp",
    "cc-exp-month",
    "cc-exp-year",
  ]);

  // Input types whose value is ordinary text the helper may read and write.
  const TEXT_INPUTS = new Set(["", "text", "search", "url", "email", "tel"]);

  // Pages the helper never runs on, whatever the person's list says.
  const NEVER_PROTOCOLS = new Set(["http:", "https:"]);

  function str(v) {
    return typeof v === "string" ? v : "";
  }

  // normHost turns what a person typed ("https://Example.com:8080/x", "*.a.b")
  // into a bare lower-case host name, or "" when it is not one.
  function normHost(entry) {
    let s = str(entry).trim().toLowerCase();
    if (!s) return "";
    s = s.replace(/^[a-z][a-z0-9+.-]*:\/\//, "");
    s = s.replace(/^\*\./, "");
    s = s.split(/[/?#]/)[0];
    s = s.replace(/:\d+$/, "");
    s = s.replace(/\.$/, "");
    return /^[a-z0-9-]+(\.[a-z0-9-]+)*$/.test(s) ? s : "";
  }

  // siteOff reports whether host is on the off list; an entry covers its
  // subdomains, so "example.com" turns off "mail.example.com" too.
  function siteOff(host, list) {
    const h = normHost(host);
    if (!h) return true;
    for (const e of Array.isArray(list) ? list : []) {
      const d = normHost(e);
      if (d && (h === d || h.endsWith("." + d))) return true;
    }
    return false;
  }

  // pageAllowed is false for browser pages, files and extension pages.
  function pageAllowed(url) {
    let u;
    try {
      u = new URL(str(url));
    } catch (e) {
      return false;
    }
    return NEVER_PROTOCOLS.has(u.protocol) && !!u.hostname;
  }

  // scrubURL keeps origin and path: query strings and fragments often carry
  // tokens, so they never leave the browser.
  function scrubURL(url) {
    try {
      const u = new URL(str(url));
      return u.origin + u.pathname;
    } catch (e) {
      return "";
    }
  }

  function hostOf(url) {
    try {
      return new URL(str(url)).hostname.toLowerCase();
    } catch (e) {
      return "";
    }
  }

  // excludeMatches builds the match patterns that keep the helper script off
  // the listed sites entirely.
  function excludeMatches(list) {
    const out = [];
    const seen = new Set();
    for (const e of Array.isArray(list) ? list : []) {
      const h = normHost(e);
      if (!h || seen.has(h)) continue;
      seen.add(h);
      out.push("*://" + h + "/*", "*://*." + h + "/*");
    }
    return out;
  }

  // fieldKind classifies an element described as plain data:
  // {tag, type, autocomplete, textSecurity, editable, inSecretForm}.
  // "secret" fields are never touched; "none" is not a text field.
  function fieldKind(d) {
    if (!d) return "none";
    const tag = str(d.tag).toLowerCase();
    const sec = str(d.textSecurity).trim().toLowerCase();
    if (sec && sec !== "none") return "secret";
    for (const tok of str(d.autocomplete).toLowerCase().split(/\s+/)) {
      if (SECRET_AUTOCOMPLETE.has(tok)) return "secret";
    }
    if (d.inSecretForm) return "secret";
    if (tag === "input") {
      const type = str(d.type).toLowerCase();
      if (type === "password" || type === "hidden") return "secret";
      return TEXT_INPUTS.has(type) ? "input" : "none";
    }
    if (tag === "textarea") return "textarea";
    if (d.editable) return "contenteditable";
    return "none";
  }

  function writable(kind) {
    return kind === "input" || kind === "textarea" || kind === "contenteditable";
  }

  function clampText(s, max) {
    s = str(s);
    return s.length > max ? s.slice(0, max) : s;
  }

  // cleanText folds runs of blank space but keeps paragraph breaks.
  function cleanText(s) {
    return str(s)
      .replace(/\r\n?/g, "\n")
      .replace(/[\t\f\v \u00a0]+/g, " ")
      .replace(/ *\n */g, "\n")
      .replace(/\n{3,}/g, "\n\n")
      .trim();
  }

  function num(v) {
    return typeof v === "number" && isFinite(v) ? Math.round(v * 100) / 100 : null;
  }

  function rect(r) {
    if (!r || typeof r !== "object") return null;
    const x = num(r.x),
      y = num(r.y),
      w = num(r.w),
      h = num(r.h);
    if (x === null || y === null || w === null || h === null || w < 0 || h < 0) return null;
    return { x, y, w, h };
  }

  function point(p) {
    if (!p || typeof p !== "object") return null;
    const x = num(p.x),
      y = num(p.y);
    return x === null || y === null ? null : { x, y };
  }

  function reqID(v) {
    return typeof v === "string" ? v.slice(0, 64) : typeof v === "number" && isFinite(v) ? v : "";
  }

  // fromContent validates a content-script message before the background
  // relays it. A compromised renderer can forge these, so every field is
  // rebuilt from a fixed shape; tab and frame come from the sender, not here.
  function fromContent(m) {
    if (!m || typeof m !== "object") return null;
    switch (m.type) {
      case "selection": {
        const text = clampText(m.text, MAX_SELECTION);
        if (!text.trim()) return null;
        return {
          type: "selection",
          text,
          rect: rect(m.rect),
          point: point(m.point),
          dpr: num(m.dpr) || 1,
          mode: m.mode === "write" ? "write" : "read",
          editable: !!m.editable,
          url: scrubURL(m.url),
          title: clampText(m.title, MAX_TITLE),
        };
      }
      case "clear":
        return { type: "clear" };
      case "page":
        return {
          type: "page",
          req: reqID(m.req),
          text: clampText(m.text, MAX_PAGE),
          title: clampText(m.title, MAX_TITLE),
          url: scrubURL(m.url),
          lang: clampText(m.lang, 32),
          truncated: !!m.truncated || str(m.text).length > MAX_PAGE,
        };
      case "done":
        return {
          type: "done",
          req: reqID(m.req),
          op: ["insert", "replace", "undo", "highlight"].includes(m.op) ? m.op : "",
          ok: !!m.ok,
          reason: clampText(m.reason, 64),
        };
      default:
        return null;
    }
  }

  // fromHost validates a desktop message before it reaches a tab.
  function fromHost(m) {
    if (!m || typeof m !== "object") return null;
    switch (m.type) {
      case "insert":
        return { type: "insert", text: clampText(m.text, MAX_WRITE), req: reqID(m.req) };
      case "replace":
      case "undo":
        return { type: m.type, text: clampText(m.text, MAX_WRITE), expect: clampText(m.expect, MAX_WRITE), req: reqID(m.req) };
      case "highlight":
        return m.clear ? { type: "highlight", clear: true, req: reqID(m.req) } : { type: "highlight", req: reqID(m.req) };
      case "collect":
        return m.what === "page" ? { type: "collect", what: "page", req: reqID(m.req) } : null;
      case "dismiss":
        return { type: "dismiss" };
      default:
        return null;
    }
  }

  // settings normalises the host's {enabled, disabledSites}.
  function settings(m) {
    const sites = [];
    if (m && Array.isArray(m.disabledSites)) {
      for (const e of m.disabledSites) {
        const h = normHost(e);
        if (h && !sites.includes(h)) sites.push(h);
      }
    }
    return { enabled: !!(m && m.enabled), disabledSites: sites };
  }

  // planEdit decides the range of a text field an edit replaces.
  // field: {value, selStart, selEnd}; msg: insert|replace|undo; last: the
  // previous edit {start} or null. Returns {start, end, text} or {error}.
  function planEdit(field, msg, last) {
    const value = str(field && field.value);
    let s = field && typeof field.selStart === "number" ? field.selStart : value.length;
    let e = field && typeof field.selEnd === "number" ? field.selEnd : s;
    s = Math.max(0, Math.min(s, value.length));
    e = Math.max(s, Math.min(e, value.length));
    const text = str(msg && msg.text);
    switch (msg && msg.type) {
      case "insert":
        return { start: e, end: e, text };
      case "replace": {
        const expect = str(msg.expect);
        if (expect && value.slice(s, e) !== expect) {
          const at = findNear(value, expect, s);
          if (at < 0) return { error: "changed" };
          return { start: at, end: at + expect.length, text };
        }
        return { start: s, end: e, text };
      }
      case "undo": {
        const expect = str(msg.expect);
        const hint = last && typeof last.start === "number" ? last.start : s;
        const at = expect ? findNear(value, expect, hint) : -1;
        if (at < 0) return { error: "changed" };
        return { start: at, end: at + expect.length, text };
      }
      default:
        return { error: "unknown" };
    }
  }

  // findNear returns the index of the occurrence of needle closest to hint,
  // or -1.
  function findNear(hay, needle, hint) {
    hay = str(hay);
    needle = str(needle);
    if (!needle) return -1;
    let best = -1;
    let bestDist = Infinity;
    for (let i = hay.indexOf(needle); i >= 0; i = hay.indexOf(needle, i + 1)) {
      const d = Math.abs(i - (hint || 0));
      if (d < bestDist) {
        best = i;
        bestDist = d;
      }
    }
    return best;
  }

  // quoteAnchor describes a highlighted span by its text and a little of what
  // surrounds it, so it can be found again after a reload.
  function quoteAnchor(full, start, end) {
    full = str(full);
    return {
      exact: full.slice(start, end),
      prefix: full.slice(Math.max(0, start - ANCHOR_CONTEXT), start),
      suffix: full.slice(end, end + ANCHOR_CONTEXT),
    };
  }

  // findQuote finds an anchor in the page text, preferring the occurrence
  // whose surroundings match best. Returns the start index or -1.
  function findQuote(full, a) {
    full = str(full);
    const exact = str(a && a.exact);
    if (!exact) return -1;
    let best = -1;
    let bestScore = -1;
    for (let i = full.indexOf(exact); i >= 0; i = full.indexOf(exact, i + 1)) {
      const score =
        common(full.slice(Math.max(0, i - ANCHOR_CONTEXT), i), str(a.prefix), true) +
        common(full.slice(i + exact.length, i + exact.length + ANCHOR_CONTEXT), str(a.suffix), false);
      if (score > bestScore) {
        best = i;
        bestScore = score;
      }
    }
    return best;
  }

  function common(a, b, fromEnd) {
    let n = 0;
    const max = Math.min(a.length, b.length);
    while (n < max && (fromEnd ? a[a.length - 1 - n] === b[b.length - 1 - n] : a[n] === b[n])) n++;
    return n;
  }

  // addAnchor keeps the per-page highlight list bounded and free of repeats.
  function addAnchor(list, a) {
    const out = (Array.isArray(list) ? list : []).filter(
      (x) => !(x && x.exact === a.exact && x.prefix === a.prefix && x.suffix === a.suffix)
    );
    out.push(a);
    return out.length > MAX_HIGHLIGHTS ? out.slice(out.length - MAX_HIGHLIGHTS) : out;
  }

  // Rate limiter for selection frames: at most `max` per `ms` per key.
  function limiter(max, ms) {
    const seen = new Map();
    return function (key, now) {
      const t = typeof now === "number" ? now : Date.now();
      const arr = (seen.get(key) || []).filter((x) => t - x < ms);
      if (arr.length >= max) {
        seen.set(key, arr);
        return false;
      }
      arr.push(t);
      seen.set(key, arr);
      return true;
    };
  }

  // call runs an extension API method and returns a promise on both engines:
  // Firefox's browser.* returns one, Chromium's chrome.* takes a callback.
  function call(ext, obj, name, ...args) {
    if (typeof root.browser !== "undefined") return Promise.resolve().then(() => obj[name](...args));
    return new Promise((resolve, reject) =>
      obj[name](...args, (v) => {
        const err = ext.runtime.lastError;
        if (err) reject(err);
        else resolve(v);
      })
    );
  }

  const api = {
    call,
    MAX_SELECTION,
    MAX_PAGE,
    MAX_WRITE,
    normHost,
    siteOff,
    pageAllowed,
    scrubURL,
    hostOf,
    excludeMatches,
    fieldKind,
    writable,
    clampText,
    cleanText,
    fromContent,
    fromHost,
    settings,
    planEdit,
    findNear,
    quoteAnchor,
    findQuote,
    addAnchor,
    limiter,
  };
  if (typeof module === "object" && module.exports) module.exports = api;
  else root.RyokuHelperCore = api;
})(typeof globalThis !== "undefined" ? globalThis : this);
