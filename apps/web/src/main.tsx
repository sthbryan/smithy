import { render } from "preact";
import { lazy, Suspense } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import "./theme/temper.css";
import "./kit/kit.css";
import "./glass.css";
import { getTarget, initAuth, onOtherTab, settle } from "./lib/auth";
import { DENIED_EVENT } from "./lib/transport";
import type { AppAuth } from "./lib/target";
import { checkVersion, VERSION_EVENT, type VersionSkew } from "./lib/version";
import { status } from "./lib/client";
import { initTheme } from "./lib/theme";
import { Mark } from "./components/mark";

// The first load is the ground, the bar and the check of who you are; the frame and what is in it
// come right behind, asked for at once so nothing waits twice.
const frame = import("./shell/frame");
const Frame = lazy(() => frame);
const GateView = lazy(() => import("./components/gate"));
// The desktop app's small window is this page with one thing in it (lib/small).
const Small = lazy(() => import("./shell/small"));

type Auth =
  | { state: "checking" }
  | { state: "ok" }
  | { state: "denied" }
  | { state: "down"; error: string }
  | AppAuth
  | VersionSkew;

// ask is that check: the app build's own (lib/target), else whether the daemon takes this page's token. Its answer
// is settled (lib/auth): taken, this browser remembers it; refused, it is forgotten and the page says so.
const ask = (): Promise<Auth> =>
  (import.meta.env.MODE === "app"
    ? import("./lib/target").then((m): Promise<Auth> => m.appAuth())
    : status("/v1/state").then((c): Auth | Promise<Auth> => {
        if (c === 401 && settle(false)) return ask();
        if (c === 200) settle(true);
        return c === 200 ? { state: "ok" } : c === 401 ? { state: "denied" } : { state: "down", error: `HTTP ${c}` };
      })
  ).catch((e): Auth => ({ state: "down", error: String(e) }));

// useAuth is the first check, and again, which asks once more where the page stands: the gate goes on from there
// with no load. The daemon has to run this build's version too (GET /v1/hello, read on connect and again whenever it
// answers 426), and a version skew wins. A 401 later checks once more, so a session that ended shows it too.
function useAuth(first: Auth) {
  const [a, put] = useState(first);
  const now = useRef(a.state);
  const set = (n: Auth) =>
    put((p) => {
      const to = p.state === "version" ? p : n;
      now.current = to.state;
      return to;
    });
  const again = async () => {
    if (import.meta.env.MODE === "app") await import("./lib/target").then((m) => m.locate(true));
    const n = (await checkVersion(getTarget().base)) ?? (await ask());
    now.current = n.state;
    put(n);
    return n;
  };
  useEffect(() => {
    const skew = () => void checkVersion(getTarget().base).then((s) => s && set(s));
    if (first.state === "checking") (skew(), void ask().then(set));
    addEventListener(VERSION_EVENT, skew);
    const off = () => removeEventListener(VERSION_EVENT, skew);
    if (import.meta.env.MODE === "app") return off;
    // Only a page that was in asks again, one at a time; a refusal then starts it clean, at the gate.
    let asking = false;
    const denied = () => {
      if (now.current !== "ok" || asking) return;
      asking = true;
      status("/v1/state").then(
        (c) => (c === 401 ? (settle(false), location.reload()) : (asking = false)),
        () => (asking = false),
      );
    };
    addEventListener(DENIED_EVENT, denied);
    const tabs = onOtherTab(
      () => location.reload(),
      () => now.current === "denied" && location.reload(),
    );
    return () => (off(), tabs(), removeEventListener(DENIED_EVENT, denied));
  }, []);
  return [a, again] as const;
}

// The gate stays until it has gone by itself: what opens after it comes in under it, once it says so (open).
function App({ first }: { first: Auth }) {
  const [auth, again] = useAuth(first);
  const [open, setOpen] = useState(false);
  const gate = useRef<Auth | null>(null);
  const ok = auth.state === "ok";
  if (!ok && auth.state !== "checking") gate.current = auth;
  const empty = (
    <div class="app">
      <header class="bar" data-tauri-drag-region>
        <div class="l">
          <div class="cps">
            <span class="cb brand">
              <span class="logo">
                <Mark />
              </span>
            </span>
          </div>
        </div>
      </header>
    </div>
  );
  if (auth.state === "checking") return empty;
  return (
    <>
      {ok && (open || !gate.current) && (
        <Suspense key="in" fallback={gate.current ? null : empty}>
          <Frame />
        </Suspense>
      )}
      {gate.current && (
        <Suspense key="gate" fallback={<div class="app" />}>
          <GateView
            auth={gate.current}
            ok={ok}
            again={again}
            open={() => setOpen(true)}
            gone={() => ((gate.current = null), setOpen(false))}
          />
        </Suspense>
      )}
    </>
  );
}

initTheme();
// Geist arrives after the app is on screen (theme/fonts.css): the first paint never waits on it.
const show = (first: Auth = { state: "checking" }) => (
  render(
    import.meta.env.MODE === "app" && "__SMITHY_SMALL__" in window ? (
      <Suspense fallback={<div class="app" />}>
        <Small />
      </Suspense>
    ) : (
      <App first={first} />
    ),
    document.getElementById("app")!,
  ),
  void import("./theme/fonts.css")
);
// The app build finds its daemon first (lib/target, off the daemon build's first load).
if (import.meta.env.MODE === "app") import("./lib/target").then((m) => m.initApp().then(show));
else {
  initAuth();
  show();
}

if (import.meta.env.PROD && "serviceWorker" in navigator)
  navigator.serviceWorker.register(import.meta.env.BASE_URL + "sw.js").catch(() => {});
