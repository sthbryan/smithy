// Appearance: light or dark, what the home lists and where the bots stand, the colours, what stands behind the home, movement and the small things.
import { useEffect, useRef, useState } from "preact/hooks";
import { lookOf, paint } from "../../features/chat/homepaint";
import type { Loop } from "../../kit/dots";
import { Box, I, Switch } from "../../kit/kit";
import { still } from "../../kit/move";
import { loadSettings, setSetting, type Settings, unsetSetting } from "../../lib/actions";
import { api } from "../../lib/auth";
import { applyLevel, desktopGlass, type GlassState, levelOf, showGlass } from "../../lib/glass";
import { ART, artOf, homeArtOf, HOME_VIS_EVENT, homeArtValue, keepVis } from "../../lib/homeart";
import {
  DOTS_KINDS,
  DOTS_NAMES,
  type DotsKind,
  type HomeBg,
  homeBgs,
  useDots,
  useFire,
  useHomeBg,
} from "../../lib/homebg";
import { swatches } from "../../lib/palettes";
import { setPref, usePref, useSimple } from "../../lib/prefs";
import { partsOf } from "../../lib/settingsnav";
import {
  applyAccent,
  chosen,
  current,
  saveAccent,
  setMode,
  stillOf,
  THEMES,
  type ThemeName,
  themeOf,
} from "../../lib/theme";
import { EVERY, everyOf, took, type Turner } from "../../lib/turns";
import { ARTS, loadArt } from "../../shell/art";
import { useMode, useWho } from "../../shell/backdrop";
import { ConfigBoxes, type Ctx } from "./config";
import { failed, Pick, say, SRow, why } from "./parts";

const MODES = ["system", "light", "dark"] as const;

export default function Appearance({ st, ctx }: { st: Settings; ctx: Ctx }) {
  const mode = useMode();
  const [pick, setPick] = useState(chosen);
  const [theme, setTheme] = useState<ThemeName>(() => themeOf(st));
  useEffect(() => setTheme(themeOf(st)), [st]);
  const [sw, setSw] = useState<Awaited<ReturnType<typeof swatches>>>({});
  useEffect(() => void swatches(current() === "dark").then(setSw), [mode]);
  // A rejected theme (an older daemon) says so once and puts the last one back.
  const paintWith = (n: ThemeName) => {
    const was = theme;
    setTheme(n);
    saveAccent(api, n).then(ctx.saved, (e) => (setTheme(was), applyAccent(was), say("error: " + why(e))));
  };
  const reduce = st.settings.find((r) => r.key === "ui.reduce_motion");
  return (
    <>
      <section class="box" id="set-mode">
        <h2>Mode</h2>
        <div class="pad">
          <div class="pics three" role="group" aria-label="Mode">
            {MODES.map((m) => (
              <button type="button" aria-pressed={pick === m} onClick={() => (setMode(m), setPick(m))}>
                <span class={`mini m-${m}`} aria-hidden="true">
                  <i />
                  <i />
                  <i />
                </span>
                {m}
              </button>
            ))}
          </div>
        </div>
      </section>
      <Views />
      <section class="box" id="set-theme">
        <h2>
          Colours
          <span class="sp" />
          <span class="set-note">Shared with the terminal</span>
        </h2>
        <div class="pad">
          <div class="pics nine" role="group" aria-label="Colour theme">
            {THEMES.map((t) => {
              const w = sw[t.name];
              return (
                <button type="button" aria-pressed={t.name === theme} title={t.hint} onClick={() => paintWith(t.name)}>
                  <span class="sw3" aria-hidden="true" style={w && { background: w.bg }}>
                    {w && (
                      <>
                        <i style={{ background: w.text }} />
                        <i style={{ background: w.accent }} />
                      </>
                    )}
                  </span>
                  {t.name}
                </button>
              );
            })}
          </div>
        </div>
      </section>
      <Behind st={st} ctx={ctx} mode={mode} theme={theme} />
      <Box t="Movement">
        <Forge />
        <Faces />
        {reduce && <Still on={reduce.value === "true"} saved={ctx.saved} />}
      </Box>
      <Glass st={st} />
      <ConfigBoxes parts={partsOf("appearance", st.settings)} ctx={ctx} />
    </>
  );
}

