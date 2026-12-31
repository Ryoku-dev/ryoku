pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services
import Ryoku.Ui.Singletons
import Lithic
import "look"
import "cards"
import "recording.js" as Recording
import "discordVoice/layout.js" as VoiceLayout

PanelWindow {
    id: win

    required property var modelData

    readonly property string mon: modelData ? modelData.name : ""
    readonly property var cfg: Config.gamebar
    readonly property real us: Tokens.uiScaleFor(win.mon) * win.cfg.scale
    readonly property int fadeMs: Motion.dur(win.cfg.fade)

    readonly property var catalogue: [
        { id: "capture", label: I18n.tr("Capture"), gloss: "記録", symbol: "photo_camera" },
        { id: "performance", label: I18n.tr("Performance"), gloss: "性能", symbol: "speed" },
        { id: "resources", label: I18n.tr("Resources"), gloss: "資源", symbol: "monitoring" },
        { id: "tasks", label: I18n.tr("Tasks"), gloss: "任務", symbol: "checklist" },
        { id: "media", label: I18n.tr("Media"), gloss: "音楽", symbol: "music_note" },
        { id: "voice", label: I18n.tr("Voice"), gloss: "通話", symbol: "headset_mic", glyph: "discord", minimal: true },
        { id: "audio", label: I18n.tr("Audio"), gloss: "音響", symbol: "volume_up" },
        { id: "gallery", label: I18n.tr("Gallery"), gloss: "画廊", symbol: "photo_library" },
        { id: "tactical", label: I18n.tr("Tactical"), gloss: "戦術", symbol: "tune" },
        { id: "session", label: I18n.tr("Session"), gloss: "時計", symbol: "timer" }
    ]

    readonly property var cards: GameBarStore.visibleCards
    readonly property bool mine: {
        const saved = GameBarStore.monitor;
        if (saved.length === 0)
            return Wm.focusedOutput === win.mon;
        if (Wm.outputs.length === 0 || Wm.outputByName(saved) !== null)
            return saved === win.mon;
        return Wm.focusedOutput === win.mon;
    }
    readonly property bool active: win.cfg.enabled && win.mine
        && (GameBarStore.open || GameBarStore.pinned.length > 0)

    readonly property string displaySummary: {
        if (win.mon.length === 0)
            return "";
        const out = Wm.outputByName(win.mon);
        if (!out)
            return win.mon;
        const sc = out.scale > 0 ? out.scale : 1;
        return win.mon + " · " + Math.round(out.width * sc) + "×" + Math.round(out.height * sc);
    }

    readonly property var cardSizes: ({
        capture: { w: 336, h: 274 },
        performance: { w: 344, h: 374 },
        resources: { w: 344, h: 234 },
        tasks: { w: 344, h: 304 },
        media: { w: 344, h: 264 },
        voice: { w: 348, h: 336 },
        audio: { w: 344, h: 294 },
        gallery: { w: 344, h: 304 },
        tactical: { w: 344, h: 340 },
        session: { w: 344, h: 314 }
    })
    property var cardPreferred: ({})

    function reportPreferred(id, value) {
        if (win.cardPreferred[id] === value)
            return;
        const next = Object.assign({}, win.cardPreferred);
        next[id] = value;
        win.cardPreferred = next;
    }

    readonly property real gap: 10 * win.us
    readonly property real gridStep: win.cfg.snapGrid * win.us
    readonly property real gridLine: win.cfg.gridStep * win.us
    readonly property real sidePad: 16 * win.us
    readonly property real safeTop: deck.topReserve
    readonly property real safeBottom: Math.max(win.safeTop + 200 * win.us,
        win.height - deck.bottomReserve)

    function symbolFor(id) {
        for (let i = 0; i < win.catalogue.length; i++) {
            if (win.catalogue[i].id === id)
                return win.catalogue[i].symbol;
        }
        return "";
    }

    readonly property var cardLimits: ({
        capture: { minW: 260, minH: 215, maxW: 680, maxH: 520 },
        performance: { minW: 280, minH: 260, maxW: 780, maxH: 660 },
        resources: { minW: 260, minH: 195, maxW: 780, maxH: 580 },
        tasks: { minW: 280, minH: 210, maxW: 680, maxH: 660 },
        media: { minW: 270, minH: 195, maxW: 740, maxH: 600 },
        voice: { minW: 260, minH: 210, maxW: 1100, maxH: 720 },
        audio: { minW: 280, minH: 220, maxW: 760, maxH: 720 },
        gallery: { minW: 260, minH: 220, maxW: 880, maxH: 700 },
        tactical: { minW: 280, minH: 230, maxW: 680, maxH: 580 },
        session: { minW: 270, minH: 240, maxW: 700, maxH: 580 }
    })

    function glyphFor(id) {
        for (let i = 0; i < win.catalogue.length; i++) {
            if (win.catalogue[i].id === id && win.catalogue[i].glyph)
                return win.catalogue[i].glyph;
        }
        return "";
    }

    function limitsFor(id) {
        const base = win.cardLimits[id] || { minW: 220, minH: 160, maxW: 800, maxH: 700 };
        const screenW = Math.max(240, Math.floor((win.width - win.sidePad * 2) / Math.max(0.25, win.us)));
        const screenH = Math.max(180, Math.floor((win.safeBottom - win.safeTop) / Math.max(0.25, win.us)));
        const minW = Math.min(base.minW, screenW);
        const minH = Math.min(base.minH, screenH);
        let maxW = Math.max(minW, Math.min(base.maxW, screenW));
        const maxH = Math.max(minH, Math.min(base.maxH, screenH));
        if (id !== "voice")
            return { minW: minW, minH: minH, maxW: maxW, maxH: maxH };
        const vLayout = VoiceLayout.normalizeLayout(win.cfg.voiceLayout);
        if (VoiceLayout.layoutUsesVertical(vLayout) && win.cfg.voiceVertical !== false) {
            const avatar = VoiceLayout.avatar(win.cfg.voiceAvatarSize);
            const gap = VoiceLayout.NAME_GAP;
            const chars = typeof win.cfg.voiceNameChars === "number" ? win.cfg.voiceNameChars : 12;
            const cell = vLayout === "pills"
                ? VoiceLayout.pillWidth(avatar, true, chars)
                : VoiceLayout.cell(avatar, true, win.voiceNameSide(), gap, chars);
            maxW = Math.max(minW, Math.min(cell + 40, maxW));
        }
        return { minW: minW, minH: minH, maxW: maxW, maxH: maxH };
    }

    function minimalCard(id) {
        for (let i = 0; i < win.catalogue.length; i++) {
            if (win.catalogue[i].id === id)
                return win.catalogue[i].minimal === true;
        }
        return false;
    }

    function voiceNameSide() {
        const vLayout = VoiceLayout.normalizeLayout(win.cfg.voiceLayout);
        if (!VoiceLayout.layoutUsesVertical(vLayout) || win.cfg.voiceVertical === false)
            return "below";
        return (win.cfg.voiceAlign || "left") === "right" ? "left" : "right";
    }

    function voiceAvatarLimit(avatar, chrome, spacing, cols) {
        const want = Math.max(1, Math.min(8, win.cfg.voiceAvatars || 8));
        const gap = VoiceLayout.NAME_GAP;
        const rowH = VoiceLayout.rowHeight(avatar, true, win.voiceNameSide(), gap);
        const available = Math.max(rowH, (win.height - win.safeTop - win.gap * 2) / Math.max(0.25, win.us));
        return Math.max(1, Math.min(want, cols * VoiceLayout.maxRows(chrome, rowH, spacing, available)));
    }

    // Reactive property so VoiceCard's compact grid never goes stale on resize or config change
    readonly property real voiceFullWidthLogical: (win.resizeCard === "voice" ? win.liveW : win.fullSizeFor("voice").w) / Math.max(0.25, win.us)

    function voiceOpenAvatarLimit(width) {
        const want = Math.max(1, Math.min(8, win.cfg.voiceAvatars || 8));
        const vLayout = VoiceLayout.normalizeLayout(win.cfg.voiceLayout);
        if (vLayout !== "grid")
            return want;
        const avatar = VoiceLayout.avatar(win.cfg.voiceAvatarSize);
        const gap = VoiceLayout.NAME_GAP;
        const chars = typeof win.cfg.voiceNameChars === "number" ? win.cfg.voiceNameChars : 12;
        const cell = VoiceLayout.cell(avatar, true, win.voiceNameSide(), gap, chars);
        const stageW = Math.max(0, width - 36);
        const cols = win.cfg.voiceVertical === false
            ? Math.max(1, Math.min(8, Math.floor((stageW + 4) / (cell + 4)))) : 1;
        return win.voiceAvatarLimit(avatar, 54 + 54 + 8 + 8 + 44 + 28, 4, cols);
    }

    function voicePinnedAvatarLimit(width) {
        const want = Math.max(1, Math.min(8, win.cfg.voiceAvatars || 8));
        const vLayout = VoiceLayout.normalizeLayout(win.cfg.voiceLayout);
        const avatar = VoiceLayout.avatar(win.cfg.voiceAvatarSize);
        const available = Math.max(80, (win.height - win.gap * 2) / Math.max(0.25, win.us));
        if (vLayout === "strip")
            return want;
        if (vLayout === "spotlight")
            return want;
        if (vLayout === "roster")
            return Math.max(1, Math.min(want, VoiceLayout.maxRows(VoiceLayout.PAD * 2 + VoiceLayout.HEADER + VoiceLayout.GAP,
                VoiceLayout.rosterRowHeight(avatar), 5, available)));
        if (vLayout === "pills") {
            const cols = VoiceLayout.pillColumns(width, want, avatar, win.cfg.voiceNames !== false,
                win.cfg.voiceVertical !== false, typeof win.cfg.voiceNameChars === "number" ? win.cfg.voiceNameChars : 12);
            return Math.max(1, Math.min(want, cols * VoiceLayout.maxRows(VoiceLayout.PAD * 2 + VoiceLayout.HEADER + VoiceLayout.GAP,
                VoiceLayout.pillHeight(avatar), 6, available)));
        }
        const names = win.cfg.voiceNames !== false;
        const vertical = win.cfg.voiceVertical !== false;
        const gap = VoiceLayout.NAME_GAP;
        const chars = typeof win.cfg.voiceNameChars === "number" ? win.cfg.voiceNameChars : 12;
        const cols = VoiceLayout.columns(width, want,
            avatar, names, vertical, win.voiceNameSide(), gap, chars);
        return win.voiceAvatarLimit(avatar, VoiceLayout.PAD * 2 + VoiceLayout.HEADER + VoiceLayout.GAP,
            VoiceLayout.SPACE, cols);
    }

    function compactSizeFor(id) {
        if (!win.minimalCard(id))
            return null;
        const vLayout = VoiceLayout.normalizeLayout(win.cfg.voiceLayout);
        const avatars = Math.max(1, Math.min(8, win.cfg.voiceAvatars || 8));
        const fullWidth = win.voiceFullWidthLogical;
        const count = Math.min(avatars, DiscordVoice.participantCount,
            win.voicePinnedAvatarLimit(fullWidth));
        const avatar = VoiceLayout.avatar(win.cfg.voiceAvatarSize);
        const names = win.cfg.voiceNames !== false;
        const vertical = VoiceLayout.layoutUsesVertical(vLayout) && win.cfg.voiceVertical !== false;
        const namePosition = win.voiceNameSide();
        const gap = VoiceLayout.NAME_GAP;
        const chars = typeof win.cfg.voiceNameChars === "number" ? win.cfg.voiceNameChars : 12;
        const controls = win.cfg.voiceControls !== false;
        const raw = VoiceLayout.sizeForLayout(vLayout, fullWidth, count, avatar, names, vertical, namePosition, gap, chars, controls);
        const maxLogicalW = Math.max(240, Math.floor((win.width - win.sidePad * 2) / Math.max(0.25, win.us)));
        const maxLogicalH = Math.max(80, Math.floor((win.height - win.gap * 2) / Math.max(0.25, win.us)));
        return {
            w: Math.min(maxLogicalW, raw.w),
            h: Math.min(maxLogicalH, raw.h)
        };
    }

    function voiceContentSize(width) {
        const vLayout = VoiceLayout.normalizeLayout(win.cfg.voiceLayout);
        const want = Math.max(1, Math.min(8, win.cfg.voiceAvatars || 8));
        const count = Math.min(want, DiscordVoice.participantCount,
            win.voiceOpenAvatarLimit(width));
        const avatar = VoiceLayout.avatar(win.cfg.voiceAvatarSize);
        const pos = win.voiceNameSide();
        const gap = VoiceLayout.NAME_GAP;
        const chars = typeof win.cfg.voiceNameChars === "number" ? win.cfg.voiceNameChars : 12;
        const chromeH = 70 + 50 + 8 + 42 + 8;
        const chromeW = 36;
        if (count <= 0)
            return { w: 260, h: 210 };
        if (vLayout === "grid") {
            const cell = VoiceLayout.cell(avatar, true, pos, gap, chars);
            const gridGap = 6;
            const stageW = Math.max(cell, width - chromeW);
            const vertical = win.cfg.voiceVertical !== false;
            const cols = vertical ? 1
                : Math.max(1, Math.min(8, count, Math.floor((stageW + gridGap) / (cell + gridGap))));
            const rows = Math.ceil(count / cols);
            const gridW = cols * cell + Math.max(0, cols - 1) * gridGap;
            const gridH = rows * VoiceLayout.rowHeight(avatar, true, pos, gap) + Math.max(0, rows - 1) * gridGap;
            return {
                w: Math.max(260, gridW + chromeW + 4),
                h: Math.max(210, chromeH + gridH + 12)
            };
        }
        if (vLayout === "pills") {
            const vertical = win.cfg.voiceVertical !== false;
            const pw = VoiceLayout.pillWidth(avatar, true, chars);
            const ph = VoiceLayout.pillHeight(avatar);
            const stageW = Math.max(pw, width - chromeW);
            const cols = vertical ? 1
                : Math.max(1, Math.min(4, count, Math.floor((stageW + 6) / (pw + 6))));
            const rows = Math.ceil(count / cols);
            const h = chromeH + rows * ph + Math.max(0, rows - 1) * 6 + 12;
            return { w: Math.max(260, pw + chromeW + 4), h: Math.max(210, h) };
        }
        if (vLayout === "strip") {
            const sav = VoiceLayout.stripAvatar(avatar);
            const speakerW = Math.min(148, VoiceLayout.nameWidth(chars) + 26);
            const avatarsW = count * (sav + 6);
            return {
                w: Math.max(260, Math.min(1100, chromeW + avatarsW + speakerW + 12)),
                h: Math.max(210, chromeH + Math.max(38, sav + 10) + 12)
            };
        }
        if (vLayout === "spotlight") {
            const heroAv = Math.min(72, Math.round(avatar * 1.12));
            const heroH = Math.max(64, heroAv + 16);
            const railAv = Math.max(26, Math.min(40, Math.round(avatar * 0.62)));
            const railCell = Math.max(railAv, 48);
            const railItemH = railAv + 16;
            const stageW = Math.max(railCell, width - chromeW);
            const quiet = Math.max(0, count - 1);
            const perRow = Math.max(1, Math.floor((stageW + 6) / (railCell + 6)));
            const railRows = quiet > 0 ? Math.ceil(quiet / perRow) : 0;
            const railH = railRows > 0 ? railRows * railItemH + (railRows - 1) * 6 : 0;
            return {
                w: Math.max(260, Math.min(420, heroAv + VoiceLayout.nameWidth(chars) + 140)),
                h: Math.max(210, chromeH + heroH + (railH > 0 ? 8 + railH : 0) + 12)
            };
        }
        const rowH = VoiceLayout.rosterRowHeight(avatar);
        return {
            w: Math.max(260, Math.min(390, Math.round(avatar * 0.72) + VoiceLayout.nameWidth(chars) + 140)),
            h: Math.max(210, chromeH + count * rowH + Math.max(0, count - 1) * 5 + 12)
        };
    }

    function fullSizeFor(id) {
        const e = win.cardSizes[id] || { w: 344, h: 300 };
        const saved = GameBarStore.sizeFor(id);
        const lim = win.limitsFor(id);
        let w = Math.max(lim.minW, Math.min(lim.maxW,
            saved && typeof saved.w === "number" ? saved.w : e.w));
        let h = Math.max(lim.minH, Math.min(lim.maxH,
            saved && typeof saved.h === "number" ? saved.h : e.h));
        if (id === "voice") {
            const floor = win.voiceContentSize(w);
            w = Math.min(lim.maxW, Math.max(w, floor.w));
            h = Math.min(lim.maxH, Math.max(h, floor.h));
        }
        const availW = Math.max(220, win.width - win.sidePad * 2);
        const availH = Math.max(180, win.safeBottom - win.safeTop);
        return {
            w: Math.min(availW, Math.round(w * win.us)),
            h: Math.min(availH, Math.round(h * win.us))
        };
    }

    function extentFor(id) {
        const size = win.sizeFor(id);
        // Never let a card's preferredHeight fight a compact pinned overlay or manual resize!
        if (!GameBarStore.open && GameBarStore.isPinned(id) && win.minimalCard(id))
            return size;
        if (id === win.resizeCard || GameBarStore.sizeFor(id) !== null)
            return size;
        const preferred = win.cardPreferred[id] || 0;
        if (preferred <= size.h)
            return size;
        return { w: size.w, h: Math.max(size.h, Math.min(preferred, win.height - win.us)) };
    }

    function sizeFor(id) {
        if (id === win.resizeCard)
            return { w: win.liveW, h: win.liveH };
        if (!GameBarStore.open && GameBarStore.isPinned(id)) {
            const compact = win.compactSizeFor(id);
            if (compact)
                return { w: compact.w * win.us, h: compact.h * win.us };
        }
        return win.fullSizeFor(id);
    }

    property bool live: false
    property var shownCards: []
    property int count: win.shownCards.length

    property bool suppressed: false
    property bool sawSelecting: false
    property bool hidingForRecording: false
    property bool recordingCycle: false
    property bool reopenAfterRecording: false

    property bool stripUp: GameBarStore.open

    // Free placement & live magnetic snap sightlines
    property real liveX: 0
    property real liveY: 0
    property string dragCard: ""
    property string settlingCard: ""
    property bool settlingAll: false
    property string frontCard: ""
    property real dragFromX: 0
    property real dragFromY: 0
    property real liveSnapX: -1
    property real liveSnapY: -1
    property rect liveSnapRect: Qt.rect(0, 0, 0, 0)

    property real liveW: 0
    property real liveH: 0
    property string resizeCard: ""
    property real resizeFromW: 0
    property real resizeFromH: 0

    function shown(id) {
        return win.shownCards.indexOf(id) !== -1;
    }

    function clampTo(size, x, y) {
        const maxX = Math.max(0, win.width - size.w);
        const maxY = Math.max(0, win.height - size.h);
        return {
            x: Math.round(Math.max(0, Math.min(maxX, x))),
            y: Math.round(Math.max(0, Math.min(maxY, y)))
        };
    }

    function clampPos(id, x, y) {
        return win.clampTo(win.extentFor(id), x, y);
    }

    // Computes snapped position AND the exact visual alignment guide lines
    // (lineX / lineY >= 0 when magnetically locked to a screen/card axis).
    function snapAnalysis(id, x, y) {
        const size = win.extentFor(id);
        if (!win.cfg.snap) {
            const c = win.clampPos(id, x, y);
            return { x: c.x, y: c.y, lineX: -1, lineY: -1 };
        }

        const reach = win.cfg.snapReach * win.us;
        const xTargets = [
            { pos: win.sidePad, line: win.sidePad },
            { pos: 0, line: 0 },
            { pos: Math.round((win.width - size.w) / 2), line: Math.round(win.width / 2) },
            { pos: win.width - win.sidePad - size.w, line: win.width - win.sidePad },
            { pos: win.width - size.w, line: win.width - 1 }
        ];
        const yTargets = [
            { pos: win.safeTop, line: win.safeTop },
            { pos: 0, line: 0 },
            { pos: Math.round((win.height - size.h) / 2), line: Math.round(win.height / 2) },
            { pos: win.safeBottom - size.h, line: win.safeBottom },
            { pos: win.height - size.h, line: win.height - 1 }
        ];

        for (let i = 0; i < win.shownCards.length; i++) {
            const other = win.shownCards[i];
            if (other === id)
                continue;
            const o = win.positionFor(other);
            const os = win.extentFor(other);
            xTargets.push(
                { pos: o.x, line: o.x },
                { pos: o.x + os.w + win.gap, line: o.x + os.w },
                { pos: o.x - size.w - win.gap, line: o.x },
                { pos: o.x + os.w - size.w, line: o.x + os.w }
            );
            yTargets.push(
                { pos: o.y, line: o.y },
                { pos: o.y + os.h + win.gap, line: o.y + os.h },
                { pos: o.y - size.h - win.gap, line: o.y },
                { pos: o.y + os.h - size.h, line: o.y + os.h }
            );
        }

        let sx = x;
        let sy = y;
        let dx = reach;
        let dy = reach;
        let lineX = -1;
        let lineY = -1;

        for (let i = 0; i < xTargets.length; i++) {
            const d = Math.abs(x - xTargets[i].pos);
            if (d <= dx) {
                dx = d;
                sx = xTargets[i].pos;
                lineX = xTargets[i].line;
            }
        }
        for (let i = 0; i < yTargets.length; i++) {
            const d = Math.abs(y - yTargets[i].pos);
            if (d <= dy) {
                dy = d;
                sy = yTargets[i].pos;
                lineY = yTargets[i].line;
            }
        }

        if (lineX < 0 && win.gridStep > 0)
            sx = Math.round(x / win.gridStep) * win.gridStep;
        if (lineY < 0 && win.gridStep > 0)
            sy = Math.round(y / win.gridStep) * win.gridStep;

        const clamped = win.clampPos(id, sx, sy);
        return { x: clamped.x, y: clamped.y, lineX: lineX, lineY: lineY };
    }

    // Column-packed arrangement solver supporting Wings (flank columns keeping
    // center game view clear), Grid (balanced center layout), and Focus
    // (right-flank HUD stack). Never overlaps cards in 1440x900+.
    readonly property var autoPositions: {
        const list = win.shownCards || [];
        const map = {};
        if (list.length === 0 || win.width <= 0 || win.height <= 0)
            return map;

        const preset = GameBarStore.arrangement || "wings";
        const usableH = Math.max(240 * win.us, win.safeBottom - win.safeTop);
        const usableW = Math.max(300 * win.us, win.width - win.sidePad * 2);

        // Pack cards into vertical columns respecting both usableH and actual column widths
        const cols = [];
        let usedW = 0;
        for (let i = 0; i < list.length; i++) {
            const id = list[i];
            const ext = win.extentFor(id);
            let placed = false;
            for (let c = 0; c < cols.length; c++) {
                const nextY = cols[c].y + (cols[c].items.length > 0 ? win.gap : 0);
                const growth = Math.max(0, ext.w - cols[c].w);
                if (nextY + ext.h <= win.safeTop + usableH && usedW + growth <= usableW) {
                    cols[c].items.push({ id: id, w: ext.w, h: ext.h, y: nextY });
                    cols[c].y = nextY + ext.h;
                    cols[c].w += growth;
                    usedW += growth;
                    placed = true;
                    break;
                }
            }
            if (!placed) {
                const newColCost = ext.w + (cols.length > 0 ? win.gap : 0);
                if (cols.length < 4 && usedW + newColCost <= usableW) {
                    cols.push({
                        w: ext.w,
                        y: win.safeTop + ext.h,
                        items: [{ id: id, w: ext.w, h: ext.h, y: win.safeTop }]
                    });
                    usedW += newColCost;
                } else {
                    // Pick shortest column when monitor width or height cannot fit another column
                    let best = 0;
                    for (let c = 1; c < cols.length; c++) {
                        if (cols[c].y < cols[best].y)
                            best = c;
                    }
                    if (cols.length === 0) {
                        cols.push({
                            w: ext.w,
                            y: win.safeTop + ext.h,
                            items: [{ id: id, w: ext.w, h: ext.h, y: win.safeTop }]
                        });
                        usedW = ext.w;
                    } else {
                        const nextY = cols[best].y + win.gap;
                        const growth = Math.max(0, ext.w - cols[best].w);
                        cols[best].items.push({ id: id, w: ext.w, h: ext.h, y: nextY });
                        cols[best].y = nextY + ext.h;
                        cols[best].w += growth;
                        usedW += growth;
                    }
                }
            }
        }

        // Assign column X coordinates according to preset
        const colX = [];
        if (preset === "wings") {
            // Alternate outer-left, outer-right, inner-left, inner-right
            let leftCursor = win.sidePad;
            let rightCursor = win.width - win.sidePad;
            for (let c = 0; c < cols.length; c++) {
                if (c % 2 === 0) {
                    colX.push(leftCursor);
                    leftCursor += cols[c].w + win.gap;
                } else {
                    rightCursor -= cols[c].w;
                    colX.push(rightCursor);
                    rightCursor -= win.gap;
                }
            }
        } else if (preset === "focus") {
            // Stack from right flank inward
            let rightCursor = win.width - win.sidePad;
            for (let c = 0; c < cols.length; c++) {
                rightCursor -= cols[c].w;
                colX.push(rightCursor);
                rightCursor -= win.gap;
            }
        } else {
            // Centered Grid
            let totalW = 0;
            for (let c = 0; c < cols.length; c++)
                totalW += cols[c].w + (c > 0 ? win.gap : 0);
            let cursor = Math.max(win.sidePad, Math.round((win.width - totalW) / 2));
            for (let c = 0; c < cols.length; c++) {
                colX.push(cursor);
                cursor += cols[c].w + win.gap;
            }
        }

        for (let c = 0; c < cols.length; c++) {
            for (let j = 0; j < cols[c].items.length; j++) {
                const it = cols[c].items[j];
                map[it.id] = win.clampTo({ w: it.w, h: it.h }, colX[c], it.y);
            }
        }
        return map;
    }

    function applyArrangement(preset) {
        if (preset === GameBarStore.arrangement)
            return;
        if (GameBarStore.asList(GameBarStore.layout).length > 0)
            GameBarStore.saveLayoutSnapshot();
        GameBarStore.arrangement = preset;
        win.settlingCard = "";
        win.settlingAll = true;
        GameBarStore.clearLayout();
        settleTimer.restart();
    }

    function undoArrangement() {
        if (!GameBarStore.canUndoLayout)
            return;
        win.settlingCard = "";
        win.settlingAll = true;
        GameBarStore.restoreLayout();
        settleTimer.restart();
    }

    function defaultPos(id) {
        const p = win.autoPositions[id];
        if (p)
            return p;
        return win.clampTo(win.extentFor(id), win.sidePad, win.safeTop);
    }

    // Smart edge-anchored compact placement: when a pinned minimal card (Voice)
    // shrinks after the bar closes, keep it locked to whichever screen half/edge
    // its full card sat against so it never jumps across the screen or drifts
    // away from its corner as participants join or leave.
    function compactPositionFor(id) {
        const saved = GameBarStore.positionFor(id);
        const full = win.fullSizeFor(id);
        const compact = win.sizeFor(id);
        let fx, fy;
        if (saved && typeof saved.x === "number" && typeof saved.y === "number") {
            const k = typeof saved.us === "number" && saved.us > 0 ? win.us / saved.us : 1;
            fx = saved.x * k;
            fy = saved.y * k;
        } else {
            const d = win.defaultPos(id);
            fx = d.x;
            fy = d.y;
        }
        const rightHalf = (fx + full.w / 2) > (win.width / 2);
        const nearBottom = (fy + full.h) >= (win.height - 96 * win.us);
        const cx = rightHalf ? (fx + full.w - compact.w) : fx;
        const cy = nearBottom ? (fy + full.h - compact.h) : fy;
        return win.clampTo(compact, cx, cy);
    }

    // Lock the current visual position of any pinned card into GameBarStore so
    // closing the bar (which removes unpinned cards from autoPositions) never
    // teleports a pinned card to column 0!
    function anchorPinnedCards() {
        const pins = GameBarStore.asList(GameBarStore.pinned);
        for (let i = 0; i < pins.length; i++) {
            const id = pins[i];
            if (GameBarStore.positionFor(id) !== null)
                continue;
            const p = win.autoPositions[id];
            if (p)
                GameBarStore.place(id, p.x, p.y, win.us);
        }
    }

    function positionFor(id) {
        if (id === win.dragCard)
            return { x: win.liveX, y: win.liveY };
        if (!GameBarStore.open && GameBarStore.isPinned(id)
                && win.minimalCard(id))
            return win.compactPositionFor(id);
        const saved = GameBarStore.positionFor(id);
        if (saved && typeof saved.x === "number" && typeof saved.y === "number") {
            const k = typeof saved.us === "number" && saved.us > 0 ? win.us / saved.us : 1;
            return win.clampPos(id, saved.x * k, saved.y * k);
        }
        return win.defaultPos(id);
    }

    function beginDrag(id) {
        const p = win.positionFor(id);
        win.settlingCard = "";
        win.settlingAll = false;
        settleTimer.stop();
        win.liveX = p.x;
        win.liveY = p.y;
        win.dragFromX = p.x;
        win.dragFromY = p.y;
        win.liveSnapX = -1;
        win.liveSnapY = -1;
        win.liveSnapRect = Qt.rect(0, 0, 0, 0);
        win.frontCard = id;
        win.dragCard = id;
    }

    function dragBy(id, dx, dy) {
        if (win.dragCard !== id)
            return;
        const p = win.clampPos(id, win.dragFromX + dx, win.dragFromY + dy);
        win.liveX = p.x;
        win.liveY = p.y;
        const snap = win.snapAnalysis(id, p.x, p.y);
        const ext = win.extentFor(id);
        win.liveSnapX = snap.lineX;
        win.liveSnapY = snap.lineY;
        win.liveSnapRect = Qt.rect(snap.x, snap.y, ext.w, ext.h);
    }

    // freeze the other cards once someone drags so overlapping works and resizing stays put
    function anchorVisibleCards(placed) {
        const auto = win.autoPositions;
        const next = [];
        const existing = GameBarStore.asList(GameBarStore.layout);
        const skipId = placed ? placed.id : "";
        const seen = {};
        for (let i = 0; i < existing.length; i++) {
            const entry = existing[i];
            if (!entry || !entry.id || entry.id === skipId)
                continue;
            next.push(entry);
            seen[entry.id] = true;
        }
        for (let i = 0; i < win.shownCards.length; i++) {
            const id = win.shownCards[i];
            if (id === skipId || seen[id])
                continue;
            const p = auto[id];
            if (p)
                next.push({ id: id, x: Math.round(p.x), y: Math.round(p.y), us: win.us });
        }
        if (placed)
            next.push({ id: placed.id, x: Math.round(placed.x), y: Math.round(placed.y), us: win.us });
        GameBarStore.setLayout(next);
    }

    function endDrag(id) {
        if (win.dragCard !== id)
            return;
        const snap = win.snapAnalysis(id, win.liveX, win.liveY);
        win.anchorVisibleCards({ id: id, x: snap.x, y: snap.y });
        if (snap.lineX >= 0 || snap.lineY >= 0)
            stageLayer.pulse(snap.lineX, snap.lineY);
        win.liveSnapX = -1;
        win.liveSnapY = -1;
        win.liveSnapRect = Qt.rect(0, 0, 0, 0);
        win.settlingCard = id;
        settleTimer.restart();
        win.dragCard = "";
    }

    function beginResize(id) {
        if (GameBarStore.asList(GameBarStore.layout).length > 0)
            win.anchorVisibleCards(null);
        const size = win.extentFor(id);
        win.settlingCard = "";
        win.settlingAll = false;
        settleTimer.stop();
        win.liveW = size.w;
        win.liveH = size.h;
        win.resizeFromW = size.w;
        win.resizeFromH = size.h;
        win.frontCard = id;
        win.resizeCard = id;
    }

    function resizeBy(id, dx, dy) {
        if (win.resizeCard !== id)
            return;
        const lim = win.limitsFor(id);
        let nextW = Math.round(Math.max(lim.minW * win.us,
            Math.min(lim.maxW * win.us, win.resizeFromW + dx)));
        let nextH = Math.round(Math.max(lim.minH * win.us,
            Math.min(lim.maxH * win.us, win.resizeFromH + dy)));
        if (id === "voice") {
            const floor = win.voiceContentSize(nextW / win.us);
            nextW = Math.max(nextW, floor.w * win.us);
            nextH = Math.max(nextH, floor.h * win.us);
        }
        win.liveW = nextW;
        win.liveH = nextH;
    }

    function endResize(id) {
        if (win.resizeCard !== id)
            return;
        GameBarStore.resize(id, win.liveW / win.us, win.liveH / win.us);
        win.resizeCard = "";
        const saved = GameBarStore.positionFor(id);
        if (saved && typeof saved.x === "number" && typeof saved.y === "number") {
            const k = typeof saved.us === "number" && saved.us > 0 ? win.us / saved.us : 1;
            const clamped = win.clampPos(id, saved.x * k, saved.y * k);
            if (clamped.x !== saved.x * k || clamped.y !== saved.y * k)
                GameBarStore.place(id, clamped.x, clamped.y, win.us);
        }
    }

    Connections {
        target: GameBarStore
        function onOpenChanged() {
            if (GameBarStore.open) {
                win.stripUp = true;
            } else if (GameBarStore.pinned.length > 0) {
                win.anchorPinnedCards();
                win.stripUp = false;
            }
        }
        function onPinnedChanged() {
            if (GameBarStore.open)
                win.anchorPinnedCards();
        }
    }

    Connections {
        target: Config
        function onGamebarChanged() {
            if (!win.cfg.enabled)
                GameBarStore.closeBar();
        }
    }

    onActiveChanged: {
        if (win.active) {
            exitTimer.stop();
            win.live = true;
            win.shownCards = win.cards;
        } else {
            exitTimer.restart();
        }
    }
    onWantedChanged: {
        if (!win.wanted)
            return;
        exitTimer.stop();
        win.live = true;
        if (win.shownCards.length === 0)
            win.shownCards = win.cards;
    }
    // keep newly opened cards off top of dragged ones without shifting existing cards
    function placeNewCards(prevList, nextList) {
        const existing = GameBarStore.asList(GameBarStore.layout);
        if (existing.length === 0)
            return;
        const auto = win.autoPositions;
        const savedMap = {};
        const updated = [];
        for (let i = 0; i < existing.length; i++) {
            const entry = existing[i];
            if (!entry || !entry.id)
                continue;
            savedMap[entry.id] = entry;
            updated.push(entry);
        }

        const fresh = [];
        for (let i = 0; i < nextList.length; i++) {
            const id = nextList[i];
            if (prevList.indexOf(id) === -1 && !savedMap[id])
                fresh.push(id);
        }
        if (fresh.length === 0)
            return;

        const occupied = [];
        for (let i = 0; i < nextList.length; i++) {
            const id = nextList[i];
            if (fresh.indexOf(id) !== -1)
                continue;
            const ext = win.extentFor(id);
            const s = savedMap[id];
            let pos;
            if (s && typeof s.x === "number" && typeof s.y === "number") {
                const k = typeof s.us === "number" && s.us > 0 ? win.us / s.us : 1;
                pos = win.clampTo(ext, s.x * k, s.y * k);
            } else {
                pos = auto[id] || win.clampTo(ext, win.sidePad, win.safeTop);
            }
            occupied.push({ x: pos.x, y: pos.y, w: ext.w, h: ext.h });
        }

        const pad = win.gap;
        const preset = GameBarStore.arrangement || "wings";
        const firstHit = (x, y, w, h) => {
            for (let k = 0; k < occupied.length; k++) {
                const r = occupied[k];
                if (x < r.x + r.w + pad && x + w + pad > r.x
                        && y < r.y + r.h + pad && y + h + pad > r.y)
                    return r;
            }
            return null;
        };
        const overlapArea = (x, y, w, h) => {
            let area = 0;
            for (let k = 0; k < occupied.length; k++) {
                const r = occupied[k];
                const ox = Math.max(0, Math.min(x + w, r.x + r.w) - Math.max(x, r.x));
                const oy = Math.max(0, Math.min(y + h, r.y + r.h) - Math.max(y, r.y));
                area += ox * oy;
            }
            return area;
        };

        for (let i = 0; i < fresh.length; i++) {
            const id = fresh[i];
            const ext = win.extentFor(id);
            const maxX = Math.max(win.sidePad, win.width - win.sidePad - ext.w);
            const maxY = Math.max(win.safeTop, win.safeBottom - ext.h);
            const stepX = ext.w + pad;
            const candX = [];
            const pushX = raw => {
                const x = Math.round(Math.max(win.sidePad, Math.min(maxX, raw)));
                if (candX.indexOf(x) === -1)
                    candX.push(x);
            };
            if (preset === "wings") {
                for (let k = 0; k < 4; k++) {
                    pushX(win.sidePad + k * stepX);
                    pushX(maxX - k * stepX);
                }
            } else if (preset === "focus") {
                for (let k = 0; k < 5; k++)
                    pushX(maxX - k * stepX);
            } else {
                const mid = Math.round((win.width - ext.w) / 2);
                pushX(mid);
                for (let k = 1; k < 4; k++) {
                    pushX(mid - k * stepX);
                    pushX(mid + k * stepX);
                }
            }
            for (let k = 0; k < occupied.length; k++) {
                const r = occupied[k];
                pushX(r.x + r.w + pad);
                pushX(r.x - ext.w - pad);
                pushX(r.x);
            }

            let chosen = null;
            let bestPos = null;
            let bestArea = Infinity;
            for (let c = 0; c < candX.length && !chosen; c++) {
                const cx = candX[c];
                let y = win.safeTop;
                let guard = 0;
                while (y <= maxY && guard < 24) {
                    const hit = firstHit(cx, y, ext.w, ext.h);
                    if (!hit) {
                        chosen = win.clampTo(ext, cx, y);
                        break;
                    }
                    const area = overlapArea(cx, y, ext.w, ext.h);
                    if (area < bestArea) {
                        bestArea = area;
                        bestPos = win.clampTo(ext, cx, y);
                    }
                    y = Math.round(hit.y + hit.h + pad);
                    guard++;
                }
            }
            const pos = chosen || bestPos || win.clampTo(ext, win.sidePad, win.safeTop);
            updated.push({ id: id, x: Math.round(pos.x), y: Math.round(pos.y), us: win.us });
            occupied.push({ x: pos.x, y: pos.y, w: ext.w, h: ext.h });
        }
        GameBarStore.setLayout(updated);
    }

    onCardsChanged: {
        if (!win.active)
            return;
        const prev = win.shownCards || [];
        win.shownCards = win.cards;
        if (GameBarStore.open && GameBarStore.asList(GameBarStore.layout).length > 0)
            win.placeNewCards(prev, win.cards);
    }

    function migrateLayout() {
        const list = GameBarStore.layout;
        const out = [];
        let migrated = false;
        for (let i = 0; i < list.length; i++) {
            const entry = list[i];
            if (!entry || typeof entry.x !== "number" || typeof entry.y !== "number") {
                out.push(entry);
                continue;
            }
            if (typeof entry.us === "number" && entry.us > 0) {
                out.push(entry);
                continue;
            }
            migrated = true;
            out.push({ id: entry.id, x: entry.x, y: entry.y, us: win.us });
        }
        if (migrated)
            GameBarStore.setLayout(out);
    }

    Component.onCompleted: {
        win.live = win.active;
        if (win.active)
            win.shownCards = win.cards;
        if (!win.cfg.enabled)
            GameBarStore.closeBar();
        win.migrateLayout();
    }

    readonly property bool wanted: win.active && !win.suppressed
    readonly property bool authorizing: DiscordVoice.status === "authorizing" || DiscordVoice.authHold
    readonly property bool takingInput: win.wanted && GameBarStore.open && !win.authorizing
    readonly property bool holding: win.live || win.recordingCycle || win.suppressed || win.authorizing

    screen: modelData
    visible: win.live && !win.suppressed
    color: "transparent"
    exclusiveZone: -1
    exclusionMode: ExclusionMode.Normal
    anchors { top: true; left: true; right: true; bottom: true }
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "ryoku-gamebar"
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None

    mask: Region {
        x: win.takingInput ? 0 : (authBanner.visible ? authBanner.x : 0)
        y: win.takingInput ? 0 : (authBanner.visible ? authBanner.y : 0)
        width: win.takingInput ? win.width : (authBanner.visible ? authBanner.width : 0)
        height: win.takingInput ? win.height : (authBanner.visible ? authBanner.height : 0)
    }

    property bool faded: false
    property real reveal: win.faded && win.wanted ? 1 : 0
    Behavior on reveal {
        NumberAnimation {
            duration: win.fadeMs
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Lithic.curveTint
        }
    }

    onBackingWindowVisibleChanged: {
        if (win.backingWindowVisible) {
            win.faded = false;
            fadeIn.restart();
        } else {
            win.faded = false;
        }
    }

    Timer {
        id: fadeIn
        interval: 32
        onTriggered: win.faded = true
    }

    Timer {
        id: exitTimer
        interval: Math.max(1, win.fadeMs)
        onTriggered: {
            if (win.wanted) {
                win.live = true;
                return;
            }
            win.live = false;
            win.stripUp = GameBarStore.open;
            if (!GameBarStore.open)
                win.shownCards = [];
        }
    }

    // Style-native Stage (backdrop scrim, drafting rulers / crop marks / snap ghost)
    GameBarStage {
        id: stageLayer
        anchors.fill: parent
        s: win.us
        reveal: win.authorizing ? 0 : win.reveal
        stripUp: win.stripUp && !win.authorizing
        dim: win.cfg.dim
        fadeMs: win.fadeMs
        dragging: win.dragCard !== "" && win.cfg.snap
        showGrid: win.cfg.guideGrid
        gridStep: win.gridLine
        gridAlpha: win.cfg.gridAlpha
        snapLineX: win.liveSnapX
        snapLineY: win.liveSnapY
        snapPreview: win.liveSnapRect
    }

    // Cards paint under the masthead and footer; each keeps one slot for the
    // surface's life so toggling another card never recreates active ones.
    Repeater {
        model: win.catalogue

        delegate: Item {
            id: slot
            required property var modelData
            required property int index

            readonly property string cardId: slot.modelData.id
            readonly property bool on: win.shown(slot.cardId)
            readonly property var size: win.extentFor(slot.cardId)
            readonly property var pos: win.positionFor(slot.cardId)

            readonly property real preferred: cardLoader.item ? cardLoader.item.preferredHeight : 0
            onPreferredChanged: win.reportPreferred(slot.cardId, slot.preferred)
            Component.onCompleted: win.reportPreferred(slot.cardId, slot.preferred)

            visible: slot.on
            width: size.w
            height: size.h
            x: slot.pos.x
            y: slot.pos.y
            z: win.dragCard === slot.cardId || win.resizeCard === slot.cardId ? 30
                : (win.frontCard === slot.cardId ? 20 : 10)
            opacity: win.authorizing ? 0 : win.reveal
            enabled: win.stripUp && !win.authorizing
            Behavior on opacity {
                NumberAnimation { duration: GameBarTone.dur(160); easing.type: Easing.OutCubic }
            }

            Behavior on x {
                enabled: !Motion.reduce && !Lithic.reduceMotion
                    && (win.settlingAll || win.settlingCard === slot.cardId)
                SpringAnimation {
                    spring: win.cfg.spring
                    damping: win.cfg.damping
                    mass: win.cfg.mass
                    epsilon: 0.4 * win.us
                }
            }
            Behavior on y {
                enabled: !Motion.reduce && !Lithic.reduceMotion
                    && (win.settlingAll || win.settlingCard === slot.cardId)
                SpringAnimation {
                    spring: win.cfg.spring
                    damping: win.cfg.damping
                    mass: win.cfg.mass
                    epsilon: 0.4 * win.us
                }
            }

            Loader {
                id: cardLoader
                anchors.fill: parent
                active: slot.on && win.live
                sourceComponent: win.componentFor(slot.cardId)
                onLoaded: {
                    if (item && item.appearIndex !== undefined)
                        item.appearIndex = Math.max(0, win.shownCards.indexOf(slot.cardId));
                }
            }
        }
    }

    Timer {
        id: settleTimer
        interval: 900
        onTriggered: {
            win.settlingCard = "";
            win.settlingAll = false;
        }
    }

    // Style-dispatched Command Deck (each design owns its edge, silhouette & motion)
    GameBarDeck {
        id: deck
        anchors.fill: parent
        z: 40
        s: win.us
        visible: win.live
        shown: win.stripUp && win.faded && win.wanted && !win.authorizing
        cards: win.catalogue
        activeIds: win.shownCards
        snapping: win.cfg.snap
        arrangement: GameBarStore.arrangement
        canUndoLayout: GameBarStore.canUndoLayout
        displaySummary: win.displaySummary
        pinnedCount: GameBarStore.asList(GameBarStore.pinned).length
        onPicked: id => GameBarStore.toggleCard(id)
        onSnapToggled: Config.setGameBar("snap", !win.cfg.snap)
        onArrangeRequested: preset => win.applyArrangement(preset)
        onUndoRequested: win.undoArrangement()
        onUnpinRequested: GameBarStore.unpinAll()
        onSettingsRequested: {
            GameBarStore.closeBar();
            Bus.run("hub open game-bar");
        }
        onCloseRequested: GameBarStore.closeBar()
    }

    // keep mounted during oauth or the whole surface tears down mid-click
    CutRect {
        id: authBanner
        readonly property real lithicScale: win.us
        visible: win.live && win.authorizing
        z: 50
        anchors.horizontalCenter: parent.horizontalCenter
        y: Math.round(18 * win.us)
        width: authRow.implicitWidth + Math.round(24 * win.us)
        height: Math.round(42 * win.us)
        part: "pane"
        fill: GameBarTone.overlay
        strokeColor: GameBarTone.select
        strokeWidth: LithicTokens.size.hairline

        Row {
            id: authRow
            anchors.centerIn: parent
            spacing: Math.round(10 * win.us)

            Flake {
                anchors.verticalCenter: parent.verticalCenter
                tone: "becoming"
            }

            Label {
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Confirm Discord authorization in the Discord window")
                typeRole: "label"
                ink: GameBarTone.ink
            }

            Plaque {
                anchors.verticalCenter: parent.verticalCenter
                small: true
                kind: "quiet"
                text: I18n.tr("Cancel")
                onClicked: DiscordVoice.cancelAuthorize()
            }
        }
    }

    function componentFor(id) {
        switch (id) {
        case "capture": return captureComp;
        case "performance": return performanceComp;
        case "resources": return resourcesComp;
        case "tasks": return tasksComp;
        case "media": return mediaComp;
        case "voice": return voiceComp;
        case "audio": return audioComp;
        case "gallery": return galleryComp;
        case "tactical": return tacticalComp;
        case "session": return sessionComp;
        }
        return null;
    }

    function shoot(mode) {
        if (Capture.selecting !== "")
            return;
        restoreDelay.stop();
        win.sawSelecting = false;
        win.suppressed = true;
        if (win.recordingCycle) {
            win.hidingForRecording = true;
            if (GameBarStore.open)
                GameBarStore.closeBar();
        }
        Capture.shoot(mode);
        if (mode === "all" || Capture.selecting === "")
            win.restoreAfter(Capture.delay * 1000 + 800);
    }

    function startRecording() {
        if (Recorder.anyActive || Recorder.countingDown) {
            Recorder.stop();
            return;
        }
        restoreDelay.stop();
        recordStartFallback.stop();
        const plan = Recording.begin(GameBarStore.open);
        win.reopenAfterRecording = plan.reopen;
        win.recordingCycle = true;
        win.hidingForRecording = true;
        win.suppressed = true;
        if (plan.closeBar)
            GameBarStore.closeBar();
        Recorder.startAfter(Recorder.recordArgs(), 1);
        recordStartFallback.restart();
    }

    function endRecordingSuppression() {
        if (!win.recordingCycle)
            return;
        const plan = Recording.finish(win.recordingCycle, win.reopenAfterRecording,
            GameBarStore.open);
        win.recordingCycle = plan.cycle;
        win.hidingForRecording = plan.hold;
        recordStartFallback.stop();
        if (plan.openBar)
            GameBarStore.openBar(GameBarStore.monitor);
        else if (plan.closeBar)
            GameBarStore.closeBar();
        win.reopenAfterRecording = false;
        win.restoreAfter(900);
    }

    function releaseRecordingHold() {
        if (!Recording.release(win.hidingForRecording, win.recordingCycle))
            return;
        win.hidingForRecording = false;
        restoreDelay.stop();
        win.suppressed = false;
    }

    function restoreAfter(ms) {
        restoreDelay.interval = Math.max(900, ms);
        restoreDelay.restart();
    }

    Connections {
        target: Capture
        function onSelectingChanged() {
            if (!win.suppressed)
                return;
            if (Capture.selecting !== "") {
                win.sawSelecting = true;
                return;
            }
            if (!win.sawSelecting)
                return;
            win.sawSelecting = false;
            win.restoreAfter(Capture.delay * 1000 + 700);
        }
    }

    Connections {
        target: GameBarStore
        function onOpenChanged() {
            if (GameBarStore.open)
                win.releaseRecordingHold();
        }
    }

    Connections {
        target: Recorder
        function onAnyActiveChanged() {
            if (!win.recordingCycle)
                return;
            if (Recorder.anyActive) {
                recordStartFallback.stop();
                return;
            }
            win.endRecordingSuppression();
        }
    }

    Timer {
        id: recordStartFallback
        interval: 1500
        repeat: true
        onTriggered: {
            if (!win.recordingCycle || Recorder.anyActive) {
                stop();
                return;
            }
            if (!Recorder.countingDown)
                win.endRecordingSuppression();
        }
    }

    Timer {
        id: restoreDelay
        onTriggered: win.suppressed = win.hidingForRecording
    }

    Component {
        id: captureComp
        CaptureCard { s: win.us; host: win; cardId: "capture" }
    }
    Component {
        id: performanceComp
        PerformanceCard { s: win.us; host: win; cardId: "performance"; monitorName: win.mon }
    }
    Component {
        id: resourcesComp
        ResourcesCard { s: win.us; host: win; cardId: "resources" }
    }
    Component {
        id: tasksComp
        TasksCard { s: win.us; host: win; cardId: "tasks" }
    }
    Component {
        id: mediaComp
        MediaCard { s: win.us; host: win; cardId: "media" }
    }
    Component {
        id: voiceComp
        VoiceCard { s: win.us; host: win; cardId: "voice"; minimalWhenPinned: win.minimalCard("voice")
            visibleAvatars: win.voiceOpenAvatarLimit(win.voiceFullWidthLogical)
            miniVisibleAvatars: win.voicePinnedAvatarLimit(win.voiceFullWidthLogical) }
    }
    Component {
        id: audioComp
        AudioCard { s: win.us; host: win; cardId: "audio" }
    }
    Component {
        id: galleryComp
        GalleryCard { s: win.us; host: win; cardId: "gallery" }
    }
    Component {
        id: tacticalComp
        TacticalCard { s: win.us; host: win; cardId: "tactical" }
    }
    Component {
        id: sessionComp
        SessionCard { s: win.us; host: win; cardId: "session" }
    }
}
