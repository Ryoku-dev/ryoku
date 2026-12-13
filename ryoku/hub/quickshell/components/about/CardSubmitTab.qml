pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"
import ".."

// the studio's Submit tab: a design or picture sent for online review under the Ryoku Account.
// Signing in and linking this computer live on the Ryoku Account page; this tab leads there
Column {
    id: root
    property var hub: null
    property bool live: false
    property string submissionKind: "design"
    property string submissionPath: ""
    property bool rights: false
    property bool policy: false
    property bool review: false
    readonly property bool cardConsentReady: CardAccount.status.cardConsentReady !== undefined
        ? CardAccount.status.cardConsentReady === true : !!CardAccount.status.consent
        && !!CardAccount.status.consent.account && CardAccount.status.consent.account.accepted === true
        && !!CardAccount.status.consent.cards && CardAccount.status.consent.cards.accepted === true
    spacing: LithicTokens.space.s4
    onLiveChanged: {
        CardAccount.active = root.live;
        if (!root.live)
            root.clearAssent();
        else if (!CardAccount.busy)
            CardAccount.refresh();
    }
    Component.onDestruction: CardAccount.active = false
    function clearAssent() { root.rights = false; root.policy = false; root.review = false; }
    function chooseDesign() { folder.open(); }
    function chooseHero() { image.open(); }
    Connections {
        target: CardAccount
        function onDraftChanged() { root.clearAssent(); }
    }
    FolderChooser {
        id: folder
        overlayParent: root.hub ? root.hub.overlayItem : null
        title: I18n.tr("Choose the design folder to submit")
        onAccepted: {
            root.submissionKind = "design";
            root.submissionPath = folder.localPath(folder.selectedFolder);
            CardAccount.draft = null;
        }
    }
    ImageChooser {
        id: image
        inspectImages: true
        overlayParent: root.hub ? root.hub.overlayItem : null
        title: I18n.tr("Choose an image or animation to submit")
        videos: false
        onAccepted: {
            root.submissionKind = "hero";
            root.submissionPath = image.localPath(image.selectedFile);
            CardAccount.draft = null;
        }
    }
    Note {
        text: CardAccount.signedIn
            ? I18n.tr("Submissions go out under your Ryoku Account. Making and wearing cards offline needs no account.")
            : I18n.tr("Submitting a design for online review needs your Ryoku Account. Making and wearing cards offline needs none.")
    }
    Plaque {
        text: I18n.tr("Open Ryoku Account")
        kind: CardAccount.signedIn ? "quiet" : "gold"
        small: true
        glyph: "account_circle"
        enabled: !!root.hub
        onClicked: root.hub.navigate("ryoku-account", "")
    }
    Note { visible: CardAccount.error !== ""; text: CardAccount.error; ink: Lithic.jasper }
    Note { visible: CardAccount.message !== ""; text: CardAccount.message }
    CardSubmissionPanel { width: parent.width; visible: CardAccount.signedIn; hub: root.hub; host: root }
    component Note: Label {
        textFormat: Text.PlainText
        width: root.width
        typeRole: "detail"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }
}