// Views is what the home lists and where the bots stand, drawn small.
function Views() {
  const home = useSimple() ? "simple" : "advanced";
  const bots = usePref("bots", "top") === "side" ? "side" : "top";
  const pics = (label: string, k: string, v: string, of: [string, string][]) => (
    <div class="pad">
      <div class="pics two" role="group" aria-label={label}>
        {of.map(([x, t]) => (
          <button type="button" key={x} class="set-v" aria-pressed={v === x} onClick={() => setPref(k, x)}>
            <span class={`mini set-view v-${x}`} aria-hidden="true">
              {x === "side" ? <u /> : <s />}
              <b />
              <i />
              <i />
              <i />
            </span>
            {t}
          </button>
        ))}
      </div>
    </div>
  );
  return (
    <>
      <section class="box" id="set-view">
        <h2>
          Home
          <span class="sp" />
          <span class="set-note">Kept on this device</span>
        </h2>
        {pics("Home", "home", home, [
          ["advanced", "Advanced"],
          ["simple", "Simple"],
        ])}
      </section>
      <section class="box set-wide" id="set-bots-at">
        <h2>
          Bots
          <span class="sp" />
          <span class="set-note">Kept on this device</span>
        </h2>
        {pics("Bots", "bots", bots, [
          ["top", "On top"],
          ["side", "At the side"],
        ])}
      </section>
    </>
  );
}

function Forge() {
  const fire = useFire();
  return (
    <SRow
      id="set-forge"
      t="Beside a chat"
      d="The forge burns by a coding session, and a bot has its own light. Kept on this device."
    >
      <Switch label="Beside a chat" on={fire} set={(on) => setPref("forge", on ? "on" : "off")} />
    </SRow>
  );
}

function Faces() {
  const move = usePref("faces", "on") !== "off";
  return (
    <SRow id="set-faces" t="Faces move" d="When they greet you, work or finish. Kept on this device.">
      <Switch label="Faces move" on={move} set={(on) => setPref("faces", on ? "on" : "off")} />
    </SRow>
  );
}

function Still({ on, saved }: { on: boolean; saved: () => unknown }) {
  const [v, setV] = useState(on);
  useEffect(() => setV(on), [on]);
  const set = (x: boolean) => {
    setV(x);
    stillOf({ settings: [{ key: "ui.reduce_motion", value: String(x) }] });
    setSetting("ui.reduce_motion", String(x)).then(saved, (e) => (setV(!x), say("error: " + why(e))));
  };
  return (
    <SRow id="set-still" t="Reduce motion" d="Also stills the terminal. Your system's setting is always followed.">
      <Switch label="Reduce motion" on={v} set={set} />
    </SRow>
  );
}

// Preview is one background drawn small, the way the home draws it.
function Preview({ kind, dots, art, vis }: { kind: HomeBg; dots: DotsKind; art: number; vis: number }) {
  const r = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    if (kind !== "painting") return;
    let gone = false;
    void loadArt(art).then(
      (img) => !gone && paint(r.current!, img, vis / 100, art, lookOf(r.current!)),
      () => {},
    );
    return () => void (gone = true);
  }, [kind, art, vis]);
  const box = useSamples([dots], false);
  return (
    <span class="mini set-preview" aria-hidden="true" ref={box}>
      {kind === "painting" && <canvas ref={r} />}
      {kind === "glow" && <canvas data-dots={dots} />}
    </span>
  );
}

