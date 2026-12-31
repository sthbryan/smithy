// The dots behind the home: eight drawings, each in the colours of who you write to. A bot's come from above
// and thin out downwards; the code's come from below and thin out upwards, the same drawing turned over. So
// one can tell who it is with the colours taken away.
// Two passes, as in dots.ts: the first paints one pixel for each dot on a small sheet, the second prints it.
import { isDark, type Sheet } from "../features/chat/homepaint";
import type { DotsKind } from "../lib/homebg";
import { beat } from "./beat";
import { card, flat, type Loop, near, play, size, wash } from "./dots";
import { pictures } from "./pictures";

export type HomeDots = {
  tint: number[][]; // four colours
  below: boolean; // the code's
  kind: DotsKind;
};
/** Scene is what stands behind the home, read again on each beat: a drawing, or the sheet of an image. */
export type Scene = Omit<HomeDots, "kind"> & {
  kind?: DotsKind | Sheet;
  next?: DotsKind | Sheet; // what probably follows: it is got ready while nothing changes
  again?: () => void; // draws once more what does not move
};

// G: the sheet in dots. Z: the page in pixels. E: from one dot to the next. S: 0 above, 1 below. L and R: the
// colours above and below. B: how far away it is looked at from, for the small ones in Settings.
// A drawing says, for a point p (x from the middle, y from the edge it comes from; m is half the width and the
// height), its colour and how strong the dot is there. The middle of the page, where one reads and writes, stays dark
// whatever the drawing (far). side is 0 in the column of the words and 1 beside it.
const HEAD = `precision highp float;uniform vec2 G,Z;uniform float E,T,S,O,B,H,A;uniform vec3 L[4],R[4];uniform sampler2D N;
float n(vec2 p){return texture2D(N,p/256.).r;}
float hash(vec2 p){p=fract(p*vec2(.1031,.1030));p+=dot(p,p.yx+33.33);return fract((p.x+p.y)*p.x);}
vec3 ramp(vec3 C[4],float f){f=clamp(f,0.,1.)*3.;return f<1.?mix(C[0],C[1],f):f<2.?mix(C[1],C[2],f-1.):mix(C[2],C[3],f-2.);}
float beside(vec2 p,vec2 m){return mix(smoothstep(.36,.86,abs(p.x)/m.x),smoothstep(.55,1.,abs(p.x)/m.x)*.8,A);}
float fall(float y,float to){float v=clamp(1.-y/to,0.,1.);return v*v*(3.-2.*v);}
`;
const TAIL = `
void main(){vec2 c=floor(gl_FragCoord.xy),q=(c+.5+vec2(H*.5*mod(c.y,2.),0.))*vec2(E,E*mix(1.,.866,H)),m=vec2(Z.x*.5,Z.y)*B,f=m*vec2(1.,mix(1.,.74,A));
vec4 a=vec4(0.),b=vec4(0.);float x=(q.x-Z.x*.5)*B,y=(Z.y-q.y)*B;
if(S<.995){a=look(vec2(x,y+S*m.y*.3),f,c,L);a.a*=1.-S;}
if(S>.005){b=look(vec2(x,m.y-y+(1.-S)*m.y*.3),f,c,R);b.a*=S;}
float s=a.a+b.a,far=mix(smoothstep(min(330.,m.x*.5),min(620.,m.x*.98),abs(x)),.12+.88*smoothstep(.25,.95,abs(x)/m.x),A);gl_FragColor=vec4((a.rgb*a.a+b.rgb*b.a)/max(s,.001),clamp(s,0.,1.)*O*far);}`;

