var designs = []
var index = Object.create(null)
var groups = ["Tool Bar","Business","Wallpaper","Mindfulness","System","Calendar","Clock","Music","Weather","GIF","Animations"]
function family(group, names, spans, many, renderer) {
    names.forEach((name, style) => {
        const key = group + ":" + style
        const descriptor = {key, name, group, style, span:Number(spans[style]), many, renderer,
            surfaces: group === "Business" ? ["dock"] : ["dock","launcher"], sizes: [1,2,3], enabled: group !== "Business"}
        designs.push(descriptor)
        index[key] = descriptor
    })
}
family("Tool Bar",["Controls"],"5",false,"Controls")
family("Business",["Paddle","Polar","Stripe","Dodo Payments","RevenueCat"].reduce((a,n)=>a.concat([n+" Info",n+" Trend"]),[]),"3333333333",false,"Disconnected")
family("Wallpaper",["Glowing"],"4",false,"Glow")
family("Mindfulness",["Background Sounds"],"3",false,"Sounds")
family("System",["CPU","CPU chart","RAM","RAM chart","Network","Network chart","Temperature","Temperature chart","Disk","Disk free"],"1212121211",true,"Stats")
family("Calendar",["Date","Month","Classic","Modern","Minimal","Duo","Year dots","Year dots wide","Month dots","Month dots wide"],"1434342424",true,"Dates")
family("Clock","Pomodoro|Compact|Standard|Minimal|Flip|Classic|Dots|Modern|Minimal Analog|Simple Squared|Lens|Lens Squared|Mist|Ring|Disc|Orbit|Matrix|Rounded numeral|Wide numeral".split("|"),"3122212111111111212",true,"Face")
family("Music",["Compact player","Full player","Compact player (hover)","Full player (hover)","Cover player","Wide cover player","Album cover"].concat(["Vinyl Adaptive · Classic","Vinyl Adaptive · Burst","Vinyl Adaptive · Wide"],["Vinyl · Classic","Vinyl · Burst","Vinyl · Wide"],["Minimal","Minimal Art Color","Vinyl Art Color","Half Cover","Vinyl Compact","Vinyl Compact Art Color"]),"3434241124124334433",false,"Playback")
family("Weather","Temperature|Sky condition|Humidity|Wind|Minimal|Compact|Detailed|Forecast|Panel|Almanac|Dynamic|Horizon|Horizon wide|Bold|Story".split("|"),"111122344422423",true,"Conditions")
family("GIF",["Square","Wide","Panorama"],"124",true,"Image")
family("Animations",["Beige","Black","Blue","Brown","Grey","Orange"].reduce((a,n)=>a.concat([n+" cat",n+" cat Christmas",n+" cat Tree"]),[]),"111111111111111111",true,"Cat")

var extras = ["Launcher","Apps","Files","Trash","App Folder","Downloads","Separator","Folder","Workflow","System","Battery","Network","Storage","Timer"]
extras.forEach(key=>index[key]={key,name:key,group:"Items",many:["Separator","Folder","App Folder"].includes(key),enabled:true,style:0,span:key==="Separator" ? 0.25 : 1,renderer:"Item",surfaces:key==="App Folder"?["dock","launcher"]:["dock"]})
var legacy = {"Time":"Clock:2","Flip Clock":"Clock:4","Dot Clock":"Clock:6","Analog Clock":"Clock:5","Modern Clock":"Clock:7","Date":"Calendar:0","Month Dots":"Calendar:9","Agenda":"Calendar:2","CPU Ring":"System:0","RAM Ring":"System:2","CPU Chart":"System:1","RAM Chart":"System:3","Network Speed":"System:4","Temperature":"System:6","Disk Ring":"System:8","Vinyl Player":"Music:9","Cover Player":"Music:5","Pomodoro":"Clock:0","GIF":"GIF:0","Pixel Cat":"Animations:0","Weather":"Weather:5","Music":"Music:1"}
function descriptor(key) {return index[key]}
function appFolderIds(options, layout) {
    if(Array.isArray(options?.apps))return options.apps.slice()
    const name=options?.folder||layout?.dockFolder
    return name?Object.keys(layout?.group||{}).filter(k=>layout.group[k]===name):[]
}
function launchpadModules(configured, mode) {
    if (mode === 0) return configured.filter(k => k !== "Launcher")
    return configured.includes("Launcher") ? configured.slice() : ["Launchpad"].concat(configured)
}
function visibleDockApps(apps, items, layout, canonicalize) {
    const hidden = new Set()
    for (const item of items) {
        if (item.key !== "App Folder") continue
        for (const id of appFolderIds(item.options, layout)) {
            const canonical = canonicalize(id)
            if (canonical) hidden.add(canonical)
        }
    }
    return apps.filter(id => !hidden.has(canonicalize(id)))
}
function toggleFolderApp(ids,id) {
    if(typeof id!=="string"||!id||id.length>512)return ids.slice()
    return ids.includes(id)?ids.filter(k=>k!==id):ids.length<128?ids.concat(id):ids.slice()
}
function dockDesigns() {return designs.concat([index["App Folder"],index.Folder])}
function folderOptions(k,v) {
    if(k==="folderName")return typeof v==="string"&&v.length<=80
    if(k==="apps")return Array.isArray(v)&&v.length<=128&&new Set(v).size===v.length&&v.every(id=>typeof id==="string"&&id.length>0&&id.length<=512)
    return false
}

