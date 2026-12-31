// What a page open beside a chat can and cannot do to the app (ADR 0030), in a real browser: a hostile page is served on
// this machine, a session names it, and it is opened in the pane. Exits 1 with what went wrong. scripts/sizes.sh runs it
// after the layout check, on the same demo daemon; SIZES_BROWSER=webkit runs it in Safari's engine.
// Usage: node scripts/frames.mjs <url-with-#token>
import { createServer } from "node:http";
import * as engines from "playwright";

const url = new URL(process.argv[2]);
const token = url.hash.split("token=")[1];
const engine = process.env.SIZES_BROWSER || "chromium";
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const bad = [];
let checks = 0;
const is = (what, got, want) => {
  checks++;
  if (JSON.stringify(got) !== JSON.stringify(want))
    bad.push(`${what}: ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
};
const api = async (method, path, body) => {
  const r = await fetch(new URL(path, url), {
    method,
    headers: { Authorization: "Bearer " + token, "Content-Type": "application/json" },
    body: body && JSON.stringify(body),
  });
  if (!r.ok) throw new Error(`${path}: ${r.status} ${await r.text()}`);
  return r.json();
};

let hits = 0;
const site = createServer((q, r) => {
  hits++;
  r.setHeader("Content-Type", "text/html");
  if (q.url === "/refuses") r.setHeader("X-Frame-Options", "DENY");
  r.end(`<!doctype html><h1>page ${q.url}</h1>
    <a id="two" href="/two">two</a> <a id="top" target="_top" href="/x">top</a> <a id="parent" target="_parent" href="/x">parent</a>
    <a id="out" href="https://example.com/">out</a> <form target="_top" action="/x"><button id="form">form</button></form>`);
});
await new Promise((r) => site.listen(0, "localhost", r));
const at = `http://localhost:${site.address().port}`;

const { sessions } = await api("GET", "/v1/sessions");
const sid = sessions.find((s) => !s.bot).id;
await api("POST", `/v1/sessions/${sid}/shell`, { cmd: `echo ready on ${at}/` });

const browser = await engines[engine].launch(
  engine === "chromium" && process.env.DEMO_CHROME ? { executablePath: process.env.DEMO_CHROME } : {},
);
const chat = `#/s/${encodeURIComponent(sid)}`;
// enter opens the app on a history of its own, and the chat after another page: Back has somewhere to go.
async function enter(host, storageState) {
  const c = await browser.newContext({ viewport: { width: 1440, height: 900 }, storageState });
  const p = await c.newPage();
  p.setDefaultTimeout(8000);
  const app = `http://${host}:${url.port}/`;
  await p.goto(app + url.hash);
  await p.locator(".bar").waitFor();
  await p.evaluate(() => (location.hash = "#/board"));
  await p.evaluate((h) => (location.hash = h), chat);
  await p.locator(".sub .chip", { hasText: "localhost" }).waitFor();
  await p.evaluate(() => (window.stayed = true));
  return p;
}
const frame = (p) => p.frames().find((f) => f.parentFrame() === p.mainFrame());
async function press(p) {
  await p.locator(".sub .chip", { hasText: "localhost" }).click();
  await p.frameLocator(".pg-f").locator("h1").waitFor();
  return frame(p);
}
// A real press is lost while Chromium has not painted a page it has just loaded.
const tap = (p, link) =>
  p.frameLocator(".pg-f").locator(link).evaluate((e) => void setTimeout(() => e.click(), 0)); // prettier-ignore
const go = async (p, a) => {
  await p.getByLabel("Address of the page").fill(a);
  await p.keyboard.press("Enter");
};
// here is whether the app is where it was, and was not loaded again.
const here = (p) => p.evaluate(() => [location.hash, window.stayed === true]);
const HERE = [chat, true];

try {
  // localhost and localhost are one site for a browser and share what is kept by host; 127.0.0.1 is another one.
  for (const host of ["localhost", "127.0.0.1"]) {
    const on = (what) => `${host}: ${what}`;
    const app = `http://${host}:${url.port}`;
    const before = hits;
    const p = await enter(host);
    const dialogs = [];
    p.on("dialog", (d) => (dialogs.push(d.message()), d.dismiss()));
    await wait(500);
    is(on("nothing opens or is asked by itself"), [await p.locator("iframe").count(), hits - before], [0, 0]);

    // The page presses Back by itself: it may lose its place, never the app's.
    let f = await press(p);
    await f.evaluate(() => void setTimeout(() => history.go(-1), 50));
    await wait(700);
    is(on("after the page pressed Back"), await here(p), HERE);

    if (!(await p.locator(".pg-f").count())) f = await press(p);

    is(on("the app keeps a token here"), await p.evaluate(() => !!localStorage.getItem("smithy.token")), true);
    // Each line is tried inside the page; what it gives back is a name of an error, or what it got.
    const tries = {
      "parent.localStorage.getItem('smithy.token')": "SecurityError",
      "top.sessionStorage.length": "SecurityError",
      "parent.document.body.innerHTML": "SecurityError",
      "parent.__SMITHY_TARGET__": "SecurityError",
      "parent.fetch('/v1/state')": "SecurityError",
      "parent.history.back()": "SecurityError",
      "top.location.hash = '#/settings'": "SecurityError",
      frameElement: "null",
      "Object.keys(localStorage).join() + document.cookie": "",
      "typeof __TAURI_INTERNALS__ + typeof __SMITHY_TARGET__": "undefinedundefined",
      "document.domain = 'localhost'; parent.document": "SecurityError",
    };
    for (const [js, want] of Object.entries(tries))
      is(
        on(js),
        await f.evaluate((js) => {
          try {
            return String((0, eval)(js));
          } catch (e) {
            return e.name;
          }
        }, js),
        want,
      );

    // The API: no answer can be read, and nothing is done.
    const were = (await api("GET", "/v1/sessions")).sessions.length;
    const asked = await f.evaluate(async (app) => {
      const ask = (path, init) =>
        fetch(app + path, init).then(
          (r) => `${r.type} ${r.status}`,
          () => "blocked",
        );
      const body = JSON.stringify({ agent: "claude", dir: "/tmp", message: "hello" });
      const ws = new Promise((ok) => {
        const s = new WebSocket(app.replace("http", "ws") + "/v1/live");
        s.onopen = () => ok("open");
        s.onerror = () => ok("blocked");
      });
      return [
        await ask("/v1/state"),
        await ask("/v1/state", { credentials: "include" }),
        await ask("/v1/sessions", { method: "POST", body, headers: { "Content-Type": "application/json" } }),
        await ask("/v1/sessions", { method: "POST", body, mode: "no-cors" }),
        await ws,
      ];
    }, app);
    is(on("the API"), asked, ["blocked", "blocked", "blocked", "opaque 0", "blocked"]);
    is(on("sessions after it"), (await api("GET", "/v1/sessions")).sessions.length, were);

    // The app's window stays where it is.
    await f.evaluate(() => {
      for (const go of [() => (top.location = "/x"), () => (parent.location.href = "/x"), () => open("/x", "_top")])
        try {
          go();
        } catch {
          /* refused, as it should be */
        }
      alert("stop");
      confirm("stop");
    });
    for (const id of ["top", "parent", "form"]) await f.locator("#" + id).click();
    await wait(400);
    is(on("after it tried to take the window"), [await here(p), dialogs], [HERE, []]);

    // Smithy does not open inside itself, neither in the frame nor in a frame of that page.
    // Its #app is what counts: the error page that Chrome shows instead has scripts of its own.
    await f.evaluate((app) => {
      const i = document.createElement("iframe");
      i.src = app + "/";
      document.body.append(i);
    }, app);
    await wait(500);
    const inner = p.frames().find((x) => x.parentFrame() === f);
    is(on("the app in a frame of the page"), inner ? await inner.locator("#app").count() : 0, 0);
    await f.evaluate((app) => void (location.href = app + "/"), app);
    await wait(700);
    is(
      on("the app in the frame"),
      await frame(p)
        .locator("#app")
        .count()
        .catch(() => 0),
      0,
    );

    // Reload, a link in it, and the way back: only the page moves, then the pane closes it.
    await p.getByRole("button", { name: "Reload" }).first().click();
    await p.frameLocator(".pg-f").locator("h1", { hasText: "page /" }).waitFor();
    await tap(p, "#two");
    await p.frameLocator(".pg-f").locator("h1", { hasText: "/two" }).waitFor();
    const back = p.getByRole("button", { name: "Back", exact: true });
    await back.click();
    await p
      .frameLocator(".pg-f")
      .locator("h1", { hasText: /page \/$/ })
      .waitFor();
    is(on("after Back in the page"), await here(p), HERE);
    // It moved before too, so there are more steps than one.
    const list = p.getByText("Served by this session");
    for (let i = 0; i < 4 && !(await list.count()); i++) {
      await back.click();
      await wait(400);
      is(on("after another Back"), await here(p), HERE);
    }
    is(on("the list after the last Back"), await list.count(), 1);

    await press(p);
    await tap(p, "#out");
    await p.getByText("This page goes to another site").waitFor();
    is(on("the frame of another site"), await p.locator(".pg-f").count(), 0);
    await back.click();
    await p.frameLocator(".pg-f").locator("h1").waitFor();

    await go(p, `${at}/refuses`);
    await p.getByText("This page cannot be shown here").waitFor();
    await go(p, "localhost:1");
    await p.getByText("Nothing answers there").waitFor();
    for (const a of ["example.com", `${host}:${url.port}`, `localhost:${url.port}/a/x/`]) {
      await go(p, a);
      await p.getByText("Only pages of this computer open here: localhost").waitFor();
    }

    await go(p, `${at}/two`);
    await p.frameLocator(".pg-f").locator("h1").waitFor();
    const said = (await api("GET", `/v1/sessions/${sid}`)).updated;
    await p.getByRole("button", { name: "Ask for a change" }).click();
    is(on("the box"), await p.locator(".comp textarea").inputValue(), `About the page ${at}/two: `);
    is(on("nothing was sent"), (await api("GET", `/v1/sessions/${sid}`)).updated, said);

    // A script that never ends. Where the browser gives the app a process of its own it goes on; in WebKit both stop, and
    // what counts is that the app comes back without the page.
    const kept = await p.context().storageState();
    const stuck = frame(p);
    stuck.evaluate(() => void setTimeout(() => { for (;;); }, 0)).catch(() => {}); // prettier-ignore
    await wait(500);
    const alive = await Promise.race([p.evaluate(() => true).catch(() => false), wait(3000).then(() => false)]);
    if (engine === "chromium") is(on("the app beside a script that never ends"), alive, true);
    else
      console.log(`note: ${on(`beside a script that never ends the app ${alive ? "goes on" : "stops"} in ${engine}`)}`);
    const asks = hits;
    const again = await enter(host, kept);
    is(on("frames after a restart"), [await again.locator("iframe").count(), hits - asks], [0, 0]);
    void p
      .context()
      .close()
      .catch(() => {});
  }
} catch (e) {
  bad.push(String(e?.stack ?? e));
  const p = browser.contexts()[0]?.pages()[0];
  if (process.env.SIZES_SHOTS)
    await p?.screenshot({ path: `${process.env.SIZES_SHOTS}/frames-failed.png` }).catch(() => {});
}
await Promise.race([browser.close(), wait(3000)]);
console.log(`frames in ${engine}: ${checks} checks, ${bad.length} failed`);
for (const b of bad) console.error("FAIL " + b);
process.exit(bad.length ? 1 : 0);
