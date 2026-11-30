pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import QtQml.Models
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

    property int index: 0
    property int stamp: 0
    // Paths seen on disk. Image warns once per missing file, so only these reach it.
    property var present: ({})
    readonly property var found: root.candidates.filter(p => root.present[p] === true)

    function mark(path, ok) {
        if (root.present[path] === ok)
            return;
        const next = Object.assign({}, root.present);
        next[path] = ok;
        root.present = next;
    }

    function reload() {
        root.index = 0;
        root.stamp++;
        for (let i = 0; i < probes.count; i++)
            (probes.objectAt(i) as FileView).reload();
    }

    onCandidatesChanged: root.reload()
    onRevisionChanged: root.reload()
    onVisibleChanged: if (visible) root.reload()

    Instantiator {
        id: probes
        model: root.candidates
        delegate: FileView {
            required property string modelData
            path: modelData
            watchChanges: true
            printErrors: false
            onLoaded: root.mark(modelData, true)
            onLoadFailed: root.mark(modelData, false)
            onFileChanged: root.reload()
        }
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
        source: root.index < root.found.length
            ? "file://" + root.found[root.index] + "?r=" + root.stamp : ""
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
