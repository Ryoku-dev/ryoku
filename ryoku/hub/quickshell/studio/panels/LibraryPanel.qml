pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../components"

// what can go on the card: shapes and icons by category, ready-made moving pieces, your own
// pictures, and text. A press adds one in the middle; dragged onto the card, it lands there
Item {
    id: root

    property var project: null
    property var library: null
    property var canvas: null
    property Item overlayParent: null

    readonly property var tabs: ["library", "animated", "pictures"]
    property string tab: "library"
    property int chip: 0
    property string resting: ""

    // the entry being dragged to the card, and where it is
    property var carried: null
    property point carriedAt: Qt.point(0, 0)
    signal pictureRequested()
    signal resourcesRequested()

    readonly property string query: search.text.trim()
    // the manifest's categories, its shapes first
    readonly property var categories: root.library
        ? root.library.categories.filter(c => c.id === "shapes").concat(root.library.categories.filter(c => c.id !== "shapes")) : []

    // each entry: { kind, src, name, motion, art (url), photo, credit (a library item id or "") }
    readonly property var shown: {
        if (!root.library)
            return [];
        var q = root.query.toLowerCase();
        if (root.tab === "animated")
            return root.library.animated
                .filter(a => q === "" || String(a.name).toLowerCase().indexOf(q) >= 0)
                .map(a => ({ kind: a.kind, src: a.src, name: a.name, motion: a.motion, art: root.library.url(a.src), photo: false, credit: a.src }));
        if (root.tab === "pictures") {
            var data = root.project && root.project.data ? root.project.data : null;
            if (!data)
                return [];
            // every picture this project imported, still listed after its layers are gone
            return Object.keys(data.assets || {}).map((src, i) => {
                var used = data.layers.find(l => l.kind === "image" && l.src === src);
                var name = used ? used.name : I18n.tr("Picture %1").replace("%1", i + 1);
                return { kind: "image", src: src, name: name, motion: [], art: root.project.assetUrl(src), photo: true, credit: "" };
            }).filter(e => q === "" || e.name.toLowerCase().indexOf(q) >= 0);
        }
        if (root.categories.length === 0)
            return [];
        // a search looks through every category; the chips narrow browsing
        var found = root.library.search(root.query, root.query !== "" ? "" : root.categories[Math.min(root.chip, root.categories.length - 1)].id);
        return found.map(i => ({ kind: i.kind, src: i.id, name: i.name, motion: [], art: root.library.url(i.id), photo: false, credit: i.id }));
    }

    // `at` is where on the canvas it was let go, or null for the middle of its plane
    function add(entry, at) {
        if (!root.project || !root.project.data || !entry)
            return;
        var spec = Object.assign({ kind: entry.kind, src: entry.src, name: entry.name }, root.canvas.spotFor(at || null));
        if (entry.motion && entry.motion.length > 0)
            spec.motion = entry.motion;
        root.project.addLayer(spec);
    }
    function addText() {
        root.project.addLayer(Object.assign({ kind: "text", text: I18n.tr("Your words"), font: "display" }, root.canvas.spotFor(null)));
    }

    Column {
        id: head
        width: parent.width
        spacing: LithicTokens.space.s3

        Item {
            width: parent.width
            height: search.height
            Search {
                id: search
                width: parent.width - textPlaque.width - LithicTokens.space.s2
                placeholderText: root.tab === "pictures" ? I18n.tr("Search your pictures") : I18n.tr("Search shapes and icons")
                accessibleName: I18n.tr("Search the library")
                Keys.onEscapePressed: search.text = ""
                Keys.onDownPressed: grid.forceActiveFocus()
            }
            Plaque {
                id: textPlaque
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                small: true
                kind: "quiet"
                glyph: "title"
                text: I18n.tr("Text")
                accessibleName: I18n.tr("Add text")
                enabled: !!root.project && !!root.project.data
                onClicked: root.addText()
            }
        }

        Segmented {
            width: parent.width
            model: [I18n.tr("Library"), I18n.tr("Animated"), I18n.tr("Yours")]
            Binding on currentIndex {
                value: root.tabs.indexOf(root.tab)
            }
            accessibleName: I18n.tr("What to add")
            onActivated: index => {
                root.tab = root.tabs[index];
                grid.currentIndex = 0;
            }
        }

        Flickable {
            visible: root.tab === "library" && root.query === ""
            width: parent.width
            height: chips.implicitHeight
            contentWidth: chips.implicitWidth
            flickableDirection: Flickable.HorizontalFlick
            boundsBehavior: Flickable.StopAtBounds
            clip: true
            Filters {
                id: chips
                width: implicitWidth
                model: root.categories.map(c => I18n.tr(c.label))
                Binding on currentIndex {
                    value: root.chip
                }
                accessibleName: I18n.tr("Category")
                onActivated: index => {
                    root.chip = index;
                    grid.currentIndex = 0;
                }
            }
        }

        Item {
            visible: root.tab === "pictures"
            width: parent.width
            height: importPlaque.height
            Plaque {
                id: importPlaque
                small: true
                kind: "line"
                glyph: "add_photo_alternate"
                text: I18n.tr("Add a picture or GIF")
                busy: !!root.project && root.project.busy
                enabled: !!root.project && root.project.projectId !== "" && !root.project.busy
                onClicked: root.pictureRequested()
            }
        }
    }

    GridView {
        id: grid
        anchors.top: head.bottom
        anchors.topMargin: LithicTokens.space.s3
        anchors.bottom: foot.top
        anchors.bottomMargin: LithicTokens.space.s2
        width: parent.width - LithicTokens.space.s3
        readonly property int columns: Math.max(1, Math.floor(width / 72))
        cellWidth: Math.floor(width / columns)
        cellHeight: cellWidth
        model: root.shown
        clip: true
        reuseItems: true
        cacheBuffer: cellHeight * 2
        boundsBehavior: Flickable.StopAtBounds
        activeFocusOnTab: true
        keyNavigationEnabled: true
        Accessible.role: Accessible.List
        Accessible.name: I18n.tr("Library")
        Keys.onReturnPressed: root.add(root.shown[grid.currentIndex])
        Keys.onEnterPressed: root.add(root.shown[grid.currentIndex])
        Keys.onSpacePressed: root.add(root.shown[grid.currentIndex])
        onCurrentIndexChanged: if (grid.activeFocus && root.shown[grid.currentIndex]) root.resting = root.shown[grid.currentIndex].credit

        delegate: Item {
            id: cell
            required property var modelData
            required property int index
            readonly property bool current: grid.activeFocus && grid.currentIndex === cell.index
            width: grid.cellWidth
            height: grid.cellHeight
            Accessible.role: Accessible.Button
            Accessible.name: cell.modelData.name

            FocusRing {
                x: plate.x - outset
                y: plate.y - outset
                width: plate.width + outset * 2
                height: plate.height + outset * 2
                cut: plate.cut
                keyboardFocusVisible: cell.current
            }
            CutRect {
                id: plate
                anchors.fill: parent
                anchors.margins: LithicTokens.space.s1
                cut: LithicTokens.cut.small
                fill: tap.pressed ? Lithic.pressRow(Lithic.field) : hover.hovered ? Lithic.hoverPlane(Lithic.field) : Lithic.field
                strokeColor: Lithic.vein
                strokeWidth: Lithic.style.size.hairline
                Image {
                    id: art
                    anchors.fill: parent
                    anchors.margins: cell.modelData.photo ? LithicTokens.space.s1 : LithicTokens.space.s3
                    visible: cell.modelData.photo
                    source: cell.modelData.art
                    sourceSize.width: 128
                    sourceSize.height: 128
                    fillMode: cell.modelData.photo ? Image.PreserveAspectCrop : Image.PreserveAspectFit
                    asynchronous: true
                }
                MultiEffect {
                    anchors.fill: art
                    visible: !cell.modelData.photo
                    source: art
                    colorization: 1
                    colorizationColor: Lithic.fg
                }
                Glyph {
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.margins: LithicTokens.space.s1
                    visible: cell.modelData.motion.length > 0
                    name: "animation"
                    size: 14
                    ink: Lithic.fg3
                }
            }
            HoverHandler {
                id: hover
                cursorShape: Qt.PointingHandCursor
                onHoveredChanged: root.resting = hovered ? cell.modelData.credit : (root.resting === cell.modelData.credit ? "" : root.resting)
            }
            TapHandler {
                id: tap
                onTapped: {
                    grid.currentIndex = cell.index;
                    root.add(cell.modelData, null);
                }
            }
            DragHandler {
                id: carry
                target: null
                // sideways takes it to the card; up and down still scrolls the list
                yAxis.enabled: carry.active
                dragThreshold: 12
                onActiveChanged: {
                    if (carry.active) {
                        root.carried = cell.modelData;
                        return;
                    }
                    var entry = root.carried;
                    root.carried = null;
                    var at = root.canvas.mapFromItem(null, carry.centroid.scenePosition.x, carry.centroid.scenePosition.y);
                    if (entry && root.canvas.contains(at))
                        root.add(entry, at);
                }
                onCentroidChanged: if (carry.active) root.carriedAt = carry.centroid.scenePosition
            }
        }
    }
    ScrollRail {
        flickable: grid
        anchors.top: grid.top
        anchors.bottom: grid.bottom
        anchors.right: parent.right
    }

    Empty {
        anchors.centerIn: grid
        width: Math.min(grid.width, 320)
        visible: grid.count === 0 && !!root.library
        glyph: root.tab === "pictures" ? "add_photo_alternate" : "search_off"
        title: root.tab === "pictures" ? I18n.tr("No pictures yet") : I18n.tr("Nothing matches")
        body: root.tab === "pictures"
            ? I18n.tr("Add a PNG, JPEG, WebP or GIF. Moving pictures keep moving on the card.")
            : I18n.tr("Try another word or category.")
    }

    // what the pointer carries, over everything
    Item {
        parent: root.overlayParent || root
        visible: !!root.carried
        x: root.carriedAt.x - width / 2
        y: root.carriedAt.y - height / 2
        width: 72
        height: 72
        opacity: 0.8
        Image {
            id: ghost
            anchors.fill: parent
            visible: !!root.carried && root.carried.photo
            source: root.carried ? root.carried.art : ""
            sourceSize: Qt.size(144, 144)
            fillMode: Image.PreserveAspectFit
        }
        MultiEffect {
            anchors.fill: ghost
            visible: !!root.carried && !root.carried.photo
            source: ghost
            colorization: 1
            colorizationColor: Lithic.sel
        }
    }

    Plaque {
        id: sites
        anchors.bottom: parent.bottom
        width: parent.width
        small: true
        kind: "quiet"
        glyph: "travel_explore"
        text: I18n.tr("Bring in from other sites")
        onClicked: root.resourcesRequested()
    }
    Label {
        id: foot
        anchors.bottom: sites.top
        anchors.bottomMargin: LithicTokens.space.s1
        width: parent.width
        text: root.resting !== "" && root.library ? root.library.credit(root.resting)
            : I18n.tr("Press to add, or drag onto the card")
        typeRole: "caption"
        inkRole: "fg3"
        textFormat: Text.PlainText
        wrapMode: Text.Wrap
        elide: Text.ElideNone
        maximumLineCount: 2
    }
}
