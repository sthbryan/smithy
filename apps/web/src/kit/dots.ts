// What moves in dots: the light behind the home, the fire beside a coding chat, the light beside a bot's, and
// both on the first screen.
// Two passes on the graphics card. The first paints one pixel for each dot, on a sheet as small as the
// dots are many: there the noise is worked out and the sparks fall. The second prints that sheet, each
// pixel as a dot whose size is its strength, over the soft light it throws. So a screen of dots costs
// what a stamp would, and the script only says what time it is.
import { isDark } from "../features/chat/homepaint";
import { beat } from "./beat";

export type Loop = { stop: () => void };
/** Heat is what a chat's fire or light answers to; whoever draws reads it again on each beat. */
export type Heat = {
  left: number[][]; // four colours for each side
  right: number[][];
  level: number; // 0 out, about 0.4 at rest, 1 at work
  steps: number; // a step more is a blow of the hammer
  who?: string; // whose it is: somebody else sends a wave of their own
  from?: number; // where the light comes from, 0 to 1 across the top
  covered?: () => boolean; // something stands over all of it: it is not drawn
};

const S = 256;
// One sheet of soft noise that repeats, made once.
let sheet: Uint8Array | undefined;
const noise = () => {
  if (sheet) return sheet;
  const out = new Uint8Array(S * S),
    g = Float32Array.from({ length: 64 * 64 }, () => Math.random()),
    ease = (t: number) => t * t * (3 - 2 * t);
  for (let y = 0; y < S; y++)
    for (let x = 0; x < S; x++) {
      let v = 0;
      for (const [p, k] of [
        [8, 0.6],
        [16, 0.3],
        [32, 0.1],
      ]) {
        const X = (x / S) * p,
          Y = (y / S) * p,
          i = Math.floor(X),
          j = Math.floor(Y),
          f = ease(X - i),
          h = ease(Y - j),
          at = (a: number, b: number) => g[(b % p) * 64 + (a % p)];
        v +=
          k * ((at(i, j) * (1 - f) + at(i + 1, j) * f) * (1 - h) + (at(i, j + 1) * (1 - f) + at(i + 1, j + 1) * f) * h);
      }
      out[y * S + x] = v * 255;
    }
  return (sheet = out);
};

