function pen(c,w,h,ink) {
    function line(x,y,u,v,color,weight) {
        c.lineWidth=weight||1;c.strokeStyle=color;c.beginPath();c.moveTo(x,y);c.lineTo(u,v);c.stroke()
    }
    function dot(x,y,r,color,end,weight,start) {
        c.beginPath();c.arc(x,y,Math.max(.01,r),start===undefined?-Math.PI/2:start,end===undefined?Math.PI*1.5:end)
        if(weight){c.strokeStyle=color;c.lineWidth=weight;c.stroke()}
        else{c.fillStyle=color;c.fill()}
    }
    function text(t,x,y,size,color,align) {
        const value=String(t), alignment=align||"center"
        c.fillStyle=color||ink;c.textBaseline="middle";c.textAlign=alignment
        let px=Math.max(6,Math.round(size))
        const weight=size>=h*.29?"600 ":"400 "
        c.font=weight+px+"px Inter"
        const available=alignment==="left"?w-x-3:alignment==="right"?x-3:2*Math.min(x,w-x)-4
        const measured=c.measureText(value).width
        if(measured>available && available>0){
            px=Math.max(5,Math.floor(px*available/measured))
            c.font=weight+px+"px Inter"
        }
        c.fillText(value,x,y)
    }
    function rounded(x,y,w,h,r,color){
        r=Math.max(0,Math.min(r,w/2,h/2))
        c.fillStyle=color;c.beginPath();c.moveTo(x+r,y);c.lineTo(x+w-r,y);c.quadraticCurveTo(x+w,y,x+w,y+r)
        c.lineTo(x+w,y+h-r);c.quadraticCurveTo(x+w,y+h,x+w-r,y+h);c.lineTo(x+r,y+h)
        c.quadraticCurveTo(x,y+h,x,y+h-r);c.lineTo(x,y+r);c.quadraticCurveTo(x,y,x+r,y);c.closePath();c.fill()
    }
    return {line,dot,text,rounded}
}

function clock(c,w,h,i,date,options,ink) {
    const p=pen(c,w,h,ink), r=Math.min(w,h)*.45,x=w/2,y=h/2
    const hour=date.getHours(),minute=date.getMinutes(),a=(hour+minute/60)*Math.PI/6,b=minute*Math.PI/30
    const hh=String(options.hour12 ? (hour%12||12) : hour).padStart(2,"0"), mm=String(minute).padStart(2,"0")
    const time=hh+":"+mm, label=Qt.formatDateTime(date,"ddd d MMM")
    if(i<=4) {
        if(i===4) {
            for(let j=0;j<2;j++){
                const left=j*x+3, cell=x-6
                p.rounded(left,4,cell,h-8,h*.16,"#9a33363d")
                p.text(j?mm:hh,x*(j+.5),y,h*.63,"#ffffff")
                p.line(left+1,y,left+cell-1,y,"#75404750",1)
            }
        }else{
            const show=i!==3&&!options.noDate, align=i===2?"left":"center",left=i===2?w*.1:x
            p.text(time,left,show?h*.39:y,Math.min(h*(show?.49:.56),w*.29),ink,align)
            if(show)p.text(i===1?Qt.formatDateTime(date,"ddd"):label,left,h*.77,Math.min(h*.2,w*.18),ink,align)
        }
        return
    }
    if(i===6||i===16){
        const digits=["111101101101111","010110010010111","111001111100111","111001111001111","101101111001001","111100111001111","111100111101111","111001001001001","111101111101111","111101111001111"]
        const d=Math.min(w/19,h/7),matrix=i===16
        for(let j=0;j<5;j++)for(let k=0;k<15;k++){
            if(j===2&&k%3)continue
            const u=x+d*(j*4+(k%3)-8-(j>2?2:0)),v=y+d*(Math.floor(k/3)-2)
            const on=j===2?k===3||k===9:digits[Number(time[j])][k]==="1"
            if(matrix){c.fillStyle=on?"#13c6d6":"#15323b";c.fillRect(u-d*.4,v-d*.4,d*.8,d*.8)}
            else p.dot(u,v,d*.37,on?ink:"#506e737c")
        }
        return
    }
    const light=[5,8,12].includes(i),fg=light?"#303239":ink
    if(i===10||i===11||i===15) {
        const gradient=c.createRadialGradient(x,y,r*.15,x,y,r)
        gradient.addColorStop(0,"#171320");gradient.addColorStop(.7,i===15?"#251438":"#454449");gradient.addColorStop(1,"#121218")
        if(i===11){c.fillStyle=gradient;c.fillRect(0,0,w,h)}else p.dot(x,y,r,gradient)
    }else if(light)p.dot(x,y,r,"#f4f4f2")
    if(i===13)p.dot(x,y,r,ink,undefined,1.5)
    if(i===14) {
        for(let j=0;j<90;j++)p.dot(x,y,r*(.55+j/205),"hsl(0,0%,"+Math.round(25+j*.75)+"%)",a+Math.PI,Math.max(1,r*.025),a)
    }
    if(i===15){
        for(const v of [a,b]){
            const d=v===a?r*.46:r*.78
            p.dot(x,y,d,"#574274",undefined,1)
            p.dot(x+Math.sin(v)*d,y-Math.cos(v)*d,r*.095,v===a?"#f183d2":"#86ceff")
        }
        return
    }
    if([5,7,9,10,11].includes(i))for(let j=0;j<12;j++) {
        const f=j*Math.PI/6,s=Math.sin(f),t=-Math.cos(f)
        const d=r/([9,11].includes(i)?Math.max(Math.abs(s),Math.abs(t)):1)
        if(j%3===0&&i!==9)p.text(j||12,x+s*d*.74,y+t*d*.74,r*(i===10||i===11?.36:.29),fg)
        else p.line(x+s*d*.79,y+t*d*.79,x+s*d*.91,y+t*d*.91,fg,r*.036)
    }
    c.lineCap="round"
    for(const v of [a,b]) {
        const d=r*(v===a?.5:.72)
        p.line(x,y,x+Math.sin(v)*d,y-Math.cos(v)*d,fg,Math.max(1,r*(i===13?.035:i===12?.13:.074)))
    }
    p.dot(x,y,i===13?r*.24:r*.066,i===13?ink:"#ff5255")
}

