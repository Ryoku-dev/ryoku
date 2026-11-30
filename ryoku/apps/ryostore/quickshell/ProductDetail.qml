import QtQuick
import Ryoku.Ui
import Ryoku.Ui.Singletons
import Lithic as L
import "Singletons"
import "lib/store.js" as StoreLogic

FocusScope {
    id: detail

    property var item: null
    property bool open: false
    property rect originRect: Qt.rect(0, 0, 0, 0)
    property string busyKey: ""
    property string installStage: ""
    property string installProgressStage: ""
    property real installProgressDone: 0
    property real installProgressTotal: 0
    property string installErrorKey: ""
    property string installError: ""
    property bool reducedMotion: false
    // off by default: a product is shown as its author made it, and the dither is
    // a look you ask for (and the variant the install then fetches)
    property bool ditherOn: false
    readonly property bool hasDither: String(actionItem.artRaw || "") !== ""
    property real transitionProgress: open ? 1 : 0
    property int lightboxIndex: -1
    property bool lightboxActualPixels: false
    readonly property bool lightboxOpen: lightboxIndex >= 0 && lightboxIndex < galleryCount
    readonly property int filmstripHeight: (galleryCount > 1 ? 82 : 0) + (previewGroups.length > 1 ? 42 : 0)
    onOpenChanged: {
        if (!open) {
            lightboxIndex = -1;
            lightboxActualPixels = false;
            profileRemoveArmed = false;
        }
    }

    function focusInitialAction() {
        closeButton.forceActiveFocus(Qt.OtherFocusReason);
    }

    signal closeRequested()
    signal installRequested(var item, bool dither, var components)
    signal retryRequested(var item, bool dither, var components)
    signal settingsRequested(var item)
    signal removeRequested(var item)

    readonly property var actionItem: item || ({})
    readonly property string actionKey: StoreLogic.itemKey(actionItem)
    readonly property string competingLabel: StoreLogic.competingActionLabel(busyKey, actionKey, installStage)
    property int previewGroup: 0
    readonly property var previewGroups: [{name: actionItem.category === "subshells" ? I18n.tr("Subshell") : I18n.tr("Preview"), screenshots: actionItem.screenshots || []}].concat(actionItem.previews || [])
    readonly property var screenshots: (previewGroups[previewGroup] || {}).screenshots || []
    onPreviewGroupChanged: { galleryIndex = 0; closeLightbox(); }
    readonly property int screenshotCount: screenshots.length
    // The gallery and lightbox present whatever previews the product ships:
    // its screenshots, or — for a product that ships only cover art, like most
    // bar styles — that single image, so the preview is still expandable.
    readonly property var galleryShots: screenshotCount > 0
            ? screenshots
            : (String(actionItem.artRaw || actionItem.art || "") !== ""
               ? [String(actionItem.artRaw || actionItem.art)] : [])
    readonly property int galleryCount: galleryShots.length
    property int galleryIndex: 0
    readonly property var tags: Array.isArray(actionItem.tags) ? actionItem.tags : []
    readonly property string errorText: installErrorKey === actionKey ? installError : ""
    readonly property string transitionMode: reducedMotion ? "immediate" : "shared"
    readonly property string resourceTierText: Store.resourceTierLabel(actionItem)
    readonly property var resourceDelta: StoreLogic.resourceDelta(actionItem)
    readonly property string notRecommendedNote: Store.notRecommendedNote(actionItem)
    readonly property string metadataText: [
        actionItem.author ? I18n.tr("AUTHOR / %1").arg(actionItem.author) : "",
        actionItem.version ? I18n.tr("VERSION / %1").arg(actionItem.version) : "",
        actionItem.kind ? I18n.tr("KIND / %1").arg(actionItem.kind) : "",
        actionItem.license ? I18n.tr("LICENCE / %1").arg(actionItem.license) : "",
        Number(actionItem.stars || 0) > 0 ? I18n.tr("STARS / %1").arg(actionItem.stars) : "",
        actionItem.size ? I18n.tr("SIZE / %1").arg(actionItem.size) : "",
        actionItem.compatibility ? I18n.tr("COMPATIBILITY / %1").arg(valueText(actionItem.compatibility)) : "",
        actionItem.contents ? I18n.tr("CONTENTS / %1").arg(valueText(actionItem.contents)) : "",
        resourceDelta ? I18n.tr("VS ORPHEUS / %1 MB MEMORY, %2 MB GPU, %3 % CPU")
                .arg(StoreLogic.signedNumber(resourceDelta.pssMB, 0))
                .arg(StoreLogic.signedNumber(resourceDelta.gpuMB, 0))
                .arg(StoreLogic.signedNumber(resourceDelta.cpuPct, 1)) : "",
        resourceDelta ? I18n.tr("VS ORPHEUS / %1 WAKEUPS A SECOND, %2 LAUNCHES A MINUTE")
                .arg(StoreLogic.signedNumber(resourceDelta.wakeupsPerSec, 1))
                .arg(StoreLogic.signedNumber(resourceDelta.launchesPerMin, 1)) : ""
    ].filter(Boolean).join("\n")
    // Third-party plugin badges distinguish marketplace verification from the
    // community registry's unreviewed entries.
    readonly property bool isCommunityPlugin: String(actionItem.category || "") === "plugins"
            && !!(actionItem.metadata && actionItem.metadata.community === true)
    readonly property bool isProfile: String(actionItem.category || "") === "profiles"
    // a store the user added: its own badge and warning replace the community ones
    readonly property bool isUserSource: actionItem.userSource === true
    readonly property string sourceName: String(actionItem.sourceName || actionItem.source || "")
    readonly property bool sourceGone: !!(actionItem.metadata && actionItem.metadata.sourceUnavailable === true)
    readonly property string installedFrom: actionItem.installed === true ? "" : String(actionItem.installedFrom || "")
    readonly property bool isUnsandboxedPlugin: isCommunityPlugin && !isUserSource
    readonly property string trustLabel: I18n.tr("COMMUNITY")
    property bool profileRemoveArmed: false
    onItemChanged: {
        previewGroup = 0;
        galleryIndex = 0;
        profileRemoveArmed = false;
    }
    readonly property real targetX: Tokens.s6
    readonly property real targetY: Tokens.s6
    // An art-only product's dossier carries only text, so the hero can take more
    // of the page; a product with a gallery keeps the hero narrower so the dossier
    // stays wide enough for the preview beside it.
    readonly property real targetWidth: Math.round(Math.min(width * 0.58, 720))
    readonly property bool dossierAnchored: isProfile || screenshotCount > 0 || isUnsandboxedPlugin || isUserSource
    readonly property real targetHeight: Math.max(1, height - Tokens.s6 * 2)
    readonly property rect effectiveOrigin: originRect.width > 0 && originRect.height > 0
            ? originRect
            : Qt.rect(targetX, targetY, targetWidth, targetHeight)

    visible: open || transitionProgress > 0
    focus: open
    clip: true

    function valueText(value) {
        return Array.isArray(value) ? value.join(", ") : String(value || "");
    }

    function mix(from, to) {
        return from + (to - from) * transitionProgress;
    }

    function triggerClose() {
        closeRequested();
    }

    function triggerInstall() {
        if (!item || busyKey !== "")
            return;
        const action = StoreLogic.primaryAction(actionItem);
        if (action === "CREATE ACCOUNT") {
            settingsRequested(actionItem);
            return;
        }
        // Store.install wears an installed subshell or bar style instead of fetching it.
        if (action === "APPLY") {
            installRequested(actionItem, false, null);
            return;
        }
        if (!StoreLogic.primaryDone(actionItem)
                && !StoreLogic.isDownloadPaused(actionItem) && !StoreLogic.isUnavailable(actionItem)) {
            installRequested(actionItem, ditherOn, null);
        }
    }



    function triggerRetry() {
        if (item && busyKey === "" && errorText !== "" && !StoreLogic.isDownloadPaused(actionItem)
                && !StoreLogic.isUnavailable(actionItem))
            retryRequested(actionItem, ditherOn, null);
    }



    function triggerSettings() {
        if (!item || busyKey !== "")
            return;
        if (StoreLogic.secondaryAction(actionItem) === "REMOVE") {
            if (!profileRemoveArmed) {
                profileRemoveArmed = true;
                return;
            }
            triggerRemove();
            return;
        }
        if (StoreLogic.secondaryAction(actionItem) !== "")
            settingsRequested(actionItem);
    }

    function triggerRemove() {
        if (item && busyKey === "" && StoreLogic.isInstalled(actionItem)) {
            profileRemoveArmed = false;
            removeRequested(actionItem);
        }
    }


    function openLightbox(i) {
        if (i >= 0 && i < galleryCount) {
            lightboxActualPixels = false;
            lightboxIndex = i;
        }
    }
    function closeLightbox() {
        lightboxIndex = -1;
        lightboxActualPixels = false;
    }
    function stepLightbox(delta) {
        if (galleryCount > 0)
            lightboxIndex = (lightboxIndex + delta + galleryCount) % galleryCount;
    }
    Keys.onPressed: event => {
        if (!detail.lightboxOpen) {
            if (detail.galleryCount > 1 && event.key === Qt.Key_Left)
                detail.galleryIndex = (detail.galleryIndex - 1 + detail.galleryCount) % detail.galleryCount;
            else if (detail.galleryCount > 1 && event.key === Qt.Key_Right)
                detail.galleryIndex = (detail.galleryIndex + 1) % detail.galleryCount;
            else
                return;
        } else if (event.key === Qt.Key_Left) {
            detail.stepLightbox(-1);
        } else if (event.key === Qt.Key_Right) {
            detail.stepLightbox(1);
        } else if (event.key === Qt.Key_0 || event.key === Qt.Key_1) {
            detail.lightboxActualPixels = !detail.lightboxActualPixels;
        } else {
            return;
        }
        event.accepted = true;
    }

    Behavior on transitionProgress {
        enabled: !detail.reducedMotion
        NumberAnimation { duration: Tokens.swap; easing.type: Tokens.ease }
    }

    // A provenance link as a small icon action: a Nerd Font glyph in a hairline
    // chip that opens the URL in the user's browser. Hidden when the product
    // names no such link. Mirrors the header's account-action affordance.
    component LinkChip: Rectangle {
        property string glyph: ""
        property string url: ""
        property string label: ""
        implicitWidth: 30
        implicitHeight: 26
        radius: Tokens.radius
        color: activeFocus || linkHover.hovered ? Tokens.tint10 : "transparent"
        border.width: Tokens.border
        border.color: activeFocus ? Tokens.bone : (linkHover.hovered ? Tokens.lineStrong : Tokens.line)
        activeFocusOnTab: visible
        Behavior on color { ColorAnimation { duration: Tokens.snap } }
        Accessible.role: Accessible.Button
        Accessible.name: label
        Accessible.onPressAction: openLink()
        function openLink() { if (url !== "") Qt.openUrlExternally(url); }
        Keys.onPressed: event => {
            if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                openLink();
                event.accepted = true;
            }
        }
        Text {
            anchors.centerIn: parent
            text: glyph
            color: parent.activeFocus ? Tokens.ink : Tokens.inkDim
            font.family: Tokens.mono
            font.pixelSize: Tokens.fBody
        }
        HoverHandler { id: linkHover; cursorShape: Qt.PointingHandCursor }
        TapHandler { onTapped: openLink() }
    }

    // Modal input sink: swallow every pointer event that misses an interactive
    // child so the browse grid behind the open dossier never reacts to a click,
    // hover, or scroll. Declared first so the cover and dossier stay on top.
    MouseArea {
        anchors.fill: parent
        enabled: detail.open
        hoverEnabled: true
        acceptedButtons: Qt.AllButtons
        onPressed: mouse => mouse.accepted = true
        onWheel: wheel => wheel.accepted = true
    }

    Rectangle {
        anchors.fill: parent
        color: Tokens.paper
        opacity: detail.transitionProgress
    }

    ProductCover {
        id: cover
        objectName: "ryostore-detail-cover"
        x: detail.mix(detail.effectiveOrigin.x, detail.targetX)
        y: detail.mix(detail.effectiveOrigin.y, detail.targetY)
        width: detail.mix(detail.effectiveOrigin.width, detail.targetWidth)
        height: detail.mix(detail.effectiveOrigin.height, detail.targetHeight - detail.filmstripHeight)
        item: detail.actionItem
        artOverride: detail.screenshotCount > 0
                ? String(detail.galleryShots[detail.galleryIndex] || "")
                : (detail.hasDither && detail.ditherOn ? String(detail.actionItem.art || "") : "")
        mode: "plate"
        active: detail.open && !detail.lightboxOpen
        HoverHandler { enabled: detail.galleryCount > 0; cursorShape: Qt.PointingHandCursor }
        TapHandler { enabled: detail.galleryCount > 0; onTapped: detail.openLightbox(detail.galleryIndex) }
    }
    Rectangle {
        id: galleryRail
        objectName: "ryostore-detail-screenshots"
        x: detail.targetX
        y: detail.targetY + detail.targetHeight - height
        width: detail.targetWidth
        height: detail.filmstripHeight
        visible: detail.filmstripHeight > 0
        opacity: detail.transitionProgress
        color: Tokens.paper
        border.width: Tokens.border
        border.color: Tokens.line

        Flickable {
            id: groupStrip
            anchors { left: parent.left; right: parent.right; top: parent.top; margins: Tokens.s2 }
            height: detail.previewGroups.length > 1 ? 34 : 0
            visible: detail.previewGroups.length > 1
            contentWidth: groupTabs.implicitWidth
            clip: true
            L.Tabs {
                id: groupTabs
                model: detail.previewGroups.map(g => g.kind === "bar" ? I18n.tr("Bar") : g.kind === "dock" ? I18n.tr("Dock") : g.kind === "launcher" ? I18n.tr("App launcher") : g.name)
                currentIndex: detail.previewGroup
                accessibleName: I18n.tr("Screenshot groups")
                onActivated: index => detail.previewGroup = index
            }
        }

        Flickable {
            id: galleryStrip
            anchors.fill: parent
            anchors.margins: Tokens.s2
            anchors.topMargin: groupStrip.height + Tokens.s2
            contentWidth: galleryThumbs.width
            contentHeight: height
            flickableDirection: Flickable.HorizontalFlick
            boundsBehavior: Flickable.StopAtBounds
            clip: true
            WheelHandler {
                acceptedDevices: PointerDevice.Mouse | PointerDevice.TouchPad
                onWheel: event => {
                    const delta = event.pixelDelta.x || event.pixelDelta.y
                            || (event.angleDelta.y || event.angleDelta.x) / 2;
                    galleryStrip.contentX = Math.max(0, Math.min(
                        Math.max(0, galleryStrip.contentWidth - galleryStrip.width),
                        galleryStrip.contentX - delta));
                }
            }

            Row {
                id: galleryThumbs
                height: parent.height
                spacing: Tokens.s2

                Repeater {
                    model: detail.galleryShots
                    delegate: Item {
                        id: galleryThumb
                        required property var modelData
                        required property int index
                        readonly property bool current: detail.galleryIndex === index
                        width: Math.round(height * 16 / 9)
                        height: galleryStrip.height
                        activeFocusOnTab: true
                        Accessible.role: Accessible.Button
                        Accessible.name: I18n.tr("Show preview %1 of %2").arg(index + 1).arg(detail.galleryCount)
                        Accessible.onPressAction: detail.galleryIndex = index

                        ProductMedia {
                            anchors.fill: parent
                            source: galleryThumb.modelData
                            mode: "view"
                            active: false
                        }
                        Rectangle {
                            anchors.fill: parent
                            color: "transparent"
                            border.width: galleryThumb.current || thumbHover.hovered ? Tokens.border * 2 : Tokens.border
                            border.color: galleryThumb.current ? Tokens.bone
                                    : (thumbHover.hovered ? Tokens.lineStrong : Tokens.line)
                        }
                        Keys.onPressed: event => {
                            if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                                detail.galleryIndex = galleryThumb.index;
                                event.accepted = true;
                            }
                        }
                        HoverHandler { id: thumbHover; cursorShape: Qt.PointingHandCursor }
                        TapHandler { onTapped: detail.galleryIndex = galleryThumb.index }
                    }
                }
            }
        }
    }

    Item {
        id: dossier
        objectName: "ryostore-detail-dossier"
        x: detail.targetX + detail.targetWidth + Tokens.s6
        y: detail.targetY
        width: Math.max(1, detail.width - x - Tokens.s6)
        height: detail.targetHeight
        opacity: detail.transitionProgress
        transform: Translate {
            x: (1 - detail.transitionProgress) * Tokens.s4
        }
        clip: true
        readonly property bool compact: width < 240

        // An art-only product's dossier holds only text; centre the head and foot
        // as one panel so it reads as a framed hero beside balanced info rather
        // than a top-loaded block above a void. Driven by AnchorChanges, not
        // ternary anchors, so the sibling anchor rebinds cleanly.
        states: State {
            name: "centered"
            when: !detail.dossierAnchored
            AnchorChanges {
                target: dossierHead
                anchors.top: undefined
                anchors.verticalCenter: dossier.verticalCenter
            }
            PropertyChanges {
                target: dossierHead
                anchors.verticalCenterOffset: -(dossierFoot.height + Tokens.s4) / 2
            }
            AnchorChanges {
                target: dossierFoot
                anchors.bottom: undefined
                anchors.top: dossierHead.bottom
            }
            PropertyChanges {
                target: dossierFoot
                anchors.topMargin: Tokens.s4
            }
        }


        // One labelled block of component rows, used by both tier repeaters. The
        // label sits below the tier mark in the hierarchy: dimmer ink, tighter
        // tracking. An unlabelled section renders as bare rows.

        // HEAD: identity, description, tags, metadata (fixed at the top).
        Column {
            id: dossierHead
            anchors { top: parent.top; left: parent.left; right: parent.right }
            spacing: dossier.compact ? Tokens.s2 : Tokens.s3

            Text {
                width: parent.width
                text: String(detail.actionItem.categoryName || detail.actionItem.category || "").toUpperCase()
                color: Tokens.inkDim
                font.family: Tokens.mono
                font.pixelSize: Tokens.fMicro
                font.letterSpacing: Tokens.trackMark
                elide: Text.ElideRight
            }

            Column {
                width: parent.width
                spacing: Tokens.s2

                Text {
                    id: detailTitle
                    objectName: "ryostore-detail-title"
                    width: parent.width
                    text: String(detail.actionItem.name || detail.actionItem.id || "")
                    color: Tokens.ink
                    font.family: Tokens.display
                    font.pixelSize: Tokens.fTitle
                    font.weight: Font.Medium
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                }

                ProvenanceTags {
                    id: provenance
                    objectName: "ryostore-detail-provenance"
                    width: parent.width
                    item: detail.actionItem
                    glossed: true
                }

                Rectangle {
                    id: communityTag
                    objectName: "ryostore-detail-community-tag"
                    visible: detail.isUnsandboxedPlugin && !provenance.visible
                    width: communityTagLabel.implicitWidth + Tokens.s3 * 2
                    height: communityTagLabel.implicitHeight + Tokens.s2
                    radius: Tokens.radius
                    color: "transparent"
                    border.width: Tokens.border
                    border.color: Tokens.line

                    Text {
                        id: communityTagLabel
                        anchors.centerIn: parent
                        text: detail.trustLabel
                        color: Tokens.inkDim
                        font.family: Tokens.mono
                        font.pixelSize: Tokens.fMicro
                        font.letterSpacing: Tokens.trackLabel
                    }
                }

                Rectangle {
                    id: sourceTag
                    objectName: "ryostore-detail-source-tag"
                    visible: detail.isUserSource
                    width: Math.min(parent.width, sourceTagLabel.implicitWidth + Tokens.s3 * 2)
                    height: sourceTagLabel.implicitHeight + Tokens.s2
                    radius: Tokens.radius
                    color: sourceTagHover.hovered ? Tokens.tint5 : "transparent"
                    border.width: Tokens.border
                    border.color: sourceTagHover.hovered ? Tokens.lineStrong : Tokens.line
                    Behavior on color { ColorAnimation { duration: Tokens.snap } }
                    Behavior on border.color { ColorAnimation { duration: Tokens.snap } }

                    HoverHandler { id: sourceTagHover }

                    Text {
                        id: sourceTagLabel
                        anchors.centerIn: parent
                        width: Math.min(implicitWidth, sourceTag.parent.width - Tokens.s3 * 2)
                        text: I18n.tr("FROM %1").arg(detail.sourceName.toUpperCase())
                        color: Tokens.inkDim
                        font.family: Tokens.mono
                        font.pixelSize: Tokens.fMicro
                        font.letterSpacing: Tokens.trackLabel
                        elide: Text.ElideRight
                    }
                }

                // heavy reads in full ink so it's the one that stands out
                Rectangle {
                    objectName: "ryostore-detail-resource-tier"
                    visible: detail.resourceTierText !== ""
                    readonly property bool heavy: StoreLogic.resourceTier(detail.actionItem) === "heavy"
                    width: resourceTierLabel.implicitWidth + Tokens.s3 * 2
                    height: resourceTierLabel.implicitHeight + Tokens.s2
                    radius: Tokens.radius
                    color: "transparent"
                    border.width: Tokens.border
                    border.color: heavy ? Tokens.lineStrong : Tokens.line

                    Text {
                        id: resourceTierLabel
                        anchors.centerIn: parent
                        text: detail.resourceTierText
                        color: parent.heavy ? Tokens.ink : Tokens.inkDim
                        font.family: Tokens.mono
                        font.pixelSize: Tokens.fMicro
                        font.letterSpacing: Tokens.trackLabel
                    }
                }
            }

            Text {
                objectName: "ryostore-detail-description"
                width: parent.width
                text: String(detail.actionItem.description || detail.actionItem.summary || "")
                visible: text !== ""
                color: Tokens.inkDim
                font.family: Tokens.ui
                font.pixelSize: Tokens.fBody
                wrapMode: Text.Wrap
                maximumLineCount: dossier.compact ? 3 : 4
                elide: Text.ElideRight
            }

            Rectangle {
                objectName: "ryostore-detail-profile-isolation"
                width: parent.width
                visible: detail.isProfile
                implicitHeight: profileIsolation.implicitHeight + Tokens.s3 * 2
                height: implicitHeight
                radius: Tokens.radius
                color: Tokens.tint5
                border.width: Tokens.border
                border.color: Tokens.line

                Column {
                    id: profileIsolation
                    anchors {
                        left: parent.left
                        right: parent.right
                        verticalCenter: parent.verticalCenter
                        margins: Tokens.s3
                    }
                    spacing: Tokens.s2

                    Text {
                        width: parent.width
                        text: I18n.tr("A profile is a separate account, not a sandbox.")
                        color: Tokens.ink
                        font.family: Tokens.display
                        font.pixelSize: Tokens.fSmall
                        font.weight: Font.Medium
                        wrapMode: Text.Wrap
                    }

                    Text {
                        width: parent.width
                        text: I18n.tr("Its menus, dock and default apps show only its own tools, but programs installed for the whole computer can still be started from its terminal. Apps it installs also appear in the other accounts on this computer. Files in other accounts stay private: each home folder is readable only by its owner.")
                        color: Tokens.inkDim
                        font.family: Tokens.ui
                        font.pixelSize: Tokens.fSmall
                        wrapMode: Text.Wrap
                    }
                }
            }

            Flow {
                objectName: "ryostore-detail-tags"
                width: parent.width
                spacing: Tokens.s2
                visible: detail.tags.length > 0

                Repeater {
                    model: detail.tags

                    delegate: Rectangle {
                        required property string modelData
                        width: tagLabel.implicitWidth + Tokens.s3 * 2
                        height: tagLabel.implicitHeight + Tokens.s2
                        radius: Tokens.radius
                        color: Tokens.tint5
                        border.width: Tokens.border
                        border.color: Tokens.line

                        Text {
                            id: tagLabel
                            anchors.centerIn: parent
                            text: parent.modelData.toUpperCase()
                            color: Tokens.ink
                            font.family: Tokens.mono
                            font.pixelSize: Tokens.fMicro
                            font.letterSpacing: Tokens.trackLabel
                        }
                    }
                }
            }

            Text {
                objectName: "ryostore-detail-metadata"
                width: parent.width
                text: detail.metadataText
                visible: text !== ""
                color: Tokens.inkDim
                font.family: Tokens.mono
                font.pixelSize: Tokens.fMicro
                font.letterSpacing: Tokens.trackLabel
                wrapMode: Text.Wrap
            }

            // Provenance: the project's home (a github glyph) and, when it names
            // one, its community (a discord glyph). Rendered only when present.
            Row {
                objectName: "ryostore-detail-links"
                spacing: Tokens.s2
                readonly property string upstreamUrl: String(detail.actionItem.upstream || "")
                readonly property string discordUrl: String(detail.actionItem.discord || "")
                visible: upstreamUrl !== "" || discordUrl !== ""

                LinkChip {
                    objectName: "ryostore-detail-upstream"
                    glyph: "\uf09b"
                    url: parent.upstreamUrl
                    visible: url !== ""
                    label: I18n.tr("Open the project page")
                }

                LinkChip {
                    objectName: "ryostore-detail-discord"
                    glyph: "\uf1ff"
                    url: parent.discordUrl
                    visible: url !== ""
                    label: I18n.tr("Open the Discord community")
                }
            }

        }

        // FOOT: status, error, and the action row, pinned to the bottom so the
        // buttons never scroll off no matter how long the component list is.
        Column {
            id: dossierFoot
            anchors { bottom: parent.bottom; left: parent.left; right: parent.right }
            spacing: dossier.compact ? Tokens.s2 : Tokens.s3

            // Third-party plugins run with the user's permissions, so trust is
            // stated before an enable action. The warning stays monochrome.
            Rectangle {
                objectName: "ryostore-detail-community-warning"
                width: parent.width
                visible: detail.isUserSource || detail.isUnsandboxedPlugin
                implicitHeight: communityWarningRow.implicitHeight
                        + (dossier.compact ? Tokens.s2 : Tokens.s3) * 2
                height: implicitHeight
                radius: Tokens.radius
                color: "transparent"
                border.width: Tokens.border
                border.color: Tokens.line

                Row {
                    id: communityWarningRow
                    anchors {
                        left: parent.left; leftMargin: dossier.compact ? Tokens.s2 : Tokens.s3
                        right: parent.right; rightMargin: dossier.compact ? Tokens.s2 : Tokens.s3
                        verticalCenter: parent.verticalCenter
                    }
                    spacing: dossier.compact ? Tokens.s2 : Tokens.s3

                    Text {
                        id: communityWarningMark
                        visible: !dossier.compact
                        text: "\uf071"
                        color: Tokens.inkDim
                        font.family: Tokens.mono
                        font.pixelSize: Tokens.fBody
                    }

                    Text {
                        width: parent.width
                                - (communityWarningMark.visible
                                   ? communityWarningMark.width + parent.spacing : 0)
                        text: detail.isUserSource
                                ? (dossier.compact
                                   ? I18n.tr("From %1, a store you added. Ryoku does not review it.").arg(detail.sourceName)
                                   : I18n.tr("From %1, a store you added. Ryoku does not review it: it runs inside your shell with your permissions, so only install it if you trust the store.").arg(detail.sourceName))
                                  + (detail.sourceGone
                                     ? " " + I18n.tr("The store is removed, turned off or out of reach, so this gets no updates.")
                                     : "")
                                : (dossier.compact
                                   ? I18n.tr("Community plugin. Inspect its code before granting shell access.")
                                   : I18n.tr("Community plugin. Ryoku does not review or maintain it: it runs inside your shell with your permissions, so inspect its code before you trust it."))
                        color: Tokens.inkDim
                        font.family: Tokens.ui
                        font.pixelSize: Tokens.fSmall
                        wrapMode: Text.Wrap
                    }
                }
            }
            // one copy of an id runs at a time, so another store's copy blocks this one
            Text {
                objectName: "ryostore-detail-installed-from"
                width: parent.width
                visible: detail.installedFrom !== ""
                text: I18n.tr("%1 from %2 is installed. Remove it first to install this one.")
                        .arg(String(detail.actionItem.name || detail.actionItem.id || ""))
                        .arg(detail.installedFrom)
                color: Tokens.inkDim
                font.family: Tokens.ui
                font.pixelSize: Tokens.fSmall
                wrapMode: Text.Wrap
            }

            StatusReadout {
                objectName: "ryostore-detail-status"
                item: detail.actionItem
                busyKey: detail.busyKey
                installStage: detail.installStage
                installErrorKey: detail.installErrorKey
                installError: detail.installError
            }

            InstallProgress {
                objectName: "ryostore-detail-install-progress"
                width: parent.width
                stage: detail.installProgressStage
                done: detail.installProgressDone
                total: detail.installProgressTotal
                category: String(detail.actionItem.category || "")
                installed: StoreLogic.isInstalled(detail.actionItem)
                active: detail.busyKey === detail.actionKey
                reducedMotion: detail.reducedMotion
            }

            Text {
                objectName: "ryostore-detail-foreign-wm"
                width: parent.width
                visible: StoreLogic.isUnavailable(detail.actionItem)
                text: StoreLogic.unavailableReason(detail.actionItem).length > 0
                    ? StoreLogic.unavailableReason(detail.actionItem)
                    : StoreLogic.unavailableLabel(detail.actionItem)
                color: Tokens.inkDim
                font.family: Tokens.ui
                font.pixelSize: Tokens.fSmall
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                maximumLineCount: 3
                elide: Text.ElideRight
            }

            Text {
                objectName: "ryostore-detail-not-recommended"
                width: parent.width
                visible: text !== ""
                text: detail.notRecommendedNote
                color: Tokens.inkDim
                font.family: Tokens.ui
                font.pixelSize: Tokens.fSmall
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
            }

            Text {
                objectName: "ryostore-detail-pause"
                width: parent.width
                visible: StoreLogic.isDownloadPaused(detail.actionItem)
                text: I18n.tr("Under construction.") + " " + StoreLogic.downloadPauseReason(detail.actionItem)
                color: Tokens.inkDim
                font.family: Tokens.ui
                font.pixelSize: Tokens.fSmall
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
            }

            Text {
                objectName: "ryostore-detail-error"
                width: parent.width
                text: detail.errorText
                visible: text !== ""
                color: Tokens.alert
                font.family: Tokens.ui
                font.pixelSize: Tokens.fSmall
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
            }

            Text {
                objectName: "ryostore-detail-profile-remove-confirmation"
                width: parent.width
                visible: detail.profileRemoveArmed
                text: I18n.tr("Remove this profile definition? Existing accounts keep working.")
                color: Tokens.inkDim
                font.family: Tokens.ui
                font.pixelSize: Tokens.fSmall
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
            }

            Flow {
                width: parent.width
                spacing: Tokens.s2

                Btn {
                    objectName: "ryostore-detail-dither"
                    visible: detail.hasDither
                    text: detail.ditherOn ? I18n.tr("DITHER / ON") : I18n.tr("DITHER / OFF")
                    armed: detail.busyKey === ""
                    Accessible.role: Accessible.Button
                    Accessible.name: text
                    onAct: detail.ditherOn = !detail.ditherOn
                    Accessible.onPressAction: detail.ditherOn = !detail.ditherOn
                }



                InstallAction {
                    objectName: "ryostore-detail-install"
                    text: detail.busyKey === detail.actionKey && detail.installStage !== ""
                            ? I18n.tr(detail.installStage)
                            : (detail.competingLabel !== "" ? I18n.tr(detail.competingLabel)
                               : I18n.tr(StoreLogic.primaryAction(detail.actionItem)))
                    primary: true
                    busy: detail.busyKey === detail.actionKey
                    installed: StoreLogic.primaryDone(detail.actionItem)
                    reducedMotion: detail.reducedMotion
                    progressDone: detail.installProgressDone
                    progressTotal: detail.installProgressTotal
                    armed: detail.item !== null
                            && detail.busyKey === ""
                            && !installed
                            && (StoreLogic.primaryAction(detail.actionItem) === "APPLY"
                                || !StoreLogic.isDownloadPaused(detail.actionItem))
                            && !StoreLogic.isUnavailable(detail.actionItem)
                    onAct: detail.triggerInstall()
                }

                Btn {
                    objectName: "ryostore-detail-retry"
                    text: I18n.tr("RETRY")
                    visible: detail.errorText !== ""
                    armed: visible && detail.busyKey === ""
                            && !StoreLogic.isDownloadPaused(detail.actionItem)
                            && !StoreLogic.isUnavailable(detail.actionItem)
                    Accessible.role: Accessible.Button
                    Accessible.name: text
                    onAct: detail.triggerRetry()
                    Accessible.onPressAction: detail.triggerRetry()
                }


                Btn {
                    objectName: "ryostore-detail-remove"
                    text: I18n.tr("REMOVE")
                    visible: StoreLogic.isInstalled(detail.actionItem) && !detail.isProfile
                            && !StoreLogic.isShipped(detail.actionItem)
                    armed: visible && detail.busyKey === ""
                    Accessible.role: Accessible.Button
                    Accessible.name: text
                    onAct: detail.triggerRemove()
                    Accessible.onPressAction: detail.triggerRemove()
                }
                Btn {
                    objectName: "ryostore-detail-settings"
                    text: detail.profileRemoveArmed
                            ? I18n.tr("CONFIRM REMOVE")
                            : I18n.tr(StoreLogic.secondaryAction(detail.actionItem))
                    visible: StoreLogic.secondaryAction(detail.actionItem) !== ""
                    armed: visible && detail.busyKey === ""
                    Accessible.role: Accessible.Button
                    Accessible.name: text
                    onAct: detail.triggerSettings()
                    Accessible.onPressAction: detail.triggerSettings()
                }

                Btn {
                    id: closeButton
                    objectName: "ryostore-detail-close"
                    focus: detail.open
                    text: I18n.tr("BACK")
                    Accessible.role: Accessible.Button
                    Accessible.name: text
                    onAct: detail.triggerClose()
                    Accessible.onPressAction: detail.triggerClose()
                }
            }
        }

        // Bundles keep their component picker between the fixed head and actions.
        Item {
            id: dossierBody
            anchors {
                top: dossierHead.bottom
                topMargin: Tokens.s4
                bottom: dossierFoot.top
                bottomMargin: Tokens.s4
                left: parent.left
                right: parent.right
            }
            clip: true


            // Product media lives in the gallery plate beside this dossier.
        }
    }

    // Lightbox: a tapped screenshot fills the dossier so it can actually be
    // read, with a shot counter and prev/next; a tap on the backdrop or Escape
    // (via the app) closes it. Declared last so it sits above the dossier.
    Item {
        objectName: "ryostore-detail-lightbox"
        anchors.fill: parent
        visible: detail.lightboxOpen
        z: 5

        Rectangle {
            id: lightboxBackdrop
            anchors.fill: parent
            color: Tokens.paper
            MouseArea {
                anchors.fill: parent
                function hits(item, x, y) {
                    if (!item || !item.visible)
                        return false;
                    const point = item.mapFromItem(lightboxBackdrop, x, y);
                    return point.x >= 0 && point.y >= 0
                            && point.x <= item.width && point.y <= item.height;
                }
                onClicked: mouse => {
                    if (hits(lightboxViewport, mouse.x, mouse.y)
                            || hits(lightboxToolbar, mouse.x, mouse.y)
                            || hits(lightboxPrevious, mouse.x, mouse.y)
                            || hits(lightboxNext, mouse.x, mouse.y))
                        return;
                    detail.closeLightbox();
                }
            }
        }

        Flickable {
            id: lightboxViewport
            anchors.fill: parent
            anchors.margins: Tokens.s7
            contentWidth: Math.max(width, lightboxMedia.width)
            contentHeight: Math.max(height, lightboxMedia.height)
            boundsBehavior: Flickable.StopAtBounds
            clip: true
            interactive: detail.lightboxActualPixels

            function centerMedia() {
                contentX = Math.max(0, (contentWidth - width) / 2);
                contentY = Math.max(0, (contentHeight - height) / 2);
            }

            ProductMedia {
                id: lightboxMedia
                x: Math.max(0, (lightboxViewport.contentWidth - width) / 2)
                y: Math.max(0, (lightboxViewport.contentHeight - height) / 2)
                width: detail.lightboxActualPixels
                        ? Math.max(lightboxViewport.width, nativeLogicalWidth)
                        : lightboxViewport.width
                height: detail.lightboxActualPixels
                        ? Math.max(lightboxViewport.height, nativeLogicalHeight)
                        : lightboxViewport.height
                source: detail.galleryShots[Math.max(0, detail.lightboxIndex)] || ""
                mode: "view"
                actualPixels: detail.lightboxActualPixels
                active: detail.lightboxOpen

                onNativeLogicalWidthChanged: if (detail.lightboxActualPixels) Qt.callLater(lightboxViewport.centerMedia)
                onNativeLogicalHeightChanged: if (detail.lightboxActualPixels) Qt.callLater(lightboxViewport.centerMedia)
            }
        }

        Row {
            id: lightboxToolbar
            anchors { top: parent.top; horizontalCenter: parent.horizontalCenter; topMargin: Tokens.s4 }
            spacing: Tokens.s2

            Rectangle {
                width: counter.implicitWidth + Tokens.s3 * 2
                height: 28
                color: Tokens.paperLift
                border.width: Tokens.border
                border.color: Tokens.lineStrong
                Text {
                    id: counter
                    anchors.centerIn: parent
                    text: String(detail.lightboxIndex + 1) + " / " + String(detail.galleryCount)
                    color: Tokens.ink
                    font.family: Tokens.mono
                    font.pixelSize: Tokens.fMicro
                    font.letterSpacing: Tokens.trackLabel
                }
            }

            Btn {
                objectName: "ryostore-lightbox-zoom"
                text: detail.lightboxActualPixels ? I18n.tr("FIT") : I18n.tr("100%")
                armed: !lightboxMedia.video
                onAct: {
                    detail.lightboxActualPixels = !detail.lightboxActualPixels;
                    Qt.callLater(lightboxViewport.centerMedia);
                }
                Accessible.role: Accessible.Button
                Accessible.name: text
                Accessible.onPressAction: {
                    if (!lightboxMedia.video) {
                        detail.lightboxActualPixels = !detail.lightboxActualPixels;
                        Qt.callLater(lightboxViewport.centerMedia);
                    }
                }
            }
        }

        Btn {
            id: lightboxPrevious
            anchors { left: parent.left; verticalCenter: parent.verticalCenter; leftMargin: Tokens.s4 }
            text: I18n.tr("PREV")
            visible: detail.galleryCount > 1
            armed: visible
            onAct: detail.stepLightbox(-1)
            Accessible.role: Accessible.Button
            Accessible.name: I18n.tr("Previous preview")
            Accessible.onPressAction: detail.stepLightbox(-1)
        }

        Btn {
            id: lightboxNext
            anchors { right: parent.right; verticalCenter: parent.verticalCenter; rightMargin: Tokens.s4 }
            text: I18n.tr("NEXT")
            visible: detail.galleryCount > 1
            armed: visible
            onAct: detail.stepLightbox(1)
            Accessible.role: Accessible.Button
            Accessible.name: I18n.tr("Next preview")
            Accessible.onPressAction: detail.stepLightbox(1)
        }
    }
}
