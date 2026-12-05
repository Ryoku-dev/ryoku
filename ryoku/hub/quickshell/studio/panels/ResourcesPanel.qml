pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../editor/Studio.js" as Studio
import "PlaneNames.js" as PlaneNames
import "Resources.js" as Resources

// designs from outside sites, brought in by pasting what their Copy button copied (or an
// emblem's page link). The text only ever goes to the backend to be read as data
Item {
    id: root

    property var project: null
    property var library: null
    property var canvas: null
    property Item overlayParent: null

    signal designRequested()

    // longer text stays out of the field, where laying it out would stall the window
    readonly property int fieldLimit: 64 * 1024
    property string held: ""
    property string targetPlane: "art0"
    // the Battlefield choice: 0 editable layers, 1 one picture
    property int modeIndex: 0
    property bool working: false
    // the last answer from project.paste, and the plane it went to
    property var outcome: null
    property string sentPlane: ""
    // the design guide page, shown over the paste half
    property bool guideOpen: false

    readonly property string pasted: root.held !== "" ? root.held : field.text
    readonly property bool battlefield: Resources.looksBattlefield(root.pasted)
    readonly property bool linked: Resources.hasLink(root.pasted)
    readonly property bool ready: !!root.project && root.project.projectId !== "" && root.pasted.trim() !== "" && !root.working

    function siteName(entry) {
        return entry.name !== "" ? entry.name : I18n.tr("Any site with SVG");
    }
    function about(id) {
        switch (id) {
        case "emblemsbf":
            return I18n.tr("Player emblems for Battlefield 1, 4, Hardline, V, 2042 and 6. They come in as layers you can edit.");
        case "gtalogo":
            return I18n.tr("GTA V crew emblems. They come in as one sharp picture.");
        case "iconify":
            return I18n.tr("Over 200,000 open source icons in hundreds of sets. Each comes in as one sharp picture.");
        }
        return I18n.tr("Any SVG you copied from a site or a drawing app. It comes in as one sharp picture.");
    }
    function ownership(id) {
        switch (id) {
        case "emblemsbf":
            return I18n.tr("Emblems are made by players, and their shapes are EA's Battlefield artwork, so Ryoku draws its own stand-ins for them.");
        case "gtalogo":
            return I18n.tr("Crew emblems are made by players and often copy game or brand logos.");
        case "iconify":
            return I18n.tr("Each icon set has its own licence, shown on the site. Check it before you publish.");
        }
        return I18n.tr("Whoever made the SVG owns it. Use it only if its licence lets you.");
    }
    function howTo(key) {
        switch (key) {
        case "copy":
            return I18n.tr("Press Copy to clipboard on an emblem, then Paste here. The emblem's page link works too.");
        case "svg":
            return I18n.tr("Open an icon, press Copy SVG, then Paste here.");
        }
        return I18n.tr("Copy the SVG markup, from <svg to its end, then Paste here.");
    }

    function takeText(text) {
        root.outcome = null;
        if (text.trim() === "") {
            root.outcome = { ok: false, error: I18n.tr("The clipboard holds no text. Press Copy on the site first."), tooMany: false };
            return;
        }
        if (text.length > Resources.MAX_LENGTH) {
            root.outcome = { ok: false, error: I18n.tr("That is more than 4 MB of text, too much for one design."), tooMany: false };
            return;
        }
        if (text.length > root.fieldLimit) {
            field.text = "";
            root.held = text;
        } else {
            root.held = "";
            field.text = text;
        }
    }
    function pasteClipboard() {
        root.takeText(String(Quickshell.clipboardText ?? ""));
    }
    function clearPasted() {
        root.held = "";
        field.text = "";
        root.outcome = null;
    }
    function bring(mode) {
        if (!root.ready)
            return;
        root.working = true;
        root.outcome = null;
        root.sentPlane = root.targetPlane;
        root.project.paste(root.pasted, root.targetPlane, mode, function (answer) {
            root.working = false;
            root.outcome = answer;
        });
    }
    function chosenMode() {
        return !root.battlefield ? "auto" : root.modeIndex === 1 ? "picture" : "layers";
    }
    function reportLine(answer) {
        var r = answer.report || {};
        var n = r.layers !== undefined ? r.layers : answer.layers.length;
        if (answer.format !== "battlefield")
            return I18n.tr("Added it to %1 as one picture.").replace("%1", PlaneNames.label(root.sentPlane, I18n.tr));
        var line;
        if (n === 1)
            line = r.standIn > 0 ? I18n.tr("Added one layer, a Ryoku stand-in for Battlefield's own shape.")
                : I18n.tr("Added one layer, an exact match.");
        else if (r.standIn > 0)
            line = I18n.tr("Added %1 layers: %2 exact, %3 Ryoku stand-ins for Battlefield's own shapes.")
                .replace("%1", n).replace("%2", r.exact || 0).replace("%3", r.standIn);
        else
            line = I18n.tr("Added %1 layers, every one an exact match.").replace("%1", n);
        if (r.skipped > 0)
            line += " " + I18n.tr("%1 could not be drawn and were left out.").replace("%1", r.skipped);
        return line;
    }

    // a fresh visit starts on the plane the canvas was focused on, and closes the guide
    onVisibleChanged: {
        if (root.visible && root.canvas && root.canvas.focusPlane !== "")
            root.targetPlane = root.canvas.focusPlane;
        else if (!root.visible)
            root.guideOpen = false;
    }

    Flickable {
        id: flick
        anchors.fill: parent
        visible: !root.guideOpen
        contentHeight: page.implicitHeight
        boundsBehavior: Flickable.StopAtBounds
        clip: true

        Column {
            id: page
            x: Math.max(0, (flick.width - width) / 2)
            width: Math.min(flick.width - LithicTokens.space.s4, 960)
            spacing: LithicTokens.space.s5

            Column {
                width: parent.width
                spacing: LithicTokens.space.s2
                Label {
                    width: parent.width
                    text: I18n.tr("Resources")
                    typeRole: "section"
                }
                Label {
                    width: parent.width
                    text: I18n.tr("Bring an emblem or icon from another site into your design.")
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
            }

            Slab {
                width: parent.width
                Row {
                    width: parent.width
                    spacing: LithicTokens.space.s3
                    Glyph {
                        id: guideGlyph
                        name: "auto_awesome"
                        size: LithicTokens.size.plaqueIcon
                        ink: Lithic.amber
                    }
                    Column {
                        width: parent.width - guideGlyph.width - guideBtn.width - parent.spacing * 2
                        spacing: LithicTokens.space.s1
                        Label {
                            width: parent.width
                            text: I18n.tr("Maximum eye candy, under the ceilings")
                            typeRole: "label"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                        Label {
                            width: parent.width
                            text: I18n.tr("What a pack may hold, which motion is free, what a moving layer costs, and how to stay under review's lossless ceiling.")
                            typeRole: "detail"
                            inkRole: "fg2"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                    }
                    Plaque {
                        id: guideBtn
                        anchors.verticalCenter: parent.verticalCenter
                        kind: "line"
                        glyph: "arrow_forward"
                        text: I18n.tr("Guide")
                        accessibleName: I18n.tr("Open the design guide")
                        onClicked: root.guideOpen = true
                    }
                }
            }

            Slab {
                width: parent.width
                tone: "attention"
                Row {
                    width: parent.width
                    spacing: LithicTokens.space.s3
                    Glyph {
                        id: warnGlyph
                        name: "warning"
                        size: LithicTokens.size.plaqueIcon
                        ink: Lithic.amber
                    }
                    Column {
                        width: parent.width - warnGlyph.width - parent.spacing
                        spacing: LithicTokens.space.s1
                        Label {
                            width: parent.width
                            text: I18n.tr("Designs from other sites are not yours")
                            typeRole: "label"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                        Label {
                            width: parent.width
                            text: I18n.tr("They belong to the people who made them, and many hold game or brand artwork you have no right to reuse. Only bring in what you are allowed to use. Ryoku reads what you paste as data and never runs it, and anything you publish to friends still goes through review.")
                            typeRole: "detail"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                    }
                }
            }

            Column {
                width: parent.width
                spacing: LithicTokens.space.s3

                Label {
                    width: parent.width
                    text: I18n.tr("Where designs come from")
                    typeRole: "title"
                }
                Flow {
                    id: sites
                    width: parent.width
                    spacing: LithicTokens.space.s3
                    readonly property int columns: Math.max(1, Math.floor((sites.width + sites.spacing) / (280 + sites.spacing)))
                    readonly property real cardWidth: (sites.width - (sites.columns - 1) * sites.spacing) / sites.columns

                    Repeater {
                        model: Resources.sources
                        delegate: Slab {
                            id: card
                            required property var modelData
                            width: sites.cardWidth
                            Column {
                                width: parent.width
                                spacing: LithicTokens.space.s2
                                Label {
                                    width: parent.width
                                    text: root.siteName(card.modelData)
                                    typeRole: "label"
                                }
                                Label {
                                    width: parent.width
                                    text: root.about(card.modelData.id)
                                    wrapMode: Text.Wrap
                                    elide: Text.ElideNone
                                }
                                Label {
                                    width: parent.width
                                    text: root.howTo(card.modelData.howTo)
                                    typeRole: "detail"
                                    wrapMode: Text.Wrap
                                    elide: Text.ElideNone
                                }
                                Label {
                                    width: parent.width
                                    text: root.ownership(card.modelData.id)
                                    typeRole: "caption"
                                    inkRole: "fg3"
                                    wrapMode: Text.Wrap
                                    elide: Text.ElideNone
                                }
                                Plaque {
                                    visible: card.modelData.url !== ""
                                    small: true
                                    kind: "line"
                                    glyph: "open_in_new"
                                    text: I18n.tr("Open site")
                                    accessibleName: I18n.tr("Open %1").replace("%1", root.siteName(card.modelData))
                                    onClicked: Qt.openUrlExternally(card.modelData.url)
                                }
                            }
                        }
                    }
                }
            }

            Column {
                width: parent.width
                spacing: LithicTokens.space.s3

                Label {
                    width: parent.width
                    text: I18n.tr("Paste here")
                    typeRole: "title"
                }
                Label {
                    width: parent.width
                    text: I18n.tr("What the site's Copy button copied, or an emblem's page link.")
                    typeRole: "detail"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }

                CutRect {
                    id: well
                    width: parent.width
                    height: 180
                    cut: LithicTokens.cut.mid
                    fill: Lithic.field
                    strokeColor: field.activeFocus ? Lithic.fg2 : Lithic.edge
                    strokeWidth: LithicTokens.size.hairline

                    Flickable {
                        id: fieldFlick
                        anchors.fill: parent
                        anchors.margins: LithicTokens.size.textFieldInset
                        visible: root.held === ""
                        contentWidth: width
                        contentHeight: field.implicitHeight
                        boundsBehavior: Flickable.StopAtBounds
                        clip: true

                        function follow(r) {
                            if (contentY > r.y)
                                contentY = r.y;
                            else if (contentY + height < r.y + r.height)
                                contentY = r.y + r.height - height;
                        }

                        TextEdit {
                            id: field
                            width: fieldFlick.width
                            textFormat: TextEdit.PlainText
                            wrapMode: TextEdit.WrapAnywhere
                            selectByMouse: true
                            readOnly: root.working
                            color: Lithic.fg
                            selectionColor: Lithic.sel
                            selectedTextColor: Lithic.onSel
                            font.family: Lithic.type.monoSm.family
                            font.pixelSize: Lithic.type.monoSm.pixelSize
                            font.weight: Lithic.type.monoSm.weight
                            Accessible.role: Accessible.EditableText
                            Accessible.name: I18n.tr("Pasted code or link")
                            onTextChanged: root.outcome = null
                            onCursorRectangleChanged: fieldFlick.follow(cursorRectangle)
                            // Ctrl+V goes the same way as the button, so a long paste is held, not laid out
                            Keys.onPressed: event => {
                                if (event.matches(StandardKey.Paste)) {
                                    root.pasteClipboard();
                                    event.accepted = true;
                                }
                            }
                        }
                    }
                    Label {
                        anchors.fill: fieldFlick
                        visible: root.held === "" && field.text === ""
                        text: I18n.tr("Paste with Ctrl+V or the button below")
                        typeRole: "monoSm"
                        inkRole: "fg3"
                    }
                    Label {
                        anchors.fill: parent
                        anchors.margins: LithicTokens.size.textFieldInset
                        visible: root.held !== ""
                        text: I18n.tr("Holding %1 KB from the clipboard, too long to show here.").replace("%1", Math.ceil(root.held.length / 1024))
                        inkRole: "fg2"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }

                Row {
                    spacing: LithicTokens.space.s2
                    Plaque {
                        kind: "line"
                        glyph: "content_paste"
                        text: I18n.tr("Paste from clipboard")
                        enabled: !root.working
                        onClicked: root.pasteClipboard()
                    }
                    Plaque {
                        kind: "quiet"
                        glyph: "close"
                        text: I18n.tr("Clear")
                        enabled: !root.working && root.pasted !== ""
                        onClicked: root.clearPasted()
                    }
                }
            }

            Slab {
                width: parent.width
                Column {
                    width: parent.width
                    SettingRow {
                        width: parent.width
                        first: true
                        stacked: true
                        title: I18n.tr("Plane")
                        detail: PlaneNames.hint(root.targetPlane, I18n.tr) || I18n.tr("Where on the card it goes. It fills most of the plane, centred.")
                        Picker {
                            width: parent.width
                            label: I18n.tr("Plane")
                            options: Studio.planes.map(p => PlaneNames.label(p, I18n.tr))
                            Binding on currentIndex {
                                value: Studio.planes.indexOf(root.targetPlane)
                            }
                            overlayParent: root.overlayParent
                            onActivated: index => root.targetPlane = Studio.planes[index]
                        }
                    }
                    SettingRow {
                        width: parent.width
                        visible: root.battlefield
                        stacked: true
                        title: I18n.tr("Battlefield emblem")
                        detail: root.modeIndex === 1 && !root.linked
                            ? I18n.tr("A picture needs the emblem's page link. Paste the link instead of the code.")
                            : root.modeIndex === 1 ? I18n.tr("One picture of the emblem as the site shows it.")
                            : I18n.tr("Every part as its own layer you can move and recolour.")
                        Segmented {
                            width: parent.width
                            model: [I18n.tr("Editable layers"), I18n.tr("Picture")]
                            Binding on currentIndex {
                                value: root.modeIndex
                            }
                            accessibleName: I18n.tr("Bring it in as")
                            onActivated: index => root.modeIndex = index
                        }
                    }
                }
            }

            Column {
                width: parent.width
                spacing: LithicTokens.space.s3

                Plaque {
                    kind: "gold"
                    glyph: "add"
                    text: I18n.tr("Add to my design")
                    busy: root.working
                    enabled: root.ready
                    onClicked: root.bring(root.chosenMode())
                }

                Label {
                    width: parent.width
                    visible: !!root.outcome
                    text: !root.outcome ? "" : root.outcome.ok === true ? root.reportLine(root.outcome) : String(root.outcome.error || "")
                    typeRole: root.outcome && root.outcome.ok === true ? "body" : "detail"
                    ink: root.outcome && root.outcome.ok === true ? Lithic.fg : Lithic.jasper
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Repeater {
                    model: root.outcome && root.outcome.ok === true && root.outcome.report && Array.isArray(root.outcome.report.notes)
                        ? root.outcome.report.notes : []
                    delegate: Label {
                        required property var modelData
                        width: page.width
                        text: String(modelData)
                        typeRole: "detail"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }
                Row {
                    spacing: LithicTokens.space.s2
                    Plaque {
                        visible: !!root.outcome && root.outcome.ok === true
                        kind: "line"
                        glyph: "brush"
                        text: I18n.tr("Show in Design")
                        onClicked: root.designRequested()
                    }
                    Plaque {
                        visible: !!root.outcome && root.outcome.ok !== true && root.outcome.tooMany === true && root.linked
                        kind: "line"
                        glyph: "image"
                        text: I18n.tr("Bring it in as a picture")
                        enabled: root.ready
                        onClicked: root.bring("picture")
                    }
                }
            }
        }
    }
    ScrollRail {
        flickable: flick
        visible: !root.guideOpen
        anchors.top: flick.top
        anchors.bottom: flick.bottom
        anchors.right: parent.right
    }

    GuidePanel {
        anchors.fill: parent
        visible: root.guideOpen
        onBack: root.guideOpen = false
    }
}