function calendar(c,w,h,i,date,events,ink) {
    const p=pen(c,w,h,ink),month=date.getMonth(),day=date.getDate(),year=date.getFullYear()
    const red="#ff5753",x=w*.5,y=h*.5
    if(i>=6){
        const annual=i<8,count=annual?(new Date(year,1,29).getMonth()===1?366:365):new Date(year,month+1,0).getDate()
        const elapsed=annual?Math.round((Date.UTC(year,month,day)-Date.UTC(year,0,1))/86400000)+1:day
        const cols=annual?Math.ceil(count/9):Math.ceil(count/4),rows=Math.ceil(count/cols)
        const d=Math.min(w*.92/cols,h*.66/rows)
        for(let j=0;j<count;j++)p.dot(x+(j%cols-cols/2+.5)*d,h*.4+(Math.floor(j/cols)-rows/2+.5)*d,d*.33,j===elapsed-1?red:j<elapsed?ink:"#686871")
        p.text((i%2?(annual?year:Qt.formatDateTime(date,"MMMM"))+"    ":"")+(count-elapsed)+" days left",x,h*.86,h*.18)
        return
    }
    const agenda=i>=2, split=i===3?w*.53:agenda?w*.31:i===1?w*.27:w
    if(i!==3){
        p.text(Qt.formatDateTime(date,"ddd"),split/2,h*.18,h*.16,red)
        p.text(day,split/2,y,h*.44)
        if(!agenda || i===5)p.text(Qt.formatDateTime(date,"MMM"),split/2,h*.83,h*.16)
    }
    if(agenda && i!==5){
        p.text("‹",split*.26,h*.81,h*.23)
        p.text("›",split*.74,h*.81,h*.23)
    }
    if(i===1||i===3){
        const offset=i===1?split:0,cols=i===1?7:7
        const first=i===1?1:day-(date.getDay()+6)%7
        for(let j=0;j<(i===1?new Date(year,month+1,0).getDate():7);j++){
            const slot=j+(i===1?(new Date(year,month,1).getDay()+6)%7:0)
            const u=offset+(slot%cols+.5)*(i===1?w-split:split)/cols,v=i===1?h*(.14+Math.floor(slot/7)*.142):y
            if(i===3)p.text("MTWTFSS"[j],u,h*.2,h*.13)
            if(j+first===day)p.dot(u,v,h*(i===1?.074:.11),red)
            p.text(new Date(year,month,first+j).getDate(),u,v,h*(i===1?.12:.145))
        }
    }
    if(agenda){
        c.save();c.beginPath();c.rect(split,0,w-split-4,h);c.clip()
        if(i===5)p.text("Upcoming",split+6,h*.18,h*.17,red,"left")
        if(!events.length)p.text("No events",split+6,y,h*.2,ink,"left")
        events.slice(0,i===5?2:3).forEach((e,j)=>{
            const v=h*(.24+j*.26+(i===5?.18:0))
            if(i!==4)p.line(split+3,v-h*.08,split+3,v+h*.08,["#48a6ff","#36c590","#cd6ce1"][j],2)
            const label=String(e.text||e.title||e.summary||e.date)
            const budget=w-split-15-(e.time?h*.7:0)
            const chars=Math.max(1,Math.floor(budget/(h*.1)))
            p.text(label.length>chars?label.slice(0,chars-1)+"…":label,split+9,v,h*.155,ink,"left")
            if(e.time)p.text(e.time,w-7,v,h*.135,ink,"right")
        })
        c.restore()
    }
}
function cat(c,w,h,i,frame){
    const body=["  11    11  "," 1221  1221 "," 1222112221 "," 1222222221 "," 1232222321 "," 1222442221 ","  12222221  ","   111111   ","   122221   ","  12222221  ","  122222211 ","  11  11  11"]
    const fur=["#e8d4ba","#47454c","#91bedd","#b78260","#aaa7a7","#ed984a"][Math.floor(i/3)]
    const palette=["","#252329",fur,frame===3?fur:"#101018","#fc7f87","#dd3139","#fff9ec","#469454","#ffd747"]
    const d=Math.min(w,h)/17
    function pixel(x,y,v){c.fillStyle=palette[v];c.fillRect(Math.floor(w/2+(x-6)*d),Math.floor(h/2+(y-5)*d),Math.ceil(d),Math.ceil(d))}
    body.forEach((row,y)=>row.split("").forEach((v,x)=>{if(v!==" ")pixel(x,x===11?y-frame%3:y,Number(v))}))
    if(i%3) {
        const tree=i%3===2
        for(let y=0;y<4;y++)for(let j=0;j<=y*2;j++)pixel(5-y+j,y-3,y===3?6:tree?7:5)
        pixel(5,-3,tree?8:6)
        for(let y=7;y<=9;y++)for(let j=0;j<6;j++)pixel(3+j,y,tree?(j===y-6?8:7):y===7?6:5)
    }
}
