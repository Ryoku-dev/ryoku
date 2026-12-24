import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import vm from "node:vm";

function js(path) {
    const target = vm.createContext({});
    const file = readFileSync(new URL(path, import.meta.url), "utf8");
    vm.runInContext(file.replace(/^\.pragma library\s*/, ""), target);
    return target;
}

const tools = js("./AssistantTools.js");
const studio = js("../editor/Studio.js");
const library = { byId: {"shape/circle": {kind:"shape"}}, items: [] };
const layer = { id:"l1234", kind:"image", name:"private photo", src:"private image", plane:"frame", motion:[] };
const data = {
    name:"private name", face:"private.qml", assets:{"private image":{}},
    layers:[layer, {id:"l1235", kind:"text", text:"private message"}, {id:"l1236", kind:"path", path:"private geometry", locked:true}],
    card:{palette:{accent:"#fff000"}, scene:{preset:"print",cloud:"private cloud"}, words:{tagline:"private tagline"}}
};
const schema = {
    project:{"card.scene.preset":"pond | tidepool | dragon", "card.sticker.back":"bool", face:"file", loop:"seconds"},
    layer:{name:"name",x:"x", parentPart:"parent", motion:"motion",path:"svg",pathTo:"svg",src:"src","fill.color":"color"}
};
const project = {
    data,
    makeLayer(spec, doc) { return {...spec, id:"l000" + doc.layers.length}; },
    patched(layer, changes) { return studio.clampLayer({...layer, ...changes}); }
};
function suggest(edits, scope = "card") {
    return tools.propose(project, library, schema, edits, studio, scope, [layer.id]).data;
}

