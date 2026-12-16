import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// the last install, update or removal that went well, for a few seconds
Row {
    id: line

    property var job: null
    property string text: ""

    spacing: LithicTokens.space.s2
    opacity: line.text !== "" ? 1 : 0
    visible: opacity > 0
    Behavior on opacity {
        NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
    }

    Connections {
        target: line.job
        function onFinished(target, action, ok) {
            if (!ok)
                return;
            var name = line.job.label;
            if (action === "install")
                line.text = I18n.tr("%1 was installed.").arg(name);
            else if (action === "off")
                line.text = I18n.tr("%1 is off. Ryoku updates leave it as it is.").arg(name);
            else if (action === "on")
                line.text = I18n.tr("%1 is on again.").arg(name);
            else if (action === "update" && (target === "ryoku:ryotunes" || target === "ryoku:ryoport"))
                line.text = I18n.tr("%1 was updated. If it is running, quit and reopen it.").arg(name);
            else
                line.text = action === "update" ? I18n.tr("%1 is up to date.").arg(name) : I18n.tr("%1 was removed.").arg(name);
            doneTimer.restart();
        }
    }
    Timer {
        id: doneTimer
        interval: 8000
        onTriggered: line.text = ""
    }

    Glyph {
        anchors.verticalCenter: parent.verticalCenter
        name: "check"
        size: 16
        ink: Lithic.jade
    }
    Label {
        anchors.verticalCenter: parent.verticalCenter
        text: line.text
        typeRole: "detail"
    }
}
