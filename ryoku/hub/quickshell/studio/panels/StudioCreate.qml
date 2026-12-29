pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons

// Browsing reads the shipped examples. No project is created, changed or worn until
// a person chooses a starting point. Only the selected design has a running clock.
Item {
    id: root
    required property var projects
    required property var library
    signal build(string key, string name, bool play)
    signal choosePicture()
    signal openProjects()
    signal importRequested()

    property bool preparing: false
    property int category: 0
    property string picked: ""
    readonly property var collections: [
        ["dragon", "tidepool", "pond", "garden", "ascii", "press", "mesh", "aurora", "cosmos", "city"],
        ["fox", "morph", "puppet", "neon", "orbit", "frost", "oni"],
        ["plain", "paper", "crest", "root", "oni", "frost", "neon", "orbit"]
    ]
    readonly property var options: collections[category].map(k => projects.templates.find(t => t.id === k)).filter(t => !!t)
    readonly property var choice: options.find(t => t.id === picked) || options[0] || null
    readonly property string key: choice?.id || ""
    readonly property real gap: LithicTokens.space.s4
    readonly property bool compact: width < 1050 || height < 660
    readonly property bool busy: !!projects.working || projects.switching
    readonly property string hint: ({
        dragon: I18n.tr("Drag sideways to circle the dragon in 3D. Drag vertically to look down from above or return to its side. Watch it breathe and glance around on its own."),
        tidepool: I18n.tr("Drag the current through a school of jellyfish. Tap to send a pulse of light."),
        garden: I18n.tr("Tug the branches. Add your Aseprite frames and tune the wind and falling leaves."),
        pond: I18n.tr("Orbit the lantern bridge, zoom into the shrine or tap the water to make ripples."),
        ascii: I18n.tr("Turn the city through a moving field of characters. Adjust the type and contrast."),
        press: I18n.tr("Explore the pond through an ink screen. Change the grain or switch to dithering."),
        mesh: I18n.tr("Drag the colour stops to steer a looping gradient."),
        aurora: I18n.tr("Pan across the northern lights and tap the lake for a reflection."),
        city: I18n.tr("Orbit a neon street and change the weather, light and lens."),
        cosmos: I18n.tr("Drift through the stars. Change the camera and the density of the sky."),
        fox: I18n.tr("Watch a sleeping fox breathe. Open Layers to move its ears, tail and hanging stars."),
        morph: I18n.tr("Animate one silhouette into another. Change the two paths or add your own SVG."),
        puppet: I18n.tr("A garden of moving cutouts. Change the bones, wind and timing of each layer.")
    })[key] || (category === 1 ? I18n.tr("Edit the layers and their timing, then save the loop as a GIF.")
                              : I18n.tr("Keep your machine stats and team badge. Change the artwork, colours and foil."))
    onCategoryChanged: {
        picked = "";
        scroll.contentY = 0;
    }
    onVisibleChanged: if (visible) projects.showTemplates()
    Component.onCompleted: if (visible) projects.showTemplates()

    QtObject {
        id: sample
        property var data: null
        readonly property string dir: ""
    }
    FileView {
        path: root.visible && root.key ? Qt.resolvedUrl("../templates/" + root.key + ".json") : ""
        printErrors: false
        onPathChanged: sample.data = null
        onLoaded: {
            sample.data = JSON.parse(text());
            preview.playing = root.category !== 2;
            preview.back = false;
        }
        onLoadFailed: sample.data = null
    }
    StudioPreview {
        id: preview
        width: root.width - browser.width - root.gap * 2
        height: parent.height
        project: sample
        library: root.library
    }
    Item {
        id: browser
        anchors.right: parent.right
        width: Math.min(root.width * .56, 860)
        height: parent.height
        Row {
            id: actions
            spacing: LithicTokens.space.s2
            Plaque {
                small: root.compact
                kind: "line"
                text: I18n.tr("Picture or GIF")
                glyph: "add_photo_alternate"
                onClicked: root.choosePicture()
            }
            Plaque {
                small: root.compact
                kind: "quiet"
                text: I18n.tr("My designs")
                glyph: "folder_open"
                onClicked: root.openProjects()
            }
            Plaque {
                small: root.compact
                kind: "quiet"
                text: I18n.tr("Import")
                glyph: "file_open"
                onClicked: root.importRequested()
            }
        }
        Tabs {
            id: filters
            anchors.top: actions.bottom
            anchors.topMargin: root.compact ? LithicTokens.space.s1 : root.gap
            model: [I18n.tr("Playable"), I18n.tr("GIF loops"), I18n.tr("Classic")]
            currentIndex: root.category
            onActivated: index => root.category = index
        }
        Flickable {
            id: scroll
            anchors.top: filters.bottom
            anchors.topMargin: root.gap
            anchors.bottom: selection.top
            anchors.bottomMargin: root.gap
            width: parent.width
            boundsBehavior: Flickable.StopAtBounds
            contentHeight: tiles.height + root.gap
            clip: true
            Grid {
                id: tiles
                width: scroll.width - root.gap
                spacing: root.gap
                columns: width < 620 ? 3 : 4
                Repeater {
                    model: root.options
                    delegate: TemplateTile {
                        required property var modelData
                        width: Math.floor((tiles.width + tiles.spacing) / tiles.columns) - tiles.spacing
                        template: modelData
                        selected: root.key === modelData.id
                        onPicked: root.picked = modelData.id
                    }
                }
            }
        }
        ScrollRail {
            flickable: scroll
            anchors.right: scroll.right
            anchors.top: scroll.top
            anchors.bottom: scroll.bottom
        }
        Column {
            id: selection
            anchors.bottom: parent.bottom
            width: parent.width - root.gap
            spacing: LithicTokens.space.s2
            Label {
                width: parent.width
                typeRole: "title"
                text: root.choice ? I18n.tr(root.choice.name) : I18n.tr("Choose a design")
                elide: Text.ElideRight
            }
            Label {
                width: parent.width
                wrapMode: Text.Wrap
                elide: Text.ElideNone
                typeRole: "body"
                ink: root.projects.error ? Lithic.jasper : Lithic.fg2
                text: root.projects.error || (root.preparing ? I18n.tr("Preparing picture…") : root.choice ? root.hint : I18n.tr("You can also start with a picture or a blank canvas."))
            }
            Row {
                spacing: LithicTokens.space.s2
                Plaque {
                    kind: "gold"
                    glyph: "brush"
                    text: I18n.tr("Create design")
                    enabled: !!sample.data && !root.busy
                    onClicked: root.build(root.key, I18n.tr(root.choice.name), root.category !== 2)
                }
                Plaque {
                    kind: "quiet"
                    glyph: "add"
                    text: I18n.tr("Blank canvas")
                    enabled: !root.busy
                    onClicked: root.build("", I18n.tr("My card"), false)
                }
            }
        }
    }
}