/** useSamples draws the dots on each canvas of a box that names one, in the colours of who you write to. */
function useSamples(kinds: DotsKind[], move: boolean) {
  const r = useRef<HTMLSpanElement & HTMLDivElement>(null);
  const who = useWho();
  const key = [who.tint, who.below, kinds].join();
  useEffect(() => {
    const l = [...(r.current?.querySelectorAll<HTMLCanvasElement>("canvas[data-dots]") ?? [])];
    if (!l.length) return;
    let gone = false;
    let loop: Loop | undefined;
    void import("../../kit/homedots").then((k) => {
      if (gone) return;
      loop = k.samples(
        l.map((cv) => ({ cv, kind: cv.dataset.dots as DotsKind })),
        who,
        !move || still(),
      );
    });
    return () => ((gone = true), loop?.stop());
  }, [key, move]);
  return r;
}

const KEEP = "keep";
// Turns is how often what stands there gives its place to another, or that it stays.
const Turns = ({ k, kept, keep }: { k: Turner; kept: boolean; keep: (on: boolean) => void }) => {
  const every = everyOf(usePref(k + "_every", ""));
  return (
    <SRow t="Change" d={kept ? "The one you picked stays." : "They take turns. Pick one and it stays."}>
      <Pick
        menu
        label="Change"
        v={kept ? KEEP : every}
        of={[...EVERY.map((x): [string, string] => [x.v, x.label]), [KEEP, "Keep this one"]]}
        set={(v) => {
          if (v !== KEEP) setPref(k + "_every", v);
          keep(v === KEEP);
        }}
      />
    </SRow>
  );
};

function DotsChoice() {
  const { kind, kept } = useDots();
  const box = useSamples([...DOTS_KINDS], true);
  return (
    <>
      <div class="set-pics">
        <div class="pics" role="group" aria-label="Dots" ref={box}>
          {DOTS_KINDS.map((x) => (
            <button
              key={x}
              type="button"
              aria-pressed={x === kind}
              onClick={() => (took("dots", x), setPref("dots", x))}
            >
              <span class="mini set-preview" aria-hidden="true">
                <canvas data-dots={x} />
              </span>
              {DOTS_NAMES[x]}
            </button>
          ))}
        </div>
      </div>
      <Turns k="dots" kept={kept} keep={(on) => (took("dots", kind), setPref("dots", on ? kind : ""))} />
    </>
  );
}

function Behind({ st, ctx, mode, theme }: { st: Settings; ctx: Ctx; mode: string; theme: string }) {
  const bg = useHomeBg();
  const dots = useDots().kind;
  const [a, setA] = useState(() => homeArtOf(st));
  useEffect(() => setA(homeArtOf(st)), [st]);
  const now = artOf(usePref("art_now", ""));
  const art = a.mode === "fixed" ? a.n : now;
  // One pending save of the strength, sent at once if the page closes first.
  const t = useRef<{ id: number; v: number } | null>(null);
  const flush = () => {
    const p = t.current;
    if (!p) return;
    clearTimeout(p.id);
    t.current = null;
    setSetting("ui.home_art_vis", String(p.v)).then(ctx.saved, (e) =>
      say("Warning: the strength is kept on this device only (" + why(e) + ")"),
    );
  };
  useEffect(() => flush, []);
  const vis = (v: number) => {
    setA((was) => ({ ...was, vis: v }));
    keepVis(v);
    dispatchEvent(new CustomEvent(HOME_VIS_EVENT, { detail: v }));
    if (t.current) clearTimeout(t.current.id);
    t.current = { id: window.setTimeout(flush, 300), v };
  };
  // n stays, or with -1 they take turns, from the one that is there.
  const painting = (n: number) => {
    const next = { ...a, mode: n < 0 ? ("random" as const) : ("fixed" as const), n: Math.max(0, n) };
    if (n >= 0 || art >= 0) took("art", String(n < 0 ? art : n));
    setA(next);
    (n < 0 ? unsetSetting("ui.home_art") : setSetting("ui.home_art", homeArtValue(next))).then(
      () => (dispatchEvent(new CustomEvent("smithy:home-art")), ctx.saved()),
      (e) => say("error: " + why(e)),
    );
  };
  return (
    <section class="box" id="set-home">
      <h2>Behind the home</h2>
      <div>
        <div class="set-pics">
          <div class="pics three" role="group" aria-label="Behind the home">
            {homeBgs().map((x) => (
              <button type="button" aria-pressed={bg === x.v} title={x.hint} onClick={() => setPref("home_bg", x.v)}>
                <Preview
                  key={x.v + mode + theme}
                  kind={x.v}
                  dots={dots}
                  art={Math.max(art, 0)}
                  vis={Math.max(a.vis, 60)}
                />
                {x.label}
              </button>
            ))}
          </div>
        </div>
        {bg === "glow" && <DotsChoice key={mode + theme} />}
        {bg === "painting" && (
          <>
            <SRow t="Image" d="Public-domain paintings, printed in dots.">
              <Pick
                menu
                label="Image"
                v={art < 0 ? "Pick one" : String(art)}
                of={ARTS.map((n): [string, string] => [String(n), ART[n][1]])}
                set={(v) => painting(Number(v))}
              />
            </SRow>
            <Turns k="art" kept={a.mode === "fixed"} keep={(on) => painting(on ? Math.max(art, 0) : -1)} />
            <SRow t="Strength" d="How dense the dots are.">
              <Range label="Image strength" min={0} max={100} v={a.vis} set={vis} />
            </SRow>
          </>
        )}
      </div>
    </section>
  );
}

