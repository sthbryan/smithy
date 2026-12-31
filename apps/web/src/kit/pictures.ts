// The images behind the home, printed by the graphics card from a sheet with one pixel for each dot
// (features/chat/homepaint). The sheet is small, so a new image costs the page next to nothing.
import { CELL, type Sheet, STEP } from "../features/chat/homepaint";
import type { card } from "./dots";

// A fire that is not in the image lights it, slowly and unevenly, and its own flames flicker. It appears out
// of the dark in patches, and I is how much of it there is while it gives its place to another.
// P: the canvas in pixels. Z: the page. Y: the page the sheet was made for. G: the sheet in dots.
const HEAD = `precision highp float;uniform vec2 P,Z,Y,G;uniform float D,T,O,I,F;uniform sampler2D X,N;float n(vec2 p){return texture2D(N,p/256.).r;}
vec4 dot_();
void main(){vec4 f=dot_();if(f.a<=0.){gl_FragColor=vec4(0.);return;}
vec2 px=gl_FragCoord.xy/D;px.y=Z.y-px.y;
float away=length((px/Z-vec2(.5,.44))/vec2(.5,.74)),m=away<.74?.45*smoothstep(.46,.74,away):mix(.45,1.,clamp((away-.74)/.38,0.,1.));
if(m<=0.){gl_FragColor=vec4(0.);return;}
float l=.62+.76*n(px*.085+vec2(T*2.1,T*3.3)),hot=smoothstep(.3,.75,(f.r-f.b)/f.a)*smoothstep(.45,.85,f.r/f.a);
l*=mix(1.,.72+.62*n(px*.5+vec2(T*9.,T*46.)),hot);
l*=smoothstep(0.,.3,O*1.35-n(px*.4)*.75-.15*length(px/Z-.5));
f*=l*m;gl_FragColor=f/max(1.,f.a)*I;}
`;
// Dark: a square of light at each step of the grid, there or not by the dither.
const LIGHTS = `float two(vec2 a){a=floor(a);return fract(a.x*.5+a.y*a.y*.75);}
vec4 dot_(){vec2 q=vec2(gl_FragCoord.x,P.y-gl_FragCoord.y)*floor(Y*D+.5)/P,s=vec2(${CELL}*D),c=ceil(q/s)-1.,o=floor(q)-floor(c*s+.5);
if(max(o.x,o.y)>=floor(2.*D+.5))return vec4(0.);
vec4 f=texture2D(X,(c+.5)/G);return vec4(f.rgb,F*step(16.*(two(c*.5)*.25+two(c))+.5,f.a*${255 / STEP}.));}`;
// Light: ink and its grain, one for each pixel of the screen.
const INKS = `float grain(vec2 p){vec3 q=fract(p.xyx*.1031);q+=dot(q,q.yzx+33.33);return fract((q.x+q.y)*q.z);}
vec4 dot_(){vec4 f=texture2D(X,vec2(gl_FragCoord.x,P.y-gl_FragCoord.y)/P);return vec4(f.rgb,F*(.69*f.a+.31*step(grain(floor(gl_FragCoord.xy))+.002,f.a)));}`;

/** pictures draws the images with the card that draws the dots. */
export function pictures(c: NonNullable<ReturnType<typeof card>>, vs: string) {
  const { gl, prog, tex, grain, all } = c;
  const progs: Record<string, ReturnType<typeof prog>> = {};
  const on = new Map<Sheet, WebGLTexture | null>();
  const upload = (s: Sheet) => {
    progs[+s.dark] ??= prog(vs, HEAD + (s.dark ? LIGHTS : INKS));
    if (on.has(s)) return on.get(s)!;
    const t = tex(s.dark ? gl.NEAREST : gl.LINEAR, gl.CLAMP_TO_EDGE);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, s.gw, s.gh, 0, gl.RGBA, gl.UNSIGNED_BYTE, s.px);
    on.set(s, t);
    return t;
  };
  return {
    upload,
    /** only forgets every sheet that is not one of l. */
    only: (l: unknown[]) =>
      on.forEach((t, s) => {
        if (!l.includes(s)) (gl.deleteTexture(t), on.delete(s));
      }),
    /** show paints i of an image on what is bound, z being the page and came how far it has come out of the dark. */
    show(s: Sheet, i: number, t: number, came: number, z: { w: number; h: number; D: number }) {
      const page = upload(s),
        p = progs[+s.dark];
      gl.useProgram(p.p);
      gl.activeTexture(gl.TEXTURE1);
      gl.bindTexture(gl.TEXTURE_2D, grain);
      gl.activeTexture(gl.TEXTURE0);
      gl.bindTexture(gl.TEXTURE_2D, page);
      gl.uniform1i(p.u("N"), 1);
      gl.uniform2f(p.u("P"), gl.drawingBufferWidth, gl.drawingBufferHeight);
      gl.uniform2f(p.u("Z"), z.w, z.h);
      gl.uniform2f(p.u("Y"), s.w, s.h);
      gl.uniform2f(p.u("G"), s.gw, s.gh);
      for (const [k, v] of [
        ["D", z.D],
        ["T", t],
        ["O", came],
        ["I", i],
        ["F", s.alpha],
      ] as const)
        gl.uniform1f(p.u(k), v);
      all(p.p);
    },
  };
}
