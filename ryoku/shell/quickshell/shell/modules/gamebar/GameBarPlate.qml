import QtQuick
import Quickshell.Widgets
import Lithic

// clippingrect because StageClip's MultiEffect mask loves blanking images on style switch
// keep decodeSize fixed too so changing scale doesn't churn the pixmap cache
Item {
    id: root

    property url source
    property string glyph: ""
    property string placeholder: ""
    property int cut: LithicTokens.cut.small
    property color plane: Lithic.field
    property int decodeSize: 128
    property real artZoom: 1
    default property alias content: overlay.data

    readonly property bool hasImage: image.status === Image.Ready
    readonly property real _scale: Lithic.scaleOf(root)
    readonly property var _style: Lithic.styleOf(root)
    readonly property bool _rounded: root._style.shape === "round"
    readonly property real _clipRadius: root._rounded
        ? Lithic.cornerRadius(root.cut * root._scale, root.width, root.height, root._style.id)
        : 0

    property int _retryCount: 0
    property url _activeSource: root.source

    onSourceChanged: {
        retryTimer.stop();
        root._retryCount = 0;
        root._activeSource = root.source;
    }

    Timer {
        id: retryTimer
        onTriggered: {
            const raw = String(root.source || "");
            if (raw.length === 0)
                return;
            root._activeSource = "";
            const sep = raw.indexOf("?") >= 0 ? "&" : "?";
            root._activeSource = raw + sep + "_r=" + root._retryCount;
        }
    }

    CutRect {
        anchors.fill: parent
        fill: root.plane
        cut: root.cut
    }

    ClippingRectangle {
        anchors.fill: parent
        visible: root.hasImage
        color: "transparent"
        radius: root._clipRadius

        Image {
            id: image
            anchors.fill: parent
            source: root._activeSource
            sourceSize.width: root.decodeSize
            sourceSize.height: root.decodeSize
            asynchronous: true
            cache: true
            smooth: true
            fillMode: Image.PreserveAspectCrop
            scale: root.artZoom
            onStatusChanged: {
                if (status === Image.Ready) {
                    retryTimer.stop();
                    root._retryCount = 0;
                } else if (status === Image.Error) {
                    const raw = String(root.source || "");
                    if ((raw.startsWith("https://") || raw.startsWith("http://")) && root._retryCount < 3) {
                        root._retryCount++;
                        retryTimer.interval = root._retryCount * 3000;
                        retryTimer.restart();
                    }
                }
            }
        }
    }

    Glyph {
        anchors.centerIn: parent
        visible: !root.hasImage && root.glyph.length > 0
        name: root.glyph
        size: Math.round(Math.min(root.width, root.height) * 0.42 / root._scale)
        ink: Lithic.fg3
    }

    Label {
        anchors.centerIn: parent
        visible: !root.hasImage && root.glyph.length === 0 && root.placeholder.length > 0
        text: root.placeholder
        typeRole: "title"
        inkRole: "fg2"
    }

    CutRect {
        anchors.fill: parent
        fill: "transparent"
        strokeColor: Lithic.vein
        strokeWidth: LithicTokens.size.hairline
        cut: root.cut
    }

    Item {
        id: overlay
        anchors.fill: parent
    }
}
