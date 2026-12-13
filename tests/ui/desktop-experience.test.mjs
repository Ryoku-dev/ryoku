import {test} from "node:test"
import assert from "node:assert/strict"
import {readFileSync} from "node:fs"
import vm from "node:vm"

const path = "../../ryoku/shell/quickshell/shell/modules/gokkoEnhanced/qml/Layouts.js"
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

const catalog = vm.createContext({})
vm.runInContext(readFileSync(new URL(path.replace("Layouts","Catalogue"), import.meta.url),"utf8"),catalog)
function oldProfile() {
    const data = lib.initial()
    const p = data.screens["output:Test"] = lib.profile()
    p.layouts[0].dockModules = ["Apps","GIF","Music","Weather"]
    p.layouts[0].decorativeGif = "/tmp/cat.gif"
    p.layouts[0].moduleSizes = {"dock:GIF":3}
    p.layouts.push(lib.layout("Work"))
    return data
}
test("v1 migration is deterministic, lossless and idempotent",()=>{
    const old=oldProfile(), raw=JSON.stringify(old)
    const data=catalog.upgrade(old,lib)
    assert.equal(JSON.stringify(old),raw)
    assert.equal(JSON.stringify(catalog.upgrade(data,lib)),JSON.stringify(data))
    assert.equal(JSON.stringify(catalog.upgrade(old,lib)),JSON.stringify(data))
    const dock=data.docks["output:Test"]
    assert.equal(dock.spaces.length,2)
    const gif=dock.spaces[0].items[1]
    assert.equal(gif.options.path,"/tmp/cat.gif")
    assert.equal(gif.size,3)
    assert.equal(JSON.stringify(data.screens),JSON.stringify(old.screens))
    assert.ok(catalog.valid(data,lib))
})
test("gallery has unique descriptors, presets and instance policies",()=>{
    assert.equal(catalog.designs.length,107)
    assert.equal(new Set(catalog.designs.map(v=>v.key)).size,107)
    assert.equal(catalog.presets.length,30)
    const data=catalog.upgrade(oldProfile(),lib)
    const d=data.docks["output:Test"]
    for(const p of catalog.presets) {
        const space=catalog.fromPreset(p)
        assert.ok(catalog.validSpace(space))
        assert.ok(space.items.some(v=>v.key==="Apps"))
    }
    let s=d.spaces[0]
    for(const key of ["Weather:1","Weather:1","Clock:2","Clock:3","Music:1","Music:4"])s=catalog.add(s,key)
    assert.equal(s.items.filter(i=>i.key.startsWith("Weather:")).length,3)
    assert.equal(s.items.filter(i=>i.key.startsWith("Music:")).length,1)
    assert.equal(s.items.filter(i=>i.key.startsWith("Clock:")).length,2)
    assert.ok(catalog.validSpace(s))
    assert.equal(d.spaces[0].items.length,4)
})
test("reject malformed and future formats without rewriting them",()=>{
    const data=catalog.upgrade(oldProfile(),lib)
    const space=data.docks["output:Test"].spaces[0]
    for(const change of [{key:"bad"},{size:0},{id:space.items[1].id},{options:{path:[]}}, {options:{tint:"url(red)"}}]){
        const copy=JSON.parse(JSON.stringify(data))
        Object.assign(copy.docks["output:Test"].spaces[0].items[0],change)
        assert.equal(catalog.valid(copy,lib),false)
    }
    assert.throws(()=>catalog.upgrade({...data,version:3},lib))
})

test("paged widget packing keeps every app and never overlaps",()=>{
    const l=lib.layout("Work")
    for(const shape of [0,1,2,3])Object.assign(l,lib.addWidget(l,"Weather",shape))
    l.cards["Weather#1"].slot=37
    for (const [cols,rows] of [[1,1],[3,6],[8,5],[12,3]]){
        const pages=lib.pack(l,137,cols,rows,true)
        const apps=[]
        for(const page of pages){
            const seen=new Set()
            for(const c of page){
                assert.ok(c.x+c.w<=cols&&c.y+c.h<=rows)
                if(c.app>=0)apps.push(c.app)
                for(let x=0;x<c.w;x++)for(let y=0;y<c.h;y++){
                    const pos=c.x+x+(c.y+y)*cols
                    assert.ok(!seen.has(pos))
                    seen.add(pos)
                }
            }
        }
        assert.deepEqual(apps,Array.from({length:137},(_,i)=>i))
    }
})
test("independent launcher duplicates and malformed shape rejection",()=>{
    const data=oldProfile(),l=data.screens["output:Test"].layouts[0]
    for(const s of [0,1])Object.assign(l,lib.addWidget(l,"Photo",s))
    l.cards["Photo#2"].photo="/second"
    assert.ok(lib.validate(data))
    assert.equal(lib.cardLayout(l,"Photo#1").photo,"")
    assert.equal(lib.cardLayout(l,"Photo#2").photo,"/second")
    l.cards["Photo#1"].shape=7
    assert.equal(lib.validate(data),false)
})

