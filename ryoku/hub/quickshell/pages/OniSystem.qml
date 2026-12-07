import QtQuick
import "../components"
import "../schema/oni-system.js" as Schema

// Oni is set up in its own app; Settings keeps only the switch and the way in, so the page
// reads nothing of its own and has nothing to refresh when it is shown again
SettingsPage {
    pageId: "oni-system"
    schema: Schema
}