type Drawing = { pitch: number; stagger?: boolean; stamp?: boolean; look: string };
const DRAWINGS: Record<DotsKind, Drawing> = {
  // Four lamps that drift and breathe. A dot is there or not by a fixed grid of thresholds, as in the images.
  lamps: {
    pitch: 3,
    stamp: true,
    look: `float b2(vec2 a){a=floor(a);return fract(a.x*.5+a.y*a.y*.75);}
vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float s=0.,by=b2(c*.25)*.0625+b2(c*.5)*.25+b2(c);vec3 k=vec3(0.);vec2 q=vec2(p.x/m.x,p.y/m.y);
for(int j=0;j<4;j++){float i=float(j),a=T*.11+i*1.9;vec3 l=j==0?vec3(-1.,.02,.74):j==1?vec3(1.,.06,.7):j==2?vec3(-.96,.42,.42):vec3(1.02,.36,.46);
float d=length((q-l.xy-vec2(sin(a)*.1,cos(a*.83+i)*.05))*vec2(clamp(m.x/m.y,.55,.85),1.))/l.z,e=max(0.,1.-d);e*=e*(1.+.16*sin(T*.4+i*2.1));s+=e;k+=e*(j==0?C[0]:j==1?C[1]:j==2?C[2]:C[3]);}
s*=mix(1.,.3+beside(p,m),A)*(.86+.4*(n(c*.55+vec2(T*1.1,T*-.7))-.35));
return vec4(k/max(s,.001),smoothstep(.012,.075,s*.6-fract(by)));}`,
  },
  // Three waters, one over the other, each with its own shore.
  tide: {
    pitch: 4,
    look: `vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float w=beside(p,m),a=0.,shore=0.,under=1.;vec3 k=C[0];
for(int j=0;j<3;j++){float i=float(j),x=p.x+i*430.,swell=sin(x*.0052+T*.16*(1.+i*.2))*.5+sin(x*.0113-T*.11+i*2.)*.27+sin(T*.21+i*1.7)*.2;
shore+=m.y*(.135+.02*i)*mix(.42,1.05,smoothstep(.2,1.,abs(p.x)/m.x))*(1.+.42*swell);
float d=shore-p.y,on=smoothstep(-1.,3.,d),b=on*under*(exp(-max(d,0.)/(24.+16.*i))*.8+.07)*(1.-.2*i);
k=mix(k,mix(C[j==0?0:j==1?1:2],C[3],exp(-max(d,0.)/9.)*.5),step(a,b));a=max(a,b);under*=1.-on;}
return vec4(k,a*mix(.4,1.,w));}`,
  },
  // The lines of a map, of hills that move very slowly.
  contour: {
    pitch: 4,
    look: `float land(vec2 p){return sin(p.x*.0061+T*.035)+sin(p.y*.0083-T*.028+1.)+sin((p.x+p.y)*.0049+T*.022+2.)+.7*sin((p.x-p.y*1.3)*.0071-T*.03)+.4*sin(p.x*.013+p.y*.011+4.);}
vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float f=land(p)*1.7,g=length(vec2(land(p+vec2(2.,0.)),land(p+vec2(0.,2.)))*1.7-f)*.5,d=abs(fract(f+.5)-.5)/max(g,.007),w=beside(p,m);
float a=smoothstep(1.1,.15,d/(E*B))*smoothstep(.001,.006,g)*mix(.42,.85,step(.5,fract(floor(f+.5)*.25+.1)*1.3))*fall(p.y,m.y*mix(.3,.95,w))*mix(.45,1.,w);
return vec4(ramp(C,.5+f*.09),a);}`,
  },
  // Two drops fall, and their rings cross.
  ripples: {
    pitch: 4,
    look: `vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float w=beside(p,m),d=length(p-vec2(-.66*m.x,-46.)),e=length(p-vec2(.8*m.x,-70.));
float a=pow(.5+.5*sin(d*.078-T*.75),4.)*exp(-d/(m.y*.46)),b=pow(.5+.5*sin(e*.078-T*.75+2.),4.)*exp(-e/(m.y*.46)),s=a+b;
return vec4(mix(ramp(C,d/(m.y*1.1)),ramp(C,1.-e/(m.y*1.1)),b/max(s,.001)),s*mix(.35,.95,w)*fall(p.y,m.y*.95));}`,
  },
  // A few stars, and the lines that join those that are near.
  stars: {
    pitch: 4,
    look: `vec2 star(vec2 i){return i+.5+(vec2(hash(i),hash(i+71.))-.5)*.74;}
float lit(vec2 i){return .55+.45*sin(T*(.25+.5*hash(i+13.))+hash(i+29.)*6.3);}
float line(vec2 p,vec2 a,vec2 b){vec2 u=p-a,v=b-a;return length(u-v*clamp(dot(u,v)/dot(v,v),0.,1.))+max(0.,length(v)-1.05)*9.;}
vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float z=104.,w=beside(p,m),far=fall(p.y,m.y*mix(.42,1.,w)),a=0.;vec2 q=p/z,i=floor(q),o=star(i);float t=hash(i+5.),pt=E*B/z;
for(int y=-1;y<=1;y++)for(int x=-1;x<=1;x++){vec2 j=i+vec2(float(x),float(y)),s=star(j);float l=lit(j),d=length(q-s)/pt;
a=max(a,exp(-d*d/(.35+1.5*hash(j+3.)*l))*(.5+.5*l));
a=max(a,smoothstep(.75,.2,line(q,o,s)/pt)*.42*lit(i+j));}
a=max(a,smoothstep(.75,.2,min(min(line(q,star(i+vec2(0.,1.)),star(i+vec2(1.,0.))),line(q,star(i+vec2(1.,0.)),star(i+vec2(0.,-1.)))),min(line(q,star(i+vec2(0.,-1.)),star(i+vec2(-1.,0.))),line(q,star(i+vec2(-1.,0.)),star(i+vec2(0.,1.)))))/pt)*.3);
a=max(a,step(.965,hash(c+9.))*.24);
return vec4(ramp(C,t),a*far*mix(.4,1.,w));}`,
  },
  // Threads of drops: they fall for a bot, and rise for the code.
  rain: {
    pitch: 5,
    look: `vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float w=beside(p,m),h=hash(vec2(c.x,7.)),l=mix(260.,560.,hash(vec2(c.x,3.))),s=p.y/l-T*mix(.05,.11,h)+h*17.,f=fract(s),on=step(.6,hash(vec2(c.x,floor(s))));
float a=pow(f,3.2)*smoothstep(1.,.985,f)*on*fall(p.y,m.y*mix(.4,1.05,w));
return vec4(mix(ramp(C,h),C[3],smoothstep(.93,1.,f)*.6),a*mix(.4,.85,w));}`,
  },
  // A sun at the edge of the page, in the big dots of a newspaper.
  sun: {
    pitch: 9,
    stagger: true,
    look: `vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float w=beside(p,m),r=min(m.y*.52,m.x*1.2)*(1.+.02*sin(T*.3)),d=length(p-vec2(m.x*.8,m.y*.03))/r;
float a=d<1.?.2+.62*pow(1.-d,.8):.2*exp(-(d-1.)*3.4)*(.8+.2*sin(d*14.-T*.5));
return vec4(ramp(C,d*.8),a*mix(.5,1.,w)*fall(p.y,m.y*1.1));}`,
  },
  // A cloth in herringbone, with a light that passes over it.
  weave: {
    pitch: 4,
    look: `vec4 look(vec2 p,vec2 m,vec2 c,vec3 C[4]){float w=beside(p,m),z=68.,i=floor(p.x/z),x=(p.x/z-i-.5)*(mod(i,2.)*2.-1.)*z,s=(p.y+x)/22.6,j=floor(s);
float a=smoothstep(.02,.2,.42-abs(s-j-.5))*smoothstep(0.,4.,z*.5-3.-abs(x)),l=smoothstep(.34,.72,n(vec2(p.x+T*9.,p.y*1.4-T*7.)*.085)*.75+hash(vec2(i,j))*.25);
return vec4(ramp(C,n(p*.07+40.)*1.5-.25),a*(.1+.8*l)*fall(p.y,m.y*mix(.36,.95,w))*mix(.4,1.,w));}`,
  },
};
const VS = "attribute vec2 p;void main(){gl_Position=vec4(p,0.,1.);}";
// The print: a dot of the size of its strength, over the soft light they throw. W is how much of it there is.
const PRINT = `precision highp float;uniform vec2 G,Z;uniform float D,E,S,O,H,M,W,U,I,Q;uniform vec3 L[4],R[4];uniform sampler2D X;
float h(vec2 p){return fract(sin(dot(p,vec2(12.9898,78.233)))*43758.5453);}
void main(){vec2 px=gl_FragCoord.xy/D,e=vec2(E,E*mix(1.,.866,H)),c;c.y=floor(px.y/e.y);float o=H*.5*mod(c.y,2.);c.x=floor(px.x/e.x-o);
vec4 f=texture2D(X,(c+.5)/G);float r=E*mix(.49*sqrt(f.a),.35,M),d=length(px-(c+.5+vec2(o,0.))*e),a=(1.-smoothstep(r-.45/D-.12,r+.45/D+.12,d))*mix(smoothstep(.004,.07,f.a),f.a,M)*W;
float q=px.x/Z.x,x=q*2.-1.,y=px.y/Z.y,w=mix(x*x,q*q*q*1.6,Q),t=max(0.,1.-(1.-y)*(1.-y)*2.),b=max(0.,1.-y*y*2.),g=t*t*t*(1.-S)*w,j=b*b*b*S*w,s=g+j;
vec3 k=(mix(L[1],L[2],q)*g+mix(R[1],R[2],q)*j)/max(s,.001);
s=max(0.,s*U*O+(h(gl_FragCoord.xy)-.5)/200.*step(.004,s));gl_FragColor=vec4(f.rgb*a+k*s*(1.-a),a+s*(1.-a))*I;}`;