const VS = "attribute vec2 p;void main(){gl_Position=vec4(p,0.,1.);}";
// G: the sheet's size in dots. C: half the width of the conversation, in dots. V: the level. K: what is
// left of the last blow. P: seconds since it. O: how far the light has come in.
const HEAD = `precision highp float;uniform vec2 G;uniform float T,C,V,K,P,O,F,A;uniform vec3 L[4],R[4];uniform sampler2D N;
float n(vec2 p){return texture2D(N,p/256.).r;}
vec3 ramp(vec3 a,vec3 b,vec3 c,vec3 d,float f){f=clamp(f,0.,1.)*3.;return f<1.?mix(a,b,f):f<2.?mix(b,c,f-1.):mix(c,d,f-2.);}
`;
// The light behind the home: four lamps in the colours of who you write to, that drift and breathe. A dot
// is there or not by a fixed grid of thresholds, as in the paintings, and comes and goes softly.
const LAMPS = `vec3 lamp(float i){float a=T*.11+i*1.9;vec2 m=vec2(sin(a),cos(a*.83+i))*.055;return i<.5?vec3(vec2(0.,.5)+m,.62):i<1.5?vec3(vec2(1.,.98)+m,.66):i<2.5?vec3(vec2(.1,1.06)+m,.6):vec3(vec2(1.,.3)+m,.5);}
`;
const GLOW =
  HEAD +
  LAMPS +
  `float b2(vec2 a){a=floor(a);return fract(a.x*.5+a.y*a.y*.75);}
void main(){vec2 c=vec2(gl_FragCoord.x-.5,G.y-gl_FragCoord.y-.5),q=c/G;float s=0.,by=b2(c*.25)*.0625+b2(c*.5)*.25+b2(c);vec3 k=vec3(0.);
for(int j=0;j<4;j++){vec3 p=lamp(float(j));float d=length((q-p.xy)*vec2(min(G.x/G.y,1.7),1.))/p.z,e=max(0.,1.-d);e*=e*(1.+.16*sin(T*.4+float(j)*2.1));s+=e;k+=e*(j==0?L[0]:j==1?L[1]:j==2?L[2]:L[3]);}
s*=mix(1.,.6,A)*(.86+.4*(n(c*.55+vec2(T*1.1,T*-.7))-.35));
gl_FragColor=vec4(k/max(s,.001),smoothstep(.012,.075,s*.52*O-fract(by)));}`;
// The forge: the heat of a bed of coals, in soft folds that rise and lean as the light's curtains hang. It has
// no tongues and no edge: it thins out as it rises, pale at the coals and deep above. A blow of the hammer
// lights the coals and sends one wave up through it.
const FORGE = `vec4 forge(vec2 c,vec3 L[4],vec3 R[4],float V){float all=step(C,0.),side=step(G.x*.5,c.x),dx=mix(c.x,G.x-1.-c.x,side),room=max(8.,G.x*.5-C),u=dx/room,y=c.y,o=side*(1.-all)*97.;
float env=mix(smoothstep(1.08,.1,u),mix(1.,.34,smoothstep(0.,.95,u)),all);if(A>.5)env=.8;
if(env<=0.)return vec4(0.);
float H=G.y*mix(.13+.42*V+.05*K,.05+.1*V,A)*(.35+.65*env),h=y/H,a=0.,t=0.;
if(h>1.5)return vec4(0.);
for(int j=0;j<3;j++){float i=float(j),s=T*(.75+.25*i)+i*9.,x=c.x+o+i*71.;
float wave=n(vec2(x*.8,s*2.6+i*40.)),fold=x+(wave-.5)*80.*(.3+h)+(n(vec2(x*1.1,y*.5-s*7.))-.5)*30.*h;
float ray=smoothstep(.26,.74,n(vec2(fold*1.9,y*.22-s*8.))*.62+n(vec2(fold*5.2,y*.4-s*15.))*.38);
float reach=(.62+.6*smoothstep(.26,.74,n(vec2(x*1.1,s*3.4+7.))))*(1.-.13*i),v=h/reach,b=pow(max(0.,1.-v),1.6)*(.3+.85*ray);
a+=b;t+=b*(.8*exp(-h*3.4)+.42*(1.-v)+(ray-.5)*.22-.05*i);}
t/=max(a,.001);
float bed=exp(-y/(1.6+2.*V))*env,coal=smoothstep(.3,.75,n(vec2(c.x*6.+o,y*8.)))*(.6+.4*sin(T*1.1+n(vec2(c.x*4.,y*4.))*20.));
float wv=exp(-pow((h-P*1.15)*4.2,2.))*K;
a=(1.-exp(-a*(.62+.6*V)))*mix(env,1.,.25)*smoothstep(0.,.3,env)*(1.+.9*wv)+bed*coal*(.55+.6*K);
t+=wv*.3+bed*coal*.35;
vec3 k=mix(ramp(L[0],L[1],L[2],L[3],t),ramp(R[0],R[1],R[2],R[3],t),mix(side,smoothstep(.3,.7,c.x/G.x),all));
return vec4(k,clamp(a,0.,1.)*O);}
`;
const FIRE = HEAD + FORGE + `void main(){gl_FragColor=forge(gl_FragCoord.xy-.5,L,R,V);}`;
// The light: curtains that hang from above and leave an arch for the conversation. Each has its folds, its
// rays and its own depth, and is brightest along its hem. What comes in, and what each step sends, falls
// from where the bot stands in the row, as shafts.
// A phone has no room beside the words: its light runs down the two margins and only touches the top bar.
const AURORA = `vec4 aurora(vec2 c,vec3 L[4],float V){float side=step(G.x*.5,c.x),dx=mix(c.x,G.x-1.-c.x,side),room=max(8.,G.x*.5-C),u=dx/room,y=c.y/G.y;
float rim=smoothstep(4.5,2.5,dx),edge=A>.5?mix(.5,1.,rim):smoothstep(1.2,.12,u),deep=A>.5?mix(.08,.3+.4*V,rim):mix(.16,.5+.42*V,edge),a=0.,hem=0.;vec3 k=vec3(0.);
for(int j=0;j<3;j++){float i=float(j),s=T*(.8+.3*i)+i*9.,x=c.x+i*71.;
float wave=n(vec2(x*.8,s*3.1+i*40.)),fold=x+(wave-.5)*90.+(n(vec2(x*1.2,c.y*.3+s*4.))-.5)*22.;
float ray=smoothstep(.3,.72,n(vec2(fold*2.4,s*5.+c.y*.06))*.55+n(vec2(fold*6.8,s*11.))*.45);
float hang=smoothstep(.28,.74,n(vec2(x*1.5,s*2.6+7.))),d=deep*(.34+.82*hang)*(1.-.14*i),v=y/max(d,.01);
float b=(.08+.92*ray)*(.18+.82*smoothstep(.3,.68,wave))*smoothstep(1.12,.62+.2*ray,v)*(.2+.8*v*v)*(.75+.6*V);
a+=b;hem+=b*smoothstep(.55,.95,v);k+=b*ramp(L[0],L[1],L[2],L[3],fract(.06+i*.33+.45*u+.3*v));}
k/=max(a,.001);
vec2 d=c-vec2(F*G.x,-G.y*.1);float D=length(d),t=atan(d.x,d.y),front=O*1.3*length(G),beam=smoothstep(.34,.72,n(vec2(t*58.,T*1.5))*.6+n(vec2(t*150.,T*2.))*.4);
float come=exp(-pow(max(0.,front-D)/26.,1.3))*smoothstep(front+1.,front-16.,D)*(1.-O)*(.12+1.1*beam),blow=K*exp(-pow((D-P*G.x*.6)/15.,2.))*(.3+beam);
a=a*edge*edge*smoothstep(front,front-34.,D)*(1.+1.5*blow)+(come*.75+blow*.2)*mix(.22,1.,edge);
k=mix(k,L[3],clamp(come+blow*.4+hem*.25,0.,.8));
if(A>.5)a*=max(rim,.3*smoothstep(13.,8.,c.y));
return vec4(k,a);}
`;
const LIGHT = HEAD + AURORA + `void main(){gl_FragColor=aurora(vec2(gl_FragCoord.x-.5,G.y-gl_FragCoord.y-.5),L,V);}`;
// Where the two meet, on the first screen: the light above, the forge below, and Q, the card with the words,
// clear of both. B are the two things that can call them, a button each, and J how much each one does: then the
// light comes down to it, or the heat comes up, in rays that run to its ends, and it is lit from beneath.
const MEET =
  HEAD +
  AURORA +
  FORGE +
  `uniform vec4 Q,B[2];uniform vec2 J,H;
vec4 call(vec2 c,vec4 b,float up,float j,vec3 L[4]){vec2 q=c-b.xy,o=q-clamp(q,-b.zw,b.zw);float D=length(o),w=sign(q.x),t=atan(o.y*up,abs(o.x)+.001);
float ray=smoothstep(.36,.7,n(vec2(t*110.+w*40.,T*2.+up*30.))*.6+n(vec2(t*260.+w*9.,T*3.))*.4),run=.3+.7*smoothstep(.3,.7,n(vec2(t*40.+w*17.,D*2.2+T*70.)));
float a=ray*run*smoothstep(-.3,.05,t)*smoothstep(1.15,.55,t)*exp(-D/(G.x*.11))*smoothstep(0.,7.,abs(o.x));
float lens=length(vec2(max(abs(q.x)-b.z+b.w,0.)/3.4,q.y))-b.w,halo=exp(-max(lens,0.)/(q.y>0.?1.1:1.9))*step(.01,D)*(.25+.75*smoothstep(.25,.75,n(vec2(q.x*4.+T*12.*w,q.y*7.-T*16.*up))));
return vec4(ramp(L[0],L[1],L[2],L[3],clamp(.25+.75*exp(-D/14.)+.3*(ray-.5),0.,1.)),clamp(a+halo*.8,0.,1.)*j);}
vec4 over(vec4 a,vec4 b){float s=a.a+b.a;return vec4((a.rgb*a.a+b.rgb*b.a)/max(s,.001),1.-(1.-a.a)*(1.-b.a));}
void main(){vec2 c=gl_FragCoord.xy-.5,o=abs(c-Q.xy)-Q.zw;float clear=smoothstep(-6.,26.,length(max(o,0.))+min(max(o.x,o.y),0.));
vec4 a=aurora(vec2(c.x,G.y-1.-c.y),L,H.x),f=forge(c,R,R,H.y);a.a=clamp(a.a,0.,1.)*clear;f.a*=clear;
gl_FragColor=over(over(a,f),over(call(c,B[0],1.,J.x,L),call(c,B[1],-1.,J.y,R)));}`;
const MEET_PRINT = `precision highp float;uniform vec2 G,Z,J,H;uniform float D,E,O,W;uniform vec4 B[2];uniform vec3 L[4],R[4];uniform sampler2D X;
float h(vec2 p){return fract(sin(dot(p,vec2(12.9898,78.233)))*43758.5453);}
float under(vec2 p,vec4 b){vec2 q=p-b.xy*E,o=vec2(max(abs(q.x)-(b.z-b.w)*E,0.)/150.,q.y/(b.w*E+(q.y>0.?18.:34.)));return exp(-dot(o,o)*2.);}
void main(){vec2 p=gl_FragCoord.xy/D,c=floor(p/E);vec4 f=texture2D(X,(c+.5)/G);
float r=E*.49*sqrt(clamp(f.a,0.,1.)),a=(1.-smoothstep(r-.45/D-.12,r+.45/D+.12,length(p-(c+.5)*E)))*step(.012,f.a)*W;
float x=abs(p.x/Z.x-.5)*2.,u=1.-p.y/Z.y,l=exp(-pow(u/(.2+.3*H.x),2.)*1.9)*(.05+.14*H.x)*(.35+.65*x),e=exp(-pow(p.y/(Z.y*(.12+.2*H.y)),2.)*2.)*(.1+.16*H.y);
float j=under(p,B[0])*J.x*.42,m=under(p,B[1])*J.y*.42,g=(l+e)*O+j+m;
vec3 k=(mix(L[1],L[2],x)*l*O+R[2]*e*O+L[2]*j+R[2]*m)/max(g,.001);
g=min(g*W+(h(gl_FragCoord.xy)-.5)/200.*step(.004,g),1.);g=max(g,0.);
gl_FragColor=vec4(f.rgb*a+k*g*(1.-a),a+g*(1.-a));}`;
// The print. The soft light under the dots comes from below for a fire and from above for a light.
const PRINT = `precision highp float;uniform vec2 G,Z;uniform float D,E,C,V,K,M,W,F,O,T,Y,U,A;uniform vec3 L[4],R[4];uniform sampler2D X;
${LAMPS}float h(vec2 p){return fract(sin(dot(p,vec2(12.9898,78.233)))*43758.5453);}
void main(){vec2 px=gl_FragCoord.xy/D,q=M<.5||M>1.5?vec2(px.x,G.y*E-Z.y+px.y):px,c=floor(q/E);vec4 f=texture2D(X,(c+.5)/G);
float r=M<.5?E*.35:E*.49*sqrt(clamp(f.a,0.,1.)),d=length(q-(c+.5)*E),a=(1.-smoothstep(r-.45/D-.12,r+.45/D+.12,d))*(M<.5?f.a:step(.012,f.a))*W;
vec3 k=f.rgb;float g=0.;vec3 gk=vec3(0.);
if(M<.5){for(int j=0;j<4;j++){vec3 p=lamp(float(j));float d=length((vec2(px.x,Z.y-px.y)-p.xy*Z)/max(Z.x,Z.y))/(p.z*.62),e=max(0.,1.-d);e*=e*U;gk+=e*(j==0?L[0]:j==1?L[1]:j==2?L[2]:L[3]);g+=e;}gk/=max(g,.001);g*=O;}
else{float side=step(Z.x*.5,px.x),dx=mix(px.x,Z.x-px.x,side),room=max(30.,Z.x*.5-C*E),y=M>1.5?Z.y-px.y:px.y;vec3 hot=mix(L[1],R[1],side);
if(M<1.5){float w=length(vec2((dx-room*.3)/(room*1.05),y/(Z.y*mix(.2+.3*V,.12,A)))),fl=length(vec2((dx-room*.2)/(Z.x*.5),y/(Z.y*.045)));g=(exp(-w*w*2.2)*(.13+.2*V+.12*K)+exp(-fl*fl*2.4)*(.1+.16*V+.1*K))*Y;gk=hot;}
else{float w=length(vec2(dx/(room*1.1),(y-Z.y*.1*(1.-A))/(Z.y*mix(.32+.3*V,.16,A))));g=exp(-w*w*1.9)*(.1+.15*V+.07*K)*O;gk=mix(hot,mix(L[2],R[2],side),clamp(y/Z.y*1.4,0.,1.));}
g*=W;}g+=(h(gl_FragCoord.xy)-.5)/200.*step(.004,g);
gl_FragColor=vec4(k*a+gk*max(g,0.)*(1.-a),a+max(g,0.)*(1.-a));}`;
// An image, already printed in dots: a fire that is not in it lights it, slowly and unevenly, and its own
// flames flicker. It appears out of the dark in patches.
const IMAGE = `precision highp float;uniform vec2 Z;uniform float D,T,O;uniform sampler2D X,N;float n(vec2 p){return texture2D(N,p/256.).r;}
void main(){vec2 px=gl_FragCoord.xy/D;px.y=Z.y-px.y;vec4 f=texture2D(X,px/Z);if(f.a<=0.){gl_FragColor=vec4(0.);return;}
float away=length((px/Z-vec2(.5,.44))/vec2(.5,.74)),m=away<.74?.45*smoothstep(.46,.74,away):mix(.45,1.,clamp((away-.74)/.38,0.,1.));
if(m<=0.){gl_FragColor=vec4(0.);return;}
float l=.62+.76*n(px*.085+vec2(T*2.1,T*3.3)),hot=smoothstep(.3,.75,(f.r-f.b)/f.a)*smoothstep(.45,.85,f.r/f.a);
l*=mix(1.,.72+.62*n(px*.5+vec2(T*9.,T*46.)),hot);
l*=smoothstep(0.,.3,O*1.35-n(px*.4)*.75-.15*length(px/Z-.5));
f*=l*m;gl_FragColor=f/max(1.,f.a);}`;
const PV =
    "attribute vec4 q;attribute vec4 k;uniform vec2 G;varying vec4 v;void main(){gl_Position=vec4(q.xy/G*2.-1.,0.,1.);gl_PointSize=q.z;v=vec4(k.rgb,q.w);}",
  PF =
    "precision mediump float;varying vec4 v;void main(){float d=length(gl_PointCoord-.5)*2.;gl_FragColor=vec4(v.rgb,v.a*(1.-smoothstep(.35,1.,d)));}";

