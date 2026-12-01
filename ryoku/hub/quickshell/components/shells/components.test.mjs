import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const context = vm.createContext({});
const file = new URL("components.js", import.meta.url);
if (fs.existsSync(file)) vm.runInContext(fs.readFileSync(file, "utf8").replace(/^\.pragma .*$/gm, ""), context);

test("a component keeps its package install identity and its own screenshots", () => {
    const item = {id:"python", category:"subshells", name:"Python", installed:false,
        provides:{dock:["python"], launcher:["python"]}, screenshots:["full.png"],
        previews:[{kind:"dock",id:"python",name:"Python Dock",screenshots:["dock.png"]}]};
    const cards = context.cards([item], [], "dock");
    assert.equal(cards.length, 1);
    assert.equal(cards[0].ownerId, "python");
    assert.equal(cards[0].ownerCategory, "subshells");
    assert.equal(cards[0].componentId, "python");
    assert.equal(cards[0].name, "Python Dock");
    assert.deepEqual(Array.from(cards[0].screenshots), ["dock.png"]);
    assert.equal(cards[0].componentInstalled, false);
});

test("an older installed package does not make a new contribution selectable", () => {
    const item = {id:"paper",category:"subshells",name:"Paper",installed:true,provides:{launcher:["paper-search"]}};
    assert.equal(context.cards([item], [], "launcher")[0].componentInstalled, false);
    const local = [{id:"paper-search",itemId:"paper",name:"Paper Search"}];
    assert.equal(context.cards([item], local, "launcher")[0].componentInstalled, true);
});

test("offline installed contributions remain visible without a remote catalogue", () => {
    const cards = context.cards([], [{id:"local-dock",itemId:"local",itemName:"Local",name:"Local Dock"}], "dock");
    assert.equal(cards.length, 1);
    assert.equal(cards[0].componentInstalled, true);
    assert.equal(cards[0].installed, true);
});

test("a part written for another window manager is unavailable while its siblings stay offered", () => {
    const item = {id:"port", category:"subshells", name:"Port", standaloneBar:true, provides:{dock:["portdock","other"]},
        partGates:[{kind:"bar",id:"port",requiredWindowManager:"wm-one",unavailable:true,unavailableReason:"Written for wm-one."},
            {kind:"dock",id:"portdock",requiredWindowManager:"wm-one",unavailable:true}]};
    const cards = context.cards([item], [], "dock");
    const gated = cards.find(c => c.componentId === "portdock");
    const free = cards.find(c => c.componentId === "other");
    assert.equal(gated.unavailable, true);
    assert.equal(gated.requiredWindowManager, "wm-one");
    assert.ok(!free.unavailable);
    const bar = context.barGated(item);
    assert.equal(bar.unavailable, true);
    assert.equal(bar.unavailableReason, "Written for wm-one.");
    assert.ok(!item.unavailable, "the owner itself stays installable for its parts");
    const open = {id:"free", partGates:[{kind:"bar",id:"free",requiredWindowManager:"wm-one",unavailable:false}]};
    assert.equal(context.barGated(open), open);
});

const tansu = () => ({id:"tansu", category:"subshells", name:"Tansu", installed:false,
    provides:{desktopWidgets:["tansu-widgets"], dock:["tansu-dock"]},
    parts:{"desktopWidgets/tansu-widgets":{bytes:1500000, files:100, name:"Tansu widgets"}, desktop:{bytes:11000000, files:2183}},
    widgets:{"tansu-widgets":[{id:"clock",label:"Clock",icon:"schedule"},{id:"weather",label:"Weather"}]}});

test("a part card carries its part key, its own download size and the set's widget labels", () => {
    const card = context.cards([tansu()], [], "desktopWidgets")[0];
    assert.equal(card.partKey, "desktopWidgets/tansu-widgets");
    assert.equal(card.partBytes, 1500000);
    assert.equal(card.name, "Tansu widgets", "the parts summary names a set no preview names");
    assert.deepEqual(Array.from(card.widgets, w => w.label), ["Clock", "Weather"]);
    assert.equal(card.installedParts, null);
    const dock = context.cards([tansu()], [], "dock")[0];
    assert.equal(dock.partBytes, 0, "a part the summary does not list shows no size");
});

test("an installed set without catalogue labels reads them from its installed roster", () => {
    const local = [{id:"tansu-widgets", itemId:"tansu", name:"Tansu widgets", roster:[{id:"a",label:"Alarm"},{id:"b"}]}];
    const card = context.cards([], local, "desktopWidgets")[0];
    assert.deepEqual(Array.from(card.widgets, w => w.label), ["Alarm", "b"]);
});

test("a part of an item installed in parts installs and removes on its own", () => {
    const owner = Object.assign(tansu(), {installed:true, installedParts:["dock/tansu-dock"]});
    const local = [{id:"tansu-dock", itemId:"tansu", name:"Tansu Dock"}];
    const set = context.cards([owner], [], "desktopWidgets")[0];
    const dock = context.cards([owner], local, "dock")[0];
    assert.deepEqual(Array.from(set.installedParts), ["dock/tansu-dock"]);
    assert.equal(context.partInstallable(set), true, "an item installed in parts takes another part");
    assert.equal(context.partRemovable(set), false);
    assert.equal(context.partInstallable(dock), false);
    assert.equal(context.partRemovable(dock), true);
});