test("reject unsafe geometry and unsupported widget options",()=>{
    const s=catalog.createSpace("Test",["Clock:1"])
    for(const style of [{edge:4},{dock:0},{length:1},{material:3},{unknown:0}])
        assert.equal(catalog.validSpace({...s,style}),false)
    for(const options of [{volume:101},{zone:841},{zone:3},{sound:-1},{hour12:2}]){
        s.items[0].options=options
        assert.equal(catalog.validSpace(s),false)
    }
    s.items[0].options={zone:345,hour12:1}
    assert.ok(catalog.validSpace(s))
})

test("sparse grids preserve far corner widget placements after a resize",()=>{
    const layout=lib.profile().layouts[0]
    layout.widgets=["Music"]
    layout.cards={Music:{shape:3,slot:30}}
    const at=(cols,rows)=>lib.pack(layout,1,cols,rows,true)[0].find(c=>c.key==="Music")
    assert.equal(at(8,5).x,6)
    assert.equal(at(8,5).y,3)
    assert.equal(at(3,6).x,0)
    assert.equal(at(3,6).y,4)
})

test("Launchpad appearance belongs to one space and rejects invalid overrides",()=>{
    const data=catalog.upgrade(oldProfile(),lib)
    const layouts=data.screens["output:Test"].layouts
    layouts.push(lib.layout("Second"))
    layouts[0].appearance={glow:1,columns:8,rows:5,wallpaperBlur:70,labels:1,type:13}
    assert.ok(catalog.valid(data,lib))
    assert.equal(layouts.at(-1).appearance,undefined)
    for(const appearance of [{columns:0},{glow:3},{rows:-1},{size:105},{labels:true},{volume:1}]){
        layouts[0].appearance=appearance
        assert.equal(catalog.valid(data,lib),false)
    }
})

test("batch commands preserve unrelated group, hidden and workflow entries",()=>{
    const l={...lib.layout("Apps"),group:{x:"X"},hidden:["a"],workflow:["b"]}
    const ids=["b","a","b"]
    const grouped={...l,...lib.batch(l,ids,"folder"," Tools ")}
    assert.deepEqual({...grouped.group},{x:"X",a:"Tools",b:"Tools"})
    assert.deepEqual({...lib.batch(grouped,ids,"ungroup").group},{x:"X"})
    assert.deepEqual(Array.from(lib.batch(l,ids,"hide").hidden),["a","b"])
    assert.deepEqual(Array.from(lib.batch(l,ids,"show").hidden),[])
    assert.deepEqual(Array.from(lib.batch(l,ids,"workflow").workflow),["b","a"])
    assert.deepEqual(l.group,{x:"X"})
})

test("inspector clones supported widgets with independent options in place",()=>{
    const s=catalog.createSpace("Home",["Weather:1","Clock:2","Music:4"])
    s.items[0].options.city="Liverpool"
    const copy=catalog.duplicate(s,"w1")
    assert.ok(catalog.validSpace(copy))
    assert.deepEqual(Array.from(copy.items,x=>x.id),["w1","w4","w2","w3"])
    copy.items[1].options.city="London"
    assert.equal(s.items[0].options.city,"Liverpool")
    assert.equal(copy.items[0].options.city,"Liverpool")
    assert.equal(catalog.duplicate(copy,"w3"),copy)
    assert.equal(catalog.duplicate(copy,"missing"),copy)
})

test("launchpad catalogue shares all enabled dock designs and supports independent instances", () => {
    const c=vm.createContext({})
    vm.runInContext(readFileSync(new URL("../../ryoku/shell/quickshell/shell/modules/gokkoEnhanced/qml/Catalogue.js",import.meta.url),"utf8"),c)
    const designs=c.launchDesigns().filter(d=>!d.legacy)
    assert.equal(designs.length,98)
    const data=c.upgrade(lib.initial(),lib)
    const profile=data.screens.test=lib.profile()
    const l=profile.layouts[0]
    Object.assign(l,lib.addWidget(l,"Catalogue",2,"Music:9"))
    Object.assign(l,lib.addWidget(l,"Catalogue",1,"Weather:5"))
    const a=l.widgets.at(-2),b=l.widgets.at(-1)
    l.cards[b].options={city:"London"}
    assert.ok(c.valid(data,lib))
    assert.notEqual(a,b)
    assert.equal(l.cards[a].design,"Music:9")
    l.cards[b].design="Business:0"
    assert.equal(c.valid(data,lib),false)
    l.cards[b].design="Weather:5"
    l.cards[b].options={fahrenheit:9}
    assert.equal(c.valid(data,lib),false)
})

test("launchpad groups preserve every available variant and preferred previews", () => {
    const designs = catalog.launchDesigns()
    const groups = catalog.launchGroups(designs)
    assert.deepEqual(Array.from(groups.slice(0,3),g=>g.name),["Music","Weather","Clock"])
    assert.equal(groups[0].variants[0].key,"Music:5")
    assert.equal(groups[1].variants[0].key,"Weather:5")
    const keys = Array.from(groups).flatMap(g=>Array.from(g.variants,d=>d.key))
    assert.equal(keys.length,105)
    assert.equal(new Set(keys).size,105)
    assert.deepEqual(keys.sort(),Array.from(designs,d=>d.key).sort())
    assert.equal(catalog.launchGroups(designs.filter(d=>d.name==="Detailed"))[0].variants[0].key,"Weather:6")
})