export const near = (a: number[], b: number[], k: number) => a.map((x, i) => x + (b[i] - x) * k);
/** flat is four colours as the card takes them: a face may have three, and a missing one would turn the light black. */
export const flat = (l: number[][]) => [0, 1, 2, 3].flatMap((i) => (l[i % l.length] ?? [0, 0, 0]).map((x) => x / 255));
const rnd = (a: number, b: number) => a + Math.random() * (b - a);
const lum = (c: number[]) => (c[0] * 0.3 + c[1] * 0.59 + c[2] * 0.11) / 255;
// A flame is dark at its tips and pale at its heart. On paper the heart stays strong, or it would not show.
const flame = (l: number[][], dark: boolean) => {
  const s = [...l].sort((a, b) => lum(a) - lum(b));
  return dark ? s : s.map((c) => (lum(c) > 0.72 ? c.map((x, i) => x * [0.98, 0.76, 0.42][i]) : c));
};
// The light keeps the face's colours; on paper they are pressed a little deeper.
export const wash = (l: number[][], dark: boolean) =>
  dark
    ? l
    : l.map((c) => {
        const m = lum(c) * 255,
          k = Math.min(1, 150 / m);
        return c.map((x) => Math.min(255, Math.max(0, (m + (x - m) * 1.5) * k)));
      });

