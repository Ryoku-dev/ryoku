import QtQuick

// The active item's own wallpaper change (Shells.wallpaperOverlay), drawn over one screen's picture
// and under everything else. It is loaded when the picture changes, reads `from`, `to`, `fit` and
// `screenName` from its parent, and is unloaded when it calls parent.done(). It takes no input.
Loader {
    id: root

    property Component overlay: null
    property url url
    property string fit
    property string screenName
    // false over a video, a live wallpaper, a stage or a layout: the picture changes as usual
    property bool allowed: true

    property url from
    property url to

    function done(): void {
        root.active = false;
    }

    // an overlay that never says done does not stay
    property Timer limit: Timer {
        running: root.active
        interval: 70000
        onTriggered: root.done()
    }

    active: false
    enabled: false
    sourceComponent: overlay

    // The address is "file://…?v=revision", and one new picture changes it twice (the path, then the
    // revision): only another file is a change, or the overlay would start over from the new picture.
    function file(address: url): string {
        return String(address).replace(/\?.*$/, "");
    }

    onUrlChanged: {
        if (file(url) === file(to)) {
            to = url;
            return;
        }
        root.active = false;
        from = to;
        to = url;
        root.active = allowed && overlay !== null && String(from) !== "";
    }
    onOverlayChanged: root.active = false
    onAllowedChanged: if (!allowed)
        root.active = false
}