/** painter draws any of the eight on cv: fit says how big it is, show paints one, i of it over what is there, or all of
 * it in its place. A
 * small one is looked at from further away (zoom), with finer dots. */
function painter(cv: HTMLCanvasElement, zoom = 1, fine = 1) {
  const c = card(cv);
  if (!c) return;
  const { gl, prog, tex, grain, all } = c,
    dark = isDark(),
    print = prog(VS, PRINT),
    fb = gl.createFramebuffer(),
    pics = pictures(c, VS);
  type Field = { p: ReturnType<typeof prog>; page: WebGLTexture | null; gw: number; gh: number };
  const sheets = new Map<DotsKind, Field>();
  let w = 0,
    h = 0,
    D = 1;
  const sheet = (kind: DotsKind) => {
    let s = sheets.get(kind);
    if (!s) {
      s = { p: prog(VS, HEAD + DRAWINGS[kind].look + TAIL), page: tex(gl.NEAREST, gl.CLAMP_TO_EDGE), gw: 0, gh: 0 };
      sheets.set(kind, s);
    }
    const { stagger } = DRAWINGS[kind],
      pitch = DRAWINGS[kind].pitch * fine,
      gw = Math.ceil(w / pitch) + 1,
      gh = Math.ceil(h / (stagger ? pitch * 0.866 : pitch));
    if (gw !== s.gw || gh !== s.gh) {
      Object.assign(s, { gw, gh });
      gl.bindTexture(gl.TEXTURE_2D, s.page);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gw, gh, 0, gl.RGBA, gl.UNSIGNED_BYTE, null);
    }
    return s;
  };
  return {
    gl,
    tints: (l: number[][]) => flat(wash(l, dark)),
    fit: (z: { w: number; h: number; D: number }) => void ({ w, h, D } = z),
    clear: () => (gl.bindFramebuffer(gl.FRAMEBUFFER, null), gl.clearColor(0, 0, 0, 0), gl.clear(gl.COLOR_BUFFER_BIT)),
    /** ready does ahead what the first time costs, and forgets the images that are not one of these. */
    ready: (l: (DotsKind | Sheet)[]) => {
      for (const k of l) typeof k === "string" ? sheet(k) : pics.upload(k);
      pics.only(l);
    },
    show(kind: DotsKind | Sheet, i: number, t: number, side: number, came: number, top: number[], low: number[]) {
      gl.disable(gl.BLEND);
      gl.blendFunc(gl.ONE, gl.ONE);
      if (typeof kind !== "string") {
        if (i < 1) gl.enable(gl.BLEND);
        gl.bindFramebuffer(gl.FRAMEBUFFER, null);
        gl.viewport(0, 0, cv.width, cv.height);
        return pics.show(kind, i, t, came, { w, h, D });
      }
      const s = sheet(kind),
        { pitch, stagger, stamp } = DRAWINGS[kind];
      const set = (p: Field["p"]) => {
        gl.useProgram(p.p);
        gl.uniform2f(p.u("G"), s.gw, s.gh);
        gl.uniform2f(p.u("Z"), w, h);
        for (const [k, v] of [
          ["T", t],
          ["E", pitch * fine],
          ["S", side],
          ["O", came],
          ["B", zoom],
          ["D", D],
          ["H", +!!stagger],
          ["M", +!!stamp],
          ["A", +(zoom === 1 && w < 900)],
          ["I", i],
          ["Q", +(kind === "sun")], // it throws its light from one corner
          ["U", dark ? 0.11 : 0.17], // the soft light, against the dots' W
          ["W", dark ? 0.74 : 0.8],
        ] as const)
          gl.uniform1f(p.u(k), v);
        gl.uniform3fv(p.u("L"), top);
        gl.uniform3fv(p.u("R"), low);
      };
      gl.bindFramebuffer(gl.FRAMEBUFFER, fb);
      gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, s.page, 0);
      gl.viewport(0, 0, s.gw, s.gh);
      gl.bindTexture(gl.TEXTURE_2D, grain);
      set(s.p);
      all(s.p.p);
      if (i < 1) gl.enable(gl.BLEND);
      gl.bindFramebuffer(gl.FRAMEBUFFER, null);
      gl.viewport(0, 0, cv.width, cv.height);
      gl.bindTexture(gl.TEXTURE_2D, s.page);
      set(print);
      all(print.p);
    },
  };
}

