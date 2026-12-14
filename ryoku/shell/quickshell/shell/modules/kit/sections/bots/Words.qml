pragma Singleton

import QtQuick
import Ryoku.Ui.Singletons

// What the Bots tab calls things: states, approvals and times.
QtObject {
    readonly property var states: ({
        needs: I18n.tr("Needs you"), working: I18n.tr("Working"), paused: I18n.tr("Paused"),
        scheduled: I18n.tr("Scheduled"), ready: I18n.tr("Ready")
    })
    readonly property var asks: ({
        team: I18n.tr("Change this team?"), configure: I18n.tr("Update this bot?"), read: I18n.tr("Read this chat?"),
        create: I18n.tr("Start a chat?"), rename: I18n.tr("Rename this chat?"), draft: I18n.tr("Save a draft in this chat?"),
        send: I18n.tr("Send a message to this chat?"), settle: I18n.tr("Settle this chat?"), snooze: I18n.tr("Snooze this chat?"),
        wake: I18n.tr("Wake this chat?"), schedule: I18n.tr("Change this schedule?"), hire: I18n.tr("Create this bot?"),
        assign: I18n.tr("Assign this task?"), vault: I18n.tr("Use a saved credential?"), secret: I18n.tr("A secret is needed"), show: I18n.tr("Show this file?"),
        "connector-access": I18n.tr("Change connector access?"), ryoport: I18n.tr("Allow this Ryoport action?"),
        "ryoport-view": I18n.tr("Open the guest view?"), "ryoku-desktop": I18n.tr("Allow this desktop action?"), doctor: I18n.tr("Repair this?")
    })

    // a bot's shell command arrives under two lines of label
    readonly property var shell: /^Allow tool: bash\nCommand: /

    function ask(approval) {
        return shell.test(approval.detail ?? "") ? I18n.tr("Run this command?") : approval.projectTool ? I18n.tr("Run this project tool?") : asks[approval.action] ?? I18n.tr("Allow this action?");
    }

    // everything the owner needs to judge a request; a project tool says where it runs and what it reaches
    function request(approval) {
        const tool = approval.projectTool;
        return tool ? [tool.command, tool.directory, [tool.method, tool.endpoint].filter(Boolean).join(" "), tool.variable, tool.arguments].filter(Boolean).join("\n")
            : (approval.detail ?? "").replace(shell, "");
    }

    function ago(at, now) {
        const minutes = Math.max(0, Math.floor((now - at) / 60000));
        return !at ? "" : minutes < 1 ? I18n.tr("Just now") : minutes < 60 ? I18n.tr("%1m ago").arg(minutes)
            : minutes < 1440 ? I18n.tr("%1h ago").arg(Math.floor(minutes / 60)) : I18n.tr("%1d ago").arg(Math.floor(minutes / 1440));
    }

    function clock(at, now) {
        const seconds = at ? Math.max(0, Math.floor((now - at) / 1000)) : 0;
        const pad = value => String(value).padStart(2, "0");
        const hours = Math.floor(seconds / 3600), minutes = Math.floor(seconds / 60) % 60;
        return (hours > 0 ? hours + ":" + pad(minutes) : minutes) + ":" + pad(seconds % 60);
    }

    function when(at) {
        const date = new Date(at), today = new Date();
        const time = TimeFormat.format(date);
        if (date.toDateString() === today.toDateString())
            return time;
        const near = at - today.getTime() < 6 * 86400000;
        return date.toLocaleDateString(TimeFormat.locale, near ? "ddd" : "MMM d") + ", " + time;
    }
}
