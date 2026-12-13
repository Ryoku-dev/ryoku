pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../core"
import "../parts"

Item {
    id: page
    required property var host
    required property int panelIndex

    readonly property string kanji: "系"
    readonly property string title: T.tr("System")
    readonly property string lead: T.tr("Choose the distribution and kernel to install from the network.")
    readonly property string nextLabel: ""
    readonly property bool ownsNext: false
    readonly property string art: ""
    readonly property real u: page.host.unit
    readonly property var targets: Installer.facts?.targets || []
    readonly property var distros: page.targets.filter((t, i, all) => all.findIndex(d => d.variant === t.variant) === i)
    readonly property var kernels: page.targets.filter(t => t.variant === page.variant)
    readonly property var selection: page.targets.find(t => t.id === Installer.answers.target)
    readonly property string variant: String(page.selection?.variant || "")
    readonly property string problem: Installer.targetError || (Installer.selecting
        ? T.tr("Checking the selected system")
        : !page.selection ? T.tr("Choose a distribution and kernel") : "")
    readonly property real rowHeight: Math.round(Math.max(40 * page.u, Math.min(88 * page.u,
        (page.host.safeBottom - page.host.safeTop - 228 * page.u) / Math.max(1, page.distros.length))))
    property bool kernelFocus: false

    focus: true

    function enter() {
        head.enter();
        page.sync();
    }
    function leave() {}
    function sync() {
        page.host.blockNext = page.problem.length > 0;
        page.host.nextHint = page.problem;
    }
    onProblemChanged: page.sync()
    Component.onCompleted: page.sync()

    function choose(t, kernel) {
        if (!t || Installer.selecting)
            return;
        page.kernelFocus = kernel;
        if (!kernel && t.variant === page.variant)
            return;
        Installer.chooseTarget(t.id);
    }

    Keys.onPressed: event => {
        if (!page.host.current)
            return;
        if (event.key === Qt.Key_Left || event.key === Qt.Key_Right || event.key === Qt.Key_Tab) {
            page.kernelFocus = !!page.selection && (event.key === Qt.Key_Tab ? !page.kernelFocus : event.key === Qt.Key_Right);
        } else if (event.key === Qt.Key_Up || event.key === Qt.Key_Down) {
            const list = page.kernelFocus ? page.kernels : page.distros;
            const current = list.findIndex(t => page.kernelFocus ? t.id === Installer.answers.target : t.variant === page.variant);
            const next = Math.max(0, Math.min(list.length - 1, current + (event.key === Qt.Key_Up ? -1 : 1)));
            page.choose(list[next], page.kernelFocus);
        } else {
            return;
        }
        event.accepted = true;
    }

    ChapterHead {
        id: head
        x: page.host.col(1)
        y: page.host.safeTop
        width: page.host.span(1, 12)
        number: page.panelIndex + 1
        kanji: page.kanji
        title: page.title
        lead: page.lead
    }

    component Options: Column {
        id: options
        required property bool kernel
        required property var items
        y: head.y + Math.round(114 * page.u)
        width: page.host.span(1, 5)

        Label {
            text: options.kernel ? T.tr("Kernel") : T.tr("Distribution")
            typeRole: "label"
            inkRole: options.kernel === page.kernelFocus ? "sel" : "fg3"
            font.pixelSize: Math.round(15 * page.u)
            height: Math.round(34 * page.u)
        }
        Repeater {
            model: options.items
            Item {
                id: row
                required property var modelData
                required property int index
                width: options.width
                height: page.rowHeight
                readonly property bool selected: options.kernel ? row.modelData.id === Installer.answers.target
                    : row.modelData.variant === page.variant
                Accessible.name: name.text
                Accessible.role: Accessible.RadioButton
                Accessible.checked: row.selected
                Accessible.onPressAction: page.choose(row.modelData, options.kernel)
                Magnet { id: hover }
                TapHandler { onTapped: page.choose(row.modelData, options.kernel) }
                Rectangle {
                    width: parent.width
                    height: 1
                    color: row.selected || hover.hovered ? Lithic.sel : Lithic.vein
                }
                Label {
                    anchors.verticalCenter: parent.verticalCenter
                    text: String(row.index + 1).padStart(2, "0")
                    typeRole: "mono"
                    inkRole: row.selected ? "sel" : "fg3"
                }
                Label {
                    id: name
                    x: Math.round(48 * page.u)
                    width: row.width - x
                    anchors.verticalCenter: parent.verticalCenter
                    text: String(options.kernel ? row.modelData.kernelLabel : row.modelData.distro)
                    typeRole: "body"
                    inkRole: row.selected ? "sel" : "fg"
                    font.pixelSize: Math.round(22 * page.u)
                }
            }
        }
    }

    Options {
        id: systems
        x: page.host.col(1)
        kernel: false
        items: page.distros
    }
    Options {
        x: page.host.col(7)
        kernel: true
        items: page.kernels
    }
    Label {
        x: systems.x
        y: systems.y + systems.height + Math.round(16 * page.u)
        width: page.host.span(1, 11)
        text: page.problem || String(page.selection?.detail || "")
        inkRole: Installer.targetError || Installer.nixos ? "jasper" : "fg2"
        typeRole: "body"
        font.pixelSize: Math.round(16 * page.u)
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