/** Mix is how much there is of each thing that is on screen: one comes through what was there. All of it together
 * is always one, however many times it is asked for another half way, so nothing flashes and nothing goes empty. */
export class Mix<K> {
  private share = new Map<K, number>();
  /** toward moves by d, 0 to 1, to k and away from the rest, and says what there is. */
  toward(k: K, d: number): [K, number][] {
    const had = this.share.size ? (this.share.get(k) ?? 0) : 1,
      has = Math.min(1, had + d);
    if (has > had) this.share.forEach((v, o) => this.share.set(o, (v * (1 - has)) / (1 - had)));
    this.share.set(k, has);
    this.share.forEach((v, o) => v <= 0 && this.share.delete(o));
    const l = [...this.share].map(([o, v]): [K, number] => [o, v * v * (3 - 2 * v)]),
      all = l.reduce((n, x) => n + x[1], 0);
    return l.map(([o, v]) => [o, v / all]);
  }
}

// The last image that was there: going back to the home, it does not come out of the dark again.
let last: Scene["kind"];
/** home draws what h says, read again on each beat: another drawing or image comes through the one before, and from
 * a bot to the code the dots leave by one side and come in by the other. Either can turn back half way. */
export function home(cv: HTMLCanvasElement, h: Scene, still: boolean): Loop {
  const p = painter(cv);
  if (!p) return { stop() {} };
  let came = still ? 1 : 0,
    side = +h.below,
    speed = 0,
    rush = 0.7, // seconds left of moving at the full rate
    was: unknown[] = [],
    ready: unknown;
  const tint = [p.tints(h.tint), p.tints(h.tint)];
  const mix = new Mix<DotsKind | Sheet>();
  const fit = () => {
    const z = size(cv);
    if (z) p.fit(z);
    return !!z;
  };
  const draw = (t: number, dt: number) => {
    const { kind } = h;
    if (!kind) return p.clear(); // the first image is on its way
    if (!was.length && kind === last) came = 1;
    last = typeof kind === "string" ? undefined : kind;
    const now = [kind, h.below, h.tint.join()];
    if (now.some((x, i) => x !== was[i])) ((was = now), (rush = 0.8));
    rush -= dt;
    came = Math.min(1, came + dt / (typeof kind === "string" ? 0.6 : 1.1));
    // A spring with no bounce: it keeps its speed when it is called back.
    const to = +h.below,
      unseen = still || Math.abs(to - side) > 0.98;
    for (let left = dt; left > 0; left -= 0.016) {
      const d = Math.min(left, 0.016);
      speed += ((to - side) * 110 - speed * 21) * d;
      side += speed * d;
    }
    if (still || (Math.abs(to - side) < 0.002 && Math.abs(speed) < 0.02)) ((side = to), (speed = 0));
    // One that is not seen takes its new colours at once.
    tint[to] = near(tint[to], p.tints(h.tint), unseen ? 1 : 1 - Math.exp(-dt * 5));
    const l = mix.toward(kind, still ? 1 : dt / 0.6);
    if (l.length > 1) p.clear();
    for (const [k, v] of l) p.show(k, v, t, side, came * came * (3 - 2 * came), tint[0], tint[1]);
    // A quiet moment: what follows is got ready, so that asking for it only starts the change.
    if (l.length > 1 || (rush > 0 && !still) || ready === (h.next ?? kind)) return;
    ready = h.next ?? kind;
    p.ready(h.next ? [kind, h.next] : [kind]);
  };
  if (still) h.again = () => draw(40, 0);
  return play(cv, p.gl, still, fit, draw, () => rush > 0);
}

