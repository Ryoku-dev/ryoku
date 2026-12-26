import QtQuick
import QtQuick.Effects
import "I18n.js" as I18n

Item {
    id: ls
    required property var st
    property bool isPrimary: true
    property bool shown: false
    readonly property real u: Math.max(0.6, height / 1200)
    readonly property string fam: "Open Runde"
    readonly property bool leaving: st.unlocking

    readonly property real clockPx: 118 * u
    readonly property int clockWght: 560
    readonly property real lightX: 0.45
    readonly property real lightY: -0.75

    focus: true

    Timer { id: showTimer; interval: 450; running: true; onTriggered: ls.shown = true }
    Connections {
        target: wall
        function onStatusChanged() {
            if (wall.status === Image.Ready || wall.status === Image.Error)
                ls.shown = true
        }
    }

    opacity: shown && !leaving ? 1 : 0
    Behavior on opacity { NumberAnimation { duration: ls.leaving ? 380 : 550; easing.type: Easing.OutQuint } }

    // ═════════════ BACKDROP ═════════════
    Rectangle {
        anchors.fill: parent
        gradient: Gradient {
            GradientStop { position: 0.0; color: "#11131a" }
            GradientStop { position: 1.0; color: "#090a0f" }
        }
    }

    Item {
        id: scene
        anchors.fill: parent
        Image {
            id: wall
            anchors.fill: parent
            source: ls.st.wallpaper !== "" ? "file://" + ls.st.wallpaper : ""
            fillMode: Image.PreserveAspectCrop
            asynchronous: true
            cache: true
            smooth: true
            sourceSize.width: Math.max(1, Math.min(ls.width * 1.15, 2560))
            scale: ls.leaving ? 1.05 : (ls.shown ? 1.0 : 1.07)
            Behavior on scale { NumberAnimation { duration: ls.leaving ? 450 : 650; easing.type: Easing.OutQuint } }
        }
        MultiEffect {
            source: wall
            anchors.fill: wall
            scale: wall.scale
            blurEnabled: true
            blurMax: 48
            blur: ls.st.engaged ? 0.50 : 0.0
            opacity: ls.st.engaged ? 1 : 0
            visible: wall.status === Image.Ready && opacity > 0.002
            Behavior on blur { NumberAnimation { duration: 600; easing.type: Easing.OutQuint } }
            Behavior on opacity { NumberAnimation { duration: 600; easing.type: Easing.OutQuint } }
        }
        Rectangle {
            anchors.fill: parent
            gradient: Gradient {
                GradientStop { position: 0.0; color: Qt.rgba(0, 0, 0, 0.22) }
                GradientStop { position: 0.35; color: Qt.rgba(0, 0, 0, 0.0) }
                GradientStop { position: 0.72; color: Qt.rgba(0, 0, 0, 0.0) }
                GradientStop { position: 1.0; color: Qt.rgba(0, 0, 0, 0.32) }
            }
        }
    }

    ShaderEffectSource {
        id: sceneTex
        sourceItem: scene
        live: true
        visible: false
        textureSize: Qt.size(Math.max(1, Math.round(ls.width / 2)), Math.max(1, Math.round(ls.height / 2)))
    }
    MultiEffect {
        id: sceneBlurFx
        source: sceneTex
        width: sceneTex.textureSize.width
        height: sceneTex.textureSize.height
        blurEnabled: true
        blurMax: 32
        blur: 0.35
        autoPaddingEnabled: false
        visible: false
    }
    ShaderEffectSource {
        id: glassTex
        sourceItem: sceneBlurFx
        live: true
        mipmap: true
        visible: false
    }

    // ═════════════ CLOCK ═════════════
    Item {
        id: clock
        anchors.horizontalCenter: parent.horizontalCenter
        y: (ls.shown && !ls.leaving ? 0.075 : 0.035) * ls.height
        width: Math.max(dateTxt.implicitWidth, timeItem.width)
        height: dateTxt.implicitHeight + timeItem.y - dateTxt.height + timeItem.height
        opacity: ls.shown && !ls.leaving ? 1 : 0
        Behavior on y { NumberAnimation { duration: ls.leaving ? 420 : 650; easing.type: Easing.OutQuint } }
        Behavior on opacity { NumberAnimation { duration: ls.leaving ? 300 : 650; easing.type: Easing.OutQuint } }

        MorphText {
            id: dateTxt
            horizontalAlignment: Text.AlignHCenter
            renderType: Text.NativeRendering
            anchors.horizontalCenter: parent.horizontalCenter
            text: I18n.locale().toString(ls.st.now, I18n.tr("dddd, MMMM d"))
            color: Qt.rgba(1, 1, 1, 0.92)
            font.family: ls.fam
            font.pixelSize: 25 * ls.u
            font.weight: Font.DemiBold
            layer.enabled: true
            layer.effect: MultiEffect { shadowEnabled: true; shadowBlur: 0.6; shadowOpacity: 0.25; shadowVerticalOffset: 1 }
        }

        Item {
            id: timeItem
            anchors.top: dateTxt.bottom
            anchors.topMargin: -14 * ls.u
            anchors.horizontalCenter: parent.horizontalCenter
            width: timeTxt.implicitWidth + 40
            height: timeTxt.implicitHeight
            readonly property real mp: Math.max(48 * ls.u, ls.clockPx * 0.5)

            MorphText {
                id: timeTxt
                anchors.centerIn: parent
                horizontalAlignment: Text.AlignHCenter
                duration: 560
                useBlur: false
                animateWidth: false
                stretch: false
                scaleIn: 1.03
                scaleOut: 0.97
                text: ls.st.use24h
                    ? Qt.formatTime(ls.st.now, I18n.tr("H:mm"))
                    : ((ls.st.now.getHours() % 12) || 12) + Qt.formatTime(ls.st.now, ":mm")
                color: "white"
                font.family: ls.fam
                font.pixelSize: ls.clockPx
                font.weight: Font.Bold
                font.variableAxes: ({ "wght": ls.clockWght })
                font.letterSpacing: -1.5 * ls.u
                renderType: Text.QtRendering
                visible: false
            }
            ShaderEffectSource {
                id: timeMaskRaw
                sourceItem: timeTxt
                hideSource: true
                visible: false
                smooth: true
                sourceRect: Qt.rect(-timeItem.mp, -timeItem.mp, timeTxt.width + 2 * timeItem.mp, timeTxt.height + 2 * timeItem.mp)
            }
            MultiEffect {
                id: timeMaskFx
                width: timeMaskRaw.sourceRect.width
                height: timeMaskRaw.sourceRect.height
                source: timeMaskRaw
                blurEnabled: true
                blurMax: 48
                blur: timeTxt.morphBlur
                autoPaddingEnabled: false
                visible: false
            }
            ShaderEffectSource { id: timeMask; sourceItem: timeMaskFx; visible: false; smooth: true }
            MultiEffect {
                id: timeHeightFx
                width: timeMaskFx.width
                height: timeMaskFx.height
                source: timeMask
                blurEnabled: true
                blurMax: 16
                blur: Math.max(0.12, Math.min(0.6, ls.clockPx * 0.04 / 16))
                autoPaddingEnabled: false
                visible: false
            }
            ShaderEffectSource { id: timeHeight; sourceItem: timeHeightFx; visible: false; smooth: true }
            MultiEffect {
                x: timeTxt.x - timeItem.mp
                y: timeTxt.y - timeItem.mp + 8 * ls.u
                width: timeMaskFx.width
                height: timeMaskFx.height
                source: timeMask
                blurEnabled: true
                blurMax: 64
                blur: 1.0
                colorization: 1.0
                colorizationColor: "black"
                brightness: -1.0
                opacity: 0.22
            }
            ShaderEffect {
                id: timeGlass
                x: timeTxt.x - timeItem.mp
                y: timeTxt.y - timeItem.mp
                width: timeMaskFx.width
                height: timeMaskFx.height
                fragmentShader: Qt.resolvedUrl("glasstext.frag.qsb")
                readonly property point fp: { ls.clockPx; clock.y; clock.x; timeItem.x; timeTxt.x; timeTxt.width; return timeGlass.mapToItem(ls, 0, 0); }
                property variant src: glassTex
                property variant mask: timeMask
                property variant hmap: timeHeight
                property vector2d itemSize: Qt.vector2d(width, height)
                property vector2d srcSize: Qt.vector2d(ls.width, ls.height)
                property vector2d srcOffset: Qt.vector2d(fp.x, fp.y)
                property real mode: 1.0
                property real intensity: 0.85
                property real refract: 7.0 * ls.u
                property real bevel: 4.5
                property color tint: Qt.rgba(1, 1, 1, 0.14)
                property vector2d lightDir: Qt.vector2d(ls.lightX, ls.lightY)
            }
        }
    }

    // ═════════════ USER + PASSWORD (bottom) ═════════════
    Column {
        id: login
        visible: ls.isPrimary
        anchors.horizontalCenter: parent.horizontalCenter
        y: ls.height - height - (ls.shown && !ls.leaving ? 78 : 30) * ls.u
        opacity: ls.shown && !ls.leaving ? 1 : 0
        spacing: 10 * ls.u
        Behavior on y { NumberAnimation { duration: ls.leaving ? 380 : 650; easing.type: Easing.OutQuint } }
        Behavior on opacity { NumberAnimation { duration: ls.leaving ? 260 : 650; easing.type: Easing.OutQuint } }

        // avatar
        Item {
            anchors.horizontalCenter: parent.horizontalCenter
            width: 70 * ls.u; height: width
            scale: ls.st.engaged ? 1.0 : 0.94
            Behavior on scale { NumberAnimation { duration: 650; easing.type: Easing.OutQuint } }
            Rectangle {
                anchors.fill: parent; radius: width / 2
                color: Qt.rgba(1, 1, 1, 0.16)
                Text {
                    anchors.centerIn: parent
                    visible: avatarImg.status !== Image.Ready
                    text: (ls.st.userName || "?").charAt(0).toUpperCase()
                    color: "white"; font.family: ls.fam; font.pixelSize: 30 * ls.u; font.weight: Font.DemiBold
                }
            }
            Item {
                id: avMask
                anchors.fill: parent; visible: false
                layer.enabled: true; layer.smooth: true
                Rectangle { anchors.fill: parent; radius: width / 2; color: "black" }
            }
            Image {
                id: avatarImg
                anchors.fill: parent
                source: ls.st.avatar !== "" ? "file://" + ls.st.avatar : ""
                fillMode: Image.PreserveAspectCrop
                asynchronous: true; smooth: true; mipmap: true
                sourceSize: Qt.size(256, 256)
                layer.enabled: true; layer.smooth: true
                layer.effect: MultiEffect { maskEnabled: true; maskSource: avMask; maskThresholdMin: 0.5; maskSpreadAtMin: 1.0 }
            }
            Rectangle {
                anchors.fill: parent; radius: width / 2; color: "transparent"
                border.width: 1; border.color: Qt.rgba(1, 1, 1, 0.22)
            }
        }

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            text: ls.st.userName
            color: "white"; font.family: ls.fam; font.pixelSize: 15 * ls.u; font.weight: Font.DemiBold
            layer.enabled: true
            layer.effect: MultiEffect { shadowEnabled: true; shadowBlur: 0.5; shadowOpacity: 0.3; shadowVerticalOffset: 1 }
        }

        // password pill
        Item {
            id: pwBox
            anchors.horizontalCenter: parent.horizontalCenter
            width: (ls.st.pass.length > 0 || ls.st.engaged ? 236 : 210) * ls.u
            height: 36 * ls.u
            Behavior on width { NumberAnimation { duration: 450; easing.type: Easing.OutQuint } }
            readonly property bool pressed: pwMa.pressed || ls.enterHeld
            transform: [
                Translate { id: shakeT; x: 0 },
                Scale {
                    origin.x: pwBox.width / 2; origin.y: pwBox.height / 2
                    xScale: pwBox.pressed ? 1.045 : 1.0
                    yScale: pwBox.pressed ? 0.86 : 1.0
                    Behavior on xScale { NumberAnimation { duration: pwBox.pressed ? 140 : 420; easing.type: Easing.OutQuint } }
                    Behavior on yScale { NumberAnimation { duration: pwBox.pressed ? 140 : 420; easing.type: Easing.OutQuint } }
                }
            ]

            SequentialAnimation {
                id: shake
                NumberAnimation { target: shakeT; property: "x"; to: -16 * ls.u; duration: 55; easing.type: Easing.OutQuint }
                NumberAnimation { target: shakeT; property: "x"; to: 14 * ls.u; duration: 80; easing.type: Easing.InOutQuad }
                NumberAnimation { target: shakeT; property: "x"; to: -10 * ls.u; duration: 75; easing.type: Easing.InOutQuad }
                NumberAnimation { target: shakeT; property: "x"; to: 7 * ls.u; duration: 70; easing.type: Easing.InOutQuad }
                NumberAnimation { target: shakeT; property: "x"; to: -3 * ls.u; duration: 65; easing.type: Easing.InOutQuad }
                NumberAnimation { target: shakeT; property: "x"; to: 0; duration: 90; easing.type: Easing.OutQuint }
            }
            Connections { target: ls.st; function onFailsChanged() { if (ls.st.fails > 0) shake.restart(); } }

            Glass {
                anchors.fill: parent
                src: glassTex; frame: ls
                cornerR: height / 2; thickness: 18; tint: 0.50; shadowAmt: 0.4
            }
            MouseArea {
                id: pwMa
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.IBeamCursor
                onPressed: { ls.forceActiveFocus(); ls.st.poke(); }
            }
            ContourGlow {
                cornerR: pwBox.height / 2
                hovered: pwMa.containsMouse || pwBox.pressed
                boost: pwBox.pressed ? 1.6 : 1.0
                at: pwMa.containsMouse ? Qt.point(pwMa.mouseX, pwMa.mouseY) : Qt.point(pwBox.width / 2, 0)
                glowColor: "white"
            }

            Text {
                anchors.left: parent.left; anchors.leftMargin: 16 * ls.u
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Enter Password")
                color: Qt.rgba(1, 1, 1, 0.62)
                font.family: ls.fam; font.pixelSize: 14 * ls.u
                opacity: ls.st.pass.length === 0 ? 1 : 0
                Behavior on opacity { NumberAnimation { duration: 140 } }
            }

            ListModel { id: dotModel }
            function syncDots() {
                var want = ls.st.pass.length, alive = 0, i;
                for (i = 0; i < dotModel.count; i++) if (!dotModel.get(i).dying) alive++;
                while (alive < want) { dotModel.append({ dying: false }); alive++; }
                for (i = dotModel.count - 1; i >= 0 && alive > want; i--)
                    if (!dotModel.get(i).dying) { dotModel.setProperty(i, "dying", true); alive--; }
            }
            Connections { target: ls.st; function onPassChanged() { pwBox.syncDots(); } }
            Item {
                anchors.left: parent.left; anchors.leftMargin: 16 * ls.u
                anchors.right: goBtn.left; anchors.rightMargin: 8 * ls.u
                anchors.verticalCenter: parent.verticalCenter
                height: 12 * ls.u
                clip: true
                Row {
                    id: dotRow
                    anchors.verticalCenter: parent.verticalCenter
                    x: Math.min(0, parent.width - width)
                    Behavior on x { NumberAnimation { duration: 220; easing.type: Easing.OutCubic } }
                    Repeater {
                        model: dotModel
                        delegate: Item {
                            id: dotCell
                            required property int index
                            required property bool dying
                            readonly property real step: 12 * ls.u
                            property real grow: 0
                            width: step * grow; height: 12 * ls.u
                            Component.onCompleted: grow = 1
                            onDyingChanged: if (dying) { grow = 0; dotGone.start(); }
                            Behavior on grow { NumberAnimation { duration: dotCell.dying ? 200 : 240; easing.type: Easing.OutCubic } }
                            Rectangle {
                                x: 2.5 * ls.u; anchors.verticalCenter: parent.verticalCenter
                                width: 7 * ls.u; height: width; radius: width / 2
                                color: "white"
                                opacity: dotCell.grow
                                scale: 0.35 + 0.65 * dotCell.grow
                            }
                            Timer { id: dotGone; interval: 230; onTriggered: { for (var i = dotModel.count - 1; i >= 0; i--) if (dotModel.get(i).dying) { dotModel.remove(i); break; } } }
                        }
                    }
                }
            }

            Item {
                id: goBtn
                anchors.right: parent.right; anchors.rightMargin: 6 * ls.u
                anchors.verticalCenter: parent.verticalCenter
                width: 24 * ls.u; height: width
                readonly property bool on: ls.st.pass.length > 0 || ls.st.busy
                opacity: on ? 1 : 0
                scale: on ? 1 : 0.4
                Behavior on opacity { NumberAnimation { duration: 200 } }
                Behavior on scale { NumberAnimation { duration: 340; easing.type: Easing.OutQuint } }
                Rectangle {
                    anchors.fill: parent; radius: width / 2
                    color: Qt.rgba(1, 1, 1, goMa.pressed ? 0.42 : 0.26)
                    visible: !ls.st.busy
                }
                Canvas {
                    anchors.fill: parent
                    visible: !ls.st.busy
                    onPaint: {
                        var c = getContext("2d"); c.reset();
                        var w = width;
                        c.strokeStyle = "white"; c.lineWidth = Math.max(1.6, w * 0.085); c.lineCap = "round"; c.lineJoin = "round";
                        c.beginPath(); c.moveTo(w * 0.28, w * 0.5); c.lineTo(w * 0.72, w * 0.5); c.stroke();
                        c.beginPath(); c.moveTo(w * 0.53, w * 0.31); c.lineTo(w * 0.72, w * 0.5); c.lineTo(w * 0.53, w * 0.69); c.stroke();
                    }
                    onWidthChanged: requestPaint()
                }
                Canvas {
                    anchors.fill: parent
                    visible: ls.st.busy
                    onPaint: {
                        var c = getContext("2d"); c.reset();
                        var w = width;
                        c.strokeStyle = "white"; c.lineWidth = Math.max(1.6, w * 0.09); c.lineCap = "round";
                        c.beginPath(); c.arc(w / 2, w / 2, w * 0.36, 0, Math.PI * 1.4); c.stroke();
                    }
                    onWidthChanged: requestPaint()
                    RotationAnimator on rotation { from: 0; to: 360; duration: 800; loops: Animation.Infinite; running: ls.st.busy }
                }
                MouseArea {
                    id: goMa
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: ls.st.submit()
                }
            }
        }

        MorphText {
            horizontalAlignment: Text.AlignHCenter
            anchors.horizontalCenter: parent.horizontalCenter
            text: ls.st.message !== "" ? ls.st.message : I18n.tr("Enter your password to sign in")
            color: ls.st.message !== "" ? Qt.rgba(1, 0.78, 0.76, 0.95) : Qt.rgba(1, 1, 1, 0.55)
            font.family: ls.fam; font.pixelSize: 12 * ls.u
            opacity: ls.st.engaged || ls.st.message !== "" ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: 300 } }
        }
    }

    // ═════════════ LIGHTWEIGHT POWER ACTIONS (bottom right) ═════════════
    Row {
        visible: ls.isPrimary
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.margins: 24 * ls.u
        spacing: 10 * ls.u
        opacity: ls.shown && !ls.leaving ? 0.82 : 0
        Behavior on opacity { NumberAnimation { duration: 500; easing.type: Easing.OutQuint } }

        Repeater {
            model: [
                { label: "Restart", action: "reboot" },
                { label: "Shut Down", action: "poweroff" }
            ]
            delegate: Rectangle {
                required property var modelData
                width: btnLbl.implicitWidth + 24 * ls.u
                height: 30 * ls.u
                radius: height / 2
                color: Qt.rgba(1, 1, 1, pwrMa.containsMouse ? 0.22 : 0.12)
                border.width: 1
                border.color: Qt.rgba(1, 1, 1, 0.20)
                Behavior on color { ColorAnimation { duration: 150 } }
                Text {
                    id: btnLbl
                    anchors.centerIn: parent
                    text: modelData.label
                    color: "white"
                    font.family: ls.fam
                    font.pixelSize: 12 * ls.u
                    font.weight: Font.Medium
                }
                MouseArea {
                    id: pwrMa
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: {
                        if (modelData.action === "reboot") ls.st.reboot();
                        else ls.st.powerOff();
                    }
                }
            }
        }
    }

    // ═════════════ INPUT ═════════════
    property bool enterHeld: false
    Keys.onReleased: event => {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
            if (!event.isAutoRepeat) ls.enterHeld = false;
        }
    }
    Keys.onPressed: event => {
        ls.st.poke();
        if (ls.st.busy || ls.st.unlocking) { event.accepted = true; return; }
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
            ls.enterHeld = true;
            if (event.isAutoRepeat) { event.accepted = true; return; }
            ls.st.submit();
        } else if (event.key === Qt.Key_Escape) {
            ls.st.pass = "";
        } else if (event.key === Qt.Key_Backspace) {
            if (event.modifiers & Qt.ControlModifier) ls.st.pass = "";
            else ls.st.pass = ls.st.pass.slice(0, -1);
        } else if ((event.modifiers & Qt.ControlModifier) && event.key === Qt.Key_U) {
            ls.st.pass = "";
        } else if (event.text !== "" && event.text.charCodeAt(0) >= 32 && !(event.modifiers & Qt.ControlModifier)) {
            ls.st.pass += event.text;
            ls.st.message = "";
        }
        event.accepted = true;
    }

    MouseArea {
        anchors.fill: parent
        z: -1
        hoverEnabled: true
        property point last: Qt.point(-1, -1)
        onPositionChanged: mouse => {
            if (last.x >= 0 && (Math.abs(mouse.x - last.x) > 2 || Math.abs(mouse.y - last.y) > 2))
                ls.st.poke();
            last = Qt.point(mouse.x, mouse.y);
        }
        onClicked: { ls.forceActiveFocus(); ls.st.poke(); }
    }
}
