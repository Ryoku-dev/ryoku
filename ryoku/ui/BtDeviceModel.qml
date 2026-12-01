import QtQuick
import "Singletons"
import "lib/bluetooth.js" as BtName

// A Bluetooth device list as a ListModel whose rows ({ key, group, count })
// are edited in place as devices come, go and change, never rebuilt, so a
// view on it keeps its rows and its scroll position through a scan in a
// crowded room. Rows are grouped and ordered by BtName.rows (connected,
// paired, nearby by kind, unnamed devices folded behind one row); a view
// sections on `group` and looks each device up with device(key).
ListModel {
    id: model

    // the devices to list (Quickshell's Bluetooth.devices.values)
    property var devices: []
    // limit the list to some groups (BtName.GROUPS); empty lists them all
    property var groups: []
    // list the unnamed devices under their fold row
    property bool showUnnamed: false
    // addresses to leave out of the list
    property var exclude: []
    // keep only the devices this returns true for (null keeps them all)
    property var where: null

    readonly property var rows: BtName.rows(model.devices,
        { showUnnamed: model.showUnnamed, groups: model.groups.length > 0 ? model.groups : undefined,
          exclude: model.exclude, where: model.where })
    readonly property var byAddress: {
        var map = {};
        var list = model.devices || [];
        for (var i = 0; i < list.length; i++)
            if (list[i] && list[i].address)
                map[String(list[i].address)] = list[i];
        return map;
    }

    function device(key) { return model.byAddress[key] || null; }

    // a section heading for a group key
    function groupLabel(group) {
        switch (group) {
        case "connected": return I18n.tr("Connected");
        case "paired": return I18n.tr("Paired");
        case "audio": return I18n.tr("Audio");
        case "input": return I18n.tr("Mice & keyboards");
        case "phone": return I18n.tr("Phones");
        case "computer": return I18n.tr("Computers");
        case "unnamed": return I18n.tr("Unnamed");
        default: return I18n.tr("Other");
        }
    }

    onRowsChanged: BtName.sync(model, model.rows)
    Component.onCompleted: BtName.sync(model, model.rows)
}
