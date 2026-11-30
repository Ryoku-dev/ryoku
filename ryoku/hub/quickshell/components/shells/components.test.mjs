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
