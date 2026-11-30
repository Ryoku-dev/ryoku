import QtQuick
import Quickshell
import Lithic as Style
import shell.services as Services
import Ryoku.Ui.Singletons as Ui

ShellRoot {
    id: probe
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
                surfaceMatches: Qt.colorEqual(Services.Theme.surface, Style.Lithic.ground),
                inkMatches: Qt.colorEqual(Services.Theme.onSurface, Style.Lithic.fg),
                accentMatches: Qt.colorEqual(Services.Theme.primary, Style.Lithic.gold),
                uiDesign: Ui.Tokens.design,
                uiPaletteMatches: Qt.colorEqual(Ui.Tokens.paper, Style.Lithic.ground)
                    && Qt.colorEqual(Ui.Tokens.paperLift, Style.Lithic.stone1)
                    && Qt.colorEqual(Ui.Tokens.ink, Style.Lithic.fg)
                    && Qt.colorEqual(Ui.Tokens.sun, Style.Lithic.gold)
                    && Qt.colorEqual(Ui.Tokens.alert, Style.Lithic.jasper)
            }));
        }
    }
}
