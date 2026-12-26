import QtQuick
import QtTest
import Lithic

Item {
    id: host
    width: 600
    height: 300
    property int hostReturns: 0
    Keys.onReturnPressed: host.hostReturns++

    Column {
        width: parent.width
        SettingRow {
            id: plain
            width: parent.width
            title: "Name"
            TextField {
                id: field
                width: 200
            }
        }
        SettingRow {
            id: acting
            width: parent.width
            title: "Night light"
            activatable: true
        }
        SettingRow {
            id: narrowChanged
            width: 200
            title: "Temperature units for the weather"
            changed: true
        }
        SettingRow {
            id: wideChanged
            width: parent.width
            title: "Temperature units"
            changed: true
        }
        SettingRow {
            id: focusedCard
            width: parent.width
            title: "Pomodoro"
            activatable: false
            focusPolicy: Qt.StrongFocus
        }
        SettingRow {
            id: resettable
            width: parent.width
            title: "Brightness"
            changed: true
            onResetRequested: changed = false
            TextField {
                id: resetField
                width: 120
            }
        }
        SettingRow {
            id: stackedRow
            width: parent.width
            title: "Highlight actions"
            detail: "Choose their order"
            stacked: true
            changed: true
            Item {
                id: stackedControl
                width: stackedRow.width
                implicitHeight: 120
                TextField { id: stackedField; width: parent.width }
            }
        }
        SettingRow {
            id: topRow
            width: parent.width
            title: "Model"
            detail: "A field with a helper action"
            topAligned: true
            Item { id: tallControl; width: 200; implicitHeight: 120 }
        }
    }

    SettingRow {
        id: resized
        y: host.height * 2
        width: 600
        title: "Night light"
        Item { id: resizedControl; implicitWidth: 200; implicitHeight: 30 }
    }

    Item {
        y: host.height * 3
        width: 600
        LayoutMirroring.enabled: true
        LayoutMirroring.childrenInherit: true
        SettingRow {
            id: mirrored
            width: parent.width
            title: "Night light"
            detail: "Warmer colours in the evening"
            Item { id: mirroredControl; implicitWidth: 200; implicitHeight: 30 }
        }
    }

    Slab {
        id: slab
        y: host.height
        width: host.width
        Column {
            id: group
            width: parent.width
            SettingRow { id: firstRow; first: true; title: "One" }
            SettingRow { id: middleRow; title: "Two" }
            SettingRow { id: lastRow; title: "Three" }
        }
    }

    SignalSpy {
        id: actingSpy
        target: acting
        signalName: "activated"
    }

    TestCase {
        name: "RowReturn"
        when: windowShown

        function test_touchingRowsFormOneGroupOnFirstLayout() {
            firstRow._heads = middleRow._heads = lastRow._heads = true;
            group.forceLayout();
            slab._arrange();
            verify(firstRow._heads && !middleRow._heads && !lastRow._heads);
            verify(!firstRow._foots && !middleRow._foots && lastRow._foots);
        }

        function test_fieldReturnReachesHost() {
            field.forceActiveFocus();
            host.hostReturns = 0;
            keyClick(Qt.Key_Return);
            compare(host.hostReturns, 1, "Return in a field inside a plain row reaches the host");
        }

        function test_actingRowStillActivates() {
            acting.forceActiveFocus();
            actingSpy.clear();
            host.hostReturns = 0;
            keyClick(Qt.Key_Return);
            compare(actingSpy.count, 1);
            compare(host.hostReturns, 0, "an acting row keeps its own Return");
        }

        function labelWithText(item, text) {
            if (item.text === text && item.lineCount !== undefined)
                return item;
            for (let index = 0; index < item.children.length; ++index) {
                const found = labelWithText(item.children[index], text);
                if (found)
                    return found;
            }
            return null;
        }

        function notchIn(item) {
            if (item.toneColor !== undefined && item.count !== undefined)
                return item;
            for (let index = 0; index < item.children.length; ++index) {
                const found = notchIn(item.children[index]);
                if (found)
                    return found;
            }
            return null;
        }

        function test_changedTagFollowsAWholeTitle() {
            if (Lithic.style.look.changed !== "word")
                skip("this style marks a change with a dot");
            const title = labelWithText(narrowChanged, narrowChanged.title);
            const tag = labelWithText(narrowChanged, "Changed");
            verify(title.lineCount > 1, "the narrow title wraps");
            verify(tag.y >= title.y + title.height - 0.5, "a wrapped title keeps the tag below it, not mid-label");
            compare(tag.x, title.x);

            const wideTitle = labelWithText(wideChanged, wideChanged.title);
            const wideTag = labelWithText(wideChanged, "Changed");
            compare(wideTitle.lineCount, 1);
            fuzzyCompare(wideTag.y + wideTag.baselineOffset, wideTitle.y + wideTitle.baselineOffset, 0.5,
                         "a title that fits keeps the tag on its baseline");
            verify(wideTag.x > wideTitle.x + wideTitle.contentWidth, "after the title");
        }

        // Material's changed mark is a 6 dot in primary beside the title's first line, never the word
        function test_aDotMarksAChange() {
            if (Lithic.style.look.changed !== "dot")
                skip("this style writes the word");
            for (const row of [narrowChanged, wideChanged]) {
                const title = labelWithText(row, row.title);
                const dot = notchIn(row);
                verify(!labelWithText(row, "Changed").visible, "no word beside a dot");
                verify(dot && dot.visible, "a changed row shows its dot");
                compare(dot.width, 6);
                compare(dot.fill, Lithic.sel);
                verify(dot.x >= title.x + title.contentWidth, "after the title");
                verify(dot.x + dot.width <= dot.parent.width + 0.5, "inside the text column, even when the title wraps");
                verify(dot.y + dot.height <= title.implicitHeight / title.lineCount + 0.5, "beside the first line");
            }
        }

        function ringShows(item) {
            if (item.keyboardFocusVisible === true)
                return true;
            for (let index = 0; index < item.children.length; ++index) {
                if (ringShows(item.children[index]))
                    return true;
            }
            return false;
        }

        function test_aRowAPageMakesFocusableShowsTheRing() {
            focusedCard.forceActiveFocus(Qt.TabFocusReason);
            verify(ringShows(focusedCard), "keyboard focus on a row a page made focusable shows the ring");
        }

        function named(item, name) {
            if (item.accessibleName === name)
                return item;
            for (let index = 0; index < item.children.length; ++index) {
                const found = named(item.children[index], name);
                if (found)
                    return found;
            }
            return null;
        }

        function test_aResetFromTheKeysMovesFocusToTheRowControl() {
            resettable.changed = true;
            const reset = named(resettable, "Reset Brightness");
            verify(reset !== null, "a changed row offers its reset");
            reset.forceActiveFocus(Qt.TabFocusReason);
            keyClick(Qt.Key_Return);
            compare(resettable.changed, false, "Return on the reset resets the row");
            verify(!reset.activeFocus, "the keys leave the hidden reset button");
            verify(resetField.activeFocus, "the keys land on the row's own control");
            compare(resetField.focusReason, Qt.TabFocusReason, "with the keyboard mark");
        }

        function test_stackedGeometry_data() {
            return [{ tag: "narrow", width: 320 }, { tag: "wide", width: 600 },
                    { tag: "page maximum", width: 960 }];
        }

        function test_stackedGeometry(data) {
            if (Lithic.style.look.layer)
                skip("Lithic's own look");
            stackedRow.width = data.width;
            wait(0);
            const title = labelWithText(stackedRow, stackedRow.title);
            const detail = labelWithText(stackedRow, stackedRow.detail);
            const reset = named(stackedRow, "Reset Highlight actions");
            const controlPosition = stackedControl.mapToItem(stackedRow.contentItem, 0, 0);
            const detailBottom = detail.mapToItem(stackedRow.contentItem, 0, detail.height).y;
            fuzzyCompare(controlPosition.x, 0, 0.5);
            fuzzyCompare(stackedControl.width, data.width, 0.5);
            fuzzyCompare(detail.width, data.width, 0.5);
            fuzzyCompare(controlPosition.y - detailBottom, LithicTokens.space.s3, 0.5);
            fuzzyCompare(reset.mapToItem(stackedRow.contentItem, reset.width, 0).x, data.width, 0.5);
            fuzzyCompare(title.mapToItem(stackedRow.contentItem, 0, 0).y, 0, 0.5);
            verify(stackedRow._boxHeight >= controlPosition.y + stackedControl.height);
        }

        // a control dropped under the words goes back beside them at its own width
        function test_aWidenedRowKeepsItsWords_data() {
            return [{ tag: "left to right", row: resized, control: resizedControl, x: 600 - resized._side - 200 },
                    { tag: "mirrored", row: mirrored, control: mirroredControl, x: mirrored._side }];
        }

        function test_aWidenedRowKeepsItsWords(data) {
            const slot = data.control.parent;
            data.row.width = 300;
            tryCompare(slot, "width", 300 - data.row._side * 2);
            data.row.width = 600;
            tryCompare(slot, "width", 200);
            fuzzyCompare(slot.x, data.x, 0.5);
            verify(data.row._textWidth > 300, "the words keep their room: " + data.row._textWidth);
        }

        // right to left the words start at the right edge and the control ends at the left one
        function test_mirroredWordsStandClearOfTheControl_data() {
            return [{ tag: "beside", width: 600, changed: false }, { tag: "beside, changed", width: 600, changed: true },
                    { tag: "under, changed", width: 300, changed: true }];
        }

        function test_mirroredWordsStandClearOfTheControl(data) {
            mirrored.width = data.width;
            mirrored.changed = data.changed;
            waitForRendering(mirrored);
            const area = item => item.mapToItem(mirrored, 0, 0, item.width, item.height);
            const title = area(labelWithText(mirrored, mirrored.title));
            const detail = labelWithText(mirrored, mirrored.detail);
            const right = data.width - mirrored._side;
            fuzzyCompare(title.right, right, 0.5, "the title starts at the right edge");
            fuzzyCompare(area(detail).right, right, 0.5);
            compare(detail.effectiveHorizontalAlignment, Text.AlignRight, "Latin words in a mirrored row too");
            if (data.width === 600)
                verify(area(mirroredControl).right < area(detail).left, "the words clear the control");
            if (data.changed) {
                const reset = area(named(mirrored, "Reset " + mirrored.title));
                verify(reset.right <= title.left, "the reset clears the title");
                const mark = area(Lithic.style.look.changed === "dot" ? notchIn(mirrored) : labelWithText(mirrored, "Changed"));
                verify(mark.right <= title.left && mark.left >= reset.right - 0.5, "the mark stands after the title");
            }
            mirrored.changed = false;
            mirrored.width = 600;
        }

        function test_topAlignedSingleControl() {
            const title = labelWithText(topRow, topRow.title);
            fuzzyCompare(title.mapToItem(topRow.contentItem, 0, 0).y,
                         tallControl.mapToItem(topRow.contentItem, 0, 0).y, 0.5);
        }

        function test_stackedKeyboardRingEnclosesChildren() {
            stackedField.forceActiveFocus(Qt.TabFocusReason);
            verify(stackedRow._focusActive);
            host.forceActiveFocus();
            stackedField.forceActiveFocus(Qt.MouseFocusReason);
            verify(!stackedRow._focusActive);
        }
    }
}