const Range = ({
  label,
  v,
  set,
  min,
  max,
}: {
  label: string;
  v: number;
  set: (v: number) => void;
  min: number;
  max: number;
}) => (
  <span class="set-range">
    <input
      type="range"
      aria-label={label}
      min={min}
      max={max}
      step={5}
      value={v}
      onInput={(e) => set(Number(e.currentTarget.value))}
    />
    <output>{v}</output>
  </span>
);

// The desktop app's translucent window (lib/glass); a browser never shows it.
function Glass({ st }: { st: Settings }) {
  const d = desktopGlass(window as Parameters<typeof desktopGlass>[0]);
  const [g, setG] = useState<GlassState | null>(null);
  useEffect(() => void d?.get().then(setG, () => setG(null)), []);
  const [level, setLevel] = useState(() => levelOf(st));
  useEffect(() => setLevel(levelOf(st)), [st]);
  const t = useRef<{ id: number; v: number } | null>(null);
  const flush = () => {
    const p = t.current;
    if (!p) return;
    clearTimeout(p.id);
    t.current = null;
    setSetting("ui.transparency_level", String(p.v)).then(
      () => loadSettings(),
      (e) => say("Warning: transparency is kept on this device only (" + why(e) + ")"),
    );
  };
  useEffect(() => flush, []);
  if (!d || !g?.supported) return null;
  const flip = (on: boolean) =>
    d
      .set(on)
      .then(
        () => (
          setSetting("ui.transparency", on ? "on" : "off").catch(() => {}),
          d.get().then((n) => (setG(n), showGlass(n.active)))
        ),
        failed("Could not change transparency"),
      );
  const move = (n: number) => {
    setLevel(n);
    applyLevel(n);
    if (t.current) clearTimeout(t.current.id);
    t.current = { id: window.setTimeout(flush, 300), v: n };
  };
  const on = g.on && !g.reduce;
  return (
    <Box t="Window">
      <SRow
        id="set-glass"
        t="Translucent window"
        d={
          g.reduce
            ? "Off while the system's Reduce transparency is on."
            : "The window's ground lets the desktop show through. Cards and panels stay solid."
        }
      >
        {g.reduce ? <span class="badge">off</span> : <Switch label="Translucent window" on={on} set={flip} />}
      </SRow>
      {on && (
        <SRow t="Transparency" d="How solid the tint over the desktop is. Lower lets more of it through.">
          <Range label="Transparency" min={40} max={95} v={level} set={move} />
        </SRow>
      )}
    </Box>
  );
}
