const styles = ["Flip Clock","Dot Clock","Analog Clock","Modern Clock","Date","Month Dots","Agenda","CPU Ring","RAM Ring","CPU Chart","RAM Chart","Network Speed","Temperature","Disk Ring","Vinyl Player","Cover Player","Pomodoro","GIF","Pixel Cat","Files","Trash","App Folder"]
function isStyle(kind) { return styles.includes(kind) }
function titleFor(kind) { return kind }
function categoryFor(kind) {
    if (kind.includes("Clock") || kind === "Time" || kind === "Pomodoro" || kind === "Timer") return "Time & focus"
    if (["Music","Vinyl Player","Cover Player"].includes(kind)) return "Music"
    if (["Calendar","Date","Month","Month Dots","Agenda"].includes(kind)) return "Calendar"
    if (["CPU Ring","RAM Ring","CPU Chart","RAM Chart","Network Speed","Temperature","Disk Ring","System","Storage","Network","Battery"].includes(kind)) return "System"
    if (["Weather"].includes(kind)) return "Weather"
    if (["GIF","Pixel Cat","Photo","Notes"].includes(kind)) return "Decorative"
    return "Apps & tools"
}
function wideStyle(kind) { return ["Flip Clock","Dot Clock","Month Dots","Agenda","CPU Chart","RAM Chart","Network Speed","Vinyl Player","Cover Player","Pomodoro"].includes(kind) }
const notchOptions = ["Music","Weather","Month","Calendar","Time","System","Battery","Network","Storage","Timer","Clipboard","Notes","Photo","Shortcuts"].concat(styles.filter(k => !["Files","Trash","App Folder"].includes(k)))

function notchWidgets(l) {
    return l.notchWidgets === undefined ? ["Music", "Weather", "Month", "Calendar", "Time"] : l.notchWidgets
}

const dockOptions = ["Launcher","Apps","Music","Weather","Time","System","Battery","Network","Storage","Timer"].concat(styles)
function dockModules(l, weather = true, music = true) {
    if (l.dockModules !== undefined) return l.dockModules
    return (weather ? ["Weather"] : []).concat(music ? ["Music"] : [], ["Launcher","Apps"])
}
function modules(l, surface) {
    return surface === "dock" ? dockModules(l) : surface === "notch" ? notchWidgets(l) : l.widgets
}
function moduleSize(l, surface, kind) {
    return l.moduleSizes?.[surface + ":" + kind] || ((kind === "Music" && surface !== "launcher") || wideStyle(kind) ? 2 : 1)
}
function moduleSpan(kind, size, surface) {
    if (surface === "dock") return ["Music","Vinyl Player","Cover Player"].includes(kind) ? 3 + size : ["Pomodoro","Agenda"].includes(kind) ? size + 2 : wideStyle(kind) ? size + 1 : isStyle(kind) ? size : size + 1
    return size
}
function reorderAt(list, from, to) {
    return move(list, from, Math.max(0, Math.min(list.length - 1, to)))
}
const widgetNames = ["Affirmation","Photo Shape","Time","Calendar","Weather","Music","Battery","Network","System","Storage","Notes","Photo","Clipboard","Timer","Shortcuts"].concat(styles.filter(k => !["Files","Trash","App Folder"].includes(k)))

function initial() {
    return {version: 1, style: {}, screens: {}}
}

function layout(name) {
    return {name, order: [], hidden: [], group: {}, labels: {}, icons: {}, workflow: [],
        widgets: ["Time", "Weather", "Music"], notes: "", photo: "", wallpaper: "", workspace: ""}
}

function profile() {
    return {index: 0, layouts: [layout("Home")]}
}

function dictionary(obj) {
    return obj && typeof obj === "object" && !Array.isArray(obj)
        && !Object.keys(obj).some(k => ["__proto__", "constructor", "prototype"].includes(k))
}