/** samples draws a small one on each canvas, all with one graphics card. */
export function samples(
  l: { cv: HTMLCanvasElement; kind: DotsKind }[],
  h: Omit<HomeDots, "kind">,
  still: boolean,
): Loop {
  const own = document.createElement("canvas"),
    p = painter(own, 4, 0.42);
  if (!p) return { stop() {} };
  const tint = p.tints(h.tint);
  const draw = (t: number) => {
    const D = Math.min(2, devicePixelRatio || 1);
    for (const { cv, kind } of l) {
      const { width: w, height: g, top, bottom } = cv.getBoundingClientRect(),
        [W, H] = [w * D, g * D].map(Math.round);
      if (!W || !H || (!still && (bottom < 0 || top > innerHeight))) continue;
      if (own.width !== W || own.height !== H) ((own.width = W), (own.height = H));
      if (cv.width !== W || cv.height !== H) ((cv.width = W), (cv.height = H));
      p.fit({ w, h: g, D });
      p.clear();
      p.show(kind, 1, t, +h.below, 1, tint, tint);
      const x = cv.getContext("2d")!;
      x.clearRect(0, 0, W, H);
      x.drawImage(own, 0, 0);
    }
  };
  draw(40);
  const o = new ResizeObserver(() => draw(40));
  if (still) for (const { cv } of l) o.observe(cv);
  const from = performance.now() - 40000;
  const rest = still ? () => {} : beat((t) => draw((t - from) / 1000));
  return {
    stop() {
      rest();
      o.disconnect();
      p.gl.getExtension("WEBGL_lose_context")?.loseContext();
    },
  };
}
