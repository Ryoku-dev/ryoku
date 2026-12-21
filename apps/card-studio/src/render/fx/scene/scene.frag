// ryoku/hub/quickshell/shaders/scene.frag (sha256 f1f432b9342d) at desktop 1f47947a0, SceneLens's
// pass, in GLSL ES 3.00: its uniform block as plain uniforms of the same names (src/render/fx/pass.ts
// sets them). tex() reads a texture from its top left, as the scene graph's start there.
precision highp float;
in vec2 qt_TexCoord0;
out vec4 fragColor;
uniform float qt_Opacity;
uniform vec4 params;
uniform vec4 motion;
uniform vec4 spot;
uniform vec4 light;
uniform sampler2D source;
vec4 tex(sampler2D s, vec2 c) { return texture(s, vec2(c.x, 1.0 - c.y)); }
float grey(vec3 rgb) { return dot(rgb,vec3(.299,.587,.114)); }
float jitter(vec2 pos) {
    vec3 c=fract(pos.xyx*vec3(.1031,.1030,.0973));
    c+=dot(c,c.yzx+33.33);
    return fract((c.x+c.y)*c.z);
}
float stroke(float gap){return 1.-smoothstep(.045,.095,abs(gap));}
// Stroke-built . : / + * # @ glyphs, with stable cells under pointer motion.
float glyph(vec2 p,float y){
    if(y<.072)return 0.;
    if(y<.19)return 1.-smoothstep(.07,.13,length(p-vec2(0,.24)));
    if(y<.29)return 1.-smoothstep(.07,.13,length(vec2(p.x,abs(p.y)-.19)));
    float diag=stroke(p.x+p.y*.72);
    if(y<.39)return diag;
    float crossbar=max(stroke(p.x),stroke(p.y));
    if(y<.51)return crossbar;
    if(y<.62)return max(crossbar,max(diag,stroke(p.x-p.y*.72)));
    float grid=max(stroke(abs(p.x)-.14),stroke(abs(p.y)-.13));
    if(y<.78)return grid;
    return max(grid,max(crossbar,stroke(length(p)-.32)));
}

