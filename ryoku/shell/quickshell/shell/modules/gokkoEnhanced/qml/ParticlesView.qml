import QtQuick
import shell.services

Canvas {
    id:root
    property real energy:AudioBars.silent?0:AudioBars.energy
    property var levels:AudioBars.levels
    onEnergyChanged:if(visible)requestPaint()
    onLevelsChanged:if(visible)requestPaint()
    onWidthChanged:requestPaint()
    onHeightChanged:requestPaint()
    onVisibleChanged:if(visible)requestPaint()
    function noise(i){const n=Math.sin(i*127.1+311.7)*43758.5453;return n-Math.floor(n)}
    onPaint:{
        const c=getContext("2d");c.reset()
        c.fillStyle="#f2f2f2";c.fillRect(0,0,width,height)
        const r=Math.min(width,height)*.52
        for(let i=0;i<1800;i++){
            const a=noise(i)*Math.PI*2
            const b=levels.length?Math.min(1,levels[i%levels.length]):0
            const l=r*(.12+noise(i+1900)*.88)*(.35+.65*Math.max(energy,b))
            const turn=a+Math.sin(l/r*5)*.35
            const x=width*.5+Math.cos(turn)*l,y=height*.49+Math.sin(turn)*l
            c.fillStyle=Qt.rgba(.06,.06,.08,.06+noise(i+3800)*.3)
            c.fillRect(x,y,1+noise(i+5700)*1.8,1+noise(i+7600)*1.8)
        }
    }
}
