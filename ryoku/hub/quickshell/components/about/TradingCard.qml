import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."
import "../badge"
import "design"
import "styles"
import "../../registry/rarity.js" as Rarity
import "Shimmer.js" as Shimmer
import "PinLayout.js" as PinLayout

// the system card as a collectible: a portrait trading card of this computer, drawn at its
// design size (63 x 88 mm, a playing card's) and scaled by whoever shows it. The figure stands
// in a holo window, the parts are its moves, the machine's power is its number, and the
// motto is its flavour text. The machine sets its rarity (registry/rarity.js): a Common
// card is plain stone and each tier adds metal, ink and light. Holographic and
// Master retain the original prismatic diamond shader. `foil` (-1..1 each way) slides the holo as the card tilts, and `live` lets its
// sparkles twinkle. Saved or copied, the picture carries the card's design
// (ryoku-hub profile card)
Item {
    id: card

    readonly property real designWidth: 630
    readonly property real designHeight: 880
    property vector2d foil: Qt.vector2d(0, 0)
    property bool live: false
    property var traded: null
    property string cardsStoreRoot: ""
    readonly property bool badgeVerified: !!card.traded && card.traded.verified === true && card.traded.badgeCheck === "ok"
    readonly property bool approvedPublication: !!card.traded && card.traded.signed === true
        && /^[0-9a-f-]{36}$/.test(String(card.traded.publication || ""))
        && (card.traded.approvalState === "current" || card.traded.approvalState === "historical" || card.traded.approvalState === "last-known")
    // The device signature authenticates a record; a restricted publication
    // authenticates its whole design. Neither grants a team badge.
    readonly property bool recordPicture: card.badgeVerified || (!!card.traded && (card.traded.record === "live" || card.traded.record === "kept"))
    property var badge: card.traded ? (card.badgeVerified ? card.traded.badge || null : null) : Badge.ownBadge
    // the seal overlaps the figure's corner: the still a record's picture is cut from leaves it
    // off, or a friend's binder shows a clipped copy under (or, unverified, instead of) the seal
    property bool sealed: true
    // the seal, and with it the emblem plane, is on badge holders' cards only
    readonly property bool sealShown: card.sealed && !!card.badge
    property var design: card.traded ? (card.badgeVerified || card.approvedPublication ? card.traded.design || null : null) : Badge.ownDesign
    // Card Studio's design while it is being made: {name, palette, effects, words, badge,
    // background, art: [{name, item, depth, blend}], frame, emblem}, the planes as Items drawn
    // live where a baked pack's pictures would be. By itself a card has one only while this
    // machine wears a project live
    property var liveDesign: liveWear.item ? liveWear.item.design : null
    // off for a card that leaves this machine as a record: a project worn live is never published
    property bool wearsLive: true
    readonly property var liveSpec: card.liveDesign ? {
        name: card.liveDesign.name,
        card: { palette: card.liveDesign.palette, effects: card.liveDesign.effects, words: card.liveDesign.words },
        badge: card.liveDesign.badge
    } : null
    readonly property var videoCover: card.liveHost?.video || null
    readonly property var liveHost: card.liveDesign ? card.liveDesign.host || null : null
    // Direct cards are unverified pictures. Only a focused card instantiates
    // an environment. Tiles keep the exact poster even on a slower GPU.
    property bool sceneFocused: false
    function navigateScene(key) {
        var view = world.item;
        if (!view || card.reverse || card.scenePaused)
            return false;
        switch (key) {
        case Qt.Key_Left: view.turn(-5, 0); break;
        case Qt.Key_Right: view.turn(5, 0); break;
        case Qt.Key_Up: view.turn(0, 4); break;
        case Qt.Key_Down: view.turn(0, -4); break;
        case Qt.Key_Space:
            if (view.orbitOnly)
                return false;
            view.tap(.5, .55);
            break;
        default: return false;
        }
        return true;
    }
    property bool sceneInteractive: card.live || !!card.liveHost?.playing
    property bool scenePaused: false
    readonly property var printScene: card.sharedPrint ? card.traded.scene || null : null
    readonly property var portableScene: card.sceneFocused ? card.printScene : null
    readonly property var sticker: card.portableScene ? card.portableScene.sticker
        : card.liveDesign && card.liveDesign.sticker && card.liveDesign.sticker.enabled ? card.liveDesign.sticker : null
    readonly property var sceneSettings: card.portableScene || (card.sticker && card.liveDesign && card.liveDesign.scene ? card.liveDesign.scene : ({}))
    readonly property bool sceneActive: !!card.sticker && !!card.sceneSettings.preset && !card.ownFace
    readonly property bool worldShown: card.sceneActive && card.sceneSettings.preset !== "print"
    readonly property bool sceneFallback: card.worldShown && (world.status === Loader.Error || !!world.item?.fallback)
    readonly property bool posterOnly: !!card.portableScene && !card.worldShown
        && !card.portableScene.loopMs && !card.portableScene.parallax
    readonly property real sceneTime: card.liveHost && (card.capturing || !card.live)
        ? (card.capturing ? card.captureAt : card.liveHost.time) * 6 / Math.max(1, card.liveHost.loop) : -1
    readonly property bool scenePlaying: !card.scenePaused && !card.reverse && !Lithic.reduceMotion
        && (card.live || !!(card.liveHost && card.liveHost.playing))
    // Keep the world and lens on the same clock. A paused binder still
    // displays the exact phase and highlight at which playback stopped.
    readonly property real sceneClock: card.sceneTime >= 0 ? card.sceneTime
        : !Lithic.reduceMotion && (card.portableScene || card.scenePlaying) ? card.elapsed % 6 : 0
    property vector2d heldTilt: Qt.vector2d(0, 0)
    readonly property vector2d sceneTilt: card.scenePaused && !Lithic.reduceMotion ? card.heldTilt : card.tilt
    onScenePausedChanged: if (card.scenePaused) card.heldTilt = card.foil
    // The reviewed Classic pack carries a raster background. No scene code enters the gate.
    readonly property Item reviewBackdrop: card.worldShown && world.item && world.item.ready
        ? (card.publicArtwork ? world.item : sceneClip) : null
    readonly property Item publicComposite: !card.videoCover && !card.ownFace && card.liveDesign && card.sticker ? composite : null
    readonly property var meshPoints: world.item ? world.item.defaultMesh : []
    signal meshEdited(var points)
    Connections {
        target: world.item
        function onMeshEdited(points) { card.meshEdited(points); }
    }
    readonly property Item publicArtwork: card.worldShown && card.liveDesign
        && (card.liveDesign.background || card.liveDesign.art.length || card.liveDesign.frame || card.designEffects.length) ? artwork : null
    // Print-only editions have no world loader. Start both kinds once their
    // poster and optional environment are ready, after the settings bindings.
    readonly property string entranceEdition: card.portableScene && card.captureReady
        && (!card.worldShown || world.item?.ready) && !Lithic.reduceMotion
        ? card.traded.id + "/" + card.traded.printRev : ""
    property real entranceScale: 1
    onEntranceEditionChanged: {
        arrive.stop();
        entranceScale = 1;
        if (entranceEdition)
            Qt.callLater(card.enterEdition);
    }
    function enterEdition() {
        if (entranceEdition)
            card.replayScene();
    }
    function replayScene() {
        if (Lithic.reduceMotion)
            return;
        // Restart the creature's loop in place, keeping the viewer's angle.
        if (world.item?.orbitOnly && card.sceneTime < 0 && motionClock.running)
            motionClock.restart();
        if (card.sceneSettings.reveal === "none")
            return;
        if (world.item && world.item.replay)
            world.item.replay();
        if (card.sceneSettings.reveal === "turn" || !world.item)
            arrive.restart();
    }
    NumberAnimation {
        id: arrive
        target: card
        property: "entranceScale"
        paused: running && !card.scenePlaying
        from: card.sceneSettings.reveal === "turn" ? 0.78 : 1.15
        to: 1
        duration: Lithic.duration(900)
        easing.type: Easing.OutCubic
    }
    readonly property Item stickerItem: stickerLoader.item
    readonly property Item badgePinItem: pinLoader.item
    property bool editingPin: false
    property bool previewPin: false
    property bool forceFrontCode: false
    // A screen capture of a preview or a traded scene must not double as a legacy card.
    property bool exportLegacySticker: false
    // Signed image exports stamp the same matrix on every frame in the encoder.
    property bool omitExportSticker: false
    readonly property bool placeFront: card.forceFrontCode && !!card.sticker && (card.sticker.back || card.sticker.hidden)
    readonly property real stampX: card.placeFront ? .965 : card.sticker?.x || 0
    readonly property real stampY: card.placeFront ? .975 : card.sticker?.y || 0
    property bool flipped: false
    function flip() {
        if (card.sticker)
            card.flipped = !card.flipped;
    }
    // Turn the paper edge-on before swapping sides. A capture always
    // leaves the editor's preview state alone and draws the front.
    property real turn: card.flipped && !!card.sticker && !card.forceFrontCode ? 1 : 0
    readonly property bool reverse: card.turn >= .5
    Behavior on turn {
        enabled: !Lithic.reduceMotion && (!card.capturing || card.editingPin)
        NumberAnimation { duration: Lithic.duration(390); easing.type: Easing.InOutCubic }
    }
    transform: Rotation {
        origin.x: card.width / 2
        origin.y: card.height / 2
        axis { x: 0; y: 1; z: 0 }
        angle: (card.reverse ? card.turn - 1 : card.turn) * 180
    }
    property bool showPrint: !!card.traded && !card.traded.signed
    readonly property bool sharedPrint: card.showPrint && !!card.traded && /^[0-9a-f]{12}$/.test(card.traded.printRev || "")
        && /^[0-9a-f]{16}$/.test(card.traded.id) && card.cardsStoreRoot.charAt(0) === "/"
    // the reader's own QML drawing the whole face; until it loads, or if it cannot, Ryoku's stands
    readonly property bool ownFace: ownFaceLoader.status === Loader.Ready
    readonly property string faceProblem: ownFaceLoader.status === Loader.Error ? Qt.createComponent(ownFaceLoader.source).errorString().trim().replace(/file:\/\/\S*\//g, "") : ""
    readonly property bool liveEmblem: !!(card.liveDesign && card.liveDesign.emblem)
    readonly property var designSpec: card.liveSpec || (card.design ? card.design.spec || card.design : null)
    readonly property var cardSpec: card.designSpec && card.designSpec.card ? card.designSpec.card : null
    readonly property var palette: card.cardSpec ? card.cardSpec.palette : null
    readonly property color ink: card.palette ? card.palette.ink : Lithic.fg
    readonly property color mutedInk: card.palette ? Lithic.mix(card.palette.plate, card.palette.ink, 0.72) : Lithic.fg2
    readonly property color quietInk: card.palette ? Lithic.mix(card.palette.plate, card.palette.ink, 0.58) : Lithic.fg3
    readonly property color accent: card.palette ? card.palette.accent : Lithic.sel
    readonly property color plate: card.palette ? card.palette.plate : Lithic.stone1
    readonly property bool moving: card.live && card.visible && !Lithic.reduceMotion
    // a card style is one badge holder's own look: "stand" draws it as a Stand card
    // (styles/StandCard.qml). Your card wears it only while your badge's login owns it; a friend's
    // only from their verified live record, which the binder vouches for the same way
    readonly property string style: card.liveDesign || card.sharedPrint ? "classic"
        : card.traded ? (card.badgeVerified && card.traded.style === "stand" ? "stand" : "classic")
        : (Badge.ownStyles.indexOf("stand") >= 0 && card.f("style", "classic") === "stand" ? "stand" : "classic")
    readonly property bool classic: card.style === "classic"
    // the classic face's own motion; under another style it stays still and unseen
    readonly property bool classicMoving: card.classic && card.moving
    // seconds into a shared moving card's loop, or -1. Share draws the card frame by frame at
    // these moments, the effects on their clock and the layers on the frame shown then, with
    // `foil` tilting it; at 0 with no tilt a frame is the still card
    property real captureAt: -1
    readonly property bool capturing: card.classic && card.captureAt >= 0
    readonly property vector2d tilt: card.classicMoving || card.capturing ? card.foil : Qt.vector2d(0, 0)
    readonly property bool selectionReady: !!card.traded || !!card.liveDesign || !!card.design || Badge.loaded
    readonly property bool imagesReady: card.selectionReady && (!card.videoCover || videoFrame.status === Image.Ready) && (!card.liveHost || card.liveHost.ready)
        && ownFaceLoader.status !== Loader.Loading && (card.classic
        ? background.ready && artLayers.ready && frameOverlay.ready && (card.cardSpec || cardFigure.ready) && (!card.badge || badgeSeal.ready)
        : !!standFace.item && standFace.item.ready)
    // something on the card moves, so Share sends it moving
    readonly property bool animates: card.classic && (card.secret || card.designEffects.length > 0 || artLayers.moves || (!!card.liveHost && card.liveHost.moves)
        || background.moves || frameOverlay.moves || (!card.cardSpec && cardFigure.sharesMotion))
    readonly property bool captureReady: card.sharedPrint ? printImage.status === Image.Ready : card.imagesReady && (!card.worldShown || (!!world.item && world.item.ready)) && (!!card.cardSpec || cardFigure.motionReady)
    // Keep decoding while transparent; hiding the item would stop its motion.
    // Never flash the default face or a partly loaded set of animated layers.
    opacity: card.captureReady
        || (card.selectionReady && !card.traded && !card.cardSpec && CardMedia.error !== "") ? 1 : 0
    readonly property var designEffects: card.cardSpec ? card.cardSpec.effects || [] : []
    readonly property real glitchStrength: {
        for (var i = 0; i < card.designEffects.length; ++i)
            if (card.designEffects[i].id === "glitch") return card.designEffects[i].strength;
        return 0;
    }
    readonly property real glitchSpeed: {
        for (var i = 0; i < card.designEffects.length; ++i)
            if (card.designEffects[i].id === "glitch") return card.designEffects[i].speed;
        return 0;
    }
    readonly property var hw: card.traded ? card.traded.hw : null
    // Only CardShare's offscreen card gets an edition code. Home and sync
    // keep the ordinary identity even while a linked GIF is being drawn.
    property var exportCode: null
    readonly property var code: card.traded ? { x: 40, ys: [550, 608, 666], pitch: 4, tick: 2, unit: 2.5, levels: card.sharedPrint && card.traded.sceneLevels ? card.traded.sceneLevels : card.traded.levels } : card.exportCode || CardCode.code
    // a tier to show instead of the machine's own (About's rarity ladder previews them), or -1
    property int showLevel: -1
    // the figure, for whoever lets the reader drag it to frame it
    readonly property Item figure: standFace.item ? standFace.item.figure : cardFigure
    readonly property bool secret: card.level >= 7
    readonly property bool master: card.level === 8
    // One clock drives all live effects. Still renders always read phase zero.
    property real elapsed: 0
    readonly property real clock: card.capturing ? card.captureAt : card.classicMoving ? card.elapsed : 0
    NumberAnimation on elapsed {
        id: motionClock
        from: 0
        to: 3600
        duration: 3600000
        loops: Animation.Infinite
        running: (!!card.portableScene && !Lithic.reduceMotion)
            || (card.classicMoving && (card.secret || card.sceneActive || card.designEffects.length > 0 || !!liveWear.item))
        paused: running && (card.scenePaused || (!!card.portableScene && !card.scenePlaying))
    }
    readonly property real shimmerSeed: Math.random() * 100
    readonly property real sweepAt: card.classicMoving || card.capturing ? Shimmer.at(card.clock, card.shimmerSeed, card.capturing) : -1

    // the card prints the machine's whole read-out (cores, display, packages), which Settings
    // reads only when something asks for it
    Component.onCompleted: {
        if (!card.traded && !SysInfo.loaded && !SysInfo.loading)
            SysInfo.load();
    }

    width: card.designWidth
    height: card.designHeight

    function f(path, def) { return ProfileStore.get(path, def); }
    // where Card Studio's plane `name` (a picture of this aspect) is drawn on this card, in card
    // units: background and frame cover their boxes, art planes sit in the window at their
    // depth, the emblem in the seal's centre
    function livePlaneRect(name, aspect, depth) {
        if (card.sticker && name !== "emblem")
            return name.indexOf("art") === 0 ? freeArt.planeRect(aspect, depth) : Qt.rect(0, 0, card.width, card.height);
        if (name === "emblem" && card.badgePinItem)
            return card.badgePinItem.centreOn(card);
        if (name === "emblem")
            return badgeSeal.mapToItem(card, Qt.rect(badgeSeal.size * 0.365, badgeSeal.size * 0.365, badgeSeal.size * 0.27, badgeSeal.size * 0.27));
        var box = name === "background" ? liveBackground : name === "frame" ? liveFrame : null;
        return box ? box.mapToItem(card, box.rectFor(aspect)) : artLayers.mapToItem(card, artLayers.planeRect(aspect, depth));
    }
    // the box that clips plane `name` on this card, in card units
    function livePlaneBox(name) {
        if (card.sticker && name !== "emblem")
            return Qt.rect(0, 0, card.width, card.height);
        if (name === "emblem")
            return card.livePlaneRect(name, 1, 0);
        var box = name === "background" ? liveBackground : name === "frame" ? liveFrame : artLayers;
        return box.mapToItem(card, Qt.rect(0, 0, box.width, box.height));
    }
    function known(v) { return v !== undefined && v !== null && String(v).length > 0 && String(v) !== "-"; }
    function num(re, s) { var m = re.exec(String(s || "")); return m ? parseInt(m[1]) : 0; }

    readonly property string name: card.traded ? card.traded.name : card.f("text.name", SysInfo.sysUser)
    readonly property string stockTagline: I18n.tr("For the sake of power and beauty.")
    readonly property bool designTagline: !!(card.cardSpec && card.cardSpec.words && card.cardSpec.words.tagline !== undefined)
    // a friend's card reads its words from the binder: the badge holder's own motto from their
    // record, else the card code's line, else Ryoku's, never an empty box
    readonly property string tradedTagline: card.traded ? String(card.traded.tagline || "").trim() : ""
    readonly property string tagline: card.designTagline ? card.cardSpec.words.tagline
        : card.traded ? (card.tradedTagline !== "" ? card.tradedTagline : card.stockTagline) : card.f("text.tagline", card.stockTagline)
    readonly property bool stockWords: !card.designTagline && card.tagline === card.stockTagline
    readonly property int threads: card.hw ? card.hw.threads : card.num(/(\d+)\s*T/, SysInfo.sysCpuCores) || card.num(/(\d+)/, SysInfo.sysCpuCores)
    readonly property int ramGb: card.hw ? card.hw.ramGb : card.num(/\/\s*(\d+)/, SysInfo.sysRam) || Math.round(SysInfo.memoryKb / 1048576)
    readonly property int refresh: card.hw ? card.hw.refresh : card.num(/(\d+)/, SysInfo.sysRefresh)
    readonly property bool discrete: card.hw ? Rarity.discrete(card.hw.gpuClass, card.hw.gpu)
        : Rarity.discrete(CardCode.graphicsClass, CardCode.strongestGpu)
    readonly property int screenWidth: card.hw ? card.hw.width : card.num(/^(\d+)/, SysInfo.sysResolution)
    readonly property var rarity: Rarity.of(card.hw || { threads: card.threads, cpu: SysInfo.sysCpu,
                                              ramGb: card.ramGb, gpus: [SysInfo.sysGpu, SysInfo.sysGpu2],
                                              displays: CardCode.displays, refresh: card.refresh, width: card.screenWidth })
    readonly property int level: card.showLevel >= 0 ? card.showLevel : card.rarity.level
    readonly property var tier: Rarity.tiers[card.level]
    // Derived only from established Lithic minerals, not arbitrary per-tier hex colours.
    // Rare inherits the original selection metal. Legendary inherits the original gold.
    // Holographic / Master reuse the existing prismatic shader.
    readonly property color tierMetal: card.level === 0 ? Lithic.mix(Lithic.ground, Lithic.fg, 0.55)
        : card.level === 1 ? Lithic.mix(Lithic.fg, Lithic.jade, 0.40)
        : card.level === 2 ? Lithic.sel
        : card.level === 3 ? Lithic.mix(Lithic.sel, Lithic.gold, 0.22)
        : card.level === 4 ? Lithic.mix(Lithic.sel, Lithic.lapis, 0.55)
        : card.level === 5 ? Lithic.gold
        : card.level === 6 ? Lithic.jasper
        : card.level === 7 ? Lithic.mix(Lithic.lapis, Lithic.sel, 0.42)
        : Lithic.mix(Lithic.gold, Lithic.fg, 0.60)
    readonly property real windowFoil: [0, 0.14, 0.28, 0.40, 0.52, 0.66, 0.75, 0.86, 0.96][card.level]
    readonly property real faceFoil: [0, 0, 0.03, 0.06, 0.10, 0.14, 0.18, 0.23, 0.30][card.level]
    readonly property color rim: card.palette ? card.palette.rim : card.tierMetal
    readonly property color shine: card.palette ? card.palette.accent : card.level >= 2 ? card.tierMetal : Lithic.fg
    readonly property int power: Rarity.power(card.threads, card.ramGb, card.discrete)
    readonly property string serial: {
        var id = String(card.traded ? card.traded.id : Badge.status.cardId || (CardCode.code ? CardCode.code.cardId : "") || "");
        return /^[0-9a-f]{16}$/.test(id) ? id.slice(0, 6) : "";
    }
    readonly property var hero: card.traded ? card.traded.hero : card.f("hero", ({}))
    readonly property string heroKind: card.hero.kind || "default"
    readonly property string illustrator: card.heroKind === "default" ? I18n.tr("Caracalla Farnese, Naples. Photo Marie-Lan Nguyen, CC BY 2.5")
        : card.heroKind === "custom" ? I18n.tr("Figure by %1").replace("%1", card.name)
        : I18n.tr("Figure from Ryoku's gallery")
    readonly property string typeLine: (card.hw ? [card.hw.distro, card.hw.wm, card.hw.gpu]
        : [SysInfo.sysDistro !== "Linux" ? SysInfo.sysDistro : "", SysInfo.sysWM, card.known(SysInfo.sysGpu) ? SysInfo.sysGpu : ""])
        .filter(s => card.known(s)).join("  ·  ")
    readonly property var moves: (card.hw ? [
        { glyph: "memory", name: I18n.tr("Processor"), detail: I18n.tr("%1 threads").replace("%1", card.threads), value: card.threads, unit: I18n.tr("threads") },
        { glyph: "monitor", name: I18n.tr("Display"), detail: I18n.tr("%1 px wide").replace("%1", card.screenWidth), value: card.refresh, unit: "Hz" },
        { glyph: "developer_board", name: I18n.tr("Memory"), detail: card.ramGb + " GB", value: card.ramGb, unit: "GB" }
    ] : [
        { glyph: "memory", name: I18n.tr("Processor"), detail: SysInfo.sysCpu, value: card.threads, unit: I18n.tr("threads") },
        { glyph: "monitor", name: I18n.tr("Display"), detail: SysInfo.sysResolution, value: card.refresh, unit: "Hz" },
        { glyph: "developer_board", name: I18n.tr("Memory"), detail: SysInfo.sysRam, value: card.ramGb, unit: "GB" }
    ]).filter(m => m.value > 0)
    readonly property var traits: card.traded ? [
        { name: I18n.tr("From"), value: card.name },
        { name: I18n.tr("Added"), value: Qt.formatDate(new Date(card.traded.added), "yyyy-MM-dd") },
        { name: I18n.tr("Rarity points"), value: String(card.rarity.points) }
    ] : [
        { name: I18n.tr("Up for"), value: SysInfo.sysUptime },
        { name: I18n.tr("Packages"), value: SysInfo.sysPackages },
        { name: I18n.tr("Kernel"), value: String(SysInfo.sysKernel).replace(/-.*/, "") }
    ]
    readonly property string release: card.traded ? "" : Updates.currentName || Updates.currentVersion || "Ryoku"

    // what this machine wears from Card Studio (studio/editor/LiveWear.qml). Loaded by URL, so a
    // card drawn where there is no studio never needs it
    Loader {
        id: liveWear
        active: card.wearsLive && !card.traded && !!Badge.live && !Badge.preview
        source: liveWear.active ? Qt.resolvedUrl("../../studio/editor/LiveWear.qml") : ""
        onLoaded: {
            liveWear.item.folder = Qt.binding(() => Badge.live ? Badge.live.dir : "");
            liveWear.item.time = Qt.binding(() => card.clock % Math.max(1, liveWear.item?.loop || 1));
            liveWear.item.playing = Qt.binding(() => card.classicMoving);
        }
    }

    // the classic card: its border, face, figure window, parts and flavour text
    Item {
        id: classicFace
        anchors.fill: parent
        visible: card.classic && !card.ownFace && !card.sticker && !card.sharedPrint

        // the card's border and its face. A Secret rare's border is cut like a diamond
        CutRect {
            anchors.fill: parent
            cut: 22
            fill: card.rim
        }
        CutRect {
            visible: card.master && !card.cardSpec
            anchors.fill: parent
            anchors.margins: 6
            cut: 18
            fill: "transparent"
            strokeWidth: 2
            strokeColor: Lithic.mix(Lithic.gold, Lithic.fg, 0.65)
        }
        ShaderEffect {
            visible: card.secret && !card.cardSpec
            anchors.fill: parent
            property color c1: Lithic.jasper
            property color c2: Lithic.gold
            property color c3: Lithic.jade
            property color c4: Lithic.lapis
            property color c5: Lithic.sel
            property vector2d size: Qt.vector2d(width, height)
            property vector2d shift: card.tilt
            property real time: card.clock
            property real cut: 22
            property real facet: 9
            fragmentShader: Qt.resolvedUrl("../../shaders/diamond.frag.qsb")
        }
        DesignEffects {
            anchors.fill: parent
            effects: card.designEffects
            borderOnly: true
            accent: card.accent
            ink: card.ink
            time: card.clock
            tilt: card.tilt
            looped: card.capturing
        }
        CutRect {
            id: face
            anchors.fill: parent
            // a Secret rare's diamond border is set wider, so the stone shows
            anchors.margins: card.secret ? 20 : 14
            cut: 14
            fill: card.plate
            // from Holo rare the face is edged in gold
            strokeWidth: card.level >= 3 ? 2 : 1
            strokeColor: card.palette ? card.accent : card.level >= 3 ? card.tierMetal : Lithic.alpha(Lithic.fg, 0.2)
            clip: true

            DesignImage {
                id: background
                anchors.fill: parent
                source: card.cardSpec && card.cardSpec.background ? "file://" + card.cardSpec.background : ""
                live: card.classicMoving
                at: card.capturing ? card.captureAt : -1
            }
            LivePlane {
                id: liveBackground
                anchors.fill: parent
                plane: card.liveDesign ? card.liveDesign.background || null : null
            }
            // the face's own foil, from Rare up; a Secret rare's is every mineral, etched
            ShaderEffect {
                visible: card.faceFoil > 0 && !card.cardSpec
                anchors.fill: parent
                property color c1: card.secret ? Lithic.jasper : card.tierMetal
                property color c2: Lithic.gold
                property color c3: card.secret ? Lithic.jade : card.tierMetal
                property color c4: card.secret ? Lithic.lapis : Lithic.jade
                property vector2d size: Qt.vector2d(width, height)
                property vector2d shift: card.tilt
                property real strength: card.secret ? 0.42 : card.faceFoil
                property real cut: 14
                property real etch: card.secret ? 1 : 0
                fragmentShader: Qt.resolvedUrl("../../shaders/foil.frag.qsb")
            }
        }
        // Frame art stays below Ryoku's locked lanes, never over the code or labels.
        DesignImage {
            id: frameOverlay
            anchors.fill: parent
            source: card.cardSpec && card.cardSpec.frame ? "file://" + card.cardSpec.frame : ""
            live: card.classicMoving
            at: card.capturing ? card.captureAt : -1
        }
        LivePlane {
            id: liveFrame
            anchors.fill: parent
            plane: card.liveDesign ? card.liveDesign.frame || null : null
        }
        CutRect {
            visible: !!card.cardSpec
            x: 28; y: 22; width: card.width - 56; height: 74
            cut: 8
            fill: card.plate
        }
        CutRect {
            visible: !!card.cardSpec
            x: 28; y: 530; width: card.width - 56; height: 332
            cut: 8
            fill: card.plate
        }

        // the head: its stage, its name, its power
        Label {
            // drawn as outlines, so it stays sharp at any scale the card is shown or saved at
            renderType: Text.QtRendering
            x: 34
            y: 26
            text: I18n.tr("Ryoku machine") + "  ·  " + I18n.tr(card.tier.name) + (UiPreferences.showJapaneseGloss ? "  ·  力の機械" : "")
            typeRole: "monoSm"
            font.pixelSize: 12
            font.letterSpacing: 1.6
            font.capitalization: Font.AllUppercase
            ink: card.mutedInk
        }
        Label {
            renderType: Text.QtRendering
            id: nameLabel
            x: 32
            y: 42
            width: 400
            text: card.name
            ink: card.ink
            typeRole: "name"
            font.pixelSize: 42
            lineHeight: 50
            elide: Text.ElideRight
        }
        Label {
            renderType: Text.QtRendering
            id: powerLabel
            anchors.right: parent.right
            anchors.rightMargin: 34
            y: 40
            text: String(card.power)
            typeRole: "name"
            font.pixelSize: 44
            font.weight: Font.Black
            ink: card.shine
        }
        Label {
            renderType: Text.QtRendering
            anchors.right: powerLabel.left
            anchors.rightMargin: 6
            anchors.baseline: powerLabel.baseline
            text: "力"
            typeRole: "title"
            font.pixelSize: 22
            ink: card.accent
        }
        // a Secret rare's name is gilded too
        Binding {
            target: nameLabel
            property: "ink"
            value: card.shine
            when: card.secret && !card.cardSpec
        }

        // the figure in its holo window
        CutRect {
            id: window
            x: 30
            y: 104
            width: card.width - 60
            height: 400
            cut: 8
            fill: card.palette ? card.plate : Lithic.ground
            strokeWidth: 3
            strokeColor: card.palette ? card.rim : card.level >= 3 ? card.tierMetal : Lithic.mix(card.rim, Lithic.fg, 0.35)
            clip: true

            ShaderEffect {
                visible: card.windowFoil > 0 && !card.cardSpec
                anchors.fill: parent
                anchors.margins: 3
                property color c1: card.secret ? Lithic.jasper : card.tierMetal
                property color c2: Lithic.gold
                property color c3: card.secret ? Lithic.jade : card.tierMetal
                property color c4: card.secret ? Lithic.lapis : Lithic.jade
                property vector2d size: Qt.vector2d(width, height)
                property vector2d shift: card.tilt
                property real strength: card.windowFoil
                property real cut: 6
                property real etch: card.secret ? 0.6 : 0
                fragmentShader: Qt.resolvedUrl("../../shaders/foil.frag.qsb")
            }
            Text {
                textFormat: Text.PlainText
                visible: !card.cardSpec
                renderType: Text.QtRendering
                anchors.horizontalCenter: parent.horizontalCenter
                y: 24
                text: card.cardSpec && card.cardSpec.words && card.cardSpec.words.epithet !== undefined ? card.cardSpec.words.epithet : card.traded ? card.traded.epithet : String(card.f("text.epithets", []).length > 0 ? card.f("text.epithets", [])[0] : "Ryoku")
                color: Lithic.alpha(card.ink, 0.1)
                font.family: Lithic.font.sans
                font.weight: Font.Black
                font.capitalization: Font.AllUppercase
                font.pixelSize: 120
            }
            CardFigure {
                id: cardFigure
                override: card.traded ? card.traded.hero : null
                visible: !card.cardSpec
                cardsStoreRoot: card.cardsStoreRoot
                tradedId: card.traded ? String(card.traded.id || "") : ""
                recordPicture: card.recordPicture
                live: card.classicMoving
                at: card.capturing ? card.captureAt : -1
                readonly property real aspect: card.heroKind === "default" ? stockAspect : 900 / 1157
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.bottom: parent.bottom
                // your own picture fills the window, as a photo card's art does; a figure stands
                // in it, and from Ultra rare fills it, a full art
                readonly property bool fills: card.heroKind === "custom"
                height: fills ? parent.height - 6 : card.level >= 5 ? parent.height + 20 : parent.height - 18
                width: fills ? parent.width - 6 : Math.round(height * aspect)
                soft: true
                ink: Lithic.dark ? Lithic.fg : Lithic.stone4
            }
            ArtLayers {
                id: artLayers
                anchors.fill: parent
                anchors.margins: 3
                layers: card.cardSpec ? card.cardSpec.art || [] : []
                planes: card.liveDesign ? card.liveDesign.art || [] : []
                epithet: card.cardSpec && card.cardSpec.words ? card.cardSpec.words.epithet || "" : ""
                ink: card.ink
                live: card.classicMoving
                at: card.capturing ? card.captureAt : -1
                tilt: card.tilt
                time: card.clock * card.glitchSpeed
                glitch: card.glitchStrength
            }
            DesignEffects {
                anchors.fill: artLayers
                effects: card.designEffects
                glow: card.cardSpec ? card.cardSpec.glow || "" : ""
                accent: card.accent
                ink: card.ink
                time: card.clock
                tilt: card.tilt
                looped: card.capturing
            }
        }
        Emblem {
            id: badgeSeal
            visible: card.sealShown
            x: 502; y: 78
            size: 104
            role: card.badge ? card.badge.role : "tester"
            spec: card.designSpec ? card.designSpec.badge : null
            mark: card.liveEmblem ? card.liveDesign.emblem : null
            live: card.classicMoving
            layer.enabled: visible
            layer.effect: MultiEffect {
                shadowEnabled: true
                shadowColor: Lithic.ground
                shadowOpacity: 0.8
                shadowBlur: 0.55
                shadowVerticalOffset: 5
            }
        }
        // the type line and who made the figure, under the window as a card prints them
        CutRect {
            x: 54
            y: window.y + window.height - 6
            width: card.width - 108
            height: 30
            cut: 6
            fill: card.palette ? card.plate : Lithic.mix(Lithic.ground, Lithic.gold, 0.22)
            strokeWidth: 1
            strokeColor: card.palette ? Lithic.alpha(card.accent, 0.5) : Lithic.alpha(Lithic.fg, 0.25)
            Label {
                renderType: Text.QtRendering
                anchors.centerIn: parent
                width: parent.width - 24
                horizontalAlignment: Text.AlignHCenter
                text: "No. " + card.serial + "    " + card.typeLine
                typeRole: "monoSm"
                font.pixelSize: 11
                ink: card.ink
                elide: Text.ElideRight
            }
        }
        Label {
            renderType: Text.QtRendering
            x: 40
            y: window.y + window.height + 30
            width: card.width - 80
            horizontalAlignment: Text.AlignRight
            text: card.cardSpec ? I18n.tr("Design · %1").replace("%1", card.designSpec.name) : "Illus. " + card.illustrator
            typeRole: "monoSm"
            font.pixelSize: 9
            ink: card.quietInk
            elide: Text.ElideRight
        }

        // the moves: each part, what it is, and its number
        // each move stands in the band under its ruler, clear of the tallest tick
        Item {
            id: moveList
            x: 40
            width: card.width - 80
            readonly property var bands: card.code ? card.code.ys : [550, 608, 666]

            Repeater {
                model: card.moves
                delegate: Item {
                    required property var modelData
                    required property int index
                    y: moveList.bands[Math.min(index, moveList.bands.length - 1)] + 12
                    width: moveList.width
                    height: 44
                    CutRect {
                        x: 0
                        anchors.verticalCenter: parent.verticalCenter
                        width: 30
                        height: 30
                        cut: 6
                        fill: Lithic.alpha(card.accent, 0.18)
                        Glyph {
                            renderType: Text.QtRendering
                            anchors.centerIn: parent
                            name: modelData.glyph
                            size: 18
                            ink: card.accent
                        }
                    }
                    Column {
                        x: 44
                        anchors.verticalCenter: parent.verticalCenter
                        width: parent.width - 44 - 120
                        Label {
                            renderType: Text.QtRendering
                            text: modelData.name
                            ink: card.ink
                            typeRole: "label"
                            font.pixelSize: 19
                            font.weight: Font.Bold
                        }
                        Label {
                            renderType: Text.QtRendering
                            width: parent.width
                            text: modelData.detail
                            typeRole: "detail"
                            font.pixelSize: 13
                            ink: card.mutedInk
                            elide: Text.ElideRight
                        }
                    }
                    Label {
                        renderType: Text.QtRendering
                        id: amount
                        anchors.right: unit.left
                        anchors.rightMargin: 4
                        anchors.verticalCenter: parent.verticalCenter
                        text: String(modelData.value)
                        typeRole: "name"
                        font.pixelSize: 30
                        font.weight: Font.Black
                        ink: card.shine
                    }
                    Label {
                        renderType: Text.QtRendering
                        id: unit
                        anchors.right: parent.right
                        anchors.baseline: amount.baseline
                        text: modelData.unit
                        typeRole: "monoSm"
                        font.pixelSize: 11
                        ink: card.mutedInk
                    }
                }
            }
        }

        // its traits, as a card's weakness, resistance and retreat
        Row {
            x: 40
            y: 734
            width: card.width - 80
            Repeater {
                model: card.traits
                delegate: Column {
                    required property var modelData
                    width: (card.width - 80) / 3
                    spacing: 2
                    Label {
                        renderType: Text.QtRendering
                        text: modelData.name
                        typeRole: "monoSm"
                        font.pixelSize: 10
                        font.letterSpacing: 1.2
                        font.capitalization: Font.AllUppercase
                        ink: card.quietInk
                    }
                    Label {
                        renderType: Text.QtRendering
                        width: parent.width - 8
                        text: card.known(modelData.value) ? modelData.value : "-"
                        ink: card.ink
                        typeRole: "mono"
                        font.pixelSize: 13
                        elide: Text.ElideRight
                    }
                }
            }
        }

        // the flavour text: the reader's line, and its gloss
        CutRect {
            x: 40
            y: 780
            width: card.width - 80
            height: 46
            cut: 6
            fill: card.palette ? card.plate : "transparent"
            strokeWidth: 1
            strokeColor: Lithic.alpha(card.palette ? card.accent : Lithic.gold, 0.6)
            Label {
                renderType: Text.QtRendering
                anchors.left: parent.left
                anchors.leftMargin: 14
                anchors.right: gloss.visible ? gloss.left : parent.right
                anchors.rightMargin: 10
                anchors.verticalCenter: parent.verticalCenter
                text: card.tagline
                typeRole: "proof"
                font.pixelSize: 14
                font.italic: true
                ink: card.mutedInk
                elide: Text.ElideRight
            }
            Label {
                renderType: Text.QtRendering
                id: gloss
                visible: card.stockWords && UiPreferences.showJapaneseGloss
                anchors.right: parent.right
                anchors.rightMargin: 14
                anchors.verticalCenter: parent.verticalCenter
                text: "力と美のために"
                typeRole: "caption"
                font.pixelSize: 12
                ink: card.quietInk
            }
        }

        // the set's mark, its release and the card's rarity
        Row {
            x: 40
            y: 838
            spacing: 8
            RyokuMark {
                anchors.verticalCenter: parent.verticalCenter
                width: 16
                height: 14
                ink: card.mutedInk
                accent: card.accent
            }
            Label {
                renderType: Text.QtRendering
                anchors.verticalCenter: parent.verticalCenter
                text: card.traded ? I18n.tr("TRADED · from %1").replace("%1", card.name) : card.release + "  ·  " + card.serial
                width: 255
                elide: Text.ElideRight
                typeRole: "monoSm"
                font.pixelSize: 10
                ink: card.mutedInk
            }
        }
        // its rarity, as a card prints it in its corner
        Row {
            anchors.right: parent.right
            anchors.rightMargin: 40
            y: 836
            spacing: 8
            Label {
                renderType: Text.QtRendering
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr(card.tier.name).toUpperCase() + "  ·  " + I18n.tr("%1 pts").replace("%1", card.rarity.points)
                typeRole: "monoSm"
                font.pixelSize: 10
                font.letterSpacing: 1.2
                ink: card.palette ? card.accent : card.level >= 3 ? card.tierMetal : Lithic.fg2
            }
            Label {
                renderType: Text.QtRendering
                anchors.verticalCenter: parent.verticalCenter
                text: card.tier.mark
                typeRole: "label"
                font.pixelSize: 15
                ink: card.palette ? card.accent : card.level >= 2 ? card.tierMetal : Lithic.fg2
                property real beat: 1
                scale: card.classicMoving ? beat : 1
                // a Secret rare's stars beat while it is live
                SequentialAnimation on beat {
                    running: card.secret && card.classicMoving
                    loops: Animation.Infinite
                    NumberAnimation { to: 1.25; duration: 260; easing.type: Easing.OutCubic }
                    NumberAnimation { to: 1; duration: 520; easing.type: Easing.InOutSine }
                    PauseAnimation { duration: 1400 }
                }
            }
        }

        // from Ultra rare up, sparkles over the figure; they twinkle while the card is live. A
        // Secret rare has twice as many, and they drift up and turn
        Repeater {
            model: card.cardSpec || card.level < 4 ? []
                : [[0.12, 0.2, 18], [0.86, 0.14, 24], [0.78, 0.52, 14], [0.18, 0.62, 20], [0.52, 0.08, 12], [0.92, 0.78, 16]]
                  .concat(card.secret ? [[0.3, 0.4, 10], [0.66, 0.3, 16], [0.08, 0.86, 12], [0.44, 0.7, 14], [0.62, 0.9, 10], [0.96, 0.4, 12]] : [])
            delegate: Text {
                id: spark
                required property var modelData
                required property int index
                readonly property real rise: card.secret ? ((card.clock * 0.05 + spark.index * 0.137) % 1) : 0
                x: window.x + window.width * modelData[0] - width / 2 + (card.secret ? Math.sin(card.clock * 0.9 + spark.index) * 6 : 0)
                y: window.y + window.height * (card.secret ? (modelData[1] + 1 - spark.rise * 0.35) % 1 : modelData[1]) - height / 2
                rotation: card.secret ? card.clock * (spark.index % 2 ? 40 : -30) : 0
                text: "✦"
                font.pixelSize: modelData[2]
                color: card.secret ? [Lithic.gold, Lithic.fg, Lithic.jade, Lithic.lapis][spark.index % 4] : spark.index % 2 ? Lithic.gold : Lithic.fg
                property real glimmer: 0.85
                opacity: card.classicMoving ? glimmer : 0.85
                SequentialAnimation on glimmer {
                    running: card.classicMoving
                    loops: Animation.Infinite
                    PauseAnimation { duration: 400 * spark.index }
                    NumberAnimation { to: 0.15; duration: 700; easing.type: Easing.InOutSine }
                    NumberAnimation { to: 0.95; duration: 700; easing.type: Easing.InOutSine }
                    PauseAnimation { duration: 1200 }
                }
            }
        }

        // the light that crosses a Secret rare now and then, over everything on it
        ShaderEffect {
            visible: card.secret && !card.cardSpec && card.sweepAt > -0.5
            opacity: 0.45
            anchors.fill: parent
            property color tint: Lithic.gold
            property vector2d size: Qt.vector2d(width, height)
            property real pos: card.sweepAt
            property real cut: 22
            fragmentShader: Qt.resolvedUrl("../../shaders/sweep.frag.qsb")
        }
    }

    Item {
        id: sceneClip
        anchors.fill: parent
        visible: !!card.sticker && !card.ownFace
        clip: true
        Item {
            id: composite
            anchors.fill: parent
            scale: lens.applied ? 1 : card.entranceScale
            Rectangle {
                anchors.fill: parent
                color: card.plate
            }
            Loader {
                id: world
                anchors.fill: parent
                active: card.worldShown
                source: active ? Qt.resolvedUrl("scenes/SceneView.qml") : ""
                Binding { target: world.item; property: "settings"; value: card.sceneSettings; when: !!world.item }
                Binding { target: world.item; property: "playing"; value: card.scenePlaying; when: !!world.item }
                Binding { target: world.item; property: "interactive"; value: !card.reverse && !card.scenePaused && card.sceneInteractive; when: !!world.item }
                Binding { target: world.item; property: "time"; value: card.sceneClock; when: !!world.item }
                Binding { target: world.item; property: "reducedMotion"; value: Lithic.reduceMotion; when: !!world.item }
            }
            Loader {
                id: vector
                anchors.fill: parent
                active: !!card.portableScene?.builtin
                sourceComponent: VectorLoop {
                    kind: card.portableScene?.builtin || ""
                    playing: card.scenePlaying
                    loopMs: card.portableScene?.loopMs || 4000
                }
            }
            SceneOverlay {
                id: imported
                loopMs: card.portableScene ? card.portableScene.loopMs || 0 : 0
                playing: card.scenePlaying
                parallax: card.portableScene?.parallax || null
                tilt: card.sceneTilt
                anchors.fill: parent
                visible: !!card.portableScene && !vector.item?.ready
                source: !visible ? "" : !card.worldShown && !loopMs && !parallax ? printImage.source
                    : /^[0-9a-f]{12}$/.test(card.traded.sceneArtRev || "")
                    ? cardFigure.fileUrl(card.cardsStoreRoot + "/" + card.traded.id + ".scene.png") + "?v=" + card.traded.sceneArtRev : ""
                fillMode: Image.PreserveAspectFit
                mipmap: true
                scale: card.worldShown || parallax ? 1 : 1.012
                transform: Translate {
                    x: imported.parallax ? 0 : card.sceneTilt.x * (card.worldShown ? 7 : 3)
                    y: imported.parallax ? 0 : card.sceneTilt.y * (card.worldShown ? 5 : 3)
                }
            }
            // Portrait covers fill the print. Keep wide shots intact over
            // a soft wash sampled from the very same frame.
            Image {
                anchors.fill: parent
                source: videoFrame.fillMode === Image.PreserveAspectFit ? videoFrame.source : ""
                sourceSize: Qt.size(12, 12)
                fillMode: Image.PreserveAspectCrop
                smooth: true
                cache: false
                opacity: 0.46
            }
            Image {
                id: videoFrame
                anchors.fill: parent
                source: card.videoCover ? cardFigure.fileUrl(card.videoCover.poster) + "?v=" + card.videoCover.revision : ""
                readonly property real ratio: card.videoCover ? card.videoCover.width / card.videoCover.height : 0
                fillMode: ratio > 0.5 && ratio < 0.9 ? Image.PreserveAspectCrop : Image.PreserveAspectFit
                mipmap: true
                cache: false
            }
            Item {
                id: artwork
                anchors.fill: parent
                visible: !card.videoCover && !!card.liveDesign && sceneClip.visible
                LivePlane {
                    anchors.fill: parent
                    plane: artwork.visible ? card.liveDesign.background || null : null
                }
                ArtLayers {
                    id: freeArt
                    anchors.fill: parent
                    planes: artwork.visible ? card.liveDesign.art || [] : []
                    live: card.classicMoving
                    at: card.capturing ? card.captureAt : -1
                    tilt: card.tilt
                    time: card.clock * card.glitchSpeed
                    glitch: card.glitchStrength
                }
                LivePlane {
                    anchors.fill: parent
                    plane: artwork.visible ? card.liveDesign.frame || null : null
                }
                DesignEffects {
                    anchors.fill: parent
                    effects: artwork.visible ? card.designEffects : []
                    accent: card.accent
                    ink: card.ink
                    time: card.clock
                    tilt: card.tilt
                    looped: card.capturing
                }
            }
        }
        SceneLens {
            id: lens
            anchors.fill: parent
            scale: card.entranceScale
            input: composite
            settings: card.sceneSettings
            printed: card.posterOnly
            tilt: card.sceneTilt
            seconds: card.sceneClock
        }
    }

    // the face alone, for a render that wants it without the card's chrome
    readonly property Item faceItem: ownFaceLoader

    // a project's own QML in place of the face: only ever this machine's, from its own folder
    Loader {
        id: ownFaceLoader
        anchors.fill: parent
        active: !!card.liveDesign && !!card.liveDesign.face
        source: ownFaceLoader.active ? card.liveDesign.face : ""
        clip: true
    }
    Repeater {
        model: ["time", "loop", "playing", "colors", "planes", "card"]
        delegate: Item {
            required property string modelData
            readonly property var given: ({
                time: card.liveHost ? card.liveHost.time : 0, loop: card.liveHost ? card.liveHost.loop : 2,
                playing: card.liveHost ? card.liveHost.playing : false, colors: card.palette || ({}),
                planes: card.liveHost ? card.liveHost.planeItems : ({}), card: card
            })
            Binding {
                when: !!ownFaceLoader.item && modelData in ownFaceLoader.item
                target: ownFaceLoader.item
                property: modelData
                value: given[modelData]
            }
        }
    }

    // a badge holder's Stand card, drawn from this card's facts
    Loader {
        id: standFace
        active: !card.classic && !card.sharedPrint
        sourceComponent: StandCard {
            host: card
        }
    }

    Image {
        id: printImage
        anchors.fill: parent
        visible: card.sharedPrint && (!card.portableScene || world.status === Loader.Error || imported.status === Image.Error)
        fillMode: Image.PreserveAspectFit
        sourceSize: Qt.size(1260, 1760)
        source: card.sharedPrint ? cardFigure.fileUrl(card.cardsStoreRoot + "/" + card.traded.id + ".png") + "?v=" + card.traded.printRev : ""
    }
    // A signed online record for the same ID cannot vouch for a shared picture.
    readonly property var pinBadge: card.traded
        ? (card.printScene ? card.traded.scenePin || null : null) : card.badge
    readonly property var pinSettings: card.printScene?.sticker || card.sticker
    Loader {
        id: pinLoader
        active: !!card.pinSettings && !card.reverse && card.sealed
            && (!card.capturing || card.editingPin)
            && (!!card.pinBadge || (!card.traded && card.editingPin && card.previewPin))
        width: active ? Math.round(116 * (card.pinSettings.pinSize || 1)) : 0
        height: width
        readonly property var stamp: active && card.printScene && !card.sceneFocused
            ? PinLayout.posterCode(card.pinSettings, card.width, card.height)
            : stickerLoader.front ? stickerLoader : null
        readonly property var anchor: active
            ? PinLayout.position(card.pinSettings, width, card.width, card.height, stamp)
            : null
        x: anchor ? anchor.x : 0
        y: anchor ? anchor.y : 0
        sourceComponent: CardPin { host: card }
    }
    Loader {
        anchors.fill: parent
        active: card.reverse
        sourceComponent: CardReverse {
            host: card
            sticker: stickerLoader
        }
    }
    Loader {
        id: stickerLoader
        active: !!card.sticker && !card.omitExportSticker
        readonly property bool front: active && (card.forceFrontCode || (!card.sticker.back && !card.sticker.hidden))
        visible: active && (card.reverse || (front && !card.posterOnly))
        x: active ? Math.round((card.width - width) * card.stampX) : 0
        y: active ? Math.round((card.height - height) * card.stampY) : 0
        sourceComponent: CardSticker {
            host: card
            settings: card.sticker || ({})
        }
    }

    // the card's code: three tick rulers that rule off the parts of the card and carry its
    // design in their tick heights, so a picture of it that went through a chat app still
    // opens as a card (Singletons/CardCode.qml, backend/cardcode.go). Where they stand,
    // the card keeps clear. The window above stays where the code reads an own picture
    Repeater {
        model: !card.sharedPrint && !card.sticker && !card.omitExportSticker && card.code ? card.code.ys.length : 0
        delegate: Item {
            id: ruler
            required property int index
            readonly property var levels: card.code.levels[ruler.index]
            x: card.code.x
            y: card.code.ys[ruler.index]
            // The image code requires an uninterrupted, opaque contrast field.
            Rectangle {
                x: -4; y: -2
                width: card.width - 72; height: 14
                color: standFace.item ? standFace.item.paper : card.plate
            }
            Repeater {
                model: ruler.levels.length
                delegate: Rectangle {
                    required property int index
                    x: index * card.code.pitch
                    width: card.code.tick
                    height: (ruler.levels[index] + 1) * card.code.unit
                    color: standFace.item ? standFace.item.ink : card.palette ? card.ink : card.level >= 5 ? card.tierMetal : Lithic.fg2
                    // the share still is drawn at twice the display scale: at 133% a 2-unit tick
                    // spans 5.33 pixels, and snapped edges made some ticks 5 wide and some 6, so a
                    // wide tick read as the level above. Blended edges keep each tick's ink exact
                    antialiasing: true
                }
            }
        }
    }
}
