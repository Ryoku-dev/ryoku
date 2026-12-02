import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."

// Copy and Save draw only the owner's card. Friends collect the picture in their binder.
Item {
    id: root

    required property var hub
    property string pageId: ""

    property string message: ""
    property string error: ""
    // the job running now ("copy" or "save"), or ""
    property string job: ""
    property string last: ""
    property string syncPath: ""
    // the card goes out still even when it moves: some chats refuse GIFs
    property bool still: false
    // the card may move (a design, or a moving picture), so the reader is offered both forms;
    // a Secret rare's shine moves too but is only known once the card is drawn, and goes moving
    readonly property bool mayMove: !!Badge.ownDesign || /\.(gif|webp)$/.test(CardMedia.file)
    signal captured(string path)
    signal captureFailed(string reason)

    function fail(reason) {
        var syncing = root.job === "sync";
        root.job = "";
        root.error = reason;
        stillLoader.active = false;
        if (syncing) {
            if (root.syncPath !== "")
                Changes.run(["rm", "-f", "--", root.syncPath]);
            root.syncPath = "";
            root.captureFailed(reason);
        }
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
    function take(job, still) {
        if (root.job !== "")
            return;
        root.error = "";
        root.message = "";
        root.last = job;
        root.still = still === true;
        root.job = job;
        if (job === "sync") {
            Changes.run(["mktemp", "--suffix=.png", (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/ryoku-card-sync-XXXXXXXX"], function(ok, out) {
                if (!ok) {
                    root.fail(I18n.tr("A temporary card picture could not be created. Check the free space and try again."));
                    return;
                }
                root.syncPath = out.trim();
                root.prepare();
            });
        } else {
            root.prepare();
        }
    }
    function prepare() {
        stillLoader.active = true;
        if (!SysInfo.loaded && !SysInfo.loading)
            SysInfo.load();
        ready.tries = 0;
        ready.restart();
    }
    Timer {
        id: ready
        property int tries: 0
        interval: 150
        repeat: true
        onTriggered: {
            var ok = !!stillLoader.item && stillLoader.item.imagesReady && SysInfo.loaded === true && !SysInfo.loading && CardCode.ready;
            if (!ok && ++ready.tries < 40)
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
            design: root.job === "sync" ? Badge.design : Badge.ownDesign
            sealed: root.job !== "sync"
        }
    }

    function draw(job) {
        var card = stillLoader.item;
        if (job !== "sync" && !root.still && card.animates) {
            root.drawMoving(job);
            return;
        }
        var rendered = job === "sync" ? root.syncPath : (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/ryoku-card-render.png";
        var name = String(SysInfo.sysUser || "card").replace(/[^A-Za-z0-9._-]/g, "") || "card";
        var dst = job === "copy" ? "--copy" : Paths.picturesDir + "/ryoku-card-" + name + "-" + Qt.formatDateTime(new Date(), "yyyyMMdd-HHmmss") + ".png";
        var ok = card.grabToImage(function (result) {
            if (!result.saveToFile(rendered)) {
                root.fail(I18n.tr("The card could not be drawn into a picture. Try again."));
                return;
            }
            if (job === "sync") {
                root.job = "";
                root.syncPath = "";
                root.captured(rendered);
                stillLoader.active = false;
                return;
            }
            root.run(job, dst, rendered);
        }, Qt.size(card.designWidth * 2, card.designHeight * 2));
        if (!ok) {
            root.fail(I18n.tr("The card could not be drawn into a picture. Try again."));
        }
    }

    // A moving card leaves as a GIF chat apps play: frames a tenth of a second apart, a
    // 2.4 second loop that tilts the card once around, the first frame the still card so the
    // card's code reads from it as from any shared picture
    readonly property int movingFrames: 24
    readonly property int movingDelay: 100
    property string framesDir: ""
    property int frame: 0
    function drawMoving(job) {
        Changes.run(["mktemp", "-d", (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/ryoku-card-frames-XXXXXXXX"], function(ok, out) {
            if (!ok) {
                root.fail(I18n.tr("A temporary folder for the moving card could not be created. Check the free space and try again."));
                return;
            }
            root.framesDir = out.trim();
            root.frame = 0;
            root.pose(0);
            settle.tries = 0;
            settle.restart();
        });
    }
    function pose(i) {
        var card = stillLoader.item;
        var turn = 2 * Math.PI * i / root.movingFrames;
        card.foil = Qt.vector2d(0.5 * Math.sin(turn), 0.3 * Math.sin(2 * turn));
        card.captureAt = i * root.movingDelay / 1000;
    }
    // a frame is grabbed once its pictures have stepped to it and the scene has drawn it; only
    // the first waits for pictures to load, the rest step synchronously and grab at once
    Timer {
        id: settle
        property int tries: 0
        interval: root.frame === 0 ? 60 : 0
        onTriggered: {
            var card = stillLoader.item;
            if (!card.captureReady && ++settle.tries < 40) {
                settle.restart();
                return;
            }
            if (!card.captureReady) {
                root.dropFrames();
                root.fail(I18n.tr("The moving card's pictures could not be loaded. Try again."));
                return;
            }
            var path = root.framesDir + "/frame-" + ("00" + root.frame).slice(-3) + ".png";
            var ok = card.grabToImage(function (result) {
                if (!result.saveToFile(path)) {
                    root.dropFrames();
                    root.fail(I18n.tr("The moving card could not be drawn. Try again."));
                    return;
                }
                if (++root.frame < root.movingFrames) {
                    root.pose(root.frame);
                    settle.tries = 0;
                    settle.restart();
                    return;
                }
                root.finishMoving();
            }, Qt.size(card.designWidth, card.designHeight));
            if (!ok) {
                root.dropFrames();
                root.fail(I18n.tr("The moving card could not be drawn. Try again."));
            }
        }
    }
    function finishMoving() {
        var job = root.job;
        var name = "ryoku-card-" + (String(SysInfo.sysUser || "card").replace(/[^A-Za-z0-9._-]/g, "") || "card");
        var dst = job === "copy" ? "--copy" : Paths.picturesDir + "/" + name + "-" + Qt.formatDateTime(new Date(), "yyyyMMdd-HHmmss") + ".gif";
        var argv = ["ryoku-hub", "profile", "card", "--frames", root.framesDir, "--delay", String(root.movingDelay), "--name", name, dst];
        Changes.run(argv, function (ok, out, err, code) {
            root.dropFrames();
            root.job = "";
            stillLoader.active = false;
            if (code === -1) {
                root.error = err === Changes.missingText(argv[0])
                    ? I18n.tr("The card tool is missing from this Ryoku install. Update Ryoku, then try again.")
                    : I18n.tr("That took too long, so Settings stopped waiting. Try again.");
                return;
            }
            if (!ok) {
                root.error = root.refusal(job, err);
                return;
            }
            if (job === "copy")
                root.message = I18n.tr("Copied, moving. Paste it into a chat; friends can paste it into their binder.");
            else
                root.message = I18n.tr("Saved to %1").replace("%1", root.tilde(dst));
        }, { timeout: 120000 });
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
        if (/no space left/i.test(e))
            return I18n.tr("The disk is full, so the card could not be saved. Free some space, then press Retry.");
        if (job === "copy" && /wl-copy/i.test(e))
            return I18n.tr("The card could not be put on the clipboard. Save it instead, or press Retry.");
        if (/too large to send in a chat/i.test(e))
            return I18n.tr("The moving card came out too large to send in a chat, so it was not shared.");
        if (/could not be read back|read back as another card/i.test(e))
            return I18n.tr("The moving card's code did not come out readable, so it was not shared. Press Retry.");
        if (/needs ffmpeg/i.test(e))
            return I18n.tr("Sharing a moving card needs ffmpeg, which this Ryoku install is missing. Update Ryoku, then try again.");
        if (/permission denied|read-only file system|operation not permitted/i.test(e))
            return I18n.tr("Settings is not allowed to write in %1. Check the folder's permissions, then press Retry.").replace("%1", root.tilde(Paths.picturesDir));
        if (/no such file|not a directory/i.test(e))
            return I18n.tr("%1 is not there. Create it, then press Retry.").replace("%1", root.tilde(Paths.picturesDir));
        return I18n.tr("The card could not be made. Press Retry.");
    }

    function run(job, arg, rendered) {
        root.error = "";
        root.message = "";
        root.last = job;
        root.job = job;
        var argv = ["ryoku-hub", "profile", "card", rendered, arg];
        Changes.run(argv, function (ok, out, err, code) {
            root.job = "";
            stillLoader.active = false;
            if (code === -1) {
                root.error = err === Changes.missingText(argv[0])
                    ? I18n.tr("The card tool is missing from this Ryoku install. Update Ryoku, then try again.")
                    : I18n.tr("That took too long, so Settings stopped waiting. Try again.");
                return;
            }
            if (!ok) {
                root.error = root.refusal(job, err);
                return;
            }
            if (job === "copy")
                root.message = I18n.tr("Copied. Send the picture to a friend; they can paste it into their binder.");
            else if (job === "save")
                root.message = I18n.tr("Saved to %1").replace("%1", root.tilde(arg));
        }, { timeout: 30000 });
    }

    function retry() {
        if (root.last === "copy" || root.last === "save")
            root.take(root.last, root.still);
    }

}