type Kind = "glow" | "fire" | "light";
type Bit = {
  x: number;
  y: number;
  vx: number;
  vy: number;
  life: number;
  age: number;
  z: number;
  side: number;
  g: number;
  s: number;
};
const SHADER = { glow: GLOW, fire: FIRE, light: LIGHT };

const off: Loop = { stop() {} };

// card is what every drawing here shares: the graphics card, its programs, and the sheet of noise.
export function card(cv: HTMLCanvasElement) {
  const gl = cv.getContext("webgl", { alpha: true, antialias: false, depth: false, powerPreference: "low-power" });
  if (!gl) return;
  const prog = (v: string, f: string) => {
    const p = gl.createProgram()!;
    for (const [k, s] of [
      [gl.VERTEX_SHADER, v],
      [gl.FRAGMENT_SHADER, f],
    ] as const) {
      const x = gl.createShader(k)!;
      gl.shaderSource(x, s);
      gl.compileShader(x);
      if (!gl.getShaderParameter(x, gl.COMPILE_STATUS) && !gl.isContextLost()) console.error(gl.getShaderInfoLog(x));
      gl.attachShader(p, x);
    }
    gl.linkProgram(p);
    const at = new Map<string, WebGLUniformLocation | null>();
    return { p, u: (k: string) => (at.has(k) || at.set(k, gl.getUniformLocation(p, k)), at.get(k)!) };
  };
  const tex = (filter: number, wrap: number) => {
    const t = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, t);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, filter);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, filter);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, wrap);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, wrap);
    return t;
  };
  const quad = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, quad);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
  const grain = tex(gl.LINEAR, gl.REPEAT);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.LUMINANCE, S, S, 0, gl.LUMINANCE, gl.UNSIGNED_BYTE, noise());
  /** all paints every pixel of what is bound with p, the program in use. */
  const all = (p: WebGLProgram) => {
    gl.bindBuffer(gl.ARRAY_BUFFER, quad);
    const a = gl.getAttribLocation(p, "p");
    gl.enableVertexAttribArray(a);
    gl.vertexAttribPointer(a, 2, gl.FLOAT, false, 0, 0);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  };
  /** points draws each spark of pos, eight numbers each: where, how big, how strong, and its colour. */
  const points = (p: ReturnType<typeof prog>, buf: WebGLBuffer | null, gw: number, gh: number, pos: number[]) => {
    gl.enable(gl.BLEND);
    gl.blendFuncSeparate(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
    gl.useProgram(p.p);
    gl.uniform2f(p.u("G"), gw, gh);
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(pos), gl.DYNAMIC_DRAW);
    for (const [n, o] of [
      ["q", 0],
      ["k", 16],
    ] as const) {
      const a = gl.getAttribLocation(p.p, n);
      gl.enableVertexAttribArray(a);
      gl.vertexAttribPointer(a, 4, gl.FLOAT, false, 32, o);
    }
    gl.drawArrays(gl.POINTS, 0, pos.length / 8);
    gl.disable(gl.BLEND);
  };
  return { gl, prog, tex, grain, all, points };
}
// size gives cv the size of what holds it, at most two pixels for each of the page's; false when it had it.
export function size(cv: HTMLCanvasElement) {
  const { clientWidth: w, clientHeight: h } = cv.parentElement!,
    D = Math.min(2, devicePixelRatio || 1);
  if (cv.width === Math.round(w * D) && cv.height === Math.round(h * D)) return;
  cv.style.width = w + "px";
  cv.style.height = h + "px";
  cv.width = Math.round(w * D);
  cv.height = Math.round(h * D);
  return { w, h, D };
}
// play draws on each beat until it is stopped; what is still is drawn once, at an hour when its shape is good.
export function play(
  cv: HTMLCanvasElement,
  gl: WebGLRenderingContext,
  still: boolean,
  fit: () => boolean,
  draw: (t: number, dt: number) => void,
  fast: () => boolean,
  covered?: () => boolean,
): Loop {
  let last = 0,
    now = still ? 40 : Math.random() * 60;
  fit();
  draw(now, 0);
  const o = new ResizeObserver(() => fit() && draw(now, 0));
  o.observe(cv.parentElement!);
  const rest = still
    ? () => {}
    : beat((t) => {
        const dt = last ? Math.min(0.12, (t - last) / 1000) : 0;
        last = t;
        if (!covered?.()) draw((now += dt), dt);
      }, fast);
  return {
    stop: () => {
      rest();
      o.disconnect();
      gl.getExtension("WEBGL_lose_context")?.loseContext();
    },
  };
}

