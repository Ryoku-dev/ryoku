import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// the shell item's detail, opened by clicking its card: the preview large, the
// description, what it costs, and the action, which stays in sight however small the
// window. A picture enlarges in this same dialog; Escape goes back to the details, then
// closes and returns the keys to the card.
PictureDialog {
    id: root

    required property var card
    required property var catalog

    heading: card ? card.name : ""
    images: root.pictures
    footerActions: root.choices

    readonly property var shots: card ? catalog.screenshots(card) : []
    readonly property var pictures: root.shots.length > 0 ? root.shots : root.card && root.card.art ? [root.card.art] : []
    readonly property string action: card ? catalog.actionOf(card) : ""
    readonly property string actionText: catalog.actionText(action)
    readonly property string actionKind: action === "install" || action === "update" || action === "installbar" ? "line" : "tonal"
    // a second, quieter action a catalogue may offer beside the card's own, such as removing a part
    readonly property string extra: card && typeof catalog.extraActionOf === "function" ? catalog.extraActionOf(card) : ""
    // not "footer": the dialog's own footer property is FINAL, and redeclaring it fails the whole file
    readonly property var choices: {
        var out = [];
        if (root.action)
            out.push({ text: root.actionText, kind: root.actionKind, action: root.action });
        if (root.extra)
            out.push({ text: catalog.actionText(root.extra), kind: "quiet", action: root.extra });
        return out;
    }

    signal act(string id, string action)

    onFooterTriggered: index => {
        var chosen = root.choices[index];
        if (chosen)
            root.act(root.card.id, chosen.action);
    }

    details: Component {
        Column {
            ScreenshotGallery {
                width: parent.width
                title: root.card ? root.card.name : ""
                images: root.pictures
                heroMax: Math.max(160, root.bodyRoom * 0.45)
                shownTop: root.detailsTop - y
                shownBottom: root.detailsBottom - y
                onEnlarge: index => root.view(index)
            }

            Item { width: 1; height: LithicTokens.space.s4 }

            Label {
                width: parent.width
                text: root.describe()
                typeRole: "body"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }

            Item { width: 1; height: provenance.visible ? LithicTokens.space.s3 : 0 }

            StoreProvenance {
                id: provenance
                width: parent.width
                item: root.card
                glossed: true
            }

            Item { width: 1; height: root.facts.length > 0 ? LithicTokens.space.s4 : 0 }

            Column {
                width: parent.width
                spacing: LithicTokens.space.s2
                visible: root.facts.length > 0

                Repeater {
                    model: root.facts

                    Row {
                        required property var modelData
                        width: parent.width
                        spacing: LithicTokens.space.s3

                        Label {
                            width: 140
                            text: modelData.key
                            typeRole: "caption"
                            inkRole: "fg3"
                        }

                        Label {
                            width: parent.width - 140 - LithicTokens.space.s3
                            text: modelData.value
                            typeRole: "body"
                            inkRole: "fg"
                            wrapMode: Text.Wrap
                            elide: Text.ElideNone
                        }
                    }
                }
            }
        }
    }

    function describe() {
        if (!card)
            return "";
        var parts = [];
        if (card.summary)
            parts.push(card.summary);
        if (card.category === "subshells")
            parts.push(catalog.mode === "bar"
                ? I18n.tr("The bar from this subshell. Choose its dock and launcher separately.")
                : I18n.tr("A complete desktop preset with its supported components"));
        return parts.join(" ");
    }

    readonly property var facts: {
        if (!card)
            return [];
        var out = [];
        var blocked = catalog.blockedReason(card);
        if (card.unavailable && card.unavailableReason)
            out.push({ key: I18n.tr("Status"), value: I18n.tr(card.unavailableReason) });
        else if (card.downloadPaused && card.downloadPauseReason)
            out.push({ key: I18n.tr("Status"), value: I18n.tr(card.downloadPauseReason) });
        else if (blocked !== "")
            out.push({ key: I18n.tr("Status"), value: blocked });
        if (catalog.updatable(card))
            out.push({ key: I18n.tr("Version"), value: I18n.tr("%1 installed, %2 ready").arg(card.installedVersion).arg(card.version) });
        else if (card.installed && card.source === "shipped")
            out.push({ key: I18n.tr("Version"), value: I18n.tr("Comes with Ryoku") });
        else if (card.installed && card.installedVersion)
            out.push({ key: I18n.tr("Version"), value: I18n.tr("%1 from RyoStore").arg(card.installedVersion) });
        else if (card.version)
            out.push({ key: I18n.tr("Version"), value: I18n.tr("%1 in RyoStore").arg(card.version) });
        if (card.resourceTier)
            out.push({ key: I18n.tr("Cost"), value: card.resourceTier === "light" ? I18n.tr("Light") : card.resourceTier === "heavy" ? I18n.tr("Heavy") : I18n.tr("Standard") });
        var size = typeof catalog.sizeOf === "function" ? catalog.sizeOf(card) : "";
        if (size !== "")
            out.push({ key: I18n.tr("Download"), value: size });
        return out;
    }
}
