import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../studio/editor/Studio.js" as Studio
import ".."

// Copy and Save draw only the owner's card. Friends collect the picture in their binder.
Item {
    id: root

    required property var hub
    property string pageId: ""

    property string message: ""
    property string error: ""
    // copy, save, or a still for online sync
    property string job: ""
    property string last: ""
    property string renderPath: ""
    // the card goes out still even when it moves: some chats refuse GIFs
    property bool still: false
    property bool stickerOnly: false
    property bool frontCode: false
    property bool linked: false
    property bool signedImage: false
    // a Card Studio project to draw instead of what the card wears: its LiveDesign
    property var host: null
    property string videoRevision: ""
    // a GIF even of a card on which only the tilt moves
    property bool forceMoving: false
    // the tool's own words for what went wrong, for whoever reads them instead of `error`
    property string detail: ""
    // where the picture goes instead of the Pictures folder
    property string output: ""
    property string scratch: Quickshell.env("XDG_RUNTIME_DIR") || "/tmp"
    Binding {
        when: !!root.host && root.job !== ""
        target: CardCode
        property: "dressing"
        value: true
    }
    signal captured(string path)
    signal captureFailed(string reason)

    function releaseFrames() {
        settle.stop();
        depthReady.stop();
        root.depthCapture = null;
        if (root.host && root.framesDir !== "")
            root.host.time = 0;
        root.dropFrames();
        root.sceneCapture = null;
    }
    function cleanup() {
        ready.stop();
        root.releaseFrames();
        if (stillLoader.item)
            stillLoader.item.exportCode = null;
        if (root.renderPath !== "")
            Changes.run(["rm", "-f", "--", root.renderPath]);
        root.renderPath = "";
        stillLoader.active = false;
    }
    Component.onDestruction: root.cleanup()

    function fail(reason) {
        var syncing = root.job === "sync";
        root.error = reason;
        root.cleanup();
        // Home reads the result synchronously when the job clears.
        root.job = "";
        if (syncing)
            root.captureFailed(reason);
    }
    readonly property var cardAll: ({ store: "card", key: "*" })

    // drawn, so the still card can be grabbed, but out of sight
    width: 0
    height: 0
    clip: true

    function tilde(p) {
        var home = Quickshell.env("HOME") || "";
        return home.length > 1 && String(p).indexOf(home) === 0 ? "~" + String(p).slice(home.length) : String(p);
    }

    // the card is drawn once the machine's full read-out and the card's code are in
    function take(job, still, stickerOnly, linked) {
        if (root.job !== "")
            return;
        root.error = "";
        root.detail = "";
        root.message = "";
        root.last = job;
        root.signedImage = false;
        root.stickerOnly = job !== "sync" && stickerOnly === true;
        root.linked = linked === true && (job === "copy" || job === "save") && !root.stickerOnly;
        root.still = still === true || root.stickerOnly || job === "copyFile" || job === "portable";
        root.job = job;
        stillLoader.active = true;
        if (!SysInfo.loaded && !SysInfo.loading)
            SysInfo.load();
        if (CardCode.code === null)
            CardCode.refresh();
        ready.tries = 0;
        ready.restart();
    }
    Timer {
        id: ready
        property int tries: 0
        interval: 150
        repeat: true
        onTriggered: {
            var ok = !!stillLoader.item && stillLoader.item.captureReady && SysInfo.loaded && !SysInfo.loading && CardCode.ready;
            // SysInfo can take ten seconds. Media inspection and badge reads have longer deadlines.
            if (!ok && ++ready.tries < (CardMedia.busy || !Badge.loaded ? 310 : 100))
                return;
            ready.stop();
            if (!ok) {
                root.fail(I18n.tr("The card's picture or code could not be loaded. Update Ryoku, then try again."));
                return;
            }
            root.draw(root.job);
        }
    }
    Loader {
        id: stillLoader
        active: false
        sourceComponent: TradingCard {
            id: drawnCard
            // what is worn live stays on this machine: the published record never shows it
            wearsLive: root.job !== "sync" && !root.host
            Binding {
                when: !!root.host
                target: drawnCard
                property: "liveDesign"
                value: root.host ? root.host.design : null
            }
            design: root.job === "sync" ? Badge.design : Badge.ownDesign
            sealed: root.job !== "sync" && !drawnCard.sticker
            // The local encoder places one signed sticker on every chat frame.
            omitExportSticker: root.signsImage(drawnCard)
            exportLegacySticker: !drawnCard.omitExportSticker
            forceFrontCode: root.linked || root.stickerOnly || !root.still || root.frontCode
        }
    }

    function signsImage(card) {
        return (root.job === "copy" || root.job === "save") && !!card.sticker
            && !root.linked && !root.stickerOnly && !root.frontCode && !/\.ryokucard$/i.test(root.output);
    }
    function draw(job) {
        var card = stillLoader.item;
        root.signedImage = root.signsImage(card);
        root.videoRevision = String(root.live?.video?.revision || "");
        if (root.live?.project?.videoFailed || root.live?.project?.videoLoading) {
            root.fail(I18n.tr("Could not verify the saved video. Reopen Video before sharing."));
            return;
        }
        if (root.videoRevision && (!root.signedImage || !root.still)) {
            root.fail(I18n.tr("Share a video as the original PNG."));
            return;
        }
        if ((root.linked || job === "copyFile" || job === "portable") && (!card.sticker || root.stickerOnly)) {
            root.fail(I18n.tr("Choose Free canvas before sharing a playable file."));
            return;
        }
        if (root.linked && !card.exportCode) {
            const original = card.code;
            Changes.run(["ryoku-hub", "profile", "code", "--edition", JSON.stringify(original.levels)], function(ok, out) {
                let code;
                try { code = ok && JSON.parse(out); } catch (error) { code = null; }
                if (!code || !/^[0-9a-f]{24}$/.test(code.edition) || !Array.isArray(code.levels)
                    || code.levels.length !== 3 || !code.levels.every(row => Array.isArray(row) && row.length === 138
                        && row.every(level => Number.isInteger(level) && level >= 0 && level <= 3))) {
                    root.fail(I18n.tr("The playable sticker could not be created. Update Ryoku and try again."));
                    return;
                }
                card.exportCode = Object.assign({}, original, {levels: code.levels});
                // Let the sticker rebuild its ink before grabbing the picture.
                ready.tries = 0;
                ready.restart();
            }, { timeout: 10000 });
            return;
        }
        if (!root.linked && !root.signedImage && job !== "sync" && !root.still && (card.animates || root.forceMoving)) {
            root.drawMoving(job);
            return;
        }
        // Hub and Studio can share simultaneously. Each still needs its own private file.
        Changes.run(["mktemp", "--suffix=.png", root.scratch + "/ryoku-card-XXXXXXXX"], function(ok, out) {
            if (!ok || !out.trim()) {
                root.fail(I18n.tr("A temporary card picture could not be created. Check the free space and try again."));
                return;
            }
            root.renderPath = out.trim();
            root.drawStill(job, card, root.renderPath);
        });
    }
    function fileName() {
        var name = String(SysInfo.sysUser || "").replace(/[^A-Za-z0-9._-]/g, "").slice(0, 53);
        return "ryoku-card-" + (name || "card");
    }
    function destination(job, extension) {
        if (job === "copyFile")
            return "--copy-file";
        if (job === "copy")
            return "--copy";
        if (root.output !== "")
            return root.output;
        return Paths.picturesDir + "/" + root.fileName() + "-" + Qt.formatDateTime(new Date(), "yyyyMMdd-HHmmss-zzz") + extension;
    }
    function drawStill(job, card, rendered) {
        var target = root.stickerOnly ? card.stickerItem : card;
        if (!target) {
            root.fail(I18n.tr("Choose Free canvas before exporting a sticker."));
            return;
        }
        var size = root.stickerOnly ? Qt.size(target.width * 4, target.height * 4) : Qt.size(card.designWidth * 2, card.designHeight * 2);
        if (root.videoRevision)
            size = Qt.size(card.designWidth, card.designHeight);
        var ok = target.grabToImage(function (result) {
            if (!result.saveToFile(rendered)) {
                root.fail(I18n.tr("The card could not be drawn into a picture. Try again."));
                return;
            }
            if (job === "sync") {
                // Badge.publish owns the file until the upload finishes.
                root.renderPath = "";
                root.cleanup();
                root.job = "";
                root.captured(rendered);
                return;
            }
            // A GIF needs the exact same signed print as its PNG counterpart.
            const stage = root.linked || (root.signedImage && !root.still);
            const dst = stage ? rendered : root.destination(job, job === "portable" ? ".ryokucard" : ".png");
            if (root.signedImage !== root.signsImage(card) || (root.linked && (!card.sticker || !card.exportCode))) {
                root.fail(I18n.tr("The design changed during export. Try sharing the card again."));
                return;
            }
            if (root.stickerOnly || !card.sticker) {
                root.run(job, dst, ["ryoku-hub", "profile", "card", rendered, dst], false);
                return;
            }
            const stamp = Object.assign({}, card.sticker);
            // The shared preview shows a sticker. Playback keeps its authored
            // position and visibility unless --front explicitly overrides them.
            if (root.frontCode) {
                stamp.x = card.stampX;
                stamp.y = card.stampY;
                stamp.back = false;
                stamp.hidden = false;
            }
            const scene = Object.assign({}, card.sceneSettings, {sticker: stamp});
            if (card.liveDesign?.badge?.accent)
                scene.pinAccent = card.liveDesign.badge.accent;
            if (!card.worldShown)
                scene.preset = "print";
            // Only visible artwork is public. Never capture a face, badge,
            // hidden plane, project data, or the diorama behind the artwork.
            const art = card.publicArtwork;
            const target = card.worldShown ? art : card.publicComposite;
            const doc = root.live ? root.live.doc : null;
            const loop = target && doc && Studio.planes.some(p => p !== "emblem" && Studio.planeAnimated(doc, p));
            if (loop)
                scene.loopMs = Math.round(root.live.loop * 1000);
            if (loop && !card.worldShown)
                scene.builtin = root.vectorTemplate(doc);
            const pair = !loop && target && doc ? root.depthPair(card) : null;
            if (pair)
                scene.parallax = pair.settings;
            const args = ["ryoku-hub", "profile", "card", root.signedImage ? "--signed-scene" : "--scene", JSON.stringify(scene), JSON.stringify(card.code.levels)];
            if (loop) {
                root.sceneCapture = {item: target, args: args, dst: dst, loopMs: scene.loopMs};
                root.drawMoving(job);
                return;
            }
            if (pair) {
                root.withFrames(() => {
                    const layer = root.framesDir + "/depth.png";
                    root.depthCapture = { planes: pair.planes, path: layer,
                        done: () => root.run(job, dst, args.concat([layer, rendered, dst]), false) };
                    depthReady.restart();
                });
                return;
            }
            if (!art) {
                root.run(job, dst, args.concat(["-", rendered, dst]), false);
                return;
            }
            root.withFrames(() => {
                const layer = root.framesDir + "/still.png";
                root.grabArtwork(art, layer, () => root.run(job, dst, args.concat([layer, rendered, dst]), false));
            });
        }, size);
        if (!ok) {
            root.fail(I18n.tr("The card could not be drawn into a picture. Try again."));
        }
    }

    Component {
        id: templateFile
        FileView { blockLoading: true; printErrors: false }
    }
    function vectorTemplate(doc) {
        if (!doc?.layers?.length || doc.card.effects?.length || doc.layers.some(l => l.kind !== "path" || l.plane !== "background"))
            return "";
        // Some projects omit default values and object field order varies across a save.
        function normalized(value) {
            if (Array.isArray(value))
                return value.map(normalized);
            if (!value || typeof value !== "object")
                return value;
            var out = {};
            for (const key of Object.keys(value).sort()) {
                if (key !== "stroke" || value[key])
                    out[key] = normalized(value[key]);
            }
            return out;
        }
        const shape = JSON.stringify(normalized(doc.layers));
        for (const kind of ["puppet", "morph"]) {
            const file = templateFile.createObject(root, {path: Qt.resolvedUrl("../../studio/templates/" + kind + ".json")});
            try {
                const template = JSON.parse(file.text());
                if (shape === JSON.stringify(normalized(template.layers)) && template.loop === doc.loop)
                    return kind;
            } catch (error) {
                continue;
            } finally {
                file.destroy();
            }
        }
        return "";
    }

    // LiveDesign contains only visible planes. A hidden source photo,
    // the badge and any Studio tooling are deliberately outside this pair.
    function depthPair(card) {
        const d = card.liveDesign;
        if (!d || d.face || d.frame || d.effects?.length || !d.art?.length)
            return null;
        const layers = d.art.slice();
        if (d.background)
            layers.unshift({ item: d.background, depth: 0, flat: true });
        if (layers.length !== 2 || layers[0].depth === layers[1].depth)
            return null;
        const settings = {back: layers[0].depth, front: layers[1].depth,
            blend: d.background ? "normal" : layers[1].blend || "normal"};
        if (!card.worldShown)
            settings.plate = d.palette.plate;
        return {planes: layers, settings: settings};
    }

    // Invert design-art.frag's cover transform. Include exactly the margin
    // exposed at maximum tilt and none of the unused sides of a wide image.
    function depthCrop(plane) {
        const w = plane.item.width, h = plane.item.height;
        if (plane.flat)
            return Qt.rect(0, 0, w, h);
        const aspect = (630 / 880) / (w / h);
        const zoom = 1.025 + plane.depth * 0.12;
        const dx = Math.min(1, aspect) / zoom + 0.07 * plane.depth;
        const dy = Math.min(1, 1 / aspect) / zoom + 0.07 * plane.depth;
        return Qt.rect(w * (1 - dx) / 2, h * (1 - dy) / 2, w * dx, h * dy);
    }

    property var depthCapture: null
    Item {
        id: depthSheet
        width: 1260
        height: 880
        Repeater {
            model: root.depthCapture ? root.depthCapture.planes : []
            delegate: ShaderEffectSource {
                required property int index
                required property var modelData
                x: index * 630
                width: 630
                height: 880
                sourceItem: modelData.item
                sourceRect: root.depthCrop(modelData)
                smooth: true
            }
        }
    }
    Timer {
        id: depthReady
        interval: 60
        onTriggered: {
            const pending = root.depthCapture;
            if (!pending) return;
            if (!depthSheet.grabToImage(shot => {
                if (root.depthCapture !== pending) return;
                if (shot.saveToFile(pending.path))
                    pending.done();
                else
                    root.fail(I18n.tr("The artwork could not be saved."));
            }, Qt.size(1260, 880)))
                root.fail(I18n.tr("The artwork could not be saved."));
        }
    }

    function grabArtwork(art, layer, done) {
        if (!art.grabToImage(shot => {
            if (shot.saveToFile(layer))
                done();
            else
                root.fail(I18n.tr("The artwork could not be saved."));
        }, Qt.size(630, 880)))
            root.fail(I18n.tr("The artwork could not be saved."));
    }

    // A portable loop contains 48 evenly spaced samples of the Studio timeline.
    // The encoder can keep this still when the loop exceeds the transport budget.
    property var sceneCapture: null
    readonly property int sampleCount: root.sceneCapture ? 48 : root.movingFrames

    // A moving card leaves as a GIF chat apps play: frames a tenth of a second apart, a
    // 2.4 second loop that tilts the card once around, the first frame the still card so the
    // card's code reads from it as from any shared picture
    // of a design that moves by itself, whole loops of it, about two seconds or more
    readonly property var live: root.host || (stillLoader.item ? stillLoader.item.liveHost : null)
    readonly property real movingSeconds: root.live && root.live.moves ? root.live.loop * Math.ceil(2 / root.live.loop - 0.001) : 2.4
    readonly property int movingFrames: Math.min(48, Math.round(root.movingSeconds * 10))
    readonly property int movingDelay: Math.round(root.movingSeconds * 100 / root.movingFrames) * 10
    property string framesDir: ""
    property int frame: 0
    function withFrames(done) {
        Changes.run(["mktemp", "-d", root.scratch + "/ryoku-card-frames-XXXXXXXX"], function(ok, out) {
            if (!ok) {
                root.fail(I18n.tr("A temporary folder for the moving card could not be created. Check the free space and try again."));
                return;
            }
            root.framesDir = out.trim();
            done();
        });
    }
    function drawMoving(job) {
        root.withFrames(() => {
            root.frame = 0;
            if (root.sceneCapture && stillLoader.item.worldShown)
                root.grabArtwork(root.sceneCapture.item, root.framesDir + "/still.png", root.startFrames);
            else
                root.startFrames();
        });
    }
    function startFrames() {
        root.pose(0);
        settle.tries = 0;
        settle.restart();
    }
    function pose(i) {
        var card = stillLoader.item;
        if (root.sceneCapture) {
            // Stay on the requested side of exact frame boundaries. In
            // binary seconds 5 * 1.92 / 48 can land just before 200 ms.
            card.captureAt = (i * root.sceneCapture.loopMs / root.sampleCount + 1e-6) / 1000;
            if (root.host)
                root.host.time = card.captureAt;
            return;
        }
        var turn = 2 * Math.PI * i / root.movingFrames;
        card.foil = Qt.vector2d(0.5 * Math.sin(turn), 0.3 * Math.sin(2 * turn));
        card.captureAt = i * root.movingSeconds / root.movingFrames;
        // A plain portrait has no foil to tilt. Keep its rulers and rank fixed.
        if (root.forceMoving && !card.animates && !card.cardSpec && card.windowFoil === 0)
            card.figure.scale = 1 + 0.035 * (1 - Math.cos(turn));
        if (root.host)
            root.host.time = card.captureAt % root.host.loop;
    }
    // a frame is grabbed once its pictures have stepped to it and the scene has drawn it; only
    // the first waits for pictures to load, the rest step synchronously and grab at once
    Timer {
        id: settle
        property int tries: 0
        interval: root.frame === 0 ? 60 : (root.sceneCapture || settle.tries > 0 ? 16 : 0)
        onTriggered: {
            var card = stillLoader.item;
            if (!card.captureReady && ++settle.tries < 40) {
                settle.restart();
                return;
            }
            if (!card.captureReady) {
                root.fail(I18n.tr("The moving card's pictures could not be loaded. Try again."));
                return;
            }
            var path = root.framesDir + "/frame-" + ("00" + root.frame).slice(-3) + ".png";
            const target = root.sceneCapture ? root.sceneCapture.item : card;
            const size = root.sceneCapture ? Qt.size(252, 352) : Qt.size(card.designWidth, card.designHeight);
            var ok = target.grabToImage(function (result) {
                if (!result.saveToFile(path)) {
                    root.fail(I18n.tr("The moving card could not be drawn. Try again."));
                    return;
                }
                if (++root.frame < root.sampleCount) {
                    root.pose(root.frame);
                    settle.tries = 0;
                    settle.restart();
                    return;
                }
                root.finishMoving();
            }, size);
            if (!ok) {
                root.fail(I18n.tr("The moving card could not be drawn. Try again."));
            }
        }
    }
    function finishMoving() {
        if (root.sceneCapture) {
            const c = root.sceneCapture;
            root.run(root.job, c.dst, c.args.concat([root.framesDir, root.renderPath, c.dst]), false);
            return;
        }
        var dst = root.destination(root.job, ".gif");
        var argv = ["ryoku-hub", "profile", "card"];
        if (root.linked)
            argv.push("--linked", root.renderPath);
        else if (root.signedImage)
            argv.push("--signed-frames", root.renderPath);
        argv.push("--frames", root.framesDir, "--delay", String(root.movingDelay), "--name", root.fileName(), dst);
        root.run(root.job, dst, argv, true);
    }
    function dropFrames() {
        if (root.framesDir !== "")
            Changes.run(["rm", "-rf", "--", root.framesDir]);
        root.framesDir = "";
    }

    function reset() {
        root.hub.confirm({
            title: I18n.tr("Back to the stock card?"),
            text: I18n.tr("Your figure, words and choices are forgotten. Undo is offered right after."),
            actionText: I18n.tr("Reset the card"),
            destructive: true
        }, () => Changes.set(root.cardAll, ({}), I18n.tr("System card"), root.pageId, I18n.tr("The card is back to stock")));
    }

    function refusal(job, err) {
        var e = String(err || "");
        if (/scene upload requires/i.test(e))
            return I18n.tr("An active team badge or Ember subscription is required to host a playable card.");
        if (/scene limit/i.test(e))
            return I18n.tr("You have reached the limit of 12 hosted scenes. You can still share a PNG or GIF.");
        if (/scene upload/i.test(e))
            return I18n.tr("The scene could not be uploaded. Check your connection and try again.");
        if (/no space left/i.test(e))
            return I18n.tr("The disk is full, so the card could not be saved. Free some space, then press Retry.");
        if ((job === "copy" || job === "copyFile") && /wl-copy/i.test(e))
            return I18n.tr("The card could not be put on the clipboard. Save it instead, or press Retry.");
        if (/too large to send in a chat/i.test(e))
            return I18n.tr("The GIF is too large to send. Try Share PNG or shorten your music clip.");
        if (/picture exceeds the size limit/i.test(e))
            return I18n.tr("The card is too large. Shorten the music clip or reduce the artwork size.");
        if (/music|audio/i.test(e))
            return I18n.tr("The music could not be included. Choose the clip again or remove it in Card Studio.");
        if (/could not be read back|read back as another card/i.test(e))
            return I18n.tr("The moving card's code did not come out readable, so it was not shared. Press Retry.");
        if (/needs ffmpeg/i.test(e))
            return I18n.tr("Sharing a moving card needs ffmpeg, which this Ryoku install is missing. Update Ryoku, then try again.");
        if (/permission denied|read-only file system|operation not permitted/i.test(e))
            return I18n.tr("Settings is not allowed to write in %1. Check the folder's permissions, then press Retry.").replace("%1", root.tilde(Paths.picturesDir));
        if (/video changed/i.test(e))
            return I18n.tr("The video changed. Share the card again.");
        if (/no such file|not a directory/i.test(e))
            return I18n.tr("%1 is not there. Create it, then press Retry.").replace("%1", root.tilde(Paths.picturesDir));
        return I18n.tr("The card could not be made. Press Retry.");
    }

    function run(job, dst, argv, moving) {
        // A GIF carries the same signed print once. Hosted and classic
        // previews must never receive a project reference or its clip.
        if (root.signedImage && argv[3] === "--signed-scene") {
            const project = root.live && root.live.project;
            const id = String(project && project.dir || "").split("/").pop();
            if (String(root.live?.video?.revision || "") !== (root.videoRevision || "") || (root.videoRevision && !/^[a-f0-9]{12}$/.test(id))) {
                root.fail(I18n.tr("The video changed. Share the card again."));
                return;
            }
            if (root.videoRevision)
                argv = argv.concat(["--video-project", id, root.videoRevision]);
            else if (/^[a-f0-9]{12}$/.test(id))
                argv = argv.concat(["--music-project", id]);
        }
        Changes.run(argv, function (ok, out, err, code) {
            if (code === -1) {
                root.fail(err === Changes.missingText(argv[0])
                    ? I18n.tr("The card tool is missing from this Ryoku install. Update Ryoku, then try again.")
                    : I18n.tr("That took too long, so Settings stopped waiting. Try again."));
                return;
            }
            if (!ok) {
                root.detail = String(err || "").trim().replace(/^ryoku-hub:\s*/, "");
                root.fail(root.refusal(job, err));
                return;
            }
            if ((root.signedImage && !root.still && argv[3] === "--signed-scene") || (root.linked && argv[3] === "--scene")) {
                root.releaseFrames();
                if (!root.still) {
                    root.drawMoving(job);
                    return;
                }
                const output = root.destination(job, ".png");
                root.run(job, output, ["ryoku-hub", "profile", "card", "--linked", root.renderPath, output], false);
                return;
            }
            if (root.linked && job === "copy")
                root.message = moving ? I18n.tr("Linked GIF copied. Friends can paste it into Binder to play.")
                                      : I18n.tr("Linked PNG copied. Friends can paste it into Binder to play.");
            else if (root.signedImage && job === "copy")
                root.message = moving ? I18n.tr("GIF file copied. Send it as an attachment to keep the card playable.")
                                      : I18n.tr("PNG file copied. Send it as an attachment to keep the card playable.");
            else if (job === "copyFile")
                root.message = I18n.tr("Playable file copied. Send it as an attachment. Your friend can choose Open a card in Binder.");
            else if (job === "copy")
                root.message = moving ? I18n.tr("GIF copied. It moves in chat and opens as a still in Binder.")
                                      : I18n.tr("Picture copied. Send the original without resizing it.");
            else
                root.message = I18n.tr("Saved to %1").replace("%1", root.tilde(dst));
            root.cleanup();
            root.job = "";
        }, { timeout: moving || argv[3] === "--linked" ? 120000 : 30000 });
    }

    function retry() {
        // Upload consent applies to one attempt only.
        if (root.linked)
            return;
        if (root.last === "copy" || root.last === "copyFile" || root.last === "save" || root.last === "portable")
            root.take(root.last, root.still, root.stickerOnly);
    }

}