test("picker filters disabled runtimes, roles and invalid identifiers, preserving provider and default", () => {
    const h = {installed:true, enabled:true, models:[{provider:"p", id:"test", default:true}, {provider:"bad arg", id:"x"}]};
    const choices = tools.choices({defaultHarness:"pi", harnesses:[{...h,id:"pi"}, {...h,id:"ryoni",enabled:false}, {...h,id:"omp"}]},
        [{provider:"p",id:"agent",role:"planner"}, {provider:"p",id:"test"}]);
    assert.deepEqual(Array.from(choices, m => m.key), ["pi/p/test","omp/p/test"]);
    assert.ok(choices[0].preferred);
    assert.equal(tools.choices({harnesses:[{...h,id:"ryoni",models:[]}]},[])[0].key, "ryoni/ember/ember");
});
test("Claude Code and Codex rows come only when Ryoni's oni-helper names them, signed in", () => {
    const h = {installed:true, enabled:true, models:[{provider:"anthropic", id:"opus"}]};
    const harnesses = [{...h,id:"claude"}, {...h,id:"codex",models:[{provider:"openai", id:"gpt"}]}, {...h,id:"opencode"}];
    const keys = status => Array.from(tools.choices(status, []), m => m.key);
    assert.deepEqual(keys({harnesses}), [], "an older Ryoni takes only its three runtimes");
    const oniHelper = {harnesses:["ryoni","pi","omp","claude","codex"], tools:["card-studio"]};
    assert.deepEqual(keys({harnesses, oniHelper}), ["claude/anthropic/opus", "codex/openai/gpt"]);
    assert.deepEqual(keys({harnesses, oniHelper:{harnesses:["claude"]}}), ["claude/anthropic/opus"]);
    assert.deepEqual(keys({harnesses:[{...harnesses[0],signedIn:false}, harnesses[1]], oniHelper}), ["codex/openai/gpt"]);
    assert.deepEqual(keys({harnesses:[{...harnesses[0],id:"opencode"}], oniHelper:{harnesses:["opencode"]}}), [], "a runtime the Studio cannot name");
    assert.equal(tools.choices({harnesses, oniHelper}, [])[0].label, "opus · anthropic · Claude Code");
    assert.equal(tools.choices({harnesses, oniHelper}, [])[1].label, "gpt · openai · Codex");
});
test("context shares editable geometry, never filenames, text, image/program data or hidden project fields", () => {
    const guide = tools.skill(schema, data, [layer.id], library, "drift", "selection");
    assert.ok(guide.includes("tidepool") && guide.includes("dragon") && guide.includes("l1234"));
    assert.doesNotMatch(guide, /private (?:image|text|name|message|photo|cloud|geometry)|private\.qml|l1235/);
    assert.doesNotMatch(JSON.stringify(tools.context(data, [])), /private/);
});
test("preview omits custom code and unresolved pictures while retaining validated local art", () => {
    const shown = tools.preview({...data, layers:data.layers.concat([
        {kind:"image",src:"missing.png"}, {kind:"qml",src:"private.qml"}
    ])});
    assert.equal(shown.face, "");
    assert.deepEqual(Object.keys(shown.qml), []);
    assert.deepEqual(Array.from(shown.layers, l => l.id), ["l1234", "l1235","l1236"]);
    assert.equal(data.face, "private.qml");
});
test("one atomic proposal builds scenes, rigged SVG motion, gradients, foil and layer order", () => {
    const result = suggest([
        {op:"set",fields:{"card.scene.preset":"tidepool","card.sticker.back":true,"planes.art2.depth":.6}},
        {op:"add",kind:"shape",src:"shape/circle",as:"orb",fields:{"fill.color":"#112233"}},
        {op:"add",kind:"path",fields:{parentPart:"orb",path:"M0 0 L100 100",pathTo:"M0 0 L200 200",motion:[{preset:"morph"},{preset:"puppet"}]}},
        {op:"effects",items:[{id:"foil"}]},
        {op:"order",id:"orb",how:"front"}
    ]);
    assert.equal(result.card.scene.preset,"tidepool");
    assert.equal(result.card.sticker.enabled,true);
    assert.equal(result.planes.art2.depth,.6);
    const orb = result.layers.at(-1), contour = result.layers.at(-2);
    assert.equal(orb.fill.color,"#112233");
    assert.equal(contour.parentPart,orb.id);
    assert.equal(contour.motion[1].preset,"puppet");
    assert.equal(result.card.effects[0].color,"#fff000");
    assert.equal(data.layers.length,3);
    assert.equal(data.card.scene.preset,"print");
});
test("unsupported or forbidden changes are left out and the rest stands", () => {
    const move = {op:"edit",id:layer.id,fields:{x:.7}};
    assert.equal(suggest([move],"selection").layers[0].x,.7);
    assert.throws(() => suggest([move],"ask"));
    assert.throws(() => suggest([{...move,id:"l1235"}],"selection"));
    assert.throws(() => suggest([{op:"remove",id:"l1234"}],"selection"));
    for (const bad of [
        {op:"wear"}, {op:"publish"}, {op:"run"}, {op:"add",kind:"qml",src:"test.qml"},
        {op:"set",fields:{face:"file"}}, {op:"set",fields:{"__proto__.polluted":true}}, {op:"set",fields:{constructor:"x"}},
        {op:"set",fields:{"card.scene.preset":{bad:true}}}, {op:"add",kind:"image",src:"/tmp/file"},
        {op:"edit",id:layer.id,fields:{src:"file"}}, {op:"remove",id:"l1236"}, null
    ]) {
        assert.throws(() => suggest([bad]));
        const made = tools.propose(project, library, schema, [bad, move], studio, "card", []);
        assert.deepEqual(Array.from(made.used), [1]);
        assert.deepEqual(JSON.parse(JSON.stringify(made.data)), JSON.parse(JSON.stringify(suggest([move]))));
    }
    assert.equal(data.layers[0].x,undefined);
    assert.equal({}.polluted,undefined);
});
// A tester asked for a card six times and got none: the replies wrote the design's name and a motion
// in the schema's own words, and one such word threw the whole card away.
test("values in the schema's own words are read, not refused", () => {
    const wide = {...schema, project:{...schema.project, name:"1..24 characters", loop:"1..6 seconds", "card.palette.ink":"#rrggbb, words"},
        layer:{...schema.layer, motion:"up to 3, as preset:amount:speed:phase", opacity:"0..1", color:"#rrggbb or ink|accent|plate|rim", text:"0..160 characters", flipX:"true|false"}};
    const made = tools.propose(project, library, wide, [
        {op:"set",fields:{name:"  A lighthouse with far too long a name ", loop:"4", "card.palette.ink":"accent"}},
        {op:"add",kind:"text",as:"hi",fields:{text:"2026",motion:"bob:0.4:2:0.5,spin",color:"accent",opacity:"0.5",flipX:"true",unknown:1}},
        {op:"edit",id:"hi",fields:{motion:"none"}},
        {op:"add",kind:"text",as:"hi",fields:{text:"again"}}
    ], studio, "card", []);
    const [first, second] = made.data.layers.slice(-2);
    assert.equal(made.data.name,"A lighthouse with far to");
    assert.equal(made.data.loop,4);
    assert.equal(made.data.card.palette.ink,"#fff000");
    assert.deepEqual([first.text, first.color, first.opacity, first.flipX, first.motion.length, second.text], ["2026","#fff000",.5,true,0,"again"]);
    const moved = tools.propose(project, library, wide, [{op:"add",kind:"text",fields:{motion:"bob:0.4:2:0.5,spin"}}], studio, "card", []).data.layers.at(-1).motion;
    assert.deepEqual(JSON.parse(JSON.stringify(moved)), [{preset:"bob",amount:.4,speed:2,phase:.5},{preset:"spin",amount:.5,speed:1,phase:0}]);
});
test("only a complete explicit tool block can propose a bounded edit", () => {
    assert.equal(tools.parse("Advice only.").edits.length,0);
    assert.equal(tools.parse('Hi\n```studio\n[{"op":"set"}]\n```').text,"Hi");
    for (const value of ["{}", "[]", "[" , JSON.stringify(Array(65).fill({}))])
        assert.throws(() => tools.parse("```studio\n"+value+"\n```"));
    assert.throws(() => tools.parse("```studio\n[{}]"));
});