test("widget materials are independent of the design and surface", () => {
    const clock=catalog.descriptor("Clock:6")
    const weather=catalog.descriptor("Weather:5")
    assert.equal(catalog.material(clock,{},{},"launcher"),"solid")
    assert.equal(catalog.material(weather,{},{},"launcher"),"frost")
    assert.equal(catalog.material(weather,{material:4},{},"launcher"),"frost")
    assert.equal(catalog.material(weather,{},{},"dock"),"glass")
    assert.equal(catalog.material(weather,{}, {widgets:2},"dock"),"frost")
    assert.equal(catalog.material(weather,{material:1},{widgets:0},"dock"),"solid")
    assert.equal(catalog.material(weather,{background:1},{},"launcher"),"clear")
    assert.equal(catalog.material(weather,{background:1,material:1},{},"launcher"),"solid")
    assert.equal(catalog.material(catalog.descriptor("Music:14"),{},{},"launcher"),"artwork")
    assert.equal(catalog.material(catalog.descriptor("Music:15"),{},{},"dock"),"artwork")
    assert.ok(catalog.validOptions({material:1,opacity:80,tint:"#eeeeee"}))
    assert.equal(catalog.validOptions({material:5}),false)
    assert.equal(catalog.validOptions({opacity:101}),false)
    assert.equal(catalog.launchDesigns().filter(d=>d.group==="Music").length,19)
})

test("independent app folders validate, persist and duplicate without shared app lists",()=>{
    let s=catalog.createSpace("Home",[])
    s=catalog.add(s,"App Folder")
    s=catalog.add(s,"App Folder")
    s=catalog.patch(s,"w1",{options:{folderName:"Games",apps:["steam","lutris"]}})
    assert.ok(catalog.validSpace(s))
    assert.equal(s.items[1].options.apps,undefined)
    const copy=catalog.duplicate(s,"w1")
    copy.items[1].options.apps.push("firefox")
    assert.equal(s.items[0].options.apps.length,2)
    assert.deepEqual(Array.from(catalog.toggleFolderApp(["steam"],"steam")),[])
    assert.deepEqual(Array.from(catalog.appFolderIds({folder:"Games"},{group:{steam:"Games",firefox:"Web"}})),["steam"])
    assert.equal(catalog.validOptions({apps:["steam","steam"]}),false)
    assert.equal(catalog.validOptions({apps:[3]}),false)
    assert.ok(catalog.launchDesigns().some(d=>d.key==="App Folder"))
    assert.ok(catalog.designs.every(d=>Number.isFinite(d.span)))
})

test("dock folder members are hidden only from the current app strip",()=>{
    const pins=["firefox","steam","kitty","valen"]
    const canonical=id=>id.toLowerCase().replace(/\.desktop$/,"")
    const items=[{key:"App Folder",options:{apps:["Firefox.desktop"]}},
        {key:"App Folder",options:{folder:"Games"}}]
    const layout={group:{steam:"Games"}}
    assert.deepEqual(Array.from(catalog.visibleDockApps(pins,items,layout,canonical)),["kitty","valen"])
    assert.deepEqual(Array.from(catalog.visibleDockApps(pins,[],layout,canonical)),pins)
    assert.deepEqual(pins,["firefox","steam","kitty","valen"])
})


test("app folders share the surface material policy",()=>{
    const folder=catalog.descriptor("App Folder")
    assert.equal(catalog.material(folder,{},{},"dock"),"glass")
    assert.equal(catalog.material(folder,{material:4},{},"dock"),"glass")
    assert.equal(catalog.material(folder,{material:1,tint:"#eee7dd"},{},"dock"),"solid")
    assert.equal(catalog.material(folder,{material:2},{},"dock"),"frost")
    assert.equal(catalog.material(folder,{material:3},{},"dock"),"clear")
    assert.equal(catalog.material(folder,{}, {widgets:1},"dock"),"solid")
    assert.equal(catalog.material(folder,{},{},"launcher"),"frost")
    assert.equal(catalog.material(folder,{material:4},{},"launcher"),"frost")
})

test("launchpad activation preserves configured dock button placement",()=>{
    const keys=["Apps","Launcher","w3"]
    assert.deepEqual(Array.from(catalog.launchpadModules(keys,0)),["Apps","w3"])
    assert.deepEqual(Array.from(catalog.launchpadModules(keys,1)),keys)
    assert.deepEqual(Array.from(catalog.launchpadModules(keys,2)),keys)
    assert.deepEqual(Array.from(catalog.launchpadModules(["Apps"],2)),["Launchpad","Apps"])
    assert.deepEqual(keys,["Apps","Launcher","w3"])
    const s=catalog.createSpace("Home",["Launcher","Apps"])
    for(const mode of [0,1,2]){
        s.style.activation=mode
        assert.ok(catalog.validSpace(s))
    }
    s.style.activation=3
    assert.equal(catalog.validSpace(s),false)
})