function run(cv: HTMLCanvasElement, still: boolean, kind: Kind, heat: Heat, all = false): Loop {
  const c = card(cv);
  if (!c) return off;
  const { gl, prog, tex, grain, all: paint } = c,
    dark = isDark(),
    E = kind === "glow" ? 3 : 4,
    mode = kind === "glow" ? 0 : kind === "fire" ? 1 : 2,
    field = prog(VS, SHADER[kind]),
    print = prog(VS, PRINT),
    bits = kind !== "glow" && !still ? prog(PV, PF) : undefined,
    buf = gl.createBuffer(),
    page = tex(gl.NEAREST, gl.CLAMP_TO_EDGE),
    fb = gl.createFramebuffer();

  let w = 0,
    h = 0,
    D = 1,
    gw = 0,
    gh = 0,
    clear = 0,
    narrow = false;
  // The window can be dragged to any size: the same card draws on, only the sheets change.
  const fit = () => {
    const z = size(cv);
    if (!z) return false;
    ({ w, h, D } = z);
    gw = Math.max(1, Math.ceil(w / E));
    gh = Math.max(1, Math.ceil(h / E));
    // The conversation is 752 wide; a window with no room beside it keeps the light over it, low.
    narrow = !all && w < 900;
    clear = all || narrow ? 0 : 392 / E;
    gl.bindTexture(gl.TEXTURE_2D, page);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gw, gh, 0, gl.RGBA, gl.UNSIGNED_BYTE, null);
    return true;
  };
  const tints = () => [heat.left, heat.right].map((l) => flat(kind === "fire" ? flame(l, dark) : wash(l, dark)));
  let [cl, cr] = tints(),
    was = [heat.left, heat.right].join(),
    goal = [cl, cr],
    lv = still ? heat.level : 0,
    came = still ? 1 : 0,
    rush = kind === "glow" ? 0.7 : 1.5, // seconds left of moving at the full rate
    blow = 0,
    since = 9,
    seen = heat.steps,
    who = heat.who,
    due = 0,
    from = heat.from ?? 0.5;
  const sp: Bit[] = [];
  const add = (b: Partial<Bit>) =>
    sp.length < 160 &&
    sp.push({ x: 0, y: 0, vx: 0, vy: 0, life: 1, age: 0, z: 2, side: 0, g: 0, s: Math.random() * 9, ...b });
  const room = () => Math.max(8, gw / 2 - clear);
  const born = (n: number, hard: boolean) => {
    for (let i = 0; i < n; i++) {
      const side = i % 2 ? 1 : 0,
        x = rnd(0.04, 0.8) ** 1.2 * room(),
        X = side ? gw - 1 - x : x;
      if (kind === "fire")
        add(
          hard
            ? // A blow: sparks fly up and to the sides, and their weight brings them back.
              {
                x: X,
                y: rnd(1, 5),
                vx: rnd(-26, 26),
                vy: rnd(48, 118) * (gh / 240) * (narrow ? 0.4 : 1),
                g: -78,
                life: rnd(0.6, 1.5),
                z: rnd(1.4, 2.4),
                side,
              }
            : // An ember: the hot air carries it.
              {
                x: X,
                y: rnd(0.02, narrow ? 0.05 : 0.1 + 0.22 * lv) * gh,
                vx: rnd(-3, 3),
                vy: rnd(16, 34) * (narrow ? 0.6 : 1),
                g: 3,
                life: narrow ? 1 : rnd(1.6, 3.8),
                z: rnd(1.3, 2.5),
                side,
              },
        );
      else
        add({
          x: narrow ? (side ? gw - rnd(1, 3) : rnd(1, 3)) : X,
          y: gh * rnd(0.5, 1),
          vx: narrow ? 0 : rnd(-1.5, 1.5),
          vy: -rnd(3, 9) * (hard ? 1.6 : 1),
          life: rnd(3, 6.5),
          z: rnd(1.6, 3.2),
          side,
        });
    }
  };
  const set = (p: typeof field, t: number) => {
    gl.useProgram(p.p);
    gl.uniform2f(p.u("G"), gw, gh);
    gl.uniform2f(p.u("Z"), w, h);
    for (const [k, v] of [
      ["T", t],
      ["C", clear],
      ["V", lv],
      ["K", blow],
      ["P", since],
      ["O", came],
      ["F", from],
      ["D", D],
      ["E", E],
      ["A", +narrow],
      ["M", mode],
      ["U", dark ? 0.24 : 0.34], // the soft light, against the dots' W
      ["W", dark ? [0.6, 0.86, 0.84][mode] : [0.68, 0.84, 0.72][mode]],
    ] as const)
      gl.uniform1f(p.u(k), v);
    gl.uniform1f(p.u("Y"), 0.86 + 0.14 * Math.sin(t * 9.1) * Math.sin(t * 5.3 + 1) + 0.06 * Math.sin(t * 17));
    gl.uniform3fv(p.u("L"), cl);
    gl.uniform3fv(p.u("R"), cr);
  };
  const draw = (t: number, dt: number) => {
    const ease = (speed: number) => 1 - Math.exp(-dt * speed); // the same at any rate
    const k = [heat.left, heat.right].join();
    if (k !== was) ((was = k), (goal = tints()));
    cl = near(cl, goal[0], still ? 1 : ease(3));
    cr = near(cr, goal[1], still ? 1 : ease(3));
    lv = still ? heat.level : lv + (heat.level - lv) * ease(heat.level > lv ? 2.2 : 1.3);
    if (!still) came = Math.min(1, came + dt / (kind === "fire" ? 0.7 : kind === "glow" ? 0.8 : 1.5));
    since += dt;
    rush -= dt;
    blow *= Math.exp(-dt * 2.4);
    from += ((heat.from ?? 0.5) - from) * ease(4);
    if (who !== heat.who || heat.steps > seen) {
      blow = 1;
      since = 0;
      rush = Math.max(rush, 0.6);
      if (bits) born(narrow ? 6 : kind === "fire" ? 34 : 18, true);
    }
    seen = heat.steps;
    who = heat.who;
    if (bits && came > 0.4)
      for (due += dt * ((kind === "fire" ? 1.5 + 13 * lv : 1.5 + 8 * lv) * (narrow ? 0.25 : 1)); due > 1; due--)
        born(Math.random() < 0.5 ? 1 : 2, false);
    gl.disable(gl.BLEND);
    gl.bindFramebuffer(gl.FRAMEBUFFER, fb);
    gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, page, 0);
    gl.viewport(0, 0, gw, gh);
    gl.bindTexture(gl.TEXTURE_2D, grain);
    set(field, t);
    paint(field.p);
    if (bits && sp.length) {
      const pos: number[] = [];
      for (let i = sp.length - 1; i >= 0; i--) {
        const b = sp[i];
        b.age += dt;
        b.vy += b.g * dt;
        const sway = Math.sin(t * (kind === "fire" ? 2.6 : 0.8) + b.s * 7) * (kind === "fire" ? 7 : 3);
        b.x += (b.vx + sway) * dt;
        b.y += b.vy * dt;
        const q = b.age / b.life;
        if (q >= 1 || b.y < 0 || b.y > gh + 2) {
          sp.splice(i, 1);
          continue;
        }
        const tint = b.side ? cr : cl,
          // Fire cools from pale to deep; a mote keeps one colour and twinkles.
          j = kind === "fire" ? Math.max(0, Math.min(2.99, 3.4 - q * 3.6)) : (b.s * 3) % 2.99,
          k = Math.floor(j) * 3,
          m = j - Math.floor(j),
          a =
            kind === "fire"
              ? Math.min(1, (1 - q) * 1.6) * (0.75 + 0.25 * Math.sin(t * 21 + b.s * 5))
              : Math.sin(q * Math.PI) * (0.55 + 0.4 * Math.sin(t * 2 + b.s * 5)) * (0.6 + 0.4 * lv);
        pos.push(b.x, b.y, b.z * (kind === "fire" ? 1.25 - q * 0.5 : 1), a);
        for (let n = 0; n < 3; n++) pos.push(tint[k + n] * (1 - m) + tint[k + 3 + n] * m);
        pos.push(1);
      }
      c.points(bits, buf, gw, gh, pos);
    }
    gl.bindFramebuffer(gl.FRAMEBUFFER, null);
    gl.viewport(0, 0, cv.width, cv.height);
    gl.bindTexture(gl.TEXTURE_2D, page);
    set(print, t);
    paint(print.p);
  };
  // At 60 a second while the bot works, and for a moment when it arrives or a blow falls.
  const fast = () => rush > 0 || (kind !== "glow" && heat.level > 0.95);
  return play(cv, gl, still, fit, draw, fast, () => !!heat.covered?.());
}
/** glow is the light of who you write to, behind the home. */
export const glow = (cv: HTMLCanvasElement, heat: Heat, still: boolean) => run(cv, still, "glow", heat);
/** fire burns at both sides of a chat, or along the whole screen. */
export const fire = (cv: HTMLCanvasElement, heat: Heat, still: boolean, all = false) =>
  run(cv, still, "fire", heat, all);