var appearanceLimits = {
    columns:[3,12,8], rows:[2,9,5], labels:[0,1,1], size:[40,104,76],
    gap:[8,52,20], type:[11,20,14], wallpaperBlur:[0,100,75], glow:[0,1,0], glass:[0,1,0], iconPlate:[0,1,0]
}
function validAppearance(style) {
    return dictionary(style) && Object.entries(style).every(([key,value])=>{
        const limit=appearanceLimits[key]
        return Array.isArray(limit) && Number.isInteger(value) && value>=limit[0] && value<=limit[1]
    })
}
function validate(data) {
    if (!dictionary(data) || data.version !== 1 || !dictionary(data.screens) || !dictionary(data.style))
        return false
    if (Object.values(data.style).some(value => !Number.isInteger(value))) return false
    if (data.focus!==undefined && (!dictionary(data.focus)||typeof data.focus.day!=="string" ||
        ![data.focus.sessions,data.focus.seconds].every(n=>Number.isSafeInteger(n)&&n>=0)))return false
    for (const s of Object.values(data.screens)) {
        if (s?.notch!==undefined && (!dictionary(s.notch)||Object.entries(s.notch).some(([k,v])=>{
            if(k==="photo")return typeof v!=="string"||v.length>4096
            const limits={shape:1,hide:1,idle:3,material:2,position:2,shared:1,width:420,inset:48}
            return !Object.keys(limits).includes(k)||!Number.isInteger(v)||v<(k==="width"?160:0)||v>limits[k]
        })))return false
        if (!dictionary(s) || !Array.isArray(s.layouts) || !Number.isInteger(s.index)
            || s.index < 0 || s.index >= s.layouts.length || s.layouts.length > 32) return false
        for (const l of s.layouts) {
            if (!dictionary(l) || (l.appearance!==undefined && !validAppearance(l.appearance))) return false
            if (l.nextWidget!==undefined && (!Number.isSafeInteger(l.nextWidget)||l.nextWidget<1))return false
            if (l.cards!==undefined && (!dictionary(l.cards)||Object.entries(l.cards).some(([token,v])=>
                !widgetKey(token)||!dictionary(v)||Object.entries(v).some(([k,x])=>{
                    if(k==="shape")return ![0,1,2,3].includes(x)
                    if(k==="slot")return !Number.isInteger(x)||x<0||x>10000
                    if(k==="design")return baseKind(token)!=="Catalogue"||typeof x!=="string"||x.length>80
                    if(k==="options")return baseKind(token)!=="Catalogue"||!dictionary(x)
                    return !["notes","photo","decorativeGif"].includes(k)||typeof x!=="string"||x.length>8192
                }))))return false
            if (l.pins !== undefined && (!dictionary(l.pins) || Object.entries(l.pins).some(([k,v]) =>
                !widgetKey(k) || !Array.isArray(v) || v.length !== 3 ||
                v.some(n => !Number.isFinite(n) || n < 0 || n > 1)))) return false
            if (!Array.isArray(l.widgets) || l.widgets.some(w => !widgetKey(w)) || l.widgets.length>128) return false
            if (l.notchWidgets !== undefined && (!Array.isArray(l.notchWidgets) || l.notchWidgets.length > notchOptions.length
                || new Set(l.notchWidgets).size !== l.notchWidgets.length || l.notchWidgets.some(w => !notchOptions.includes(w)))) return false
            if (l.dockModules !== undefined && (!Array.isArray(l.dockModules) || new Set(l.dockModules).size !== l.dockModules.length
                || l.dockModules.some(w => !dockOptions.includes(w)))) return false
            if (l.dockFolder !== undefined && typeof l.dockFolder !== "string") return false
            if (l.decorativeGif !== undefined && typeof l.decorativeGif !== "string") return false
            if (l.moduleSizes !== undefined && (!dictionary(l.moduleSizes) || Object.entries(l.moduleSizes).some(([k,v]) => {
                const [surface, kind] = k.split(":")
                if (k !== surface + ":" + kind) return false
                const choices = surface === "dock" ? dockOptions : surface === "notch" ? notchOptions : surface === "launcher" ? widgetNames : []
                return !choices.includes(kind) || ![1,2,3].includes(v)
            }))) return false
            for (const [key, base] of Object.entries(layout(""))) {
                const v = l[key]
                if (Array.isArray(base)) {
                    if (!Array.isArray(v) || v.length > 10000 || v.some(x => typeof x !== "string")
                        || new Set(v).size !== v.length) return false
                } else if (typeof base === "string") {
                    if (typeof v !== "string") return false
                } else if (!dictionary(v) || Object.values(v).some(x => typeof x !== "string")) return false
            }
        }
    }
    return true
}

function move(list, from, to) {
    const copy = list.slice()
    if (from >= 0 && to >= 0 && from < list.length && to < list.length)
        copy.splice(to, 0, copy.splice(from, 1)[0])
    return copy
}

function toggle(list, id) {
    return list.includes(id) ? list.filter(x => x !== id) : list.concat(id)
}

function batch(layout, ids, action, name) {
    const chosen = new Set(ids)
    if (action === "hide" || action === "workflow") {
        const values = new Set(action === "hide" ? layout.hidden : layout.workflow)
        for (const id of chosen) values.add(id)
        return {[action === "hide" ? "hidden" : "workflow"]:Array.from(values)}
    }
    if (action === "show")
        return {hidden: layout.hidden.filter(id => !chosen.has(id))}
    const group = Object.assign({},layout.group)
    if (action === "folder" && name.trim())
        for (const id of chosen) group[id] = name.trim()
    if (action === "ungroup")
        for (const id of chosen) delete group[id]
    return {group}
}

function apps(entries, l, search, folder, hidden) {
    const rank = new Map(l.order.map((x, i) => [x, i]))
    const query = search.trim().toLowerCase()
    const groups = new Map()
    const cells = []
    for (const e of entries) {
        if (!e || !e.id || e.noDisplay || l.hidden.includes(e.id) !== hidden) continue
        const name = l.labels[e.id] || e.name
        const group = l.group[e.id] || ""
        if (query && !(name + " " + e.name + " " + e.id + " " + group).toLowerCase().includes(query)) continue
        if (!query && !hidden && folder && folder !== group) continue
        const app = {id:e.id, name, entry:e, icon:l.icons[e.id] || e.icon}
        if (!hidden && !query && group && !folder) {
            if (!groups.has(group)) {
                const g = {id:"folder:" + group, name:group, children:[]}
                groups.set(group, g)
                cells.push(g)
            }
            groups.get(group).children.push(app)
        } else cells.push(app)
    }
    return cells.sort((a,b) => (rank.get(a.id) ?? Infinity) - (rank.get(b.id) ?? Infinity)
        || a.name.localeCompare(b.name))
}

