pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import "form.js" as Form
import "logic.js" as Logic

// One approval, as a card in the desktop's design (theme.design), followed
// live: who asks, what for, the exact subject, why it matters, how long it
// waits, and the answers it offers. It reads top to bottom in the order a
// decision is made. The card draws the oldest approval it is given and steps
// to the next when that one is answered; it arrives from its edge in one move
// and leaves the same way, and at rest only the countdown's words change.
//
// It knows nothing of the shell's services: the window hands it the approval
// and hears `answered`. Escape denies. Enter and Space do nothing until Tab
// has put the focus on a choice, so a key held down can never allow anything.
Item {
    id: root

    // an entry of the oni_approval topic, or null when none waits
    property var approval: null
    // how many wait, this one included
    property int count: 0
    // the daemon's sentence when it refused an answer to this approval
    property string error: ""
    property bool shown: root.approval !== null
    property real u: 1
    // top | bottom | top-right | bottom-right: the edge it comes from
    property string place: root.form.place
    // off in a test or a still, where the clock must not run
    property bool ticking: true
    property alias timing: countdown

    signal answered(string id, string verdict)

    // Lithic's components size themselves by the nearest lithicScale
    readonly property real lithicScale: root.u

    readonly property string design: Lithic.design
    readonly property bool lithic: root.design === "lithic"
    readonly property bool material: root.design === "material"
    readonly property bool adwaita: root.design === "adwaita"
    readonly property bool fluent: root.design === "fluent"
    readonly property var form: Form.of(root.design)
    readonly property var planes: Lithic.planes()
    readonly property real pad: Math.round(root.form.pad * root.u)
    readonly property real hairline: Math.max(1, Math.round(root.u))

    // The entry is gone from the topic while its card is still leaving, so the
    // card draws what it held.
    property var held: ({})
    readonly property string heldId: String(root.held.id || "")
    readonly property bool risky: root.held.risk === "high"
    readonly property string kind: String(root.held.kind || "")
    readonly property bool plan: root.kind === "plan"
    // always a value, so no binding meets a null while the kind is changing
    readonly property var planned: Logic.planParts(root.held.kind === "plan" ? root.held : null)
    // an exact command or path must be read to its end before it can be
    // allowed, and so must the steps of a plan
    readonly property bool gated: Logic.gated(root.kind)
    readonly property bool ready: root.plan ? planBox.read : (!root.gated || strip.read)
    // a plan's numbered steps have a list of their own; its notes are its detail
    readonly property var details: root.plan ? root.planned.notes : (root.held.detail || [])
    // what shape of question this is, for the kinds that are not a plain tool
    readonly property int stepCount: root.plan ? root.planned.steps.length : 0
    readonly property string tag: root.kind === "agent" ? I18n.tr("Agent permission")
        : root.plan ? (root.stepCount === 1 ? I18n.tr("Plan of 1 step") : I18n.tr("Plan of %1 steps").arg(root.stepCount))
        : root.kind === "explicit" ? I18n.tr("Asked every time")
        : root.kind === "site" ? I18n.tr("Website") : ""
    readonly property string tagGlyph: root.kind === "agent" ? "smart_toy"
        : root.plan ? "checklist"
        : root.kind === "explicit" ? "lock"
        : root.kind === "site" ? "language" : ""
    readonly property int detailsShown: root.allDetails ? root.details.length : Math.min(3, root.details.length)
    property bool allDetails: false

    // planes, each the same as its design's notification card
    readonly property color plane: root.material ? Lithic.stone4
        : root.adwaita ? (Lithic.dark ? Lithic.mix(Lithic.stone4, Lithic.fg, 0.08) : Lithic.ground)
        : root.fluent ? Lithic.mix(root.planes.card, Lithic.sel, Lithic.dark ? 0.05 : 0.035)
        : root.planes.pane
    readonly property color planeStroke: root.material ? "transparent"
        : root.risky ? Lithic.alpha(Lithic.jasper, 0.7)
        : root.adwaita ? Lithic.alpha(Lithic.scrim, Lithic.dark ? 0.55 : 0.12)
        : root.fluent ? root.planes.cardStroke
        : root.planes.paneStroke
    readonly property color well: root.material ? Lithic.field
        : root.adwaita ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.08 : 0.06)
        : root.fluent ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.05 : 0.04)
        : "transparent"
    readonly property color wellStroke: root.lithic ? Lithic.vein
        : root.fluent ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.09 : 0.12)
        : "transparent"
    readonly property color rule: root.lithic ? Lithic.vein
        : root.adwaita ? Lithic.alpha(Lithic.fg, Lithic.dark ? 0.08 : 0.1)
        : root.fluent ? Lithic.alpha(Lithic.vein, 0.7)
        : "transparent"

    // The height follows the content at once, except when the card steps to
    // the next approval or unfolds its detail: then it eases.
    readonly property real targetHeight: Math.ceil(body.y + content.height + root.pad)
    property real drawnHeight: root.targetHeight
    property bool easeHeight: false
    Behavior on drawnHeight {
        enabled: root.easeHeight && root.arrive > 0.5
        NumberAnimation {
            duration: Lithic.duration(LithicTokens.motion.select)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Lithic.curve
        }
    }
    Timer {
        id: easeDone
        interval: LithicTokens.motion.select + 60
        onTriggered: root.easeHeight = false
    }
    function easeNext() {
        root.easeHeight = true;
        easeDone.restart();
    }

    implicitWidth: Math.round(root.form.width * root.u)
    implicitHeight: root.drawnHeight

    // 0 away, 1 at rest; a spring may pass 1 on the way in
    property real arrive: 0
    readonly property real reveal: Math.max(0, Math.min(1, root.arrive))
    Behavior on arrive {
        id: arriveMotion
        NumberAnimation {
            duration: Lithic.duration(arriveMotion.targetValue > 0.5 ? root.form.inMs : root.form.outMs)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: arriveMotion.targetValue > 0.5 ? root.form.inCurve : root.form.outCurve
        }
    }
    Component.onCompleted: {
        if (root.approval)
            root.held = root.approval;
        root.arrive = Qt.binding(() => root.shown ? 1 : 0);
    }

    onApprovalChanged: {
        const next = root.approval;
        if (!next)
            return;
        if (root.heldId === "" || String(next.id) === root.heldId || root.reveal < 0.01) {
            root.held = next;
            return;
        }
        root.easeNext();
        swap.restart();
    }
    function take() {
        if (root.approval)
            root.held = root.approval;
    }
    // Each approval starts with no choice in focus, whatever the last one
    // left there: an Enter meant for one can never answer the next.
    onHeldIdChanged: {
        root.allDetails = false;
        planBox.reset();
        choices.blur();
        keys.forceActiveFocus();
    }
    property real ink: 1
    SequentialAnimation {
        id: swap
        NumberAnimation { target: root; property: "ink"; to: 0; duration: Lithic.duration(90); easing.type: Easing.InQuad }
        ScriptAction { script: root.take() }
        NumberAnimation { target: root; property: "ink"; to: 1; duration: Lithic.duration(160); easing.type: Easing.OutQuad }
    }

    function answer(verdict) {
        if (root.heldId === "" || !root.shown || swap.running)
            return;
        if (Logic.choices(root.held.options).indexOf(verdict) < 0)
            return;
        if (verdict !== "deny" && !root.ready)
            return;
        root.answered(root.heldId, verdict);
    }
    function step(delta) {
        const stops = choices.stops();
        if (stops.length === 0)
            return;
        let at = -1;
        for (let i = 0; i < stops.length; i++) {
            if (stops[i].activeFocus)
                at = i;
        }
        const next = at < 0 ? (delta > 0 ? 0 : stops.length - 1) : (at + delta + stops.length) % stops.length;
        stops[next].forceActiveFocus(Qt.TabFocusReason);
    }
    function key(event) {
        switch (event.key) {
        case Qt.Key_Escape:
            root.answer("deny");
            break;
        case Qt.Key_Tab:
            root.step(event.modifiers & Qt.ShiftModifier ? -1 : 1);
            break;
        case Qt.Key_Backtab:
            root.step(-1);
            break;
        case Qt.Key_Left:
            strip.scrollBy(-64 * root.u, false);
            break;
        case Qt.Key_Right:
            strip.scrollBy(64 * root.u, false);
            break;
        case Qt.Key_Up:
            if (!root.plan)
                return;
            planBox.scrollBy(-40 * root.u);
            break;
        case Qt.Key_Down:
            if (!root.plan)
                return;
            planBox.scrollBy(40 * root.u);
            break;
        case Qt.Key_PageUp:
            if (!root.plan)
                return;
            planBox.scrollBy(-planBox.page);
            break;
        case Qt.Key_PageDown:
            if (!root.plan)
                return;
            planBox.scrollBy(planBox.page);
            break;
        case Qt.Key_Home:
            if (root.plan)
                planBox.scrollBy(-1e6);
            else
                strip.toStart();
            break;
        case Qt.Key_End:
            if (root.plan)
                planBox.scrollBy(1e6);
            else
                strip.toEnd();
            break;
        case Qt.Key_Return:
        case Qt.Key_Enter:
        case Qt.Key_Space:
            // swallowed here: only a choice that holds the focus answers to them
            break;
        default:
            return;
        }
        event.accepted = true;
    }

    Countdown {
        id: countdown
        expires: Number(root.held.expires || 0)
        running: root.shown && root.ticking
    }

    Item {
        id: slip

        readonly property real travel: root.form.travel * root.u * (1 - root.arrive)
        readonly property bool sideways: root.place === "top-right" || root.place === "bottom-right"

        width: root.width
        height: root.drawnHeight
        opacity: Math.max(0, Math.min(1, root.arrive * 2.5))
        scale: root.material ? 0.94 + 0.06 * root.arrive : 1
        transformOrigin: slip.sideways ? Item.Right : root.place === "top" ? Item.Top : Item.Bottom
        transform: Translate {
            x: slip.sideways ? slip.travel : 0
            y: slip.sideways ? 0 : root.place === "top" ? -slip.travel : slip.travel
        }

        Repeater {
            model: root.form.shadows

            delegate: RectangularShadow {
                required property var modelData

                anchors.fill: parent
                offset.y: modelData.y * root.u
                blur: modelData.blur * root.u
                spread: modelData.spread * root.u
                radius: Lithic.cornerRadius(LithicTokens.cut.large * root.u, slip.width, slip.height)
                color: Lithic.alpha(Lithic.scrim, Lithic.dark ? modelData.dark : modelData.light)
            }
        }

        // Lithic's slip keeps two corners square, as its notification does
        CutRect {
            anchors.fill: parent
            cut: LithicTokens.cut.large
            cutTopRight: root.lithic ? 0 : LithicTokens.cut.large
            cutBottomLeft: root.lithic ? 0 : LithicTokens.cut.large
            fill: root.plane
            strokeColor: root.planeStroke
            strokeWidth: Qt.colorEqual(root.planeStroke, "transparent") ? 0 : root.hairline
        }
        // Fluent's second, inner outline
        CutRect {
            visible: root.fluent
            anchors.fill: parent
            anchors.margins: root.hairline
            cut: LithicTokens.cut.large
            strokeColor: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.06 : 0.05)
            strokeWidth: root.hairline
        }

        FocusScope {
            id: keys

            anchors.fill: parent
            focus: true
            Keys.onPressed: event => root.key(event)

            Item {
                id: body

                x: root.pad
                y: Math.round((root.form.pad - 4) * root.u)
                width: slip.width - root.pad * 2
                height: slip.height - body.y
                opacity: root.ink
                clip: root.drawnHeight < root.targetHeight - 0.5

                Column {
                    id: content

                    width: parent.width
                    spacing: 0

                    // who asks, how many wait, and for how long
                    Item {
                        width: parent.width
                        height: Math.round(24 * root.u)

                        CutRect {
                            id: mark
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.round(20 * root.u)
                            height: width
                            cut: LithicTokens.cut.token
                            fill: Lithic.sel

                            Text {
                                anchors.centerIn: parent
                                text: "鬼"
                                color: Lithic.onSel
                                font.family: Lithic.font.sans
                                font.weight: Font.Bold
                                font.pixelSize: Math.round(12 * root.u)
                                renderType: Text.NativeRendering
                            }
                        }
                        Label {
                            id: who
                            anchors.left: mark.right
                            anchors.leftMargin: Math.round(9 * root.u)
                            anchors.verticalCenter: parent.verticalCenter
                            // the count and the countdown are never the part cut short
                            width: Math.min(implicitWidth, remaining.x - x - queue.width - Math.round(10 * root.u))
                            readonly property string asker: String(root.held.requester || "").trim()
                            readonly property string line: who.asker !== "" ? I18n.tr("Asked by %1").arg(who.asker) : I18n.tr("Oni")
                            text: root.lithic ? who.line.toUpperCase() : who.line
                            typeRole: root.lithic ? "mono" : "caption"
                            inkRole: "fg2"
                            font.letterSpacing: root.lithic ? 1.2 * root.u : 0
                        }
                        Label {
                            id: queue
                            anchors.left: who.right
                            anchors.verticalCenter: parent.verticalCenter
                            visible: root.count > 1
                            width: visible ? implicitWidth : 0
                            readonly property string line: " · " + I18n.tr("%1 of %2").arg(1).arg(root.count)
                            text: root.lithic ? queue.line.toUpperCase() : queue.line
                            typeRole: who.typeRole
                            inkRole: "fg2"
                            numeric: true
                            font.letterSpacing: who.font.letterSpacing
                            elide: Text.ElideNone
                        }
                        Label {
                            id: remaining
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            text: root.lithic ? countdown.text.toUpperCase() : countdown.text
                            typeRole: root.lithic ? "mono" : "caption"
                            // the last ten seconds take one step of colour and hold it
                            ink: countdown.closing ? Lithic.amber : Lithic.fg3
                            numeric: true
                            font.letterSpacing: root.lithic ? 1.2 * root.u : 0
                        }
                    }

                    Item { width: 1; height: Math.round(8 * root.u) }

                    // what shape of question it is, when it is not a plain tool
                    Item {
                        width: parent.width
                        height: root.tag !== "" ? Math.round(20 * root.u) : 0
                        visible: root.tag !== ""

                        Row {
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: Math.round(6 * root.u)

                            Glyph {
                                height: tagLabel.height
                                name: root.tagGlyph
                                size: 16
                                ink: root.kind === "explicit" ? Lithic.amber : Lithic.fg2
                            }
                            Label {
                                id: tagLabel
                                text: root.lithic ? root.tag.toUpperCase() : root.tag
                                typeRole: root.lithic ? "mono" : "caption"
                                inkRole: "fg2"
                                font.letterSpacing: root.lithic ? 1.2 * root.u : 0
                            }
                        }
                    }
                    Item { width: 1; height: root.tag !== "" ? Math.round(4 * root.u) : 0 }

                    Label {
                        width: parent.width
                        text: String(root.held.title || "")
                        typeRole: "title"
                        wrapMode: Text.WordWrap
                        maximumLineCount: 3
                    }

                    Item { width: 1; height: strip.visible || root.plan ? Math.round(10 * root.u) : 0 }

                    // the steps of a plan and the apps they touch
                    Column {
                        id: planBox

                        readonly property real maxHeight: Math.round(148 * root.u)
                        readonly property real inset: Math.round(13 * root.u)
                        readonly property real pad: Math.round(10 * root.u)
                        readonly property real page: stepsView.height * 0.9
                        readonly property bool overflow: stepsColumn.height > planBox.maxHeight + 0.5
                        // Only a scroll the reader made counts; a list that is
                        // shown from the top never starts at its end.
                        property bool reached: false
                        readonly property bool read: !planBox.overflow || planBox.reached
                        readonly property bool hinting: planBox.overflow && !planBox.reached

                        width: parent.width
                        visible: root.plan
                        height: root.plan ? implicitHeight : 0
                        spacing: 0

                        function reset() {
                            stepsView.contentY = 0;
                            planBox.reached = false;
                        }
                        function settle() {
                            if (planBox.overflow && !planBox.reached && stepsView.contentY >= stepsView.contentHeight - stepsView.height - 0.5) {
                                root.easeNext();
                                planBox.reached = true;
                            }
                        }
                        function scrollBy(distance) {
                            const most = Math.max(0, stepsView.contentHeight - stepsView.height);
                            stepsView.contentY = Math.max(0, Math.min(most, stepsView.contentY + distance));
                            planBox.settle();
                        }

                        Flow {
                            width: parent.width
                            spacing: Math.round(6 * root.u)
                            visible: root.plan && root.planned.apps.length > 0

                            Repeater {
                                model: root.plan ? root.planned.apps : []

                                delegate: Item {
                                    id: chip

                                    required property string modelData

                                    width: Math.min(chipText.implicitWidth + Math.round(20 * root.u), planBox.width)
                                    height: Math.round(24 * root.u)

                                    CutRect {
                                        anchors.fill: parent
                                        cut: LithicTokens.cut.token
                                        fill: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.08 : 0.06)
                                        strokeColor: root.wellStroke
                                        strokeWidth: Qt.colorEqual(root.wellStroke, "transparent") ? 0 : root.hairline
                                    }
                                    Label {
                                        id: chipText
                                        anchors.centerIn: parent
                                        width: Math.min(implicitWidth, chip.width - Math.round(20 * root.u))
                                        text: chip.modelData
                                        typeRole: "caption"
                                        inkRole: "fg"
                                    }
                                }
                            }
                        }
                        Item { width: 1; height: root.plan && root.planned.apps.length > 0 ? Math.round(8 * root.u) : 0 }

                        Item {
                            width: parent.width
                            height: stepsView.height + planBox.pad * 2

                            CutRect {
                                anchors.fill: parent
                                cut: LithicTokens.cut.small
                                fill: root.well
                                strokeColor: root.wellStroke
                                strokeWidth: Qt.colorEqual(root.wellStroke, "transparent") ? 0 : root.hairline
                            }

                            Flickable {
                                id: stepsView

                                x: planBox.inset
                                y: planBox.pad
                                width: parent.width - planBox.inset * 2
                                height: Math.min(stepsColumn.height, planBox.maxHeight)
                                contentWidth: width
                                contentHeight: stepsColumn.height
                                interactive: planBox.overflow
                                boundsBehavior: Flickable.StopAtBounds
                                clip: true
                                onContentYChanged: planBox.settle()

                                Column {
                                    id: stepsColumn
                                    width: stepsView.width
                                    spacing: Math.round(6 * root.u)

                                    Repeater {
                                        model: root.plan ? root.planned.steps : []

                                        delegate: Row {
                                            id: stepRow

                                            required property var modelData

                                            width: stepsColumn.width
                                            spacing: Math.round(8 * root.u)

                                            Label {
                                                id: stepNumber
                                                width: Math.round(22 * root.u)
                                                horizontalAlignment: Text.AlignRight
                                                text: String(stepRow.modelData.number)
                                                typeRole: "mono"
                                                inkRole: "fg3"
                                                numeric: true
                                            }
                                            Label {
                                                width: stepRow.width - stepNumber.width - stepRow.spacing
                                                text: Logic.plain(stepRow.modelData.words)
                                                typeRole: "detail"
                                                inkRole: "fg"
                                                wrapMode: Text.WordWrap
                                                maximumLineCount: 3
                                            }
                                        }
                                    }
                                }
                            }
                        }
                        Item { width: 1; height: planBox.hinting ? Math.round(6 * root.u) : 0 }
                        Label {
                            width: parent.width
                            visible: planBox.hinting
                            text: I18n.tr("Scroll to the end of the steps to allow the plan.")
                            typeRole: "caption"
                            inkRole: "fg2"
                        }
                    }

                    SubjectStrip {
                        id: strip
                        width: parent.width
                        visible: String(root.held.subject || "") !== "" && !root.plan
                        text: String(root.held.subject || "")
                        hint: root.gated ? I18n.tr("Scroll to the end of the command to allow it.") : ""
                        well: root.well
                        wellStroke: root.wellStroke
                        rule: root.rule
                    }

                    Item {
                        width: 1
                        height: root.risky || root.details.length > 0 ? Math.round(10 * root.u) : 0
                    }

                    Row {
                        width: parent.width
                        visible: root.risky
                        spacing: Math.round(8 * root.u)

                        Flake {
                            id: riskFlake
                            y: Math.round((risk.lineHeight - height) / 2)
                            tone: "failed"
                            size: LithicTokens.size.flakeNominal * root.u
                        }
                        Label {
                            id: risk
                            width: parent.width - riskFlake.width - parent.spacing
                            text: I18n.tr("High risk. Read it through before you allow it.")
                            typeRole: "detail"
                            inkRole: "fg"
                            wrapMode: Text.WordWrap
                            maximumLineCount: 2
                        }
                    }

                    Item {
                        width: 1
                        height: root.risky && root.details.length > 0 ? Math.round(4 * root.u) : 0
                    }

                    Flickable {
                        id: detailView
                        width: parent.width
                        height: Math.min(detailColumn.height, Math.round(144 * root.u))
                        visible: root.details.length > 0
                        contentHeight: detailColumn.height
                        interactive: detailColumn.height > detailView.height
                        boundsBehavior: Flickable.StopAtBounds
                        clip: true

                        Column {
                            id: detailColumn
                            width: detailView.width
                            spacing: Math.round(2 * root.u)

                            Repeater {
                                model: root.detailsShown

                                delegate: Label {
                                    required property int index
                                    width: detailColumn.width
                                    text: Logic.plain(root.details[index])
                                    typeRole: "detail"
                                    wrapMode: Text.WordWrap
                                    maximumLineCount: root.allDetails ? 6 : 2
                                }
                            }
                        }
                    }

                    // the rest of the detail, on request
                    Item {
                        id: more
                        readonly property int hidden: root.details.length - root.detailsShown
                        width: parent.width
                        height: more.hidden > 0 ? Math.round(24 * root.u) : 0
                        visible: more.hidden > 0

                        Row {
                            anchors.bottom: parent.bottom
                            spacing: Math.round(2 * root.u)

                            Label {
                                id: moreLabel
                                text: more.hidden === 1 ? I18n.tr("Show 1 more line") : I18n.tr("Show %1 more lines").arg(more.hidden)
                                typeRole: "caption"
                                ink: moreHover.hovered ? Lithic.fg : Lithic.fg2
                                font.underline: moreHover.hovered
                            }
                            Glyph {
                                height: moreLabel.height
                                name: "expand_more"
                                size: 16
                                ink: moreLabel.ink
                            }
                        }
                        HoverHandler {
                            id: moreHover
                            cursorShape: Qt.PointingHandCursor
                        }
                        TapHandler {
                            onTapped: {
                                root.easeNext();
                                root.allDetails = true;
                            }
                        }
                    }

                    Item { width: 1; height: Math.round(12 * root.u) }

                    Rectangle {
                        width: parent.width
                        height: Qt.colorEqual(root.rule, "transparent") ? 0 : root.hairline
                        color: root.rule
                    }

                    Item { width: 1; height: Math.round(12 * root.u) }

                    ChoiceRow {
                        id: choices
                        width: parent.width
                        options: root.held.options || []
                        risky: root.risky
                        ready: root.ready
                        onChosen: verdict => root.answer(verdict)
                    }

                    Item {
                        width: parent.width
                        height: root.error !== "" ? refusal.height + Math.round(8 * root.u) : 0
                        visible: root.error !== ""

                        Label {
                            id: refusal
                            anchors.bottom: parent.bottom
                            width: parent.width
                            text: root.error
                            typeRole: "detail"
                            ink: Lithic.jasper
                            wrapMode: Text.WordWrap
                            maximumLineCount: 3
                        }
                    }
                }
            }
        }
    }
}