/** light falls beside a bot's chat, or over the whole screen, in the colours of its face. */
export const light = (cv: HTMLCanvasElement, heat: Heat, still: boolean, all = false) =>
  run(cv, still, "light", heat, all);
/** Sky is what the first screen's light and forge answer to, read again on each beat. */
export type Sky = {
  light: number[][];
  ember: number[][];
  level: number;
  card?: Element | null; // the words, which stay clear
  calls: (Element | undefined)[]; // what calls the light, and what calls the forge
  still?: () => void; // draws once more what does not move
};
type Mote = {
  x: number;
  y: number;
  vx: number;
  vy: number;
  age: number;
  life: number;
  z: number;
  who: number;
  s: number;
  flew?: boolean;
  dim?: number;
};
/** meet is the first screen: the light of the bots above, the forge of the code below. What calls one of them has
 * its motes, or its sparks, fly to it. */
export function meet(cv: HTMLCanvasElement, sky: Sky, still: boolean): Loop {
  const c = card(cv);
  if (!c) return off;
  const { gl, prog, tex, grain, all: paint } = c,
    dark = isDark(),
    E = 4,
    field = prog(VS, MEET),
    print = prog(VS, MEET_PRINT),
    bits = prog(PV, PF),
    buf = gl.createBuffer(),
    page = tex(gl.NEAREST, gl.CLAMP_TO_EDGE),
    fb = gl.createFramebuffer(),
    tint = [flat(wash(sky.light, dark)), flat(flame(sky.ember, dark))];
  let w = 0,
    h = 0,
    D = 1,
    gw = 0,
    gh = 0,
    lv = still ? sky.level : 0,
    came = still ? 1 : 0,
    rush = 1.5,
    words: number[] | undefined;
  const pull = [0, 0], // how much each is called now
    hit = [0, 0], // what just arrived makes it flare
    due = [0, 0],
    to = [
      [0, -99, 1, 1],
      [0, -99, 1, 1],
    ];
  const l: Mote[] = [];
  const fit = () => {
    const z = size(cv);
    if (!z) return false;
    ({ w, h, D } = z);
    gw = Math.max(1, Math.ceil(w / E));
    gh = Math.max(1, Math.ceil(h / E));
    gl.bindTexture(gl.TEXTURE_2D, page);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gw, gh, 0, gl.RGBA, gl.UNSIGNED_BYTE, null);
    return true;
  };
  // Where something is on the page, in dots from the bottom left: its middle, and half its size.
  const at = (e: Element) => {
    const b = e.getBoundingClientRect();
    return [b.left + b.width / 2, h - b.top - b.height / 2, b.width / 2, b.height / 2].map((x) => x / E);
  };
  const born = (who: number, called: boolean) => {
    const side = Math.random() < 0.5 ? -1 : 1,
      x = gw / 2 + side * gw * rnd(called ? 0.24 : 0.2, 0.5);
    if (l.length < 220)
      l.push({
        x,
        y: gh * (who ? rnd(0.01, called ? 0.3 : 0.16) : rnd(called ? 0.6 : 0.5, 1)),
        vx: rnd(-3, 3),
        vy: who ? rnd(14, 32) : -rnd(3, 9),
        age: 0,
        life: who ? rnd(1.8, 3.8) : rnd(3, 6),
        z: who ? rnd(1.3, 2.5) : rnd(1.6, 3),
        who,
        s: Math.random() * 9,
      });
  };
  const set = (p: typeof field, t: number) => {
    gl.useProgram(p.p);
    const f = (k: string, ...v: number[]) =>
      v.length > 1 ? gl.uniform2f(p.u(k), v[0], v[1]) : gl.uniform1f(p.u(k), v[0]);
    f("G", gw, gh);
    f("Z", w, h);
    f("T", t);
    f("O", came);
    f("F", 0.5);
    f("P", 9);
    f("D", D);
    f("E", E);
    f("W", dark ? 0.85 : 0.76);
    f("J", pull[0] * (0.85 + hit[0]), pull[1] * (0.85 + hit[1]));
    // The one that is called grows, and the other makes room for it.
    f("H", ...[0, 1].map((i) => Math.max(0.05, Math.min(1, lv + 0.35 * pull[i] - 0.3 * pull[1 - i]))));
    gl.uniform4fv(p.u("Q"), words ?? [0, -99, 1, 1]);
    gl.uniform4fv(p.u("B"), to.flat());
    gl.uniform3fv(p.u("L"), tint[0]);
    gl.uniform3fv(p.u("R"), tint[1]);
  };
  const draw = (t: number, dt: number) => {
    const ease = (speed: number) => (still ? 1 : 1 - Math.exp(-dt * speed));
    lv += (sky.level - lv) * ease(2);
    came = still ? 1 : Math.min(1, came + dt / 1.5);
    rush -= dt;
    if (sky.card) words = words ? near(words, at(sky.card), ease(7)) : at(sky.card);
    for (const i of [0, 1]) {
      const e = sky.calls[i];
      if (e?.isConnected) to[i] = at(e);
      pull[i] += (+!!e?.isConnected - pull[i]) * ease(e ? 5 : 3.2);
      hit[i] *= 1 - ease(4);
      if (still || came < 0.4) continue;
      for (due[i] += dt * ((i ? 7 : 4) * lv + 46 * pull[i]); due[i] > 1; due[i]--) born(i, pull[i] > 0.3);
    }
    gl.disable(gl.BLEND);
    gl.bindFramebuffer(gl.FRAMEBUFFER, fb);
    gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, page, 0);
    gl.viewport(0, 0, gw, gh);
    gl.bindTexture(gl.TEXTURE_2D, grain);
    set(field, t);
    paint(field.p);
    const pos: number[] = [];
    for (let i = l.length - 1; i >= 0; i--) {
      const m = l[i],
        [x, y, a, b] = to[m.who],
        side = m.x < x ? -1 : 1,
        // Each has its own place at the end of the button it flies to.
        dx = x + side * (a - 1) - m.x,
        dy = y + (((m.s * 7) % 2) - 1) * b * 0.8 - m.y,
        d = Math.hypot(dx, dy),
        // Beside the words first, and in from the side.
        far = Math.hypot(dx * 0.4, dy * 1.3);
      // One let go on its way goes out soon.
      m.age += m.flew && pull[m.who] <= 0.3 ? dt * 5 : dt;
      if (pull[m.who] > 0.3) {
        const k = 1 - Math.exp(-dt * (1.4 + 90 / (d + 12))),
          v = 58 + 26 * Math.sin(m.s);
        m.vx += (((dx * 0.4) / far) * v - m.vx) * k;
        m.vy += (((dy * 1.3) / far) * v - m.vy) * k;
        m.age = Math.min(m.age, m.life * 0.45);
        m.flew = true;
      }
      m.x += (m.vx + Math.sin(t * (m.who ? 2.6 : 0.8) + m.s * 7) * (m.who ? 6 : 3)) * dt;
      m.y += m.vy * dt;
      const q = m.age / m.life,
        home = pull[m.who] > 0.3 && d < 2.5;
      if (home) hit[m.who] = Math.min(0.5, hit[m.who] + 0.07);
      if (home || q >= 1 || m.y < 0 || m.y > gh + 2) {
        l.splice(i, 1);
        continue;
      }
      const j = m.who ? Math.max(0, Math.min(2.99, 3.2 - q * 3.4)) : (m.s * 3) % 2.99,
        k = Math.floor(j) * 3,
        g = j - Math.floor(j),
        c = tint[m.who],
        [wx, wy, wa, wb] = words ?? to[0],
        faint = d > 14 && Math.abs(m.x - wx) < wa - 4 && Math.abs(m.y - wy) < wb ? 0.3 : 1; // over the words
      m.dim = (m.dim ?? faint) + (faint - (m.dim ?? faint)) * ease(8);
      pos.push(
        m.x,
        m.y,
        m.z,
        Math.min(1, m.age * 4, (1 - q) * 2) * (0.75 + 0.25 * Math.sin(t * (m.who ? 19 : 3) + m.s * 5)) * m.dim,
      );
      for (let n = 0; n < 3; n++) pos.push(c[k + n] * (1 - g) + c[k + 3 + n] * g);
      pos.push(1);
    }
    if (pos.length) c.points(bits, buf, gw, gh, pos);
    gl.bindFramebuffer(gl.FRAMEBUFFER, null);
    gl.viewport(0, 0, cv.width, cv.height);
    gl.bindTexture(gl.TEXTURE_2D, page);
    set(print, t);
    paint(print.p);
  };
  if (still) sky.still = () => draw(40, 0);
  return play(cv, gl, still, fit, draw, () => rush > 0 || pull[0] + pull[1] > 0.02);
}
/** image is one of the desktop app's, printed already (homepaint) on src; known says that it was here a moment ago. */
export function image(
  cv: HTMLCanvasElement,
  src: HTMLCanvasElement | ImageBitmap,
  still: boolean,
  known: boolean,
): Loop {
  const c = card(cv);
  if (!c) return off;
  const { gl, prog, tex, grain, all } = c,
    p = prog(VS, IMAGE);
  gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, 1);
  tex(gl.NEAREST, gl.CLAMP_TO_EDGE);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, src);
  gl.activeTexture(gl.TEXTURE1);
  gl.bindTexture(gl.TEXTURE_2D, grain);
  gl.useProgram(p.p);
  gl.uniform1i(p.u("N"), 1);
  let came = still || known ? 1 : 0;
  const fit = () => {
    const z = size(cv);
    if (!z) return false;
    gl.viewport(0, 0, cv.width, cv.height);
    gl.uniform2f(p.u("Z"), z.w, z.h);
    gl.uniform1f(p.u("D"), z.D);
    return true;
  };
  const draw = (t: number, dt: number) => {
    came = Math.min(1, came + dt / 1.1);
    gl.uniform1f(p.u("T"), t);
    gl.uniform1f(p.u("O"), came);
    all(p.p);
  };
  return play(cv, gl, still, fit, draw, () => came < 1);
}