function queue(events, next) {
    return events.filter(e => e.kind !== next.kind).concat(next)
        .sort((a,b) => b.priority - a.priority).slice(0,6)
}

function calculate(q) {
    const match = /^\s*(-?\d+(?:\.\d+)?)\s*([+*/-])\s*(-?\d+(?:\.\d+)?)\s*$/.exec(q)
    if (!match) return ""
    const a = Number(match[1]), b = Number(match[3])
    const n = ({"+":a+b, "-":a-b, "*":a*b, "/":a/b})[match[2]]
    return Number.isFinite(n) ? String(Number(n.toPrecision(12))) : ""
}

function togglePin(layout, kind) {
    const pins = Object.assign({}, layout.pins || {})
    if (pins[kind]) delete pins[kind]
    else {
        const i = Object.keys(pins).length
        pins[kind] = [0.05 + Math.floor(i / 4) * 0.28, 0.05 + (i % 4) * 0.3, 0.4]
    }
    return pins
}


function categories(entries, l) {
    const order = [
        ["Development", "Developer tools"], ["Game", "Games"],
        ["AudioVideo", "Music & video"], ["Audio", "Music & video"],
        ["Video", "Music & video"], ["Graphics", "Graphics & design"],
        ["Office", "Productivity"], ["Education", "Education"],
        ["Network", "Internet"], ["Settings", "System"], ["System", "System"],
        ["Utility", "Utilities"]
    ]
    const grouped = new Map()
    for (const app of apps(entries, Object.assign({}, l, {group: {}}), "", "", false)) {
        const tags = String(app.entry.categories || "").split(/[;,]/)
        const name = order.find(([tag]) => tags.includes(tag))?.[1] || "Other"
        if (!grouped.has(name)) grouped.set(name, [])
        grouped.get(name).push(app)
    }
    return Array.from(grouped, ([name, children]) => ({id:"category:"+name, name, children}))
        .sort((a,b) => a.name.localeCompare(b.name))
}

function baseKind(token) {return token.split("#")[0]}
function widgetKey(k) {
    return typeof k==="string" && (widgetNames.includes(baseKind(k))||baseKind(k)==="Catalogue") && (k===baseKind(k)||/^[^#]+#[1-9][0-9]*$/.test(k))
}
function cardLayout(l,k) {
    const config=l.cards?.[k]
    if(!config)return l
    return Object.assign({},l,config)
}
function addWidget(l,kind,shape,design) {
    let n=l.nextWidget||1
    while(l.widgets.includes(kind+"#"+n))n++
    const token=kind+"#"+n
    return {widgets:l.widgets.concat(token),nextWidget:n+1,cards:Object.assign({},l.cards,{[token]:design?{shape,design,options:{}}:{shape}})}
}
function pack(l,count,cols,rows,show) {
    const capacity=cols*rows,slots=[],pages=[]
    function fits(pos,w,h) {
        if(pos%cols+w>cols || Math.floor(pos%capacity/cols)+h>rows)return false
        for(let i=0;i<w;i++)for(let j=0;j<h;j++)if(slots[pos+i+j*cols])return false
        return true
    }
    function place(pos,w,h,key,app) {
        while(!fits(pos,w,h))pos++
        const page=Math.floor(pos/capacity)
        while(pages.length<=page)pages.push([])
        const cell={key,app,w,h,x:pos%cols,y:Math.floor(pos%capacity/cols)}
        pages[page].push(cell)
        for(let i=0;i<w;i++)for(let j=0;j<h;j++)slots[pos+i+j*cols]=true
    }
    let occupied = count
    if(show)for(const key of l.widgets){
        const d=l.cards?.[key]||{}
        const span=moduleSize(l,"launcher",key)
        const shape=d.shape??(span===3?3:span===2||wideStyle(baseKind(key))||baseKind(key)==="Music"?1:0)
        const w=Math.min(cols,[1,2,1,2][shape]),h=Math.min(rows,[1,1,2,2][shape])
        occupied+=w*h
        const lastPage=Math.floor((occupied-1)/capacity)
        const slot=d.slot||0
        const page=Math.min(Math.floor(slot/capacity),lastPage)
        const x=Math.min(slot%cols,cols-w)
        const y=Math.min(Math.floor(slot%capacity/cols),rows-h)
        place(page*capacity+y*cols+x,w,h,key,-1)
    }
    let cursor=0
    for(let i=0;i<count;i++){
        while(slots[cursor])cursor++
        place(cursor++,1,1,"",i)
    }
    return pages.length?pages:[[]]
}