test("an item installed whole neither adds nor drops a single part", () => {
    const owner = Object.assign(tansu(), {installed:true});
    const local = [{id:"tansu-dock", itemId:"tansu", name:"Tansu Dock"}];
    const set = context.cards([owner], [], "desktopWidgets")[0];
    const dock = context.cards([owner], local, "dock")[0];
    assert.equal(set.installedParts, null);
    assert.equal(set.componentId, "tansu-widgets");
    assert.equal(context.partInstallable(set), false, "an older whole install gets the set by updating");
    assert.equal(context.partRemovable(dock), false, "a whole install comes off as one");
    assert.equal(context.partInstallable(context.cards([tansu()], [], "dock")[0]), true);
});

test("store commands name each part, and an update of a parts install refetches only those", () => {
    assert.deepEqual(Array.from(context.storeCommand("install", "subshells", "tansu", ["desktopWidgets/tansu-widgets"], null)),
        ["ryostore", "install", "subshells", "tansu", "--part", "desktopWidgets/tansu-widgets"]);
    assert.deepEqual(Array.from(context.storeCommand("remove", "subshells", "tansu", ["dock/tansu-dock"], ["dock/tansu-dock"])),
        ["ryostore", "remove", "subshells", "tansu", "--part", "dock/tansu-dock"]);
    assert.deepEqual(Array.from(context.storeCommand("update", "subshells", "tansu", [], ["dock/tansu-dock", "bar"])),
        ["ryostore", "install", "subshells", "tansu", "--part", "dock/tansu-dock", "--part", "bar"]);
    assert.deepEqual(Array.from(context.storeCommand("update", "subshells", "tansu", [], null)),
        ["ryostore", "install", "subshells", "tansu"], "a whole install updates whole");
    assert.deepEqual(Array.from(context.storeCommand("install", "subshells", "tansu", undefined, ["bar"])),
        ["ryostore", "install", "subshells", "tansu"], "the whole-item card installs the whole item");
});

test("a large set previews a few widget labels and counts the rest", () => {
    const widgets = Array.from({length: 9}, (_, i) => ({label: "W" + i}));
    const preview = context.widgetPreview({widgets}, 6);
    assert.deepEqual(Array.from(preview.shown), ["W0", "W1", "W2", "W3", "W4", "W5"]);
    assert.equal(preview.more, 3);
    assert.equal(preview.count, 9);
    assert.equal(context.widgetPreview({widgets: []}, 6).count, 0);
});

test("a part card installs alone, a chosen kind offers Use, and a set never chosen offers Remove", () => {
    const fresh = context.cards([tansu()], [], "desktopWidgets")[0];
    assert.equal(context.partAction(fresh, {}), "install");
    assert.equal(context.partAction(fresh, {busy: true}), "", "one run at a time");
    assert.equal(context.partAction(fresh, {blocked: true}), "");

    const owner = Object.assign(tansu(), {installed:true, installedParts:["desktopWidgets/tansu-widgets", "dock/tansu-dock"]});
    const set = context.cards([owner], [{id:"tansu-widgets", itemId:"tansu"}], "desktopWidgets")[0];
    assert.equal(context.partAction(set, {wearable: true}), "remove", "sets sit side by side, each removable");
    assert.equal(context.extraPartAction(set, {wearable: true}), "", "an unchosen kind's removal is on the card itself");
    assert.equal(context.partAction(set, {wearable: true, updatable: true}), "update");

    const dock = context.cards([owner], [{id:"tansu-dock", itemId:"tansu"}], "dock")[0];
    assert.equal(context.partAction(dock, {wearable: true, bound: true}), "use");
    assert.equal(context.extraPartAction(dock, {wearable: true, bound: true}), "remove");
    assert.equal(context.partAction(dock, {wearable: true, bound: true, current: true}), "");
    assert.equal(context.extraPartAction(dock, {wearable: true, bound: true, current: true}), "", "the part in use stays");

    const whole = context.cards([Object.assign(tansu(), {installed:true})], [{id:"tansu-widgets", itemId:"tansu"}], "desktopWidgets")[0];
    assert.equal(context.partAction(whole, {wearable: true}), "", "a set installed with its whole subshell comes off with it");
});

test("an index record installed in parts without its bar reads as missing it", () => {
    assert.equal(context.barMissing({id:"t", parts:["dock/tansu-dock"], prepared:true, entry:""}), true);
    assert.equal(context.barMissing({id:"t", parts:["bar", "dock/tansu-dock"], prepared:true, entry:"/x/Main.qml"}), false);
    assert.equal(context.barMissing({id:"t", prepared:true, entry:""}), true, "prepared with no entry draws no bar");
    assert.equal(context.barMissing({id:"t", prepared:false, entry:""}), false, "a packed whole install still has its bar");
    assert.equal(context.barMissing({id:"t", prepared:true, entry:"qml/Scene.qml"}), false);
    assert.equal(context.barMissing(null), false);
});

test("a pick of a split install names the part it installs first", () => {
    const split = {id:"t", installed:true, installedParts:["dock/tansu-dock"], barMissing:true};
    assert.equal(context.missingPart(split, "bar"), "bar");
    assert.equal(context.missingPart(split, "subshells"), "desktop", "a split install never has its full desktop");
    assert.equal(context.missingPart(Object.assign({}, split, {componentsOnly:true}), "subshells"), "bar",
        "a style in Subshells is its bar");
    const withBar = {id:"t", installed:true, installedParts:["bar"], barMissing:false};
    assert.equal(context.missingPart(withBar, "bar"), "");
    const whole = {id:"t", installed:true, installedParts:null, barMissing:false};
    assert.equal(context.missingPart(whole, "subshells"), "");
    assert.equal(context.missingPart(whole, "bar"), "");
    assert.equal(context.missingPart({id:"t", installed:false}, "bar"), "", "an item not installed installs whole");
});
