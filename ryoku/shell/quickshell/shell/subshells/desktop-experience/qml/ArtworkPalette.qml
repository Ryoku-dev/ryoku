pragma ComponentBehavior: Bound
import QtQuick
import Quickshell

Item {
    id:root
    property string artwork:""
    property var inlineColors:[]
    readonly property var colors:artwork.startsWith("data:")?inlineColors:quant.colors
    width:1;height:1
    ColorQuantizer {
        id:quant
        source:root.artwork.startsWith("file:")?root.artwork:""
        depth:3;rescaleSize:48
    }
    Canvas {
        id:sample
        width:48;height:48;scale:.001;opacity:.01
        property string loaded:""
        function readArt(){
            if(loaded)unloadImage(loaded)
            loaded=root.artwork.startsWith("data:")&&root.artwork.length<16000000?root.artwork:""
            root.inlineColors=[]
            if(loaded){loadImage(loaded);requestPaint()}
        }
        Component.onCompleted:readArt()
        Connections{target:root;function onArtworkChanged(){sample.readArt()}}
        onImageLoaded:requestPaint()
        onPaint:{
            if(!loaded||!isImageLoaded(loaded))return
            const c=getContext("2d")
            c.reset();c.drawImage(loaded,0,0,width,height)
            const pixels=c.getImageData(0,0,width,height).data,bins={}
            for(let i=0;i<pixels.length;i+=4){
                if(pixels[i+3]<128)continue
                const r=pixels[i],g=pixels[i+1],b=pixels[i+2],key=(r>>5)*64+(g>>5)*8+(b>>5)
                let e=bins[key]
                if(!e)e=bins[key]=[0,0,0,0]
                e[0]++;e[1]+=r;e[2]+=g;e[3]+=b
            }
            root.inlineColors=Object.values(bins).sort((a,b)=>b[0]-a[0]).slice(0,10).map(e=>Qt.rgba(e[1]/e[0]/255,e[2]/e[0]/255,e[3]/e[0]/255,1))
            c.clearRect(0,0,width,height)
        }
    }
}
