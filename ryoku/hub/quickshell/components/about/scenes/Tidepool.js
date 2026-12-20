.pragma library

const sin = Math.sin, cos = Math.cos, tau = 2 * Math.PI

function glow(c, x, y, r, hot, cold) {
    const g = c.createRadialGradient(x,y,0,x,y,r)
    g.addColorStop(0,hot)
    g.addColorStop(1,cold)
    c.fillStyle = g
    c.fillRect(x-r,y-r,r*2,r*2)
}

function water(c, dark) {
    const sea = c.createLinearGradient(0,0,180,880)
    sea.addColorStop(0,dark ? "#165078" : "#1cb9cc")
    sea.addColorStop(.34,dark ? "#121e48" : "#105083")
    sea.addColorStop(.8,"#080e30")
    sea.addColorStop(1,"#090822")
    c.fillStyle = sea
    c.fillRect(0,0,630,880)
    glow(c,195,-85,440,"rgba(107,255,251,.7)","rgba(32,118,240,0)")
    glow(c,530,740,350,"rgba(122,55,213,.23)","rgba(13,15,43,0)")
    for (let i=0; i<33; i++) {
        const x = (i*137)%780 - 70, spread = (x-170)*1.6
        const g = c.createLinearGradient(0,0,0,330+140*sin(i))
        g.addColorStop(0,"rgba(137,247,255,.065)")
        g.addColorStop(1,"rgba(41,189,255,0)")
        c.fillStyle = g
        c.beginPath()
        c.moveTo(x,0)
        c.lineTo(x+4+(i%5)*8,0)
        c.lineTo(x+spread+90,540)
        c.lineTo(x+spread,540)
        c.fill()
    }
    for (let i=0; i<110; i++)
        glow(c,(137*i+13*i*i)%631,(293*i+51*i*i)%880,2+i%9,"rgba(103,220,255,.24)","rgba(77,132,247,0)")
}

