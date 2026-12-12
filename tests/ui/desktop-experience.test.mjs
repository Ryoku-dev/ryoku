import {test} from "node:test"
import assert from "node:assert/strict"
import {readFileSync} from "node:fs"
import vm from "node:vm"

const path = "../../ryoku/shell/quickshell/shell/subshells/desktop-experience/qml/Layouts.js"
const lib = vm.createContext({})
vm.runInContext(readFileSync(new URL(path, import.meta.url),"utf8"),lib)
const entries = ["Alpha","Beta","Gamma"].map(name => ({id:name.toLowerCase(),name}))
const ids = cells => Array.from(cells,c => c.id)

test("fresh profiles do not share arrays", () => {
    const left = lib.profile()
    left.layouts[0].hidden.push("alpha")
    assert.equal(lib.profile().layouts[0].hidden.length,0)
})

test("round trip and guard invalid state", () => {
    const data = lib.initial()
    data.screens["output:DP-1"] = lib.profile()
    assert.ok(lib.validate(JSON.parse(JSON.stringify(data))))
    for (const bad of [null,{},[],{...data,version:2},{...data,style:{size:"large"}},
        {...data,screens:{test:{index:-1,layouts:[]}}},JSON.parse('{"version":1,"screens":{"__proto__":{}},"style":{}}')])
        assert.equal(lib.validate(bad),false)
    const l = data.screens["output:DP-1"].layouts[0]
    l.widgets.push("Time")
    assert.equal(lib.validate(data),false)
    l.widgets = ["Unknown"]
    assert.equal(lib.validate(data),false)
    l.widgets = []
    l.group = {alpha:6}
    assert.equal(lib.validate(data),false)
})

test("folder contents, aliases, and hidden entries", () => {
    const l = lib.layout("Focus")
    l.hidden = ["gamma"]
    l.labels.alpha = "Text"
    l.group = {alpha:"Tools",beta:"Tools",gamma:"Tools"}
    const list = (q="",folder="",hidden=false) => lib.apps(entries,l,q,folder,hidden)
    assert.deepEqual(ids(list()),["folder:Tools"])
    assert.equal(list()[0].children.length,2)
    assert.deepEqual(ids(list("","Tools")),["beta","alpha"])
    assert.deepEqual(ids(list("TeXT")),["alpha"])
    assert.deepEqual(ids(list("Gamma")),[])
    assert.deepEqual(ids(list("","",true)),["gamma"])
})

test("moves preserve order and skip unavailable apps", () => {
    const l = lib.layout("Test")
    const start = ["alpha","beta","gamma"]
    l.order = lib.move(start,0,2)
    assert.equal(start[0],"alpha")
    assert.deepEqual(ids(lib.apps(entries,l,"","",false)),["beta","gamma","alpha"])
    assert.deepEqual(ids(lib.apps(entries.slice(1),l,"","",false)),["beta","gamma"])
    assert.deepEqual(lib.move(start,-1,2),start)
    assert.deepEqual(lib.toggle(lib.toggle(start,"delta"),"delta"),start)
})

test("activities coalesce and retain higher priorities", () => {
    let events = []
    for (let i=0;i<10;i++) events=lib.queue(events,{kind:String(i),priority:i})
    assert.equal(events.length,6)
    events=lib.queue(events,{kind:"8",priority:11,text:"latest"})
    assert.equal(events[0].text,"latest")
    assert.equal(events.filter(e=>e.kind==="8").length,1)
})

test("calculator accepts arithmetic only", () => {
    assert.equal(lib.calculate(" 2.5 * -3 "),"-7.5")
    assert.equal(lib.calculate("0.1 + 0.2"),"0.3")
    for (const input of ["1/0","alert(1)","1+2;","1+2+3"]) assert.equal(lib.calculate(input),"")
})

test("pins are optional and use bounded relative coordinates", () => {
    const data = lib.initial()
    const screen = data.screens.test = lib.profile()
    const l = screen.layouts[0]
    assert.ok(lib.validate(data))
    for (const key of ["Time","Notes","Calendar"]) l.pins = lib.togglePin(l,key)
    assert.ok(lib.validate(data))
    l.pins = lib.togglePin(l,"Time")
    assert.ok(!l.pins.Time)
    for (const point of [[1,-1,0],[0,1],[0,0,Infinity],[2,0,0],null]) {
        l.pins.Notes = point
        assert.equal(lib.validate(data),false)
    }
})

