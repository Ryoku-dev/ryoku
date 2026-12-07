import QtQuick
import QtTest
import "../../ryoku/shell/quickshell/shell/modules/oni/approval"

// The approval pop-up's card must never allow by accident. Run from the repository root:
//   QT_QPA_PLATFORM=offscreen "$(qmake6 -query QT_HOST_BINS)/qmltestrunner" -import docs/lithic/library/qml -import tests/qml/stubs -input tests/qml/tst_oni_approval.qml
Item {
    id: root
    width: 520
    height: 420

    readonly property string longCommand: "rm -rf ./build ../shared/cache && npm ci --prefer-offline && npm run build -- --mode production --outDir dist/release --verbose"

    function approval(id, kind, subject, options) {
        return {
            id: id, kind: kind, title: "Oni wants to run a program.", subject: subject, detail: [], risk: "normal",
            requester: "Claude Code", options: options || ["once", "session", "always", "deny"], expires: Date.now() / 1000 + 120
        };
    }

    // what onid sends for a plan of n steps in two apps
    function plan(id, n) {
        const detail = [];
        for (let i = 1; i <= n; i++)
            detail.push(i + ". Click element " + i + " in " + (i % 2 ? "Calculator" : "Firefox"));
        detail.push("Each step reads the window again, and that text may be sent to the model.");
        return {
            id: id, kind: "plan", title: "Oni wants to run a plan of " + n + " steps in Calculator, Firefox.",
            subject: "ryoni tool plan (" + n + " steps, 0a1b2c3d)", detail: detail, risk: "normal",
            requester: "omp", options: ["once", "session", "always", "deny"], expires: Date.now() / 1000 + 120
        };
    }

    ApprovalCard {
        id: card
        x: 40
        y: 40
        ticking: false
    }

    SignalSpy {
        id: answers
        target: card
        signalName: "answered"
    }

    // the Alt+Space bar's arrangement: the keys stay in its field, the choices sit beside it
    FocusScope {
        id: bar
        y: 340
        width: 480
        height: 70

        TextInput {
            id: field
            width: 200
            height: 24
            focus: true
        }
        ChoiceRow {
            id: barChoices
            y: 30
            width: 480
            options: ["once", "session", "always", "deny"]
            takesFocus: false
        }
    }

    SignalSpy {
        id: barAnswers
        target: barChoices
        signalName: "chosen"
    }

    TestCase {
        name: "OniApproval"
        when: windowShown

        function show(entry) {
            card.approval = null;
            tryCompare(card, "reveal", 0);
            card.approval = entry;
            tryCompare(card, "arrive", 1);
            tryCompare(card, "heldId", entry.id);
            answers.clear();
        }

        function test_enterAndSpaceAllowNothingUntilAChoiceHasTheFocus() {
            show(root.approval("a1", "tool", "git status"));
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_Enter);
            keyClick(Qt.Key_Space);
            compare(answers.count, 0);
        }

        function test_escapeDenies() {
            show(root.approval("b1", "tool", "git status"));
            keyClick(Qt.Key_Escape);
            compare(answers.count, 1);
            compare(answers.signalArguments[0][0], "b1");
            compare(answers.signalArguments[0][1], "deny");
        }

        function test_tabWalksTheChoicesAndEnterAnswersTheOneInFocus() {
            show(root.approval("c1", "tool", "git status"));
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Return);
            compare(answers.count, 1);
            compare(answers.signalArguments[0][1], "once");
            answers.clear();
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Return);
            compare(answers.signalArguments[0][1], "deny");
        }

        function test_aLongCommandCannotBeAllowedBeforeItsEndWasRead() {
            show(root.approval("d1", "tool", root.longCommand));
            verify(!card.ready);
            card.answer("once");
            card.answer("always");
            compare(answers.count, 0);
            // only Deny can take the focus while the Allow choices wait
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Return);
            compare(answers.count, 1);
            compare(answers.signalArguments[0][1], "deny");
            answers.clear();
            keyClick(Qt.Key_End);
            tryVerify(() => card.ready);
            card.answer("once");
            compare(answers.count, 1);
            compare(answers.signalArguments[0][1], "once");
        }

        function test_readingOneCommandDoesNotUnlockTheNext() {
            show(root.approval("e1", "tool", root.longCommand));
            keyClick(Qt.Key_End);
            tryVerify(() => card.ready);
            card.approval = root.approval("e2", "tool", root.longCommand.slice(0, 96));
            tryCompare(card, "heldId", "e2");
            tryCompare(card, "ink", 1);
            verify(!card.ready);
            card.answer("once");
            compare(answers.count, 0);
        }

        function test_theNextApprovalStartsWithNoChoiceInFocus() {
            show(root.approval("f1", "tool", "git status"));
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            card.approval = root.approval("f2", "tool", "git push");
            tryCompare(card, "heldId", "f2");
            tryCompare(card, "ink", 1);
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_Space);
            compare(answers.count, 0);
        }

        function test_aStoredKeyUseIsNotHeldBackByItsLength() {
            show(root.approval("g1", "use", "GET https://api.github.com/repos/ryoku-dev/ryoku/actions/runs?per_page=100&status=in_progress&branch=hyperion"));
            verify(card.ready);
            card.answer("session");
            compare(answers.signalArguments[0][1], "session");
        }

        function test_aChoiceInTheBarNeverTakesTheKeysFromItsField() {
            bar.forceActiveFocus();
            verify(field.activeFocus);
            const deny = barChoices.stops()[0];
            mouseClick(deny, deny.width / 2, deny.height / 2);
            compare(barAnswers.count, 1);
            compare(barAnswers.signalArguments[0][0], "deny");
            verify(field.activeFocus);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Return);
            keyClick(Qt.Key_Space);
            compare(barAnswers.count, 1);
        }

        function test_onlyOfferedAnswersCanBeGiven() {
            show(root.approval("h1", "tool", "git status", ["once", "deny"]));
            card.answer("always");
            card.answer("session");
            compare(answers.count, 0);
            card.answer("once");
            compare(answers.count, 1);
        }

        function test_anAgentsPermissionIsReadToItsEndLikeACommand() {
            const agent = root.approval("i1", "agent", root.longCommand, ["once", "always", "deny"]);
            agent.title = "omp wants to run a command.";
            agent.detail = ["Run the build", "/home/nero/Work/ryoku"];
            show(agent);
            compare(card.tag, "Agent permission");
            compare(card.details.length, 2);
            verify(!card.ready);
            card.answer("once");
            compare(answers.count, 0);
            keyClick(Qt.Key_End);
            tryVerify(() => card.ready);
            card.answer("always");
            compare(answers.signalArguments[0][1], "always");
        }

        function test_aPlanListsItsStepsAndTheAppsItTouches() {
            show(root.plan("j1", 3));
            compare(card.tag, "Plan of 3 steps");
            compare(card.planned.steps.length, 3);
            compare(card.planned.apps.join(","), "Calculator,Firefox");
            // only the note under the steps is left as detail, the digest is not drawn
            compare(card.details.length, 1);
            verify(card.ready);
            card.answer("session");
            compare(answers.signalArguments[0][1], "session");
        }

        function test_aLongPlanCannotBeAllowedBeforeItsLastStepWasReached() {
            show(root.plan("k1", 24));
            verify(!card.ready);
            card.answer("once");
            card.answer("always");
            compare(answers.count, 0);
            keyClick(Qt.Key_Down);
            verify(!card.ready);
            keyClick(Qt.Key_End);
            tryVerify(() => card.ready);
            card.answer("once");
            compare(answers.signalArguments[0][1], "once");
        }

        function test_readingOnePlanDoesNotUnlockTheNext() {
            show(root.plan("l1", 24));
            keyClick(Qt.Key_End);
            tryVerify(() => card.ready);
            card.approval = root.plan("l2", 25);
            tryCompare(card, "heldId", "l2");
            tryCompare(card, "ink", 1);
            verify(!card.ready);
            card.answer("once");
            compare(answers.count, 0);
        }

        function test_anExplicitApprovalOffersOnlyOnceAndDeny() {
            const explicit = root.approval("m1", "explicit", "ryoni tool desktop key gedit Super+L", ["once", "deny"]);
            explicit.title = "Oni wants to press a system shortcut, Super+L.";
            explicit.risk = "high";
            show(explicit);
            compare(card.tag, "Asked every time");
            card.answer("session");
            card.answer("always");
            compare(answers.count, 0);
            // two choices to walk: a third Tab comes back to the first
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Tab);
            keyClick(Qt.Key_Return);
            compare(answers.count, 1);
            compare(answers.signalArguments[0][1], "deny");
        }

        function test_aBrowserSiteNamesTheSiteAndIsNotHeldBack() {
            const site = root.approval("n1", "site", "github.com", ["once", "session", "always", "deny"]);
            site.title = "Oni wants to use pages of github.com in its own browser.";
            show(site);
            compare(card.tag, "Website");
            verify(card.ready);
            card.answer("once");
            compare(answers.signalArguments[0][1], "once");
        }

        function test_aPlainToolHasNoTag() {
            show(root.approval("o1", "tool", "git status"));
            compare(card.tag, "");
            show(root.approval("o2", "use", "GET https://x.test"));
            compare(card.tag, "");
        }
    }
}