// Phase, density and slope stay cyclic, even for a hand-scrubbed loop.
float weather(vec2 pos,float phase,float lane,float lengthY,float slope){
    vec2 cell=vec2(pos.x+pos.y*slope,pos.y)*vec2(lane,4.);
    float seed=jitter(vec2(floor(cell.x),lane));
    // A lane repeats every two rows. Advance by whole pairs each loop.
    cell.y+=seed*1.7-phase*2.*floor(seed*4.);
    float chance=jitter(vec2(floor(cell.x),mod(floor(cell.y),2.)));
    vec2 r=fract(cell)-vec2(.12+.76*chance,.5);
    return step(.52,seed)*exp(-r.x*r.x*1700.-r.y*r.y/lengthY)*(.28+chance*.72);
}
vec3 cinema(vec3 col, vec2 uv, vec2 aim, float phase) {
    float type=light.x;
    float lum=grey(col);
    vec2 lens=uv-vec2(.49,.44);
    float edge=smoothstep(.24,.66,length(lens*vec2(1.,1.07)));
    float energy=light.y;
    float loop=phase/6.2831853;
    vec3 gold=vec3(1.,.67,.29);
    if (type==1.) {
        // Split the print into warm highlights, inky shadows and reserved crimson.
        float cool=smoothstep(.01,.28,max(col.b,col.g)-col.r);
        float red=smoothstep(.27,.53,col.r-col.g)*(1.-smoothstep(.36,.54,col.g));
        float key=1.-smoothstep(.13,.47,length(lens*vec2(1.,.83)));
        vec3 ink=vec3(.016,.024,.055);
        vec3 sepia=mix(vec3(.38,.17,.105),vec3(1.,.875,.60),smoothstep(.48,.88,lum));
        vec3 film=mix(ink,sepia,pow(smoothstep(.0,1.,lum),.56));
        film=mix(film,mix(ink,vec3(.21,.32,.35),lum),cool);
        film=mix(film,col*(1.-.26*cool),key*.74*(1.-cool));
        film=mix(film,col*vec3(.99,.67,.56),red);
        if(light.w<.5)col=mix(film,ink,.81*edge+(.105-.07*key));
        float path=uv.x+uv.y*.57-.46-.28*sin(phase+.4)-aim.x*.23-aim.y*.12;
        float pass=exp(-path*path*21.);
        col*=1.+.16*energy*pass;
        col+=energy*gold*(.06*pass+.23*exp(-12.*length(uv-vec2(.037,.395+.063*sin(phase)))));
        float slope=.175+.08*light.z;
        float rain=weather(uv,loop,72.,.011,slope)+weather(uv,loop,34.,.018,slope+.035)*.62;
        col+=mix(vec3(.51,.65,.74),gold,pass)*rain*energy*(.16+.42*edge);
        float street=smoothstep(.68,.95,uv.y);
        float band=cos(uv.y*390.+sin(uv.x*42.+phase)*3.+phase*2.);
        col+=energy*street*(.035+.015*band)*gold*exp(-100.*pow(abs(uv.x-.115-.12*uv.y),2.));
    }else if (type==2.){
        float water=smoothstep(.22,.48,uv.y)*smoothstep(.15,.42,abs(uv.x-.5)+smoothstep(.77,.87,uv.y));
        float wave=sin(uv.y*66.+sin(uv.x*14.+phase)*2.5-phase*3.+aim.y*5.);
        if(light.w<.5)col*=mix(vec3(1.,.984,.935),vec3(.49,.60,.74),water*(.62+edge*.36));
        col+=water*energy*lum*vec3(.17,.2,.24)*wave;
        col+=water*energy*vec3(.78,.056,.03)*pow(max(0.,wave),7.)*exp(-16.*abs(uv.x-.14-.04*sin(phase)-aim.x*.05));
    }else if(type==3.){
        if(light.w<.5)col=mix(col,vec3(.067,.017,.03),.59*edge);
        float sweep=exp(-12.*pow(abs(.39+.13*sin(phase)+aim.x*.1-uv.x-.3*uv.y),2.));
        col+=gold*energy*(.075*sweep+weather(uv,-loop,26.,.0007,-.18)*.93);
    }else if(type==4.){
        float row=fract(uv.y-loop+.084*aim.y);
        float flash=pow(max(0.,cos(phase-.65)),27.);
        if(light.w<.5)col=mix(col,vec3(.01,.013,.052),.64*edge);
        col*=1.+energy*(.047*sin(uv.y*1560.)+.17*flash);
        col+=vec3(.55,.74,.92)*energy*.15*exp(-1200.*(row-.5)*(row-.5));
    }
    return col;
}
void main(){
    vec2 uv=qt_TexCoord0;
    vec2 pos=uv*vec2(630.,880.);
    float finish=params.x,mode=params.y,weight=params.z;
    vec2 tilt=motion.xy;
    float t=motion.z*1.04719755;
    vec2 size=vec2(floor(3.+params.w*10.));
    if(mode==1.)size*=vec2(1.,1.34);
    vec2 block=pos/size;
    vec2 p=fract(block)-.5;
    vec2 at=uv;
    if(mode>0.&&mode<5.&&light.w<.5)at=(floor(block)+.5)*size/vec2(630.,880.);
    vec3 rgb=tex(source,at).rgb;
    float l=grey(rgb);
    vec3 dark=vec3(.027,.028,.06);
    if(mode==1.){
        vec2 q=(uv-.5-tilt*.5)*vec2(1.,1.4);
        float scan=1.-smoothstep(.06,.26,length(q));
        float trace=scan*(.65+.35*sin(t*3.+length(q)*55.));
        if(light.w>.5){
            // The printed glyphs are already sharp. Relight their ink in place.
            rgb+=trace*vec3(.19,.69,.56)*smoothstep(.05,.48,l)*(1.-rgb);
        }else{
            l=clamp(l+.15*trace,0.,1.);
            float a=glyph(p,l)*step(abs(p.x),.413)*step(abs(p.y),.408);
            vec3 neon=mix(vec3(.15,.92,.82),vec3(1.,.82,.47),smoothstep(.28,.7,l));
            rgb=mix(dark+rgb*.10,neon*.56+rgb*.64,a);
        }
    }else if(mode==2.){
        rgb=floor(rgb*8.+.5)/8.;
    }else if(mode==3.){
        vec2 bits=mod(floor(block),2.);
        float threshold=(2.*abs(bits.x-bits.y)+bits.y+.5)*.25;
        rgb=mix(dark,vec3(1.,.89,.66),step(threshold,l));
    }else if(mode==4.){
        float dotMask=smoothstep(.0,.12,length(p)-.62*sqrt(1.-l));
        rgb=mix(dark,vec3(.996,.91,.73),dotMask);
    }else if(mode==5.){
        rgb=mix(vec3(.025,.04,.14),vec3(1.,.19,.12),smoothstep(.05,.6,l));
        rgb=mix(rgb,vec3(1.,.93,.65),smoothstep(.58,.98,l));
    }
    if(light.x>0.)rgb=cinema(rgb,uv,tilt,t);
    if(finish>0.){
        if(spot.x==1.)weight*=smoothstep(.34,.48,max(abs(uv.x-.5),abs(uv.y-.5)));
        if(spot.x==2.)weight*=1.-smoothstep(.26,.75,l);
        if(spot.x==3.)weight*=1.-smoothstep(.68*spot.w,spot.w,length((uv-spot.yz)*vec2(1.,1.397)));
        vec2 d=uv-.5;
        vec2 beam=.26*tilt+.28*vec2(sin(t),cos(t));
        float path=uv.x*.85+uv.y*.48+dot(beam,vec2(-1.1,.6));
        float spark=exp(-95.*pow(abs(path-.62),2.));
        float phase=path*15.;
        float fresnel=smoothstep(.18,.71,length(d));
        if(finish==2.){
            vec2 q=uv*vec2(21.,30.);
            float f=jitter(floor(q)+step(1.,fract(q).x+fract(q).y)*.31);
            spark*=.45+f;
            phase+=f*5.;
        }
        if(finish==3.){
            vec2 h=vec2(.0014,.0012);
            vec2 grad=vec2(grey(tex(source,at+h.xy).rgb)-grey(tex(source,at-h.xy).rgb),
                            grey(tex(source,at+h*vec2(1.,-1.)).rgb)-grey(tex(source,at-h*vec2(1.,-1.)).rgb));
            rgb+=dot(grad,normalize(vec2(1.,.3)+beam))*weight*.9;
            spark*=min(1.,.1+length(grad)*5.);
        }
        if(finish==4.){
            phase+=sin(d.x*22.+d.y*6.)*1.85;
            spark=.34+.32*sin(phase*.8);
        }
        if(finish==5.||finish==7.){
            phase=length(d-beam)*44.+.6*sin(atan(d.y,d.x+.0001)*18.);
            spark=.52+.47*cos(phase*.4);
        }
        vec3 hue=.55+.45*cos(phase+vec3(.1,2.2,4.2));
        if(finish==2.||finish==3.)hue=mix(hue,vec3(1.,.69,.24),.8);
        if(finish==6.)hue=vec3(.84,.94,1.);
        if(finish==7.)hue*=.64+.36*sin(pos.y*2.1+phase);
        vec3 shine=hue*(.09+.25*fresnel+.41*spark)+vec3(.18*spark);
        rgb+=(1.-rgb)*shine*weight*motion.w*(.28+min(.75,l*1.8));
    }
    fragColor=vec4(rgb,1.)*qt_Opacity;
}
