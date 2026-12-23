import QtQuick
import Lithic

// Lithic's layers in one window, each named by its role: the picture in look.md.
// LITHIC_CAPTURE_PATH saves it.
Rectangle {
    id: page
    width: 960
    height: 560
    color: Lithic.ground

    component Tag: Column {
        property string role: ""
        property string job: ""
        Label { text: parent.role; typeRole: "mono"; ink: Lithic.fg }
        Label { text: parent.job; typeRole: "caption"; ink: Lithic.fg2 }
    }

    // the side: its list lies on the window's ground, with no line between it and the page
    Tag { x: 24; y: 22; role: "ground"; job: "the window and its side" }
    CutRect {
        x: 16; y: 74; width: 200; height: 38
        part: "search"
        fill: Lithic.paint("search")
        Label { x: 14; anchors.verticalCenter: parent.verticalCenter; text: "Search"; typeRole: "label"; ink: Lithic.fg2 }
    }
    Column {
        x: 16; y: 126
        spacing: 2
        Repeater {
            model: ["Recent", "Documents", "Downloads", "Pictures", "Music"]
            CutRect {
                id: line
                required property string modelData
                required property int index
                width: 200; height: 34
                part: "nav"
                fill: index === 1 ? Lithic.paint("navOn") : "transparent"
                Glyph { x: 12; anchors.verticalCenter: parent.verticalCenter; name: "folder"; size: 18; ink: line.index === 1 ? Lithic.sel : Lithic.fg2 }
                Label { x: 40; anchors.verticalCenter: parent.verticalCenter; text: line.modelData; typeRole: "label"; ink: line.index === 1 ? Lithic.containerInk : Lithic.fg2 }
            }
        }
    }
    Tag { x: 24; y: 330; role: "container"; job: "chosen: the accent as a wash" }

    // the page
    Pane {
        x: 232; y: 12; width: page.width - 244; height: page.height - 12
        kind: "work"
        Tag { x: 24; y: 18; role: "stone2"; job: "the page, lighter than its side" }
        Plaque { x: 470; y: 18; width: 100; small: true; kind: "tonal"; text: "Share" }
        Plaque { x: 584; y: 18; width: 108; small: true; kind: "gold"; text: "New folder" }

        Row {
            x: 24; y: 84
            spacing: 14
            Repeater {
                model: 3
                Slab {
                    required property int index
                    width: 212; height: 150
                    Tag { role: "slab"; job: "a card on the page" }
                    CutRect {
                        y: 66; width: 80; height: 30
                        part: "button"
                        fill: Lithic.field
                    }
                    Tag { x: 92; y: 62; role: "field"; job: "a control" }
                }
            }
        }
        Slab {
            x: 24; y: 262; width: 664; height: 150
            Tag { role: "vein"; job: "a hairline inside a card" }
            Rectangle { y: 46; width: parent.width; height: 1; color: Lithic.vein }
            Tag { y: 58; role: "slab"; job: "rows of one card share its tone" }
        }
        Tag { x: 24; y: 436; role: "sel"; job: "the accent: the one main action, and small marks" }
        CutRect {
            x: 452; y: 380; width: 220; height: 140
            part: "menu"
            fill: Lithic.paint("menu")
            strokeColor: Lithic.paint("menuStroke")
            strokeWidth: 1
            Tag { x: 18; y: 14; role: "stone4"; job: "what floats over them" }
            CutRect {
                x: 8; y: 66; width: 204; height: 32
                part: "menuItem"
                fill: Lithic.paint("menuOn")
                Label { x: 12; anchors.verticalCenter: parent.verticalCenter; text: "Rename"; typeRole: "label"; ink: Lithic.paint("menuOnInk") }
            }
        }
    }

    Timer {
        interval: 700
        running: Lithic.environment("LITHIC_CAPTURE_PATH") !== ""
        onTriggered: page.grabToImage(r => { r.saveToFile(Lithic.environment("LITHIC_CAPTURE_PATH")); Qt.quit(); })
    }
}
