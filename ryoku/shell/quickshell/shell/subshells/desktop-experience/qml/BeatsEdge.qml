import QtQuick
import shell.services

ShaderEffect {
    id:root
    property color primary:"#ff8040"
    property color secondary:"#53c7fa"
    property real edgeWidth:Preferences.get("beatsWidth")
    property real glow:Preferences.get("beatsGlow")/100
    property real energy:AudioBars.silent?0:Math.max(0,Math.min(1,AudioBars.energy))
    property vector4d bands: {
        const b=AudioBars.levels
        if(AudioBars.silent||!b.length)return Qt.vector4d(0,0,0,0)
        let values=[0,0,0,0]
        for(let i=0;i<b.length;i++){
            const j=Math.min(3,Math.floor(i*4/b.length))
            values[j]=Math.max(values[j],Math.min(1,Math.max(0,b[i])))
        }
        return Qt.vector4d(values[0],values[1],values[2],values[3])
    }
    property vector2d dimensions:Qt.vector2d(width,height)
    fragmentShader:Qt.resolvedUrl("beats.frag.qsb")
    visible:status!==ShaderEffect.Error&&GraphicsInfo.api!==GraphicsInfo.Software&&!Perf.visualizerFrozen
    onStatusChanged:if(status===ShaderEffect.Error)console.warn(log)
}
