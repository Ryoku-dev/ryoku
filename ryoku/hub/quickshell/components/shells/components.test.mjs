import assert from "node:assert/strict";
import test from "node:test";
import fs from "node:fs";
import vm from "node:vm";

const context = vm.createContext({});
const file = new URL("components.js", import.meta.url);
if (fs.existsSync(file)) vm.runInContext(fs.readFileSync(file, "utf8").replace(/^\.pragma .*$/gm, ""), context);

test("a component keeps its package identity and its own screenshots", () => {
    const item = {id:"python", category:"subshells", name:"Python", installed:true,
        provides:{dock:["python"], launcher:["python"]}, screenshots:["full.png"],
        previews:[{kind:"dock",id:"python",name:"Python Dock",screenshots:["dock.png"]}]};
    const cards = context.cards([item], [{id:"python",itemId:"python"}], "dock");
    assert.equal(cards.length, 1);
    assert.equal(cards[0].ownerId, "python");
    assert.equal(cards[0].ownerCategory, "subshells");
    assert.equal(cards[0].componentId, "python");
    assert.equal(cards[0].name, "Python Dock");
    assert.deepEqual(Array.from(cards[0].screenshots), ["dock.png"]);
});

test("a part with no picture of its own shows its item's first one", () => {
    const item = {id:"pill-dock", category:"subshells", installed:true, provides:{dock:["pill-dock"]},
        screenshots:["names.webp","left.webp"], previews:[{kind:"dock",id:"pill-dock",name:"Pill Dock",screenshots:[]}]};
    const card = context.cards([item], [{id:"pill-dock",itemId:"pill-dock"}], "dock")[0];
    assert.deepEqual(Array.from(card.screenshots), ["names.webp"]);
    assert.equal(card.art, "names.webp");
});

test("a part this computer does not have is not listed, whatever the catalogue offers", () => {
    const item = {id:"paper",category:"subshells",name:"Paper",installed:true,provides:{launcher:["paper-search"]}};
    assert.equal(context.cards([item], [], "launcher").length, 0);
    const local = [{id:"paper-search",itemId:"paper",name:"Paper Search"}];
    assert.equal(context.cards([item], local, "launcher")[0].componentInstalled, true);
});

test("offline installed contributions remain visible without a remote catalogue", () => {
    const cards = context.cards([], [{id:"local-dock",itemId:"local",itemName:"Local",name:"Local Dock"}], "dock");
    assert.equal(cards.length, 1);
    assert.equal(cards[0].componentInstalled, true);
    assert.equal(cards[0].installed, true);
});

test("a part written for another window manager is unavailable while its siblings stay usable", () => {
    const item = {id:"port", category:"subshells", name:"Port", standaloneBar:true, provides:{dock:["portdock","other"]},
        partGates:[{kind:"bar",id:"port",requiredWindowManager:"wm-one",unavailable:true,unavailableReason:"Written for wm-one."},
            {kind:"dock",id:"portdock",requiredWindowManager:"wm-one",unavailable:true}]};
    const cards = context.cards([item], [{id:"portdock",itemId:"port"},{id:"other",itemId:"port"}], "dock");
    const gated = cards.find(c => c.componentId === "portdock");
    const free = cards.find(c => c.componentId === "other");
    assert.equal(gated.unavailable, true);
    assert.equal(gated.requiredWindowManager, "wm-one");
    assert.ok(!free.unavailable);
    const bar = context.barGated(item);
    assert.equal(bar.unavailable, true);
    assert.equal(bar.unavailableReason, "Written for wm-one.");
    assert.ok(!item.unavailable, "the owner itself stays usable for its parts");
    const open = {id:"free", partGates:[{kind:"bar",id:"free",requiredWindowManager:"wm-one",unavailable:false}]};
    assert.equal(context.barGated(open), open);
});

const tansu = () => ({id:"tansu", category:"subshells", name:"Tansu", installed:true,
    provides:{desktopWidgets:["tansu-widgets"], dock:["tansu-dock"]},
    parts:{"desktopWidgets/tansu-widgets":{bytes:1500000, files:100, name:"Tansu widgets"}, desktop:{bytes:11000000, files:2183}},
    widgets:{"tansu-widgets":[{id:"clock",label:"Clock",icon:"schedule"},{id:"weather",label:"Weather"}]}});
const heldSet = [{id:"tansu-widgets", itemId:"tansu"}];
const heldDock = [{id:"tansu-dock", itemId:"tansu", name:"Tansu Dock"}];

test("a part card carries its part key and the set's widget labels", () => {
    const card = context.cards([tansu()], heldSet, "desktopWidgets")[0];
    assert.equal(card.partKey, "desktopWidgets/tansu-widgets");
    assert.equal(card.name, "Tansu widgets", "the parts summary names a set no preview names");
    assert.deepEqual(Array.from(card.widgets, w => w.label), ["Clock", "Weather"]);
    assert.equal(card.installedParts, null);
});

test("an installed set without catalogue labels reads them from its installed roster", () => {
    const local = [{id:"tansu-widgets", itemId:"tansu", name:"Tansu widgets", roster:[{id:"a",label:"Alarm"},{id:"b"}]}];
    const card = context.cards([], local, "desktopWidgets")[0];
    assert.deepEqual(Array.from(card.widgets, w => w.label), ["Alarm", "b"]);
});

