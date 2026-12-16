pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import shell.services
import "../kit" as K

Item {
    id: root

    required property var scene
    property bool shown: false
    property var args: ({})
    property bool profileClaimed: false
    readonly property bool lidLoaded: LidPolicy.loaded
    readonly property bool keepRunningWithLidClosed: LidPolicy.keepRunningOnAc
    readonly property bool onlyWhenPluggedIn: LidPolicy.onlyWhenPluggedIn
    property string lidError: ""

    implicitWidth: sheet.implicitWidth
    implicitHeight: sheet.implicitHeight

    readonly property var profileModel: (PowerProfiles.profiles || []).map(function(profile) {
        return {
            value: profile,
            label: root.profileLabel(profile),
            icon: root.profileIcon(profile)
        };
    })
    readonly property string remainingText: {
        if (!Battery.hasTime)
            return "";
        if (Battery.charging)
            return "Full in " + Battery.timeStr;
        if (Battery.discharging)
            return Battery.timeStr + " remaining";
        return Battery.timeStr;
    }
    readonly property string batteryState: {
        if (Battery.charging) return "Charging";
        if (Battery.full) return "Plugged in, full";
        if (Battery.discharging) return "Discharging";
        return "Plugged in";
    }

    function profileLabel(profile) {
        if (profile === "power-saver") return "Saver";
        if (profile === "performance") return "Performance";
        if (profile === "balanced") return "Balanced";
        return String(profile || "").replace(/-/g, " ");
    }

    function profileIcon(profile) {
        if (profile === "power-saver") return "battery_saver";
        if (profile === "performance") return "bolt";
        return "balance";
    }

    function setProfileClaim(enabled) {
        if (profileClaimed === enabled)
            return;
        profileClaimed = enabled;
        PowerProfiles.setActive(root, enabled);
    }

    function refreshLid() {
        if (shown)
            LidPolicy.refresh();
    }

    function setLid(key, enabled) {
        if (!lidLoaded || LidPolicy.refreshing || lidWrite.running
                || (key !== "keepRunningOnAc" && key !== "onlyWhenPluggedIn"))
            return;
        lidError = "";
        lidWrite.command = ["ryoku-hub", "cpu", "set", "lid", key,
            enabled ? "on" : "off"];
        lidWrite.running = true;
    }

    onShownChanged: {
        setProfileClaim(shown);
        if (shown) {
            lidError = "";
            refreshLid();
        }
    }
    Component.onCompleted: {
        setProfileClaim(shown);
        refreshLid();
    }
    Component.onDestruction: setProfileClaim(false)

    Process {
        id: lidWrite
        command: []
        onExited: code => {
            if (code !== 0)
                root.lidError = I18n.tr("Could not save lid settings");
            root.refreshLid();
        }
    }

    K.Sheet {
        id: sheet
        pageWidth: 320

        Column {
            width: parent.width
            spacing: K.Style.s4

            Item {
                visible: Battery.present
                width: parent.width
                implicitHeight: Math.max(percentLabel.implicitHeight, stateLabel.implicitHeight)

                K.Label {
                    id: percentLabel
                    anchors.left: parent.left
                    text: Battery.pct + "%"
                    role: "display"
                    numeric: true
                }

                K.Label {
                    id: stateLabel
                    anchors.left: percentLabel.right
                    anchors.leftMargin: K.Style.s3
                    anchors.right: parent.right
                    anchors.baseline: percentLabel.baseline
                    text: root.batteryState
                    role: "body"
                    tone: "dim"
                }
            }

            K.Label {
                visible: Battery.present && root.remainingText.length > 0
                width: parent.width
                text: root.remainingText
                role: "body"
                numeric: true
            }

            Item {
                visible: Battery.present
                width: parent.width
                height: K.Style.rowH

                Rectangle {
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: parent.top
                    height: K.Style.border
                    color: K.Style.lineSoft
                }

                K.Label {
                    anchors.left: parent.left
                    anchors.right: healthValue.left
                    anchors.rightMargin: K.Style.s2
                    anchors.verticalCenter: parent.verticalCenter
                    text: "Battery health"
                    role: "body"
                }

                K.Label {
                    id: healthValue
                    objectName: "batteryHealthValue"
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    text: Battery.healthSupported ? Battery.health + "%" : "Unavailable"
                    role: "body"
                    tone: "dim"
                    numeric: Battery.healthSupported
                }
            }

            K.Label {
                visible: !Battery.present
                width: parent.width
                text: "No internal battery"
                role: "body"
                tone: "dim"
            }

            K.Segmented {
                visible: PowerProfiles.available
                width: parent.width
                model: root.profileModel
                value: PowerProfiles.profile
                onPicked: value => PowerProfiles.setProfile(value)
            }

            K.Section {
                visible: Battery.present
                width: parent.width

                Item {
                    id: lidRow
                    objectName: "lidRow"
                    width: parent.width
                    implicitHeight: K.Style.rowH + K.Style.s2
                    enabled: root.lidLoaded && !LidPolicy.refreshing && !lidWrite.running
                    opacity: enabled ? 1 : 0.38

                    K.Label {
                        anchors.left: parent.left
                        anchors.right: lidSwitch.left
                        anchors.rightMargin: K.Style.s3
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Keep running with lid closed")
                        role: "body"
                    }

                    K.Switch {
                        id: lidSwitch
                        objectName: "lidSwitch"
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        checked: root.keepRunningWithLidClosed
                        onToggled: value => root.setLid("keepRunningOnAc", value)
                    }
                }

                K.Segmented {
                    width: parent.width
                    enabled: root.lidLoaded && root.keepRunningWithLidClosed
                        && !LidPolicy.refreshing && !lidWrite.running
                    model: [
                        { value: "plugged", label: I18n.tr("Plugged in") },
                        { value: "always", label: I18n.tr("Always") }
                    ]
                    value: root.onlyWhenPluggedIn ? "plugged" : "always"
                    onPicked: value => root.setLid("onlyWhenPluggedIn", value === "plugged")
                }

                K.Label {
                    visible: root.lidError.length > 0 || LidPolicy.error.length > 0
                    width: parent.width
                    text: root.lidError || LidPolicy.error
                    role: "caption"
                    tone: "alert"
                }
            }

            K.Button {
                width: parent.width
                text: "Power settings"
                icon: "settings"
                variant: "outline"
                onClicked: root.scene.openHub("power")
            }
        }
    }
}
