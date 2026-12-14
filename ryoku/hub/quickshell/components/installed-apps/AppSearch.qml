import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../launcher"
import "apps.js" as Apps

// which apps the launcher leaves out of app search, and the one way these pages change that
Item {
    id: search

    required property string pageId

    readonly property var bind: ({ store: "launcher", key: "hiddenApps" })
    readonly property var hidden: {
        var v = Changes.value(search.bind);
        return Array.isArray(v) ? v : [];
    }
    readonly property bool ready: styles.ready
    // a launcher that cannot hide apps shows every one
    readonly property bool canHide: styles.ready && styles.supports("hiddenApps")

    visible: false

    function setShown(app, shown) {
        Changes.set(search.bind, Apps.withHidden(search.hidden, app.id, !shown), "Hidden apps", search.pageId,
            (shown ? I18n.tr("%1 shows in app search") : I18n.tr("%1 is out of app search")).arg(app.name));
    }

    Component.onCompleted: Changes.ensureStore("launcher", Qt.resolvedUrl("../launcher/LauncherStore.qml"))

    LauncherStyles {
        id: styles
    }
}