test("category cards classify visible applications without changing user folders", () => {
    const l = lib.layout("Home")
    l.group.alpha = "Work"
    l.hidden = ["gamma"]
    const source = [
        {...entries[0], categories: ["Development", "Utility"]},
        {...entries[1], categories: ["AudioVideo", "Audio"]},
        {...entries[2], categories: ["Game"]},
        {id:"misc", name:"Misc"}
    ]
    const grouped = lib.categories(source, l)
    assert.deepEqual(Array.from(grouped, g => g.name), ["Developer tools", "Music & video", "Other"])
    assert.deepEqual(ids(grouped[0].children), ["alpha"])
    assert.equal(l.group.alpha, "Work")
    assert.equal(grouped.flatMap(g => Array.from(g.children)).some(a => a.id === "gamma"), false)
})

test("notch widgets are independently configurable and validated", () => {
    const data = lib.initial()
    const p = data.screens.test = lib.profile()
    const layout = p.layouts[0]
    assert.deepEqual(Array.from(lib.notchWidgets(layout)), ["Music","Weather","Month","Calendar","Time"])
    layout.notchWidgets = ["Music", "System"]
    assert.ok(lib.validate(data))
    assert.deepEqual(Array.from(layout.widgets), ["Time","Weather","Music"])
    layout.notchWidgets = []
    assert.ok(lib.validate(data))
    layout.notchWidgets = ["Music","Music"]
    assert.equal(lib.validate(data), false)
    layout.notchWidgets = ["Invalid"]
    assert.equal(lib.validate(data), false)
})

test("module layouts persist independently, including dock app and launcher positions", () => {
    const data = lib.initial()
    const profile = data.screens.test = lib.profile()
    const l = profile.layouts[0]
    assert.deepEqual(Array.from(lib.dockModules(l)), ["Weather","Music","Launcher","Apps"])
    assert.deepEqual(Array.from(lib.dockModules(l,false,true)), ["Music","Launcher","Apps"])
    l.dockModules = lib.move(lib.dockModules(l), 3, 0)
    l.notchWidgets = ["Time","Music"]
    l.moduleSizes = {"dock:Music":3,"notch:Music":1,"launcher:Time":2}
    assert.ok(lib.validate(data))
    assert.deepEqual(Array.from(lib.dockModules(l)), ["Apps","Weather","Music","Launcher"])
    assert.deepEqual(Array.from(lib.modules(l,"launcher")), ["Time","Weather","Music"])
    assert.equal(lib.moduleSize(l,"dock","Music"),3)
    assert.equal(lib.moduleSpan("Music",3,"dock"),6)
    assert.deepEqual(Array.from(lib.reorderAt(l.dockModules,0,99)),["Weather","Music","Launcher","Apps"])
    l.moduleSizes["dock:Music"] = 5
    assert.equal(lib.validate(data),false)
    l.moduleSizes["dock:Music"] = 2
    l.dockModules.push("Apps")
    assert.equal(lib.validate(data),false)
})

test("styled widget catalogue round trips and offers independent designs", () => {
    const data = lib.initial()
    const l = (data.screens.test = lib.profile()).layouts[0]
    l.dockModules = ["Flip Clock","Dot Clock","CPU Ring","RAM Ring","Vinyl Player","App Folder","Trash"]
    l.widgets = ["Modern Clock","GIF","Pixel Cat"]
    l.notchWidgets = ["Pomodoro","Agenda","Month Dots","CPU Chart"]
    l.decorativeGif = "/tmp/example.gif"
    l.dockFolder = "Utilities"
    l.moduleSizes = {"dock:Flip Clock":2,"launcher:Pixel Cat":3}
    assert.ok(lib.validate(JSON.parse(JSON.stringify(data))))
    assert.equal(lib.moduleSpan("CPU Ring",1,"dock"),1)
    assert.equal(lib.categoryFor("Dot Clock"),"Time & focus")
    assert.equal(lib.categoryFor("RAM Chart"),"System")
    assert.equal(lib.moduleSize(l,"notch","Pomodoro"),2)
    l.decorativeGif = 123
    assert.equal(lib.validate(data),false)
})
