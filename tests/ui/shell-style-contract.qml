import QtQuick
import Quickshell
import Lithic as Style
import shell.services as Services
import Ryoku.Ui.Singletons as Ui

ShellRoot {
    id: probe
    // Lithic's floating surfaces are a sheet above its ground; the round styles take surface as it is
    readonly property color paper: Style.Lithic.design === "lithic" ? Style.Lithic.stone1 : Style.Lithic.ground
    readonly property color lift: Style.Lithic.design === "lithic" ? Style.Lithic.stone2 : Style.Lithic.stone1
    property bool ownershipChecked: false
    property bool fullOwnershipFollowsSetting: false
    function checkOwnership() {
        Services.Config.subshell = "fixture";
        Services.Shells.index = {schema:1, active:Services.Config.barStyle, subshell:"fixture", items:[{
            id:"fixture", source:"store", prepared:true, subshellEntry:"/fixture/extras.qml",
            subshellOwns:["notifications"], ownsSetting:{notifications:"fixture.notifications"}
        }]};
        Services.Shells.indexRead = true;
        Services.Config.frame = {fixture:{notifications:false}};
        var disabled = !Services.Shells.owns("notifications");
        Services.Config.frame = {fixture:{notifications:true}};
        var enabled = Services.Shells.owns("notifications");
        Services.Config.frame = {};
        var missing = Services.Shells.owns("notifications");
        probe.fullOwnershipFollowsSetting = disabled && enabled && missing;
        probe.ownershipChecked = true;
    }
    Timer {
        interval: 200
        repeat: true
        running: true
        onTriggered: {
            if (!probe.ownershipChecked) probe.checkOwnership();
            console.log("STYLE_CONTRACT " + JSON.stringify({
                design: Services.Theme.design,
                colours: Services.Theme.colours,
                contrast: Services.Theme.contrast,
                tint: Services.Theme.tint,
                dark: Services.Theme.dark,
                paletteReady: Style.Lithic.paletteReady,
                fullOwnershipFollowsSetting: probe.fullOwnershipFollowsSetting,
                surfaceMatches: Qt.colorEqual(Services.Theme.surface, probe.paper),
                inkMatches: Qt.colorEqual(Services.Theme.onSurface, Style.Lithic.fg),
                accentMatches: Qt.colorEqual(Services.Theme.primary, Style.Lithic.gold),
                uiDesign: Ui.Tokens.design,
                uiPaletteMatches: Qt.colorEqual(Ui.Tokens.paper, probe.paper)
                    && Qt.colorEqual(Ui.Tokens.paperLift, probe.lift)
                    && Qt.colorEqual(Ui.Tokens.ink, Style.Lithic.fg)
                    && Qt.colorEqual(Ui.Tokens.sun, Style.Lithic.gold)
                    && Qt.colorEqual(Ui.Tokens.alert, Style.Lithic.jasper)
            }));
        }
    }
}