// The lower edge, ribs and oral arms share a contracting bell. Travel down a
// filament delays the stroke and gradually transfers it to the current.
function jelly(c, x, y, size, t, flow, tilt, detail) {
    c.save()
    c.translate(x,y)
    c.rotate(tilt)
    c.scale(size,size)
    const pulse = sin(2*t), w = 161+14*pulse, h = 144-17*pulse
    const violet = "rgba(146,125,255,.8)", aqua = "#aaffff"
    glow(c,0,-58,247,"rgba(49,220,255,.43)","rgba(18,25,96,0)")
    c.lineCap = "round"
    const n = detail ? 22 : 9
    for (let i=0; i<n; i++) {
        const u = i/(n-1)*2-1, inside = Math.abs(u)<.42
        const len = 240+89*cos(i*2.1)+107*(1-u*u)
        const base = u*(w-6), phase = 4*u + 2*t
        const ink = c.createLinearGradient(0,-10,0,len)
        ink.addColorStop(0, inside ? "rgba(255,198,233,.88)" : aqua)
        ink.addColorStop(.38, inside ? "rgba(214,119,244,.65)" : violet)
        ink.addColorStop(1,"rgba(141,128,255,0)")
        c.strokeStyle = ink
        c.lineWidth = inside ? 5+(i%4)*3 : 1.1 + (i%3)*.65
        c.beginPath()
        c.moveTo(base,-20)
        for (let j=0;j<8;j++) {
            const v = (j+1)/8
            const px = base*(1-.46*v) + (58*flow+32*cos(phase-4*v))*v + 36*v*sin(t-5*v)
            const py = len*v-10
            const bend = (12+v*17)*sin(phase-j*2.1)
            c.bezierCurveTo(px+bend, py-len*.09, px+bend, py-len*.05,px,py)
        }
        c.stroke()
        if (inside && detail) {
            c.strokeStyle = "rgba(255,234,218,.52)"
            c.lineWidth = 1.3
            c.stroke()
        }
    }
    const rim = c.createLinearGradient(-w,0,w,0)
    rim.addColorStop(0,"#98feff")
    rim.addColorStop(.25,"#ffaedd")
    rim.addColorStop(.5,"#fff5ce")
    rim.addColorStop(.75,"#ed89f3")
    rim.addColorStop(1,"#74eeff")
    const bell = c.createRadialGradient(-22,22,5,0,0,w+6)
    bell.addColorStop(0,"rgba(255,154,244,.81)")
    bell.addColorStop(.32,"rgba(130,76,221,.88)")
    bell.addColorStop(.7,"rgba(52,148,251,.72)")
    bell.addColorStop(.89,"rgba(102,249,255,.91)")
    bell.addColorStop(1,"rgba(151,200,255,.49)")
    c.beginPath()
    c.moveTo(-w,0)
    c.bezierCurveTo(-w-2,-h*1.34,w+2,-h*1.34,w,0)
    for (let i=0;i<14;i++) {
        const u = (i+1)/7-1, f = 26*(1-u*u)
        c.quadraticCurveTo(w*(u-1/14), f+14+3*cos(t*2+i),w*u,f)
    }
    c.closePath()
    c.fillStyle = bell
    c.fill()
    c.lineWidth = 3
    c.strokeStyle = rim
    c.stroke()
    for (let i=-6;i<=6;i++) {
        const u = sin(i*.23)
        c.strokeStyle = i%2 ? "rgba(62,57,171,.35)" : "rgba(224,255,255,.56)"
        c.lineWidth = i%2 ? 6 : 1.6
        c.beginPath()
        c.moveTo(.12*w*u,-h+6)
        c.bezierCurveTo(.45*w*u,-h*.95,1.05*w*u,-h*.58,w*u,20*(1-u*u))
        c.stroke()
    }
    glow(c,0,-22,112,"#fff5cd","rgba(255,88,212,0)")
    for (let k=0;k<4;k++) {
        c.save()
        c.translate(0,-24)
        c.scale(1,.56)
        c.rotate(sin(t)*.4+k*tau/4)
        c.beginPath()
        c.arc(24,0,18,0,tau)
        c.lineWidth = 4.5
        c.strokeStyle = "#fff9cf"
        c.stroke()
        c.restore()
    }
    if (detail) {
        c.fillStyle = "#dfffff"
        for (let i=0;i<86;i++) {
            const a = i*2.4, r = Math.sqrt(i/86), u = cos(a)*r
            const v = -Math.abs(sin(a)*r)
            c.beginPath()
            c.arc(u*w*.94,v*h*.95, .8+1.7*(.5+.5*sin(2*t+i)),0,tau)
            c.fill()
        }
    }
    c.restore()
}

function shoal(c, t, yaw, pitch, zoom, wind, amount, wave, touch) {
    c.clearRect(0,0,630,880)
    const surge = sin(wave*Math.PI), flow = wind*1.7+.5*sin(t)
    const x = 321+1.85*yaw+23*cos(t)+surge*(touch.x-.5)*120
    const y = 337+pitch*2+33*sin(t)+16*cos(2*t)-surge*52
    c.globalAlpha = .52
    jelly(c,580+yaw*.65,128+22*cos(t),.36,t+2,flow,.35,false)
    jelly(c,64+yaw*.47,480+40*sin(t+1),.42,t+1,flow,-.25,false)
    c.globalAlpha = 1
    jelly(c,x,y,zoom*(1+.08*surge),t,flow,.13*sin(t)-.15-wind*.17,true)
    jelly(c,535+yaw*2.9,682+37*sin(t-1),.56,t+2,flow,.41,false)
    for (let i=0; i<amount*120; i++) {
        const px = (i*211+17*i*i)%660-12 + 17*sin(i+t) + wind*22*cos(t)
        const py = ((i*137+39*i*i)%910+910-910*t/tau)%910-15
        const r = 1+i%3
        c.fillStyle = i%3 ? "#b8fbff" : "#ffddaa"
        c.globalAlpha = .53+.42*sin(t*2+i)
        c.beginPath()
        c.arc(px,py,r*.74,0,tau)
        c.fill()
    }
    c.globalAlpha = 1
    if (wave > 0) {
        const px = touch.x*630, py = touch.y*880
        glow(c,px,py,170*wave,"rgba(255,237,203,.8)","rgba(253,133,255,0)")
        c.strokeStyle = "rgba(198,252,255,"+wave*.72+")"
        c.lineWidth = 2
        c.beginPath()
        c.arc(px,py,4+(1-wave)*225,0,tau)
        c.stroke()
    }
}