test("only a part installed on its own comes off on its own", () => {
    const split = Object.assign(tansu(), {installedParts:["dock/tansu-dock"]});
    const dock = context.cards([split], heldDock, "dock")[0];
    assert.deepEqual(Array.from(dock.installedParts), ["dock/tansu-dock"]);
    assert.equal(context.partRemovable(dock), true);
    assert.equal(context.partRemovable(context.cards([tansu()], heldDock, "dock")[0]), false, "a whole install comes off as one");
});

test("store commands name each part, and an update of a parts install refetches only those", () => {
    assert.deepEqual(Array.from(context.storeCommand("remove", "subshells", "tansu", ["dock/tansu-dock"], ["dock/tansu-dock"])),
        ["ryostore", "remove", "subshells", "tansu", "--part", "dock/tansu-dock"]);
    assert.deepEqual(Array.from(context.storeCommand("update", "subshells", "tansu", [], ["dock/tansu-dock", "bar"])),
        ["ryostore", "install", "subshells", "tansu", "--part", "dock/tansu-dock", "--part", "bar"]);
    assert.deepEqual(Array.from(context.storeCommand("update", "subshells", "tansu", [], null)),
        ["ryostore", "install", "subshells", "tansu"], "a whole install updates whole");
});

test("a large set previews a few widget labels and counts the rest", () => {
    const widgets = Array.from({length: 9}, (_, i) => ({label: "W" + i}));
    const preview = context.widgetPreview({widgets}, 6);
    assert.deepEqual(Array.from(preview.shown), ["W0", "W1", "W2", "W3", "W4", "W5"]);
    assert.equal(preview.more, 3);
    assert.equal(preview.count, 9);
    assert.equal(context.widgetPreview({widgets: []}, 6).count, 0);
});

test("a chosen kind offers Use, a set never chosen offers Remove, and nothing offers an install", () => {
    const owner = Object.assign(tansu(), {installed:true, installedParts:["desktopWidgets/tansu-widgets", "dock/tansu-dock"]});
    const set = context.cards([owner], heldSet, "desktopWidgets")[0];
    assert.equal(context.partAction(set, {}), "");
    assert.equal(context.partAction(set, {wearable: true, busy: true}), "", "one run at a time");
    assert.equal(context.partAction(set, {wearable: true, blocked: true}), "");
    assert.equal(context.partAction(set, {wearable: true}), "remove", "sets sit side by side, each removable");
    assert.equal(context.extraPartAction(set, {wearable: true}), "", "an unchosen kind's removal is on the card itself");
    assert.equal(context.partAction(set, {wearable: true, updatable: true}), "update");

    const dock = context.cards([owner], heldDock, "dock")[0];
    assert.equal(context.partAction(dock, {wearable: true, bound: true}), "use");
    assert.equal(context.extraPartAction(dock, {wearable: true, bound: true}), "remove");
    assert.equal(context.partAction(dock, {wearable: true, bound: true, current: true}), "");
    assert.equal(context.extraPartAction(dock, {wearable: true, bound: true, current: true}), "", "the part in use stays");

    const whole = context.cards([tansu()], heldSet, "desktopWidgets")[0];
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

test("the bar and Subshells galleries list only what can be worn whole", () => {
    const split = {id:"t", installed:true, installedParts:["dock/tansu-dock"], barMissing:true};
    assert.equal(context.complete(split, "bar"), false);
    assert.equal(context.complete(split, "subshells"), false, "a split install never has its full desktop");
    const withBar = {id:"t", installed:true, installedParts:["bar"], barMissing:false};
    assert.equal(context.complete(withBar, "bar"), true);
    assert.equal(context.complete(withBar, "subshells"), false);
    assert.equal(context.complete(Object.assign({}, withBar, {componentsOnly:true}), "subshells"), true, "a style in Subshells is its bar");
    const whole = {id:"t", installed:true, installedParts:null, barMissing:false};
    assert.equal(context.complete(whole, "subshells"), true);
    assert.equal(context.complete(whole, "bar"), true);
    assert.equal(context.complete({id:"t", installed:false}, "bar"), false);
});

test("the shells index decides what a split install holds", () => {
    const catalog = fs.readFileSync(new URL("ShellCatalog.qml", import.meta.url), "utf8");
    assert.match(catalog, /base\.installedParts = Array\.isArray\(entry\.parts\)/);
    assert.match(catalog, /base\.barMissing = Parts\.barMissing\(entry\)/);
});

// what can be added lives in Ryostore: a list of store content never offers it here
test("no list of store content reads the whole catalogue or offers an install", () => {
    const root = new URL("../../", import.meta.url);
    const files = fs.readdirSync(root, {recursive: true}).filter(f => /\.(qml|js)$/.test(f));
    files.forEach(f => {
        const text = fs.readFileSync(new URL(f, root), "utf8");
        (text.match(/"ryostore", "catalog"[^\]]*\]/g) || []).forEach(read => assert.match(read, /"--installed"\]/, f));
        assert.doesNotMatch(text, /shells-require/, f);
    });
});

test("a part card carries its subshell's unstable flag", () => {
    const item = {id:"beta",category:"subshells",name:"Beta",installed:true,unstable:true,provides:{launcher:["beta-search"]}};
    const cards = context.cards([item], [{id:"beta-search",itemId:"beta"}], "launcher");
    assert.equal(cards[0].unstable, true);
});
