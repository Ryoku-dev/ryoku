// Oni Helper content script. Senses the selection and does the two acts that
// must happen inside the page: writing an accepted answer into the field the
// person chose, and painting highlights. It draws no other UI; the desktop
// shell draws the helper. Injected only while Oni Helper is on, and it
// detaches itself the moment the desktop says it is off.
//
// It never reads, measures or writes a password or other secret field, never
// sends input values as page text, and adds nothing the page can see except
// the highlights the person asked for.
(function () {
  "use strict";
  if (globalThis.__ryokuHelper) {
    globalThis.__ryokuHelper.refresh();
    return;
  }
  const api = globalThis.browser || globalThis.chrome;
  const core = globalThis.RyokuHelperCore;
  if (!api || !core || !core.pageAllowed(location.href)) return;

  const call = (obj, name, ...args) => core.call(api, obj, name, ...args);
  const HL_NAME = "ryoku-oni";
  const HL_KEY = "ryokuHL:" + core.scrubURL(location.href);
  const POINT_FRESH_MS = 800;
  const SETTLE_MS = 160;

  let active = false;
  let disabledSites = [];
  let lastUp = null; // {x, y, t}: the last pointer-up, viewport CSS px
  let dragging = false;
  let selectAll = false; // Ctrl/Cmd+A made the selection: no pill for it
  let timer = 0;
  let reported = ""; // text of the last selection sent
  let sel = null; // {text, range, field, start, end, kind}
  let lastField = null; // the last editable non-secret element focused
  let lastEdit = null; // {el, start}
  let hlRanges = []; // ranges painted with the Highlight API
  let hlMarks = []; // <mark> elements when the API is missing
  let hlSheet = null;

  function send(msg) {
    try {
      call(api.runtime, "sendMessage", { type: "ryoku-helper", msg }).catch(() => {});
    } catch (e) {
      // extension reloaded underneath the page: stop quietly
      detach();
    }
  }

  // describe turns an element into the plain shape core.fieldKind reads.
  function describe(el) {
    if (!el || el.nodeType !== 1) return null;
    let textSecurity = "";
    try {
      const cs = getComputedStyle(el);
      textSecurity = cs.getPropertyValue("-webkit-text-security") || "";
    } catch (e) {
      // detached element
    }
    const form = el.form || (el.closest && el.closest("form"));
    const inSecretForm =
      !!form &&
      (form.getAttribute("autocomplete") || "").toLowerCase() === "off" &&
      !!form.querySelector('input[type="password"]');
    return {
      tag: el.tagName,
      type: el.getAttribute("type") || "",
      autocomplete: el.getAttribute("autocomplete") || "",
      textSecurity,
      editable: !!el.isContentEditable,
      inSecretForm,
    };
  }

  // editableRoot returns the field element for el: the input/textarea itself,
  // or the outermost contenteditable host.
  function editableRoot(el) {
    if (!el || el.nodeType !== 1) return null;
    const tag = el.tagName.toLowerCase();
    if (tag === "input" || tag === "textarea") return el;
    if (!el.isContentEditable) return null;
    let root = el;
    while (root.parentElement && root.parentElement.isContentEditable) root = root.parentElement;
    return root;
  }

  function kindOf(el) {
    return el ? core.fieldKind(describe(el)) : "none";
  }

  // secretInside is true when a range touches a secret field; its text is
  // then never read.
  function secretInside(range) {
    const node = range.commonAncestorContainer;
    const el = node.nodeType === 1 ? node : node.parentElement;
    if (!el) return false;
    if (kindOf(editableRoot(el)) === "secret") return true;
    if (el.querySelectorAll) {
      for (const f of el.querySelectorAll("input,textarea,[contenteditable]")) {
        if (range.intersectsNode(f) && kindOf(f) === "secret") return true;
      }
    }
    return false;
  }

  // frameOffset adds the offsets of same-origin parent frames so a rect is in
  // the top viewport. Cross-origin parents stop the walk; the desktop's
  // pointer calibration then absorbs the frame's offset.
  function frameOffset() {
    let x = 0;
    let y = 0;
    let w = window;
    try {
      while (w !== w.top && w.frameElement) {
        const r = w.frameElement.getBoundingClientRect();
        const cs = w.parent.getComputedStyle(w.frameElement);
        x += r.left + (parseFloat(cs.borderLeftWidth) || 0) + (parseFloat(cs.paddingLeft) || 0);
        y += r.top + (parseFloat(cs.borderTopWidth) || 0) + (parseFloat(cs.paddingTop) || 0);
        w = w.parent;
      }
    } catch (e) {
      // cross-origin parent
    }
    return { x, y };
  }

  function rectOf(r, off) {
    if (!r || (!r.width && !r.height)) return null;
    return { x: r.left + off.x, y: r.top + off.y, w: r.width, h: r.height };
  }

  // readSelection captures what is selected now, or null.
  function readSelection() {
    const ae = document.activeElement;
    const field = editableRoot(ae);
    const kind = kindOf(field);
    if (kind === "secret") return null;
    if (field && (kind === "input" || kind === "textarea")) {
      let start, end;
      try {
        start = field.selectionStart;
        end = field.selectionEnd;
      } catch (e) {
        return null;
      }
      if (typeof start !== "number" || end <= start) return null;
      return { text: field.value.slice(start, end), range: null, field, start, end, kind, rect: field.getBoundingClientRect() };
    }
    const s = window.getSelection();
    if (!s || s.isCollapsed || s.rangeCount === 0) return null;
    const range = s.getRangeAt(0);
    if (secretInside(range)) return null;
    const text = s.toString();
    if (!text.trim()) return null;
    const node = range.commonAncestorContainer;
    const owner = editableRoot(node.nodeType === 1 ? node : node.parentElement);
    const ownerKind = kindOf(owner);
    if (ownerKind === "secret") return null;
    return {
      text,
      range: range.cloneRange(),
      field: ownerKind === "contenteditable" ? owner : null,
      start: 0,
      end: 0,
      kind: ownerKind === "contenteditable" ? ownerKind : "none",
      rect: range.getBoundingClientRect(),
    };
  }

  function report() {
    timer = 0;
    if (!active || dragging) return;
    const now = readSelection();
    if (!now) {
      if (reported) {
        reported = "";
        sel = null;
        send({ type: "clear" });
      }
      return;
    }
    if (now.text === reported && sel && sel.field === now.field) {
      sel = now;
      return;
    }
    sel = now;
    reported = now.text;
    if (selectAll) return;
    const off = frameOffset();
    const fresh = lastUp && Date.now() - lastUp.t < POINT_FRESH_MS;
    send({
      type: "selection",
      text: now.text,
      rect: rectOf(now.rect, off),
      point: fresh ? { x: lastUp.x + off.x, y: lastUp.y + off.y } : null,
      dpr: window.devicePixelRatio || 1,
      mode: core.writable(now.kind) ? "write" : "read",
      editable: core.writable(now.kind),
      url: location.href,
      title: document.title,
    });
  }

  function schedule() {
    if (!active) return;
    clearTimeout(timer);
    timer = setTimeout(report, SETTLE_MS);
  }

  function onDown(e) {
    if (e.button === 0) {
      dragging = true;
      selectAll = false;
    }
  }
  function onUp(e) {
    if (e.button !== 0) return;
    dragging = false;
    lastUp = { x: e.clientX, y: e.clientY, t: Date.now() };
    schedule();
  }
  function onKeyDown(e) {
    // Ctrl/Cmd+A selects everything: no pill for that.
    if ((e.ctrlKey || e.metaKey) && (e.key === "a" || e.key === "A")) selectAll = true;
    else if (e.shiftKey && !e.ctrlKey && !e.metaKey) selectAll = false;
  }
  function onKey(e) {
    if (e.shiftKey || e.key === "Escape") schedule();
  }
  function onFocus(e) {
    const f = editableRoot(e.target);
    if (f && core.writable(kindOf(f))) lastField = f;
  }

  const listeners = [
    ["mousedown", onDown],
    ["mouseup", onUp],
    ["selectionchange", schedule],
    ["select", schedule],
    ["keydown", onKeyDown],
    ["keyup", onKey],
    ["focusin", onFocus],
  ];

  function attach() {
    if (active) return;
    active = true;
    for (const [t, f] of listeners) document.addEventListener(t, f, { capture: true, passive: true });
    restoreHighlights();
  }

  function detach() {
    if (!active) return;
    active = false;
    clearTimeout(timer);
    for (const [t, f] of listeners) document.removeEventListener(t, f, { capture: true });
    if (reported) send({ type: "clear" });
    reported = "";
    sel = null;
    lastField = null;
    lastEdit = null;
    paintClear(false);
  }

  function apply(s) {
    disabledSites = s.disabledSites;
    if (s.enabled && !core.siteOff(location.hostname, disabledSites)) attach();
    else detach();
  }

  // --- write-back ---------------------------------------------------------

  function execInsert(text) {
    try {
      if (document.execCommand("insertText", false, text)) return true;
    } catch (e) {
      // not supported here
    }
    return false;
  }

  function editField(el, kind, msg) {
    if (!el || !el.isConnected || core.fieldKind(describe(el)) !== kind) return "nofield";
    if (kind === "input" || kind === "textarea") {
      const field = { value: el.value, selStart: el.selectionStart, selEnd: el.selectionEnd };
      if (sel && sel.field === el && msg.type === "replace") {
        field.selStart = sel.start;
        field.selEnd = sel.end;
      }
      const plan = core.planEdit(field, msg, lastEdit && lastEdit.el === el ? lastEdit : null);
      if (plan.error) return plan.error;
      el.focus();
      el.setSelectionRange(plan.start, plan.end);
      if (!execInsert(plan.text)) {
        el.setRangeText(plan.text, plan.start, plan.end, "end");
        el.dispatchEvent(new InputEvent("input", { bubbles: true, inputType: "insertText", data: plan.text }));
      }
      lastEdit = { el, start: plan.start };
      return "";
    }
    // contenteditable: select the target span, then insert through the
    // browser's own editing so the page's undo and input events follow.
    let range = null;
    if (msg.type === "undo") {
      range = locateText(el, msg.expect, lastEdit && lastEdit.el === el ? lastEdit.start : 0);
      if (!range) return "changed";
    } else if (sel && sel.field === el && sel.range) {
      range = sel.range.cloneRange();
      if (msg.type === "replace" && msg.expect && range.toString() !== msg.expect) {
        range = locateText(el, msg.expect, 0);
        if (!range) return "changed";
      }
      if (msg.type === "insert") range.collapse(false);
    } else {
      const s = window.getSelection();
      if (s && s.rangeCount && el.contains(s.getRangeAt(0).commonAncestorContainer)) range = s.getRangeAt(0).cloneRange();
      else {
        range = document.createRange();
        range.selectNodeContents(el);
        range.collapse(false);
      }
      if (msg.type === "replace" && msg.expect && range.toString() !== msg.expect) return "changed";
    }
    const start = offsetIn(el, range);
    el.focus();
    const s = window.getSelection();
    s.removeAllRanges();
    s.addRange(range);
    if (!execInsert(msg.text)) {
      range.deleteContents();
      range.insertNode(document.createTextNode(msg.text));
      el.dispatchEvent(new InputEvent("input", { bubbles: true, inputType: "insertText", data: msg.text }));
    }
    lastEdit = { el, start };
    return "";
  }

  // textNodes flattens the text of root with each node's start offset.
  function textNodes(root) {
    const out = [];
    let flat = "";
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      out.push({ node: n, at: flat.length });
      flat += n.nodeValue;
    }
    return { nodes: out, flat };
  }

  function rangeAt(nodes, start, end) {
    const r = document.createRange();
    let set = 0;
    for (let i = 0; i < nodes.length; i++) {
      const { node, at } = nodes[i];
      const len = node.nodeValue.length;
      if (!(set & 1) && start >= at && start <= at + len) {
        r.setStart(node, start - at);
        set |= 1;
      }
      if (set & 1 && end >= at && end <= at + len) {
        r.setEnd(node, end - at);
        set |= 2;
        break;
      }
    }
    return set === 3 ? r : null;
  }

  function locateText(root, text, hint) {
    const { nodes, flat } = textNodes(root);
    const at = core.findNear(flat, text, hint);
    return at < 0 ? null : rangeAt(nodes, at, at + text.length);
  }

  function offsetIn(root, range) {
    const pre = document.createRange();
    pre.selectNodeContents(root);
    try {
      pre.setEnd(range.startContainer, range.startOffset);
    } catch (e) {
      return 0;
    }
    return pre.toString().length;
  }

  function write(msg) {
    let el = null;
    let kind = "none";
    if (sel && sel.field) {
      el = sel.field;
      kind = sel.kind;
    } else if (msg.type !== "replace") {
      const f = editableRoot(document.activeElement) || lastField;
      if (f) {
        el = f;
        kind = kindOf(f);
      }
    }
    if (msg.type === "undo" && lastEdit && lastEdit.el) {
      el = lastEdit.el;
      kind = kindOf(el);
    }
    if (kind === "secret") return "secret";
    if (!el || !core.writable(kind)) return "nofield";
    return editField(el, kind, msg);
  }

  // --- highlights ---------------------------------------------------------

  function hlStyle() {
    if (hlSheet || typeof CSSStyleSheet !== "function") return;
    try {
      hlSheet = new CSSStyleSheet();
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, hlSheet];
    } catch (e) {
      hlSheet = null;
      return;
    }
    call(api.storage.local, "get", "ryokuPalette").then((d) => {
      const c = (d && d.ryokuPalette && d.ryokuPalette.colors) || {};
      const bg = /^#[0-9a-f]{6}$/i.test(c.primary_container || "") ? c.primary_container : "#ffd28a";
      const fg = /^#[0-9a-f]{6}$/i.test(c.on_primary_container || "") ? c.on_primary_container : "#1d1300";
      const rule = "background-color:" + bg + ";color:" + fg + ";";
      try {
        hlSheet.replaceSync("::highlight(" + HL_NAME + "){" + rule + "}mark[data-ryoku-oni]{" + rule + "}");
      } catch (e) {
        // sheet gone with a navigation
      }
    });
  }

  function paint(range) {
    hlStyle();
    if (typeof Highlight === "function" && globalThis.CSS && CSS.highlights) {
      hlRanges.push(range);
      CSS.highlights.set(HL_NAME, new Highlight(...hlRanges));
      return;
    }
    // No Highlight API: wrap each text piece in a mark.
    const { nodes } = textNodes(range.commonAncestorContainer.nodeType === 1 ? range.commonAncestorContainer : range.commonAncestorContainer.parentNode);
    for (const { node } of nodes) {
      if (!range.intersectsNode(node)) continue;
      let n = node;
      let start = node === range.startContainer ? range.startOffset : 0;
      let end = node === range.endContainer ? range.endOffset : n.nodeValue.length;
      if (end <= start) continue;
      if (start > 0) n = n.splitText(start);
      if (end - start < n.nodeValue.length) n.splitText(end - start);
      const mark = document.createElement("mark");
      mark.setAttribute("data-ryoku-oni", "");
      n.parentNode.insertBefore(mark, n);
      mark.appendChild(n);
      hlMarks.push(mark);
    }
  }

  function paintClear(forget) {
    hlRanges = [];
    if (globalThis.CSS && CSS.highlights) CSS.highlights.delete(HL_NAME);
    for (const m of hlMarks) {
      const p = m.parentNode;
      if (!p) continue;
      while (m.firstChild) p.insertBefore(m.firstChild, m);
      p.removeChild(m);
      p.normalize();
    }
    hlMarks = [];
    if (forget) call(api.storage.local, "remove", HL_KEY).catch(() => {});
  }

  function highlight(msg) {
    if (msg.clear) {
      paintClear(true);
      return "";
    }
    if (!sel || !sel.range || sel.field) return "nofield";
    const body = document.body;
    if (!body) return "nofield";
    const { flat } = textNodes(body);
    const start = offsetIn(body, sel.range);
    const anchor = core.quoteAnchor(flat, start, start + sel.range.toString().length);
    paint(sel.range.cloneRange());
    call(api.storage.local, "get", HL_KEY).then((d) => {
      return call(api.storage.local, "set", { [HL_KEY]: core.addAnchor(d && d[HL_KEY], anchor) });
    });
    return "";
  }

  function restoreHighlights() {
    call(api.storage.local, "get", HL_KEY).then((d) => {
      const list = d && d[HL_KEY];
      if (!active || !Array.isArray(list) || !list.length || !document.body) return;
      const { nodes, flat } = textNodes(document.body);
      for (const a of list) {
        const at = core.findQuote(flat, a);
        if (at < 0) continue;
        const r = rangeAt(nodes, at, at + a.exact.length);
        if (r) paint(r);
      }
    });
  }

  // --- readable page text -------------------------------------------------

  const SKIP = new Set([
    "SCRIPT", "STYLE", "NOSCRIPT", "TEMPLATE", "SVG", "CANVAS", "IFRAME", "NAV", "ASIDE", "FOOTER",
    "INPUT", "TEXTAREA", "SELECT", "OPTION", "BUTTON", "FORM", "DIALOG",
  ]);
  const BLOCK = /^(P|DIV|SECTION|ARTICLE|MAIN|HEADER|H[1-6]|LI|UL|OL|TR|TABLE|BLOCKQUOTE|PRE|FIGURE|FIGCAPTION|DD|DT|BR|HR)$/;

  function readableRoot() {
    let best = null;
    let bestLen = 0;
    for (const el of document.querySelectorAll("article, main, [role=main]")) {
      const len = (el.textContent || "").length;
      if (len > bestLen) {
        best = el;
        bestLen = len;
      }
    }
    return best && bestLen > 400 ? best : document.body;
  }

  // readable walks rendered text, skipping chrome, forms and every input
  // value, so no field content ever becomes page text.
  function readable() {
    const root = readableRoot();
    if (!root) return { text: "", truncated: false };
    let out = "";
    let truncated = false;
    const walk = (el) => {
      for (let n = el.firstChild; n; n = n.nextSibling) {
        if (out.length > core.MAX_PAGE) {
          truncated = true;
          return;
        }
        if (n.nodeType === 3) {
          out += n.nodeValue;
          continue;
        }
        if (n.nodeType !== 1 || SKIP.has(n.tagName.toUpperCase()) || n.hidden || n.getAttribute("aria-hidden") === "true") continue;
        if (n.isContentEditable) continue;
        const block = BLOCK.test(n.tagName.toUpperCase());
        if (block) out += "\n";
        walk(n);
        if (block) out += "\n";
      }
    };
    walk(root);
    return { text: core.cleanText(out), truncated };
  }

  // --- messages from the desktop ------------------------------------------

  api.runtime.onMessage.addListener((m) => {
    if (!m || typeof m !== "object") return;
    if (m.type === "ryoku-helper-settings") {
      apply(core.settings(m));
      return;
    }
    if (m.type !== "ryoku-helper" || !active) return;
    const msg = core.fromHost(m.msg);
    if (!msg) return;
    switch (msg.type) {
      case "insert":
      case "replace":
      case "undo": {
        const reason = write(msg);
        if (!reason) {
          reported = "";
          sel = null;
        }
        send({ type: "done", req: msg.req, op: msg.type, ok: !reason, reason });
        break;
      }
      case "highlight": {
        const reason = highlight(msg);
        send({ type: "done", req: msg.req, op: "highlight", ok: !reason, reason });
        break;
      }
      case "collect": {
        if (window !== window.top) break;
        const r = readable();
        send({
          type: "page",
          req: msg.req,
          text: r.text,
          truncated: r.truncated,
          title: document.title,
          url: location.href,
          lang: document.documentElement.lang || "",
        });
        break;
      }
      case "dismiss":
        reported = "";
        break;
    }
  });

  globalThis.__ryokuHelper = {
    refresh() {
      call(api.storage.local, "get", "ryokuHelper").then((d) => apply(core.settings(d && d.ryokuHelper)), () => {});
    },
  };
  globalThis.__ryokuHelper.refresh();
})();
