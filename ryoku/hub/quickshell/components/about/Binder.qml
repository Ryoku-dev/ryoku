import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."
import "../../registry/rarity.js" as Rarity
import "../badge"

// A friend's card stays theirs. Only its picture may become part of your own design.
Item {
    id: root
    anchors.fill: parent
    // asks before a card leaves the binder
    required property var hub
    property bool opened: false
    property var entries: []
    property var selected: null
    property string job: ""
    property bool inspecting: false
    property bool printChosen: false
    readonly property bool showingPrint: !!root.selected?.printRev && (root.printChosen || !root.selected.signed)
    property string error: ""
    property string message: ""
    property real arrival: 1
    readonly property string configDir: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/ryoku"
    readonly property string cardsStoreRoot: (Quickshell.env("XDG_DATA_HOME") || (Quickshell.env("HOME") + "/.local/share")) + "/ryoku/cards"
    visible: shade.opacity > 0
    focus: root.opened
    Keys.onEscapePressed: root.close()
    Certificate {
        id: certificate
        parent: root.parent
        badge: root.showingPrint ? root.selected.scenePin || null
            : root.selected && root.badgeVerified(root.selected) ? root.selected.badge : null
        spec: !root.showingPrint && certificate.badge && root.selected.design && root.selected.design.spec ? root.selected.design.spec.badge : null
    }

    // the rarest cards lead the binder; cards as rare as each other, the newest first
    function ordered(list) {
        return list.slice().sort((a, b) => Rarity.rarest(a.hw, b.hw) || Date.parse(b.added) - Date.parse(a.added));
    }
    function take(out) {
        var list = JSON.parse(out);
        if (!list || !Array.isArray(list.cards))
            throw new Error("binder shape");
        root.entries = root.ordered(list.cards);
    }

    function badgeVerified(entry) {
        return entry.verified === true && entry.badgeCheck === "ok" && !!entry.badge;
    }
    function verification(entry) {
        if (!entry)
            return "";
        if (root.badgeVerified(entry)) {
            var badge = entry.badge;
            var role = badge.role.charAt(0).toUpperCase() + badge.role.slice(1);
            return I18n.tr("Verified %1 · issued by %2 · %3").replace("%1", role)
                .replace("%2", "neur0map").replace("%3", badge.issued);
        }
        return I18n.tr("This card is a picture. It changes only when they send you a new one.");
    }

    // Studio can ask for a paste or a file. Wait for the collection first so
    // the list response cannot replace a card we just added.
    property string pendingImport: ""
    function open(action) {
        root.pendingImport = action || "";
        if (root.pendingImport)
            root.inspecting = false;
        root.opened = true;
        root.forceActiveFocus();
        root.load();
    }
    function close() {
        root.pendingImport = "";
        root.opened = false;
        arrive.stop();
        root.arrival = 1;
    }
    // A device signature can cover the print or its playable controls.
    function pinnedScene(entry) {
        return !!entry.printRev && !!entry.scene && (!!entry.scenePin || entry.sceneSigned === true || entry.sceneSticker === true);
    }
    function show(entry, fresh) {
        root.selected = entry;
        root.printChosen = fresh ? !!entry.scene : root.pinnedScene(entry);
        root.inspecting = true;
        root.message = !fresh ? "" : entry.printRev && !entry.scene
            ? I18n.tr("Added as a still picture. Ask for a new PNG or GIF from Share, or open the original .ryokucard file to play.")
            : I18n.tr("Added to your binder");
        if (fresh && root.opened && !Lithic.reduceMotion)
            arrive.restart();
    }
    function refusal(err, code, action) {
        var e = String(err || "");
        if (/media inspection|media validation|GIF:|WebP:|requires bubblewrap|card media runtime/i.test(e))
            return e;
        if (/missing the original Ryoku file signature|needs the original artwork/i.test(e))
            return I18n.tr("Screenshots and chat previews lose the file signature. Download the original PNG or GIF, then choose Open a card.");
        if (/failed verification/i.test(e))
            return I18n.tr("Binder could not verify the Ryoku sticker or picture. Ask for the original PNG or GIF.");
        if (/more than one card code/i.test(e))
            return I18n.tr("This picture has more than one card code. Ask for a single card.");
        if (/edition limit/i.test(e))
            return I18n.tr("You can keep 12 prints per friend. Open their shared picture and remove one print to make room.");
        if (action === "edition")
            return I18n.tr("This print could not be opened. Check the saved card, then reopen your binder.");
        if (/your own card/i.test(e))
            return I18n.tr("That is your own card; your binder holds your friends'.");
        if (/no picture|clipboard.*empty/i.test(e))
            return I18n.tr("Copy a friend’s original card file, then paste it here.");
        if (/older Ryoku/i.test(e))
            return I18n.tr("That card was made by an older Ryoku. Ask your friend to update Ryoku and share their card again.");
        if (/newer Ryoku/i.test(e))
            return I18n.tr("That card was made by a newer Ryoku. Update Ryoku, then add it again.");
        if (/too small to read/i.test(e))
            return I18n.tr("That copy is too small to read. Download the original file, then choose Open a card.");
        if (/card code|not a Ryoku card/i.test(e))
            return I18n.tr("That card could not be read. Ask for the original PNG or GIF as a file attachment.");
        if (/no space left/i.test(e))
            return I18n.tr("The disk is full. Free some space, then try again.");
        if (/permission denied|read-only|operation not permitted/i.test(e))
            return I18n.tr("Settings cannot read that picture or write to your binder. Check the file and folder permissions, then try again.");
        if (code === -1)
            return /missing|not found|not installed/i.test(e) ? I18n.tr("The card tool is missing. Update Ryoku, then try again.")
                : I18n.tr("That took too long. Try again.");
        if (action === "list")
            return I18n.tr("Your binder could not be read. Close it and open it again to retry.");
        if (action === "remove")
            return I18n.tr("That card could not be removed. Try again.");
        if (action === "picture")
            return I18n.tr("Their picture could not be used. Check that the picture is still there, then try again.");
        return I18n.tr("That picture could not be added. Choose the original card picture with Open a card, or paste it again.");
    }
    function run(action, argv, done) {
        root.job = action;
        root.error = "";
        root.message = "";
        Changes.run(argv, function (ok, out, err, code) {
            root.job = "";
            if (!ok) {
                root.error = root.refusal(err, code, action);
                return;
            }
            done(out);
        }, { timeout: 30000 });
    }
    function load() {
        if (root.job !== "")
            return;
        root.run("list", ["ryoku-hub", "cards", "list"], function (out) {
            const action = root.pendingImport;
            root.pendingImport = "";
            try { root.take(out); }
            catch (e) {
                root.error = I18n.tr("Your binder could not be read. Close it and open it again to retry.");
                return;
            }
            if (root.pendingSealed !== "") {
                const fresh = root.entries.find(e => e.sealed === true && e.id === root.pendingSealed);
                root.pendingSealed = "";
                if (fresh) {
                    root.show(fresh, false);
                    root.message = root.addedNote;
                }
            }
            if (root.opened && action === "paste")
                root.add("");
            else if (root.opened && action === "file")
                chooser.open();
        });
    }
    function add(file) {
        if (root.job !== "")
            return;
        // A sealed card file is opened with its QR and the warning sheet, never as a picture.
        if (/\.ryocard$/i.test(String(file || "")))
            cardFile.begin(file);
        else
            root.addPicture(file);
    }
    // the card file the sheet just added: reload the binder and open it
    property string pendingSealed: ""
    function cardFileAdded(reply) {
        root.pendingSealed = String(reply.cardId || "");
        root.addedNote = reply.rendered === false
            ? I18n.tr("Added to your binder. The locked box could not draw its picture yet.")
            : I18n.tr("Added to your binder");
        root.load();
    }
    property string addedNote: ""
    function addPicture(file) {
        root.run("add", ["ryoku-hub", "cards", "add", file || "--clipboard"], function (out) {
            try {
                var entry = JSON.parse(out);
                root.entries = root.ordered([entry].concat(root.entries.filter(e => e.id !== entry.id)));
                root.show(entry, true);
            } catch (e) {
                root.error = I18n.tr("The card was added, but could not be displayed. Close the binder and open it again.");
            }
        });
    }
    function choosePrint(step, discard) {
        const card = root.selected;
        if (root.job !== "" || !card || !card.editions || card.editions.length < 2)
            return;
        const n = card.editions.length;
        const target = card.editions[(card.editions.indexOf(card.printRev) + step + n) % n];
        const args = ["ryoku-hub", "cards", "edition", card.id, target];
        if (discard)
            args.push("--discard-current", card.printRev);
        function openPrint() {
            if (root.job !== "" || root.selected !== card)
                return;
            root.run("edition", args, function(out) {
                try {
                    const next = JSON.parse(out);
                    root.entries = root.ordered(root.entries.map(e => e.id === next.id ? next : e));
                    if (root.selected && root.selected.id === next.id)
                        root.selected = next;
                    if (discard)
                        root.message = I18n.tr("Print removed");
                } catch (e) {
                    root.error = I18n.tr("Reopen the binder to see this print.");
                }
            });
        }
        if (discard)
            root.hub.confirm({
                title: I18n.tr("Remove this print?"),
                text: I18n.tr("Your friend's other prints and their signed card stay in your binder."),
                actionText: I18n.tr("Remove print"),
                destructive: true
            }, openPrint);
        else
            openPrint();
    }
    function remove() {
        var card = root.selected;
        root.hub.confirm({
            title: I18n.tr("Remove %1's card?").replace("%1", card.name || I18n.tr("this")),
            text: card.editions && card.editions.length > 1
                ? I18n.tr("All %1 prints from this friend will leave your binder.").replace("%1", card.editions.length)
                : I18n.tr("It leaves your binder. To have it again, ask them for their card picture."),
            actionText: I18n.tr("Remove card"),
            destructive: true
        }, function () {
            const argv = ["ryoku-hub", "cards", "remove", card.id].concat(card.sealed ? ["--sealed"] : []);
            root.run("remove", argv, function () {
                root.entries = root.entries.filter(e => !(e.id === card.id && (e.sealed === true) === (card.sealed === true)));
                root.inspecting = false;
                root.message = I18n.tr("Card removed from your binder");
            });
        });
    }
    function setHero(patch) {
        Changes.ensureStore("card", Qt.resolvedUrl("CardStore.qml"));
        var bind = { store: "card", key: "hero", fallback: { kind: "default", source: "" } };
        Changes.set(bind, Object.assign({}, Changes.value(bind) || {}, patch), I18n.tr("Card picture"), "");
        root.message = I18n.tr("Your card uses their picture. Your words and machine stay yours.");
    }
    function picturePath(entry) {
        if (!entry || !entry.hero || !/^[0-9a-f]{16}$/.test(String(entry.id || "")) || root.cardsStoreRoot.charAt(0) !== "/")
            return "";
        var record = root.badgeVerified(entry);
        var base = root.cardsStoreRoot + "/" + entry.id;
        var path = String(entry.hero.file || "");
        return path === base + ".png" || (record && path === base + "-record.png") ? path : "";
    }
    function usePicture() {
        var hero = root.selected.hero;
        if (hero.kind === "gallery") {
            if (/^[a-z0-9_-]+(?:\.(png|gif))?$/.test(String(hero.source || "")))
                root.setHero({ kind: "gallery", source: hero.source });
            return;
        }
        if (hero.kind !== "custom")
            return;
        var picture = root.picturePath(root.selected);
        if (picture === "") {
            root.error = root.refusal("", 1, "picture");
            return;
        }
        root.run("picture", ["install", "-D", "-m", "644", "--", picture, root.configDir + "/profile/hero.png"], function () {
            ProfileStore.pictureReplaced();
            root.setHero({ kind: "custom", source: "hero.png", style: "photo", fit: false, zoom: 1,
                focalX: 0.5, focalY: 0.5, brightness: 0, contrast: 0, saturation: 0 });
        });
    }
    NumberAnimation {
        id: arrive
        target: root
        property: "arrival"
        from: 0
        to: 1
        duration: Lithic.duration(260)
        easing.type: Easing.OutCubic
    }
    ImageChooser {
        id: chooser
        extraFilters: ["*.ryokucard", "*.ryocard"]
        inspectImages: true
        // Telegram and WhatsApp save a shared moving card as a short video
        videos: true
        overlayParent: root.parent
        title: I18n.tr("Open a card")
        onAccepted: root.add(chooser.localPath(chooser.selectedFile))
    }
    Rectangle {
        id: shade
        anchors.fill: parent
        color: Lithic.alpha(Lithic.ground, Lithic.dark ? 0.96 : 0.9)
        opacity: root.opened ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        MouseArea { anchors.fill: parent; onClicked: root.close() }
    }
    CutRect {
        id: panel
        anchors.centerIn: parent
        width: Math.min(1160, root.width - 48)
        height: root.height - 48
        part: Tone.engraved ? "pane" : ""
        cut: LithicTokens.cut.large
        fill: Tone.engraved ? Tone.pane : Lithic.stone1
        strokeWidth: 1
        strokeColor: Lithic.alpha(Lithic.fg, 0.2)
        opacity: shade.opacity
        MouseArea { anchors.fill: parent }
        Row {
            id: heading
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.margins: LithicTokens.space.s5
            spacing: LithicTokens.space.s3
            Glyph { anchors.verticalCenter: parent.verticalCenter; name: "collections_bookmark"; size: 28; ink: Lithic.gold }
            Label { text: I18n.tr("Binder"); typeRole: "title" }
            Label { anchors.verticalCenter: parent.verticalCenter; text: String(root.entries.length); typeRole: "mono"; inkRole: "fg2" }
            Label { anchors.verticalCenter: parent.verticalCenter; visible: UiPreferences.showJapaneseGloss; text: "収集"; typeRole: "caption"; inkRole: "fg3" }
        }
        Row {
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.margins: LithicTokens.space.s4
            spacing: LithicTokens.space.s2
            Plaque { kind: "gold"; small: true; glyph: "content_paste"; text: I18n.tr("Paste a card"); enabled: root.job === ""; busy: root.job === "add"; onClicked: root.add("") }
            Plaque { kind: "line"; small: true; glyph: "file_open"; text: I18n.tr("Open a card"); enabled: root.job === ""; busy: root.job === "convert"; onClicked: chooser.open() }
            IconButton { glyph: "close"; accessibleName: I18n.tr("Close the binder"); onClicked: root.close() }
        }
        Label {
            id: notice
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: heading.bottom
            anchors.margins: LithicTokens.space.s5
            text: root.error || root.message || (root.job === "list" ? I18n.tr("Reading your binder…") : "")
            textFormat: Text.PlainText
            visible: text !== ""
            typeRole: "detail"
            ink: root.error !== "" ? Lithic.jasper : Lithic.fg2
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Loader {
            id: body
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: notice.visible ? notice.bottom : heading.bottom
            anchors.bottom: parent.bottom
            anchors.margins: LithicTokens.space.s5
            active: root.opened
            sourceComponent: root.inspecting ? (root.selected && root.selected.sealed === true ? sealedDetail : detail) : collection
        }
    }
    CardFileOpen {
        id: cardFile
        z: 20
        overlayParent: root.parent
        onAdded: reply => root.cardFileAdded(reply)
    }
    // Play runs the card in its locked box, in a window of its own, until that window closes.
    Process {
        id: player
        stderr: StdioCollector { id: playErr }
        onExited: code => {
            if (code !== 0)
                root.error = /locked box|bwrap|weston|not in your binder|checks/i.test(String(playErr.text))
                    ? String(playErr.text).replace(/^ryoku-hub: /, "").trim().slice(0, 240)
                    : I18n.tr("The card could not be played. Try again.");
        }
    }
    function play(card) {
        if (player.running)
            return;
        root.error = "";
        player.command = ["ryoku-hub", "cardfile", "play", card.id];
        player.running = true;
    }
    // Keep the signing device legible even when a long display name is cut short.
    component CreatorCredit: Row {
        id: credit
        required property var entry
        required property bool showPrint
        visible: showPrint && entry?.sceneSticker === true
        spacing: LithicTokens.space.s2
        Label {
            visible: !!credit.entry?.sceneCreator
            width: Math.min(implicitWidth, Math.max(0, credit.parent.width - device.width - credit.spacing))
            text: I18n.tr("Original by %1").replace("%1", () => credit.entry?.sceneCreator || "")
            textFormat: Text.PlainText
            typeRole: "caption"
            elide: Text.ElideRight
        }
        Label {
            id: device
            text: I18n.tr("Device %1").replace("%1", String(credit.entry?.id || "").slice(0, 8))
            textFormat: Text.PlainText
            typeRole: "caption"
            inkRole: "fg2"
        }
    }
    Component {
        id: collection
        Item {
            // empty: three blank cards fanned like a hand waiting to be dealt
            Column {
                anchors.centerIn: parent
                width: Math.min(460, parent.width)
                spacing: LithicTokens.space.s5
                visible: root.entries.length === 0 && root.job !== "list"
                Item {
                    anchors.horizontalCenter: parent.horizontalCenter
                    width: 260
                    height: 190
                    Repeater {
                        model: [-14, 0, 14]
                        delegate: CutRect {
                            required property var modelData
                            required property int index
                            z: index === 1 ? 1 : 0
                            x: 130 - width / 2 + modelData * 4
                            y: 20 + Math.abs(modelData) * 0.6
                            width: 112
                            height: 156
                            rotation: modelData
                            transformOrigin: Item.Bottom
                            cut: 8
                            fill: Tone.engraved ? (index === 1 ? Tone.card : Tone.pane) : index === 1 ? Lithic.stone2 : Lithic.stone1
                            strokeWidth: 1
                            strokeColor: index === 1 ? Lithic.alpha(Lithic.gold, 0.7) : Lithic.vein
                            Label {
                                visible: index === 1
                                anchors.centerIn: parent
                                text: "力"
                                typeRole: "title"
                                font.pixelSize: 40
                                ink: Lithic.alpha(Lithic.gold, 0.6)
                            }
                        }
                    }
                }
                Label { width: parent.width; text: I18n.tr("A place for your friends' cards"); typeRole: "title"; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; elide: Text.ElideNone }
                Label {
                    width: parent.width
                    text: I18n.tr("Paste or open a friend’s original PNG or GIF to play it here. Older .ryokucard files still work.")
                    typeRole: "body"
                    inkRole: "fg2"
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }
            GridView {
                id: grid
                readonly property real cardWidth: 248
                readonly property int columns: Math.max(1, Math.min(root.entries.length, Math.floor(parent.width / (cardWidth + 48))))
                anchors.fill: parent
                // the cards stand centred, as a binder page is laid out
                leftMargin: Math.max(0, (width - columns * cellWidth) / 2)
                visible: root.entries.length > 0
                clip: true
                cellWidth: cardWidth + 48
                cellHeight: cardWidth * 880 / 630 + 84 + (root.entries.some(e => e.sceneSticker) ? LithicTokens.space.s5 : 0)
                model: root.entries
                boundsBehavior: Flickable.StopAtBounds
                delegate: Item {
                    id: slot
                    required property var modelData
                    readonly property var rarity: Rarity.of(modelData.hw)
                    width: grid.cellWidth
                    height: grid.cellHeight
                    Item {
                        id: thumbnail
                        readonly property bool sealed: slot.modelData.sealed === true
                        readonly property bool showPrint: !slot.modelData.signed || root.pinnedScene(slot.modelData)
                        readonly property bool pointed: sealed ? (sealedThumb.item ? sealedThumb.item.pointed : false) : (plainThumb.item ? plainThumb.item.pointed : false)
                        anchors.horizontalCenter: parent.horizontalCenter
                        // a card under the pointer lifts out of its pocket
                        y: 14 - (thumbnail.pointed ? 8 : 0)
                        Behavior on y { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                        width: grid.cardWidth
                        height: width * 880 / 630
                        Loader {
                            id: plainThumb
                            anchors.fill: parent
                            active: !thumbnail.sealed
                            sourceComponent: BinderCard {
                                width: plainThumb.width
                                entry: slot.modelData
                                showPrint: thumbnail.showPrint
                                cardsStoreRoot: root.cardsStoreRoot
                                onChosen: root.show(slot.modelData, false)
                            }
                        }
                        Loader {
                            id: sealedThumb
                            anchors.fill: parent
                            active: thumbnail.sealed
                            sourceComponent: SealedCard {
                                width: sealedThumb.width
                                entry: slot.modelData
                                onChosen: root.show(slot.modelData, false)
                            }
                        }
                    }
                    Column {
                        anchors.top: thumbnail.bottom
                        anchors.topMargin: 14
                        width: parent.width - 16
                        anchors.horizontalCenter: parent.horizontalCenter
                        spacing: LithicTokens.space.s1
                        Label {
                            width: parent.width
                            text: slot.modelData.name
                            textFormat: Text.PlainText
                            typeRole: "label"
                            font.weight: Font.DemiBold
                            horizontalAlignment: Text.AlignHCenter
                            elide: Text.ElideRight
                        }
                        CreatorCredit {
                            anchors.horizontalCenter: parent.horizontalCenter
                            entry: slot.modelData
                            showPrint: thumbnail.showPrint
                        }
                        Label {
                            width: parent.width
                            text: thumbnail.sealed ? I18n.tr("Card file") : (thumbnail.showPrint && slot.modelData.scene ? "▶  " : "") + slot.rarity.tier.mark + "  " + I18n.tr(slot.rarity.tier.name) + "  ·  " + I18n.tr("%1 pts").replace("%1", slot.rarity.points)
                            typeRole: "caption"
                            horizontalAlignment: Text.AlignHCenter
                            ink: slot.rarity.level >= 2 ? Lithic.gold : Lithic.fg2
                        }
                    }
                }
            }
        }
    }
    Component {
        id: sealedDetail
        Item {
            id: sealedRoot
            readonly property real cardWidth: Math.min(430, width * 0.43, height * 630 / 880)
            SealedCard {
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                width: sealedRoot.cardWidth
                entry: root.selected
                interactive: false
                animate: true
            }
            Flickable {
                anchors.left: parent.left
                anchors.leftMargin: sealedRoot.cardWidth + LithicTokens.space.s6
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.bottom: parent.bottom
                contentWidth: width
                contentHeight: sealedFacts.height
                boundsBehavior: Flickable.StopAtBounds
                clip: true
                Column {
                    id: sealedFacts
                    width: parent.width
                    spacing: LithicTokens.space.s4
                    Plaque { kind: "quiet"; small: true; glyph: "arrow_back"; text: I18n.tr("Back"); onClicked: { root.inspecting = false; root.message = ""; } }
                    Label { width: parent.width; text: root.selected.name; textFormat: Text.PlainText; typeRole: "name"; elide: Text.ElideRight }
                    Label {
                        width: parent.width
                        text: I18n.tr("Card file · added %1").replace("%1", Qt.formatDate(new Date(root.selected.added), "yyyy-MM-dd"))
                        typeRole: "detail"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Column {
                        width: parent.width
                        spacing: 2
                        Label { text: I18n.tr("Author key"); typeRole: "caption"; inkRole: "fg3" }
                        Label {
                            width: parent.width
                            text: String(root.selected.authorKey || "").split(" ").slice(0, 4).join("  ") + "\n" + String(root.selected.authorKey || "").split(" ").slice(4).join("  ")
                            textFormat: Text.PlainText
                            typeRole: "mono"
                            numeric: true
                            elide: Text.ElideNone
                        }
                    }
                    Label {
                        width: parent.width
                        visible: root.badgeVerified(root.selected)
                        text: root.badgeVerified(root.selected) ? I18n.tr("Ryoku team member: %1").replace("%1", root.selected.badge.login) : ""
                        textFormat: Text.PlainText
                        typeRole: "label"
                        ink: Lithic.gold
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Label {
                        width: parent.width
                        visible: String(root.selected.renderError || "") !== ""
                        text: I18n.tr("The locked box could not draw this card: %1").replace("%1", String(root.selected.renderError || ""))
                        textFormat: Text.PlainText
                        typeRole: "detail"
                        ink: Lithic.jasper
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Label {
                        width: parent.width
                        text: I18n.tr("Playing opens the card in its own window, inside a locked box. The window's name ends in Untrusted card. Everything in that window comes from the card, not from Ryoku, so never type a password there.")
                        typeRole: "detail"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Flow {
                        width: parent.width
                        spacing: LithicTokens.space.s2
                        Plaque { kind: "gold"; glyph: "play_arrow"; text: I18n.tr("Play"); enabled: !player.running; busy: player.running; onClicked: root.play(root.selected) }
                        // wearing or changing a traded design is Card Studio's work; its binder holds the same cards
                        Plaque { visible: root.selected.usable === true; kind: "quiet"; glyph: "brush"; text: I18n.tr("Use the design"); onClicked: Quickshell.execDetached(["ryoku-shell", "studio", "open", "binder"]) }
                        Plaque { kind: "quiet"; glyph: "delete"; text: I18n.tr("Remove"); enabled: root.job === ""; busy: root.job === "remove"; onClicked: root.remove() }
                    }
                }
            }
        }
    }
    Component {
        id: detail
        Item {
            id: detailRoot
            readonly property bool printShown: root.showingPrint
            readonly property var editions: root.selected.editions || []
            readonly property real cardWidth: Math.min(430, width * 0.43, height * 630 / 880)
            BinderCard {
                id: focusedCard
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                width: detailRoot.cardWidth
                entry: root.selected
                cardsStoreRoot: root.cardsStoreRoot
                interactive: false
                showPrint: detailRoot.printShown
                opacity: 0.5 + 0.5 * root.arrival
                scale: 0.94 + 0.06 * root.arrival
            }
            Flickable {
                anchors.left: parent.left
                anchors.leftMargin: detailRoot.cardWidth + LithicTokens.space.s6
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.bottom: parent.bottom
                contentWidth: width
                contentHeight: facts.height
                boundsBehavior: Flickable.StopAtBounds
                clip: true
                Column {
                    id: facts
                    width: parent.width
                    spacing: LithicTokens.space.s4
                    Plaque { kind: "quiet"; small: true; glyph: "arrow_back"; text: I18n.tr("Back"); onClicked: { root.inspecting = false; root.message = ""; } }
                    Flow {
                        width: parent.width
                        visible: focusedCard.playable
                        spacing: LithicTokens.space.s2
                        CardVideo {
                            id: sharedVideo
                            cacheRoot: Quickshell.env("XDG_CACHE_HOME") || (Quickshell.env("HOME") + "/.cache")
                            compact: facts.width < 170
                            entry: root.selected
                            activeView: root.opened && root.inspecting && detailRoot.printShown && focusedCard.playable && !focusedCard.flipped
                        }
                        Plaque {
                            small: true
                            kind: "line"
                            glyph: "flip"
                            text: focusedCard.flipped ? I18n.tr("Front") : I18n.tr("Back of card")
                            onClicked: focusedCard.flip()
                        }
                        Plaque {
                            small: true
                            kind: "line"
                            glyph: focusedCard.paused ? "play_arrow" : "pause"
                            visible: !focusedCard.previewOnly && !root.selected.videoRev
                            text: focusedCard.paused ? I18n.tr("Play") : I18n.tr("Pause")
                            onClicked: focusedCard.paused = !focusedCard.paused
                        }
                        Plaque {
                            small: true
                            kind: "quiet"
                            glyph: "replay"
                            visible: !focusedCard.previewOnly && !root.selected.videoRev
                            text: I18n.tr("Replay")
                            onClicked: {
                                focusedCard.replay();
                                sharedMusic.replay();
                            }
                        }
                        CardMusic {
                            id: sharedMusic
                            cacheRoot: sharedVideo.cacheRoot
                            compact: facts.width < 170
                            entry: root.selected
                            activeView: root.opened && root.inspecting && detailRoot.printShown && focusedCard.playable && !root.selected.videoRev
                            scenePaused: focusedCard.paused
                        }
                    }
                    Label {
                        width: parent.width
                        visible: sharedMusic.visible && sharedMusic.failed
                        text: sharedMusic.mediaMissing ? I18n.tr("Music playback needs Qt Multimedia.") : I18n.tr("This clip could not be played.")
                        typeRole: "detail"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Label {
                        width: parent.width
                        visible: text !== "" && !root.selected.videoRev
                        text: focusedCard.previewOnly ? I18n.tr("This file contains a scene, but the 3D renderer is unavailable. Showing a still preview.")
                            : focusedCard.canOrbit && focusedCard.entry.scene?.preset === "dragon"
                                ? I18n.tr("Drag sideways to circle the dragon. Drag vertically to switch between side and overhead views. You can also use the arrow keys.")
                            : focusedCard.canOrbit ? I18n.tr("Drag to rotate, scroll to zoom, or use the arrow keys.")
                            : ""
                        typeRole: "detail"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Column {
                        width: parent.width
                        spacing: LithicTokens.space.s1
                        Label { width: parent.width; text: root.selected.name; textFormat: Text.PlainText; typeRole: "name"; elide: Text.ElideRight }
                        CreatorCredit {
                            entry: root.selected
                            showPrint: detailRoot.printShown
                        }
                    }
                    Label {
                        width: parent.width
                        text: I18n.tr("Traded card · added %1").replace("%1", Qt.formatDate(new Date(root.selected.added), "yyyy-MM-dd"))
                        typeRole: "detail"
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Label {
                        width: parent.width
                        text: !detailRoot.printShown ? root.verification(root.selected)
                            : !root.selected.scene ? I18n.tr("Still picture · The sticker identifies the card. This copy has no interactive scene. The artwork is unverified.")
                            : root.selected.scenePin ? I18n.tr("Team pin verified for %1.").replace("%1", root.selected.scenePin.login)
                            : root.selected.sceneSticker && root.selected.sceneOriginal ? I18n.tr("Original file verified at import. The creator chose this display name.")
                            : root.selected.sceneSigned ? I18n.tr("Signed by the card owner’s device.")
                            : root.selected.sceneSticker ? I18n.tr("The device signed the scene settings. The picture is unverified.")
                            : I18n.tr("Shared print · The sticker identifies the card. The artwork is unverified.")
                        textFormat: Text.PlainText
                        typeRole: "detail"
                        ink: certificate.badge ? Lithic.gold : Lithic.fg2
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Label {
                        width: parent.width
                        visible: String(root.selected.designError || "") !== ""
                        text: String(root.selected.designError || "")
                        typeRole: "detail"
                        ink: Lithic.jasper
                        textFormat: Text.PlainText
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                    Flow {
                        width: parent.width
                        spacing: LithicTokens.space.s2
                        visible: !!certificate.badge || (!!root.selected.printRev && !!root.selected.signed)
                        Plaque {
                            visible: !!certificate.badge
                            small: true
                            kind: "line"
                            glyph: "verified"
                            text: I18n.tr("View certificate")
                            onClicked: certificate.open()
                        }
                        Plaque {
                            visible: !!root.selected.printRev && !!root.selected.signed
                            small: true
                            kind: detailRoot.printShown ? "quiet" : "gold"
                            text: detailRoot.printShown ? I18n.tr("Show classic card")
                                : root.selected.scene ? I18n.tr("Play shared card")
                                : detailRoot.editions.length > 1 ? I18n.tr("Show shared prints (%1)").replace("%1", detailRoot.editions.length)
                                : I18n.tr("Show shared picture")
                            onClicked: root.printChosen = !root.printChosen
                        }
                    }
                    Flow {
                        width: parent.width
                        spacing: LithicTokens.space.s2
                        visible: detailRoot.printShown && detailRoot.editions.length > 1
                        Plaque {
                            kind: "line"
                            small: true
                            glyph: "chevron_left"
                            text: I18n.tr("Previous")
                            enabled: root.job === ""
                            onClicked: root.choosePrint(-1, false)
                        }
                        Plaque {
                            kind: "line"
                            small: true
                            glyph: "chevron_right"
                            text: I18n.tr("Print %1 of %2").replace("%1", detailRoot.editions.indexOf(root.selected.printRev) + 1).replace("%2", detailRoot.editions.length)
                            accessibleName: I18n.tr("Next print")
                            enabled: root.job === ""
                            busy: root.job === "edition"
                            onClicked: root.choosePrint(1, false)
                        }
                        Plaque {
                            kind: "quiet"
                            small: true
                            glyph: "delete"
                            text: I18n.tr("Remove this print")
                            enabled: root.job === ""
                            onClicked: root.choosePrint(1, true)
                        }
                    }
                    Label { text: I18n.tr(Rarity.of(root.selected.hw).tier.name) + " · " + I18n.tr("%1 pts").replace("%1", Rarity.of(root.selected.hw).points); typeRole: "label"; ink: Lithic.gold }
                    BinderCompare { width: parent.width; entry: root.selected }
                    Flow {
                        width: parent.width
                        spacing: LithicTokens.space.s2
                        Plaque {
                            visible: root.selected.hero.kind === "custom" || root.selected.hero.kind === "gallery"
                            kind: "gold"
                            glyph: "image"
                            text: I18n.tr("Use their picture")
                            enabled: root.job === ""
                            busy: root.job === "picture"
                            onClicked: root.usePicture()
                        }
                        Plaque { kind: "quiet"; glyph: "delete"; text: I18n.tr("Remove"); enabled: root.job === ""; busy: root.job === "remove"; onClicked: root.remove() }
                    }
                    Label {
                        width: parent.width
                        text: I18n.tr("Traded cards stay in your binder. They cannot be copied, saved or shared as your own.")
                        typeRole: "caption"
                        inkRole: "fg3"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }
            }
        }
    }
}
