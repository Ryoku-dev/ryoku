pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Quickshell.Io

// A person's profile picture, clipped to a circle. It looks for the picture in
// the places the desktop stack keeps it, first hit wins: the AccountsService
// icon (what login managers and GNOME or KDE settings write), then ~/.face and
// ~/.face.icon for a system without the accounts daemon. `hasImage` is false
// when none loads, so the caller keeps drawing its letter in that case.
Item {
    id: root

    property string userName: ""
    property string home: ""
    // Bump after the picture changed on disk to load it again.
    property int revision: 0

    readonly property bool hasImage: image.status === Image.Ready
    readonly property var candidates: {
        const list = [];
        if (root.userName !== "")
            list.push("/var/lib/AccountsService/icons/" + root.userName);
        if (root.home !== "") {
            list.push(root.home + "/.face");
            list.push(root.home + "/.face.icon");
        }
        return list;
    }

    // A candidate reaches Image only after its probe confirms it is readable.
    // A missing icon never becomes a file:// source, so Qt has no warning to
    // log on any reload. A file that exists but cannot be decoded still goes
    // to Image and keeps its real error.
    property bool asPresent: false
    property bool facePresent: false
    property bool faceIconPresent: false

    readonly property var available: {
        const list = [];
        if (root.asPresent && root.userName !== "")
            list.push("/var/lib/AccountsService/icons/" + root.userName);
        if (root.facePresent && root.home !== "")
            list.push(root.home + "/.face");
        if (root.faceIconPresent && root.home !== "")
            list.push(root.home + "/.face.icon");
        return list;
    }

    property int index: 0
    property int stamp: 0

    function reload(): void {
        root.index = 0;
        root.stamp++;
    }

    onCandidatesChanged: root.reload()
    onAvailableChanged: root.reload()
    onRevisionChanged: root.reload()
    onVisibleChanged: if (visible) root.reload()

    // Stable paths: each probe only follows its candidate, so a reload never
    // races an in-flight read or mistakes one candidate for another.
    FileView {
        id: asProbe
        path: root.userName !== "" ? "/var/lib/AccountsService/icons/" + root.userName : ""
        watchChanges: true
        printErrors: false
        onLoaded: root.asPresent = true
        onLoadFailed: root.asPresent = false
        onFileChanged: root.reload()
    }

    FileView {
        id: faceProbe
        path: root.home !== "" ? root.home + "/.face" : ""
        watchChanges: true
        printErrors: false
        onLoaded: root.facePresent = true
        onLoadFailed: root.facePresent = false
        onFileChanged: root.reload()
    }

    FileView {
        id: faceIconProbe
        path: root.home !== "" ? root.home + "/.face.icon" : ""
        watchChanges: true
        printErrors: false
        onLoaded: root.faceIconPresent = true
        onLoadFailed: root.faceIconPresent = false
        onFileChanged: root.reload()
    }

    Image {
        id: image
        anchors.fill: parent
        visible: false
        layer.enabled: true
        asynchronous: true
        cache: false
        fillMode: Image.PreserveAspectCrop
        sourceSize: Qt.size(Math.max(1, root.width) * 2, Math.max(1, root.height) * 2)
        // The query is ignored for a local file; it only makes each reload a new URL.
        source: root.index < root.available.length
            ? "file://" + root.available[root.index] + "?r=" + root.stamp : ""
        onStatusChanged: if (status === Image.Error) root.index++
    }

    Rectangle {
        id: mask
        anchors.fill: parent
        radius: width / 2
        visible: false
        layer.enabled: true
    }

    MultiEffect {
        anchors.fill: parent
        source: image
        maskEnabled: true
        maskSource: mask
        visible: root.hasImage
    }
}