// An explicit appearance belongs to an instance, not a separate widget ID.
// 0 automatic, 1 solid, 2 frosted, 3 clear, 4 liquid glass (Dock only).
function material(design, options, style, surface) {
    options=options||{}
    style=style||{}
    if((options.material===undefined && options.background===1) || design?.key==="Separator")return "clear"
    const own=design?.group==="Music"&&[4,5,6,14,15,18].includes(design.style)
        ||design?.group==="Weather"&&[10,11,12].includes(design.style)
    if(own)return "artwork"
    const requested=options.material||0
    if(requested)return ["auto","solid","frost","clear",surface==="launcher"?"frost":"glass"][requested]
    if(surface!=="launcher" && style.widgets!==undefined && style.widgets!==0)
        return ["glass","solid","frost","clear"][style.widgets]
    if(options.tint)return "solid"
    if(surface!=="launcher")return "glass"
    if(design?.group==="Clock"&&[4,6,16,17,18].includes(design.style)
        ||design?.group==="System"||design?.group==="Calendar"&&[6,7,8,9].includes(design.style))
        return "solid"
    return "frost"
}
function fill(design, options, style) {
    return options?.tint || style?.tile || (design?.group==="Clock"&&[4,6,16,17,18].includes(design.style)?"#17181b":"#25272b")
}
function launchDesigns() {
    const order = ["Clock","Music","Weather","Calendar","System","GIF","Animations","Mindfulness","Tool Bar","Wallpaper"]
    return designs.concat([index["App Folder"]]).filter(d=>d.enabled&&d.surfaces.includes("launcher"))
        .sort((a,b)=>order.indexOf(a.group)-order.indexOf(b.group))
        .concat(["Photo","Photo Shape","Affirmation","Notes","Clipboard","Battery","Shortcuts"].map(name=>({key:name,name,group:"Launchpad extras",legacy:true,span:1})))
}
function launchGroups(designs) {
    const groups = ["Music","Weather","Clock","Calendar","System","Launchpad extras","GIF","Animations","Mindfulness","Tool Bar","Wallpaper","Items"]
    const preferred = {Music:"Music:5",Weather:"Weather:5",Clock:"Clock:4",Calendar:"Calendar:0",System:"System:1"}
    return groups.reduce((result,group)=>{
        const list=designs.filter(d=>d.group===group)
        if(!list.length)return result
        if(group==="Launchpad extras")return result.concat(list.map(d=>({name:d.name,group,variants:[d]})))
        const first=list.find(d=>d.key===preferred[group])||list[0]
        return result.concat([{name:group,group,variants:[first].concat(list.filter(d=>d!==first))}])
    },[])
}
function launchName(l,token,L) {return descriptor(l.cards?.[token]?.design)?.name || L.baseKind(token)}
function validOptions(options) {
    if(!options||typeof options!=="object"||Array.isArray(options))return false
    return Object.entries(options).every(([k,v])=>{
        if(["apps","folderName"].includes(k))return folderOptions(k,v)
        if(["path","folder","city"].includes(k))return typeof v==="string"&&v.length<=4096
        if(["tint","ink"].includes(k))return typeof v==="string"&&/^#[a-fA-F0-9]{6}$/.test(v)
        return inRange(optionRanges[k],v)&&(k!=="zone"||v%15===0)
    })
}
function createSpace(name, keys) {
    const items=keys.map((key,i)=>({id:"w"+(i+1),key,size:1,options:{}}))
    return {name,items,next:items.length+1,style:{}}
}
function fromLayout(l,style,L) {
    const keys=L.dockModules(l,style.shelfWeather!==0,style.shelfMusic!==0)
    const space=createSpace(l.name,keys.map(k=>legacy[k]||k))
    space.items.forEach((it,i)=>{
        const k=keys[i]
        it.size=l.moduleSizes?.["dock:"+k] || 1
        if(k==="GIF")it.options.path=l.decorativeGif||""
        if(k==="App Folder")it.options.folder=l.dockFolder||""
    })
    return space
}
function forScreen(profile,style,L) {
    return {index:profile.index,spaces:profile.layouts.map(l=>fromLayout(l,style,L))}
}
function upgrade(data,L) {
    if (data?.version===2 && valid(data,L)) return data
    if (!L.validate(data)) throw Error("Invalid desktop profile")
    const docks={}
    for (const key of Object.keys(data.screens)) docks[key]=forScreen(data.screens[key],data.style,L)
    return Object.assign({},data,{version:2,docks})
}
var styleRanges = {
    dock:[30,80], edge:[0,3], align:[0,2], hide:[0,2], zoom:[0,65], distance:[0,70],
    length:[45,100], activation:[0,2], material:[0,2], widgets:[0,3], running:[0,1], collapse:[0,1]
}
var optionRanges = {
    zone:[-720,840], hour12:[0,1], noDate:[0,1], fahrenheit:[0,1], fit:[0,2],
    pan:[0,100], background:[0,1], volume:[0,100], sound:[0,1], material:[0,4], opacity:[20,100]
}
function inRange(range,v) {
    return Array.isArray(range) && Number.isInteger(v) && v>=range[0] && v<=range[1]
}
function validSpace(s) {
    if (!s || typeof s.name!=="string" || !Array.isArray(s.items) || s.items.length>96 ||
        !Number.isSafeInteger(s.next) || s.next<1 || !s.style || typeof s.style!=="object" || Array.isArray(s.style))return false
    const ids=new Set()
    for (const it of s.items) {
        if(!it || typeof it.key!=="string" || !index[it.key]?.enabled || typeof it.id!=="string" ||
            !/^w[1-9][0-9]*$/.test(it.id) || Number(it.id.slice(1))>=s.next || ids.has(it.id) ||
            ![1,2,3].includes(it.size) || !it.options || typeof it.options!=="object" || Array.isArray(it.options))return false
        ids.add(it.id)
        for(const [k,v] of Object.entries(it.options)) {
            if (["apps","folderName"].includes(k)) {if(it.key!=="App Folder"||!folderOptions(k,v))return false}
            else if (["path","folder","city"].includes(k)) {if(typeof v!=="string" || v.length>4096)return false}
            else if (["tint","ink"].includes(k)) {if(typeof v!=="string" || !/^#[a-fA-F0-9]{6}$/.test(v))return false}
            else if(!inRange(optionRanges[k],v) || (k==="zone" && v%15!==0))return false
        }
    }
    return Object.entries(s.style).every(([k,v])=>["fill","tile"].includes(k) ? typeof v==="string" && /^#[a-fA-F0-9]{6}$/.test(v) :
        inRange(styleRanges[k],v))
}
function valid(data,L) {
    if(!data || data.version!==2 || !L.dictionary(data.docks) || !L.validate(Object.assign({},data,{version:1})))return false
    for(const profile of Object.values(data.screens))for(const l of profile.layouts){
        for(const token of l.widgets.concat(Object.keys(l.pins||{}))){
            if(L.baseKind(token)!=="Catalogue")continue
            const card=l.cards?.[token], d=index[card?.design]
            if(!d?.enabled||!d.surfaces?.includes("launcher")||!validOptions(card.options||{})||(d.key!=="App Folder"&&["apps","folderName"].some(k=>card.options?.[k]!==undefined)))return false
        }
    }
    return Object.values(data.docks).every(d=>d && Array.isArray(d.spaces) && d.spaces.length<=64 && Number.isInteger(d.index) &&
        d.index>=0 && d.index<d.spaces.length && d.spaces.every(validSpace))
}
function add(space,key) {
    const d=index[key]
    if(!d?.enabled)return space
    const existing=!d.many && space.items.find(i=>d.group==="Items" ? i.key===key : index[i.key].group===d.group)
    if(existing)return patch(space,existing.id,{key})
    if(space.items.length>=96)return space
    return Object.assign({},space,{next:space.next+1,items:space.items.concat({id:"w"+space.next,key,size:1,options:{}})})
}
function duplicate(space,id) {
    const pos=space.items.findIndex(i=>i.id===id)
    const original=space.items[pos]
    if (!original || !index[original.key]?.many || space.items.length>=96) return space
    const items=space.items.slice()
    items.splice(pos+1,0,Object.assign({},original,{id:"w"+space.next,options:Object.assign({},original.options,original.options.apps?{apps:original.options.apps.slice()}:{})}))
    return Object.assign({},space,{items,next:space.next+1})
}
function patch(space,id,changes) {
    return Object.assign({},space,{items:space.items.map(i=>i.id===id ? Object.assign({},i,changes) : i)})
}
var presets=[]
function preset(name,fill,tile,keys,glass) {
    const items=keys.split(" ").map(k=>({C:"Clock",M:"Music",W:"Weather",S:"System",D:"Calendar",A:"Animations",B:"Mindfulness"})[k[0]]+":"+k.slice(1))
    presets.push({name,keys:items.concat(["Files","Apps","Downloads","Trash"]),fill:"#"+fill,tile:"#"+tile,glass:!!glass})
}
function fromPreset(p) {
    const space=createSpace(p.name,p.keys)
    space.style={fill:p.fill,tile:p.tile,material:p.glass?0:1,widgets:p.glass?2:1}
    return space
}
preset("Morning Tide","104d59","f1ba75","C2 W5 D0 M4")
preset("Midnight Focus","202d49","efd196","C16 C0 B0")
preset("Velvet Lounge","432459","ffb4b0","C10 M5 W14")
preset("Forest Desk","203d31","b2d7ad","C5 W6 D3")
preset("Blue Hour","1c3656","a2d9ee","C15 W12 M1")
preset("Wine & Vinyl","351b2a","e7ad9e","C3 M9 D6")
preset("Developer","272932","c3b3ed","C1 S1 S3 S4 S6")
preset("Deep Work","244e55","b6d9d0","C7 C0 D4 B0")
preset("Desert Radio","b8693e","ffe5bd","W11 C14 M1")
preset("Quiet Study","293442","c9d4dc","C8 D1 B0")
preset("Fresh Start","f4cc8b","faf7dd","D0 W10 C9")
preset("Lavender Dream","9381bf","ebdafe","C13 M8 W5")
preset("Rose Studio","743a4c","ffccd5","C11 D3 M0")
preset("Coastal Weekend","aec6d1","ffeed7","C12 W6 B0")
preset("Garden Planner","c7ceac","f0dece","C1 D3 W2 W3")
preset("Slow Sunday","d4c4af","ffe1a3","C10 B0 W13")
preset("Misty Morning","798890","e6e9e3","C12 W7 D9")
preset("Golden Hour","d9b99f","f9ead3","C8 W9 M6 D6")
preset("Creative Corner","c6b8cf","e6ead8","C14 A0 M5 S9")
preset("Essential","babbb4","eceae4","C3 D0 M0")
preset("Crystal Light","ecfcff","edfaff","C11 W0 D1",true)
preset("Glass Focus","7685aa","e4efff","C0 S1 S3",true)
preset("Silver Desk","a2a7ae","d4d9de","C9 D3 M1",true)
preset("Obsidian Glass","101018","18181e","C7 W14 S8",true)
preset("Frosted Morning","c4dfef","bad7ee","C2 W5 D8",true)
preset("Glass Studio","815689","dabee5","M9 C15 S1",true)
preset("Minimalist Black","050505","141414","C3 D0")
preset("Minimalist Black II","090909","151515","C8 M6 S0")
preset("Minimalist White","e9e9e8","ffffff","C3 W0")
preset("Minimalist White II","f5f5f5","ffffff","C2 D8")
