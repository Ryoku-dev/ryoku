pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../parts"

// the last step: the general stands on the right, the left sums up what was chosen and
// offers the three ways back in. The footer's Finish is the page's one gold action
Item {
    id: page

    required property var host

    readonly property int side: width >= 1040 ? LithicTokens.space.s6 : LithicTokens.space.s5
    readonly property real heroWidth: Math.round(width * 0.40)
    readonly property real columnWidth: Math.max(0, Math.min(560, width - heroWidth - side - kanji.width / 2 - LithicTokens.space.s4))

    // an id as people read it: kairos is Kairos, iris is the bar style called Shima
    function titled(id) {
        var s = String(id || "");
        if (s === "")
            return I18n.tr("Default");
        if (s === "iris")
            return "Shima";
        return s.split(/[-_]/).map(w => w.charAt(0).toUpperCase() + w.slice(1)).join(" ");
    }

    function enter() {
        hero.develop();
        head.enter();
        kanji.enter();
        summaryRise.play();
        actionsRise.play();
    }

    Tategaki {
        id: kanji
        text: "始"
        x: Math.round(hero.x - width / 2)
        anchors.verticalCenter: parent.verticalCenter
    }

    Hero {
        id: hero
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.right: parent.right
        width: page.heroWidth
        figure: "general"
        pointer: page.host.pointer
        scan: page.host.scan
    }

    Column {
        id: column
        x: page.side
        width: page.columnWidth
        anchors.verticalCenter: parent.verticalCenter
        spacing: LithicTokens.space.s5

        Head {
            id: head
            width: column.width
            number: "06"
            title: I18n.tr("The desktop is yours")
            titleSize: page.width >= 1040 ? 56 : 48
            lead: I18n.tr("Change anything later in Settings. Super + K shows every shortcut.")
        }

        Label {
            id: summary
            width: column.width
            typeRole: "mono"
            inkRole: "fg2"
            wrapMode: Text.WordWrap
            text: I18n.tr("Subshell") + " " + page.titled(page.host.subshell) + "  ·  " + I18n.tr("Style") + " " + page.titled(page.host.design)
                  + "  ·  " + I18n.tr("Colours") + " " + (page.host.colours === "wallpaper" ? I18n.tr("Wallpaper") : I18n.tr("Ryoku"))
        }

        Flow {
            id: actions
            width: column.width
            spacing: LithicTokens.size.plaqueGap

            Plaque {
                kind: "line"
                glyph: "settings"
                text: I18n.tr("Open Settings")
                onClicked: page.host.run(["ryoku-shell", "hub", "open"])
            }

            Plaque {
                kind: "quiet"
                glyph: "storefront"
                text: I18n.tr("RyoStore")
                onClicked: page.host.run(["ryostore", "open", "discover"])
            }

            Plaque {
                kind: "quiet"
                glyph: "keyboard"
                text: I18n.tr("All shortcuts")
                onClicked: page.host.run(["ryoku-shell", "cheatsheet"])
            }
        }
    }

    Reveal {
        id: summaryRise
        item: summary
        order: 3
    }

    Reveal {
        id: actionsRise
        item: actions
        order: 4
    }
}
