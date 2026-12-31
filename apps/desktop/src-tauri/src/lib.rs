// smithy desktop (ADR 0024): one window running the bundled web app, or a small one in its place (small.rs). With this machine's daemon
// (the hub) it lists every saved server in the sidebar and switches between them in place, as
// `smithy web` does; without one it talks to the servers the app paired itself. The web app
// reaches its daemon through the http and websocket plugins (bridge.js). While the app runs, a
// watcher raises a native notification for each new inbox notice; the tray keeps it running.
#[cfg(target_os = "macos")]
mod cue;
pub mod glass;
#[cfg(target_os = "macos")]
mod hotkey;
pub mod hub;
pub mod join;
pub mod keys;
pub mod local;
#[cfg(target_os = "macos")]
mod macnotify;
pub mod servers;
#[cfg(target_os = "macos")]
mod sign;
pub mod small;
#[cfg(target_os = "macos")]
mod speech;
pub mod talk;
#[cfg(target_os = "macos")]
mod talkmac;
pub mod watch;

use hub::Hub;
use servers::Server;
use std::collections::HashMap;
use std::path::PathBuf;
use std::sync::Mutex;
use std::time::Duration;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Manager, RunEvent, WebviewUrl, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_deep_link::DeepLinkExt;
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_http::reqwest;
#[cfg(not(target_os = "macos"))]
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_updater::UpdaterExt;

const BRIDGE: &str = include_str!("../../bridge.js");
const ZOOM: &str = include_str!("../../zoom.js");
const POLL: Duration = Duration::from_secs(10);

struct Shell {
    path: PathBuf,
    file: Mutex<servers::File>,
    hub: Mutex<Option<Hub>>,
    names: Mutex<Vec<String>>,
    // why is the reason this computer's daemon did not start, "" when it did or was not asked to.
    why: Mutex<String>,
    // older is what the smithy installed here is when the app brings a newer one and so did not start
    // it (local::older), else null.
    older: Mutex<serde_json::Value>,
    // start is where the look for this computer's daemon is, when the app opens.
    start: Mutex<Start>,
    // notes is what the last setup had to say besides ok, until the window that opens after it asks.
    notes: Mutex<serde_json::Value>,
    // glass is whether the open window shows the material (glass.rs).
    glass: Mutex<bool>,
    // full is whether the full window filled the screen when the small one took its place.
    full: Mutex<bool>,
}

// Start is the look for this computer's daemon when the app opens: a window that comes before it ends
// (Late) says "Starting smithy" and is told what was found.
#[derive(Clone, Copy, PartialEq)]
enum Start {
    Looking,
    Late,
    Done,
}

// Found is what that look gives: the daemon, else why it did not start or the older smithy that was
// not started.
#[derive(Default)]
struct Found {
    hub: Option<Hub>,
    why: String,
    older: serde_json::Value,
}

// init_script is what the window runs before the web app: its target (the token stays in the
// window's memory, never in its storage), the bridge that swaps in the plugins' fetch and
// WebSocket, and the page's size (zoom.js). Windows runs it in every frame, and an artifact's frame is code an agent wrote (ADR
// 0028): only the top one gets the token.
pub fn init_script(base: &str, token: &str, glass: bool) -> String {
    let target = serde_json::json!({ "base": base, "token": token });
    let bar = if cfg!(target_os = "macos") {
        "overlay"
    } else {
        "native"
    };
    format!(
        "if (window === window.top) {{\nwindow.__SMITHY_TARGET__ = {target};\nwindow.__SMITHY_SHELL__ = {{\"titlebar\":\"{bar}\",\"glass\":{glass}}};\n{BRIDGE}\n{ZOOM}\n}}"
    )
}

// small_script is that for the small window, which shows the same server as the full one: a window of its own starts
// with nothing picked.
fn small_script(base: &str, token: &str, glass: bool, server: &str) -> String {
    let server = serde_json::json!(server);
    format!(
        "{}\nif (window === window.top) {{\nwindow.__SMITHY_SMALL__ = true;\ntry {{ sessionStorage.setItem('smithy.server', {server}) }} catch (e) {{}}\n}}",
        init_script(base, token, glass)
    )
}

fn client() -> reqwest::Client {
    reqwest::Client::builder()
        .timeout(Duration::from_secs(10))
        .build()
        .expect("http client")
}

async fn get_json(base: &str, token: &str, path: &str) -> Option<serde_json::Value> {
    let r = client()
        .get(format!("{base}{path}"))
        .bearer_auth(token)
        .send()
        .await
        .ok()?;
    if !r.status().is_success() {
        return None;
    }
    serde_json::from_slice(&r.bytes().await.ok()?).ok()
}

async fn post_json(
    base: &str,
    token: Option<&str>,
    path: &str,
    body: serde_json::Value,
) -> Result<serde_json::Value, String> {
    let mut req = client()
        .post(format!("{base}{path}"))
        .header("Content-Type", "application/json")
        .body(body.to_string());
    if let Some(t) = token {
        req = req.bearer_auth(t);
    }
    let r = req.send().await.map_err(|e| format!("{base}: {e}"))?;
    let status = r.status();
    let j: serde_json::Value = r
        .bytes()
        .await
        .ok()
        .and_then(|b| serde_json::from_slice(&b).ok())
        .unwrap_or_default();
    if status.is_success() {
        Ok(j)
    } else {
        Err(format!(
            "{base}: {}",
            j["error"].as_str().unwrap_or(status.as_str())
        ))
    }
}

async fn alive(h: &Hub) -> bool {
    get_json(&h.base, &h.token, "/v1/hello").await.is_some()
}

// running_hub is this machine's daemon when it answers.
async fn running_hub() -> Option<Hub> {
    let h = hub::read(&hub::smithy_home()?)?;
    alive(&h).await.then_some(h)
}

// find_hub is this machine's daemon: the one that runs, else one it starts with the installed smithy
// unless the person chose another computer. An installed smithy older than the one the app carries is
// never started: the first screen offers to update it.
async fn find_hub(app: &AppHandle, f: &servers::File) -> Found {
    let hub = running_hub().await;
    if hub.is_some() || !f.starts_local() {
        return Found {
            hub,
            ..Default::default()
        };
    }
    let Some(bin) = hub::smithy_bin(&f.bin) else {
        return Found::default();
    };
    if let Some(cli) = bundled_cli(app) {
        let b = bin.clone();
        let older =
            tauri::async_runtime::spawn_blocking(move || local::older(&cli, &b, CHECK_LIMIT))
                .await
                .unwrap_or_default();
        if !older.is_null() {
            return Found {
                older,
                ..Default::default()
            };
        }
    }
    match start_hub(bin).await {
        Ok(h) => Found {
            hub: Some(h),
            ..Default::default()
        },
        Err(why) => Found {
            why,
            ..Default::default()
        },
    }
}

// keep_found puts what find_hub gave where the window and the tray read it.
fn keep_found(app: &AppHandle, found: Found) {
    let st = shell(app);
    *st.why.lock().unwrap() = found.why;
    *st.older.lock().unwrap() = found.older;
    *st.hub.lock().unwrap() = found.hub;
}

// open_first opens the window the app starts with. It waits a moment for this computer's daemon, so the
// window opens on it; a start that takes longer does not hold the window back.
fn open_first(app: &AppHandle) -> tauri::Result<()> {
    let (tx, rx) = std::sync::mpsc::channel();
    let h = app.clone();
    tauri::async_runtime::spawn(async move {
        let f = shell(&h).file.lock().unwrap().clone();
        let found = find_hub(&h, &f).await;
        keep_found(&h, found);
        let late = std::mem::replace(&mut *shell(&h).start.lock().unwrap(), Start::Done);
        let _ = tx.send(());
        refresh_tray(h.clone()).await;
        if late == Start::Late {
            let a = h.clone();
            let _ = h.run_on_main_thread(move || tell(&a));
        }
    });
    let _ = rx.recv_timeout(OPEN_AFTER);
    {
        let st = shell(app);
        let mut start = st.start.lock().unwrap();
        if *start == Start::Looking {
            *start = Start::Late;
        }
    }
    open_main(app)
}

// start_hub starts the daemon (smithy daemon --bg: it lives as daemon.mode says) and waits a few
// seconds for it to answer, else says why it does not.
async fn start_hub(bin: PathBuf) -> Result<Hub, String> {
    let home = hub::smithy_home().ok_or("This computer has no home folder.")?;
    let from = local::log_size(&home);
    let (ok, said) = tauri::async_runtime::spawn_blocking(move || {
        let mut c = local::command(&bin);
        c.args(["daemon", "--bg"]);
        local::told(c, RUN_LIMIT)
    })
    .await
    .map_err(|e| e.to_string())??;
    for _ in 0..if ok { 20 } else { 1 } {
        if let Some(h) = running_hub().await {
            return Ok(h);
        }
        tokio::time::sleep(Duration::from_millis(250)).await;
    }
    Err(local::why_not(&home, from, &said))
}

// RUN_LIMIT is how long starting or stopping the daemon may take: more than the two minutes the CLI
// waits for one that is alive to listen and the 5 seconds a slow shell takes to say its PATH.
const RUN_LIMIT: Duration = Duration::from_secs(150);
// SETUP_LIMIT is how long installing smithy on this computer may take before the app gives up: that
// start and a download of the skills.
const SETUP_LIMIT: Duration = Duration::from_secs(300);
// CHECK_LIMIT is how long comparing the installed smithy with the bundled one may take. Each may run for
// the first time, which macOS holds while it checks it.
const CHECK_LIMIT: Duration = Duration::from_secs(40);
// OPEN_AFTER is how long the window waits for this computer's daemon before it opens without it.
const OPEN_AFTER: Duration = Duration::from_secs(2);

fn bundled_cli(app: &AppHandle) -> Option<PathBuf> {
    local::bundled(&app.path().resource_dir().ok()?)
}

fn installed_cli(app: &AppHandle) -> Option<PathBuf> {
    hub::smithy_bin(&shell(app).file.lock().unwrap().bin)
}

// local_state is what the page asks before it offers this computer: whether its daemon answers, smithy
// is installed, the app carries it, the app may start it, and why the last start failed.
#[tauri::command]
async fn local_state(app: AppHandle) -> serde_json::Value {
    let running = running_hub().await.is_some();
    let st = shell(&app);
    serde_json::json!({
        "running": running,
        "installed": installed_cli(&app).is_some(),
        "bundled": bundled_cli(&app).is_some(),
        "on": st.file.lock().unwrap().starts_local(),
        "why": *st.why.lock().unwrap(),
        "older": *st.older.lock().unwrap(),
        "starting": *st.start.lock().unwrap() != Start::Done,
    })
}

fn keep(app: &AppHandle, change: impl FnOnce(&mut servers::File)) -> Result<(), String> {
    let st = shell(app);
    let mut f = st.file.lock().unwrap();
    change(&mut f);
    servers::save(&st.path, &f).map_err(|e| e.to_string())
}

// set_local keeps whether the app starts this computer's daemon.
#[tauri::command]
fn set_local(app: AppHandle, on: bool) -> Result<(), String> {
    keep(&app, |f| f.local = Some(on))
}

// check_local is what the bundled smithy says of the one installed here (local::check); null without both.
// The page asks before it offers to put the app's own version in place of a newer one.
#[tauri::command]
async fn check_local(app: AppHandle) -> serde_json::Value {
    let (Some(cli), Some(bin)) = (bundled_cli(&app), installed_cli(&app)) else {
        return serde_json::Value::Null;
    };
    tauri::async_runtime::spawn_blocking(move || local::check(&cli, &bin, CHECK_LIMIT))
        .await
        .unwrap_or_default()
}

// use_local is "Use smithy on this computer", "Update it for me" and Start: the bundled CLI installs
// itself and starts its daemon (an app built without one starts the installed smithy). The page then
// asks for it (target) and goes on. It answers with what `setup machine --json` said. A newer smithy stays
// unless replace, which is the page's "Put <this version> on this computer".
#[tauri::command]
async fn use_local(app: AppHandle, force: bool, replace: bool) -> serde_json::Value {
    let said = match (bundled_cli(&app), installed_cli(&app)) {
        (Some(bin), _) => tauri::async_runtime::spawn_blocking(move || {
            local::setup(&bin, force, replace, SETUP_LIMIT)
        })
        .await
        .unwrap_or_else(|e| local::failed(&e.to_string())),
        (None, Some(_)) => serde_json::json!({ "ok": true }),
        (None, None) => local::failed(local::NO_CLI),
    };
    if said["ok"] != true {
        return said;
    }
    let bin = said["bin"].as_str().unwrap_or_default().to_string();
    if let Err(e) = keep(&app, |f| {
        f.local = Some(true);
        if !bin.is_empty() {
            f.bin = bin;
        }
    }) {
        return local::failed(&e);
    }
    let f = shell(&app).file.lock().unwrap().clone();
    let found = find_hub(&app, &f).await;
    let (ok, why) = (found.hub.is_some(), found.why.clone());
    keep_found(&app, found);
    if !ok {
        return local::failed(if why.is_empty() { local::NO_CLI } else { &why });
    }
    *shell(&app).notes.lock().unwrap() = said["warnings"].clone();
    refresh_tray(app.clone()).await;
    said
}

// target tells the page which server it is on now. What the window was built with (init_script) is as old
// as the window, so a page that loads again, or had none, asks. The answer goes to the top page alone
// (tell): a command's own answer could be read by an artifact's frame on Windows.
#[tauri::command]
fn target(app: AppHandle) {
    tell(&app);
}

// setup_notes gives, once, what the last setup warned about: a list, or null.
#[tauri::command]
fn setup_notes(app: AppHandle) -> serde_json::Value {
    std::mem::take(&mut *shell(&app).notes.lock().unwrap())
}

// use_link is "Connect to another computer" with a pair link: the app pairs with it and keeps it, and the page
// goes on with it. With a daemon here it answers with the name to see it by through that one, else "".
#[tauri::command]
async fn use_link(app: AppHandle, link: String) -> Result<String, String> {
    let name = add_from_link(&app, link.trim()).await?;
    set_local(app.clone(), false)?;
    refresh_tray(app.clone()).await;
    if hub_of(&app).is_some() {
        return Ok(name);
    }
    keep(&app, |f| f.last = name)?;
    Ok(String::new())
}

// open_outside opens a link of the page in the user's own browser (or mail program).
fn open_outside(url: &tauri::Url) {
    if !outside(url) {
        return;
    }
    #[cfg(target_os = "macos")]
    let mut c = std::process::Command::new("open");
    #[cfg(windows)]
    let mut c = {
        let mut c = std::process::Command::new("rundll32");
        c.arg("url.dll,FileProtocolHandler");
        c
    };
    #[cfg(not(any(target_os = "macos", windows)))]
    let mut c = std::process::Command::new("xdg-open");
    let c = c.arg(url.as_str()).stdin(std::process::Stdio::null());
    if let Ok(mut child) = c.spawn() {
        std::thread::spawn(move || child.wait());
    }
}

// outside is what a page may hand to the system: the same three kinds of link the web app draws
// (web lib/href.ts), never a file or another program's scheme.
fn outside(url: &tauri::Url) -> bool {
    matches!(url.scheme(), "http" | "https" | "mailto")
}

// stop_daemon is Settings > Servers' Stop: smithy stop, the CLI's own way.
#[tauri::command]
async fn stop_daemon(app: AppHandle) -> Result<(), String> {
    let bin = installed_cli(&app).ok_or("Smithy is not installed on this computer")?;
    let (ok, said) = tauri::async_runtime::spawn_blocking(move || {
        let mut c = local::command(&bin);
        c.arg("stop");
        local::told(c, RUN_LIMIT)
    })
    .await
    .map_err(|e| e.to_string())??;
    if ok { Ok(()) } else { Err(said.trim().into()) }
}

fn shell(app: &AppHandle) -> tauri::State<'_, Shell> {
    app.state::<Shell>()
}

fn hub_of(app: &AppHandle) -> Option<Hub> {
    shell(app).hub.lock().unwrap().clone()
}

fn device_name() -> String {
    let host = std::process::Command::new("hostname")
        .output()
        .ok()
        .and_then(|o| String::from_utf8(o.stdout).ok())
        .map(|h| h.trim().split('.').next().unwrap_or("").to_string())
        .unwrap_or_default();
    if host.is_empty() {
        "desktop".into()
    } else {
        format!("{host} desktop")
    }
}

// target_of is the server the window is on: this computer's daemon, else the last used one the app paired,
// and none ("") while the daemon is still looked for.
fn target_of(app: &AppHandle) -> (String, String) {
    match hub_of(app) {
        Some(h) => (h.base, h.token),
        None if *shell(app).start.lock().unwrap() != Start::Done => Default::default(),
        None => {
            let f = shell(app).file.lock().unwrap().clone();
            f.current()
                .map(|s| (s.base.clone(), s.token.clone()))
                .unwrap_or_default()
        }
    }
}

// tell gives the page the server it is on now. The first screen goes on with it in place, with no cut, and a
// page that was on another one loads again.
fn tell(app: &AppHandle) {
    let (base, token) = target_of(app);
    if let Some(w) = app.get_webview_window(small::LABEL) {
        let _ = w.eval(hub::found_script(&base, &token));
    }
    match app.get_webview_window("main") {
        Some(w) => {
            let _ = w.eval(hub::found_script(&base, &token));
        }
        None => {
            let _ = open_main(app);
        }
    }
}

// glass_wanted is whether a window opens with the material.
fn glass_wanted(app: &AppHandle) -> bool {
    let pref = shell(app).file.lock().unwrap().glass;
    glass::wanted(pref, glass::OS, glass::reduce_transparency())
}

// open_main shows the full window, on target_of's server, and puts the small one away. A window that is already open
// is only shown.
fn open_main(app: &AppHandle) -> tauri::Result<()> {
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.show();
        let _ = w.unminimize();
        let done = w.set_focus();
        small::close(app);
        return done;
    }
    let (base, token) = target_of(app);
    let want = glass_wanted(app);
    let w = WebviewWindowBuilder::new(app, "main", WebviewUrl::App("index.html".into()))
        .title("Smithy")
        .inner_size(1280.0, 820.0)
        .min_inner_size(900.0, 600.0)
        // Transparent wherever the choice is offered, on or off: the material then comes and goes
        // on this window (set_glass) and switching never rebuilds it or restarts the app.
        .transparent(glass::supported(glass::OS))
        // The page takes dropped images itself; the window's own handler would keep them from it.
        .disable_drag_drop_handler()
        .on_new_window(|url, _| {
            open_outside(&url);
            tauri::webview::NewWindowResponse::Deny
        })
        .initialization_script(init_script(&base, &token, want));
    // macOS: no title bar of its own; the traffic lights sit over the page's top-left corner, on the
    // centre line of the page's bar (37px down: macOS draws them 2px over the y it is given), which carries data-tauri-drag-region. Windows and Linux
    // keep native decorations.
    #[cfg(target_os = "macos")]
    let w = w
        .title_bar_style(tauri::TitleBarStyle::Overlay)
        .hidden_title(true)
        .traffic_light_position(tauri::LogicalPosition::new(18.0, 39.0));
    let w = w.build()?;
    // Without the material (Windows 10) the page stays opaque: it asks glass_state after load.
    *shell(app).glass.lock().unwrap() = want && glass::apply(&w);
    Ok(())
}

// switch points the window at a server: through the hub in place (the web's own switch), or,
// with no hub, by telling the page of another paired server.
fn switch(app: &AppHandle, name: &str) {
    if hub_of(app).is_some() {
        if let Some(w) = app.get_webview_window("main") {
            let _ = w.eval(hub::switch_script(name));
            let _ = w.show();
            let _ = w.set_focus();
        }
        return;
    }
    let _ = keep(app, |f| f.last = name.to_string());
    tell(app);
    let _ = open_main(app);
}

// open_notice is a click on a notification: the window comes forward on what it was about.
#[cfg(target_os = "macos")]
fn open_notice(app: &AppHandle, id: i64) {
    let _ = open_main(app);
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.eval(watch::open_script(id));
    }
}

// server_names is the tray's list: the hub's saved servers ("" is this machine), else the
// app's own.
async fn server_names(app: &AppHandle) -> Vec<String> {
    match hub_of(app) {
        Some(h) => {
            let mut out = vec![String::new()];
            if let Some(j) = get_json(&h.base, &h.token, "/v1/servers").await {
                for s in j["servers"].as_array().into_iter().flatten() {
                    if let Some(n) = s["name"].as_str() {
                        out.push(n.to_string());
                    }
                }
            }
            out
        }
        None => shell(app)
            .file
            .lock()
            .unwrap()
            .servers
            .iter()
            .map(|s| s.name.clone())
            .collect(),
    }
}

async fn refresh_tray(app: AppHandle) {
    let names = server_names(&app).await;
    *shell(&app).names.lock().unwrap() = names;
    let h = app.clone();
    let _ = app.run_on_main_thread(move || {
        if let Some(tray) = h.tray_by_id("main")
            && let Ok(menu) = tray_menu(&h)
        {
            let _ = tray.set_menu(Some(menu));
        }
    });
}

fn tray_menu(app: &AppHandle) -> tauri::Result<Menu<tauri::Wry>> {
    let menu = Menu::new(app)?;
    menu.append(&MenuItem::with_id(
        app,
        "show",
        "Show Smithy",
        true,
        None::<&str>,
    )?)?;
    menu.append(&MenuItem::with_id(
        app,
        "small",
        "Small window",
        true,
        Some("Alt+Shift+S"),
    )?)?;
    let names = shell(app).names.lock().unwrap().clone();
    if !names.is_empty() {
        menu.append(&PredefinedMenuItem::separator(app)?)?;
    }
    for n in names {
        let label = if n.is_empty() {
            "This machine".to_string()
        } else {
            n.clone()
        };
        menu.append(&MenuItem::with_id(
            app,
            format!("srv:{n}"),
            label,
            true,
            None::<&str>,
        )?)?;
    }
    if hub_of(app).is_none() && installed_cli(app).is_none() {
        menu.append(&MenuItem::with_id(
            app,
            "hint",
            "Install Smithy to run agents on this machine",
            false,
            None::<&str>,
        )?)?;
    }
    menu.append(&PredefinedMenuItem::separator(app)?)?;
    menu.append(&MenuItem::with_id(
        app,
        "update",
        "Check for updates",
        true,
        None::<&str>,
    )?)?;
    menu.append(&MenuItem::with_id(
        app,
        "quit",
        "Quit Smithy",
        true,
        None::<&str>,
    )?)?;
    Ok(menu)
}

fn notify(app: &AppHandle, title: &str, body: &str) {
    notify_about(app, title, body, 0, "");
}

// notify_about is notify for the inbox notice id: a click opens it (0: a click only shows smithy). A new one about
// the same thing takes the place of the last ("": about nothing in particular).
fn notify_about(app: &AppHandle, title: &str, body: &str, id: i64, about: &str) {
    #[cfg(target_os = "macos")]
    {
        let _ = app;
        macnotify::show(title, body, id, about);
    }
    #[cfg(not(target_os = "macos"))]
    let _ = (id, about);
    #[cfg(not(target_os = "macos"))]
    let _ = app.notification().builder().title(title).body(body).show();
}

// NO_UPDATE is what the tray's Check for updates says when there is nothing newer.
const NO_UPDATE: &str = "No newer version of the app is out.";

// update installs a newer app and restarts into it. It comes back when no newer one is out, or with why
// it did not work.
async fn update(app: &AppHandle) -> Result<(), String> {
    let found = match app.updater() {
        Ok(u) => u.check().await,
        Err(e) => Err(e),
    };
    match found {
        Ok(Some(u)) => {
            notify(app, "Smithy", &format!("Installing Smithy {}", u.version));
            match u.download_and_install(|_, _| {}, || {}).await {
                Ok(()) => app.restart(),
                Err(e) => Err(format!("The update did not work: {e}")),
            }
        }
        Ok(None) => Ok(()),
        Err(e) => Err(format!("Could not look for an update: {e}")),
    }
}

// watch looks at the inbox each POLL while the app runs: the hub's (which also keeps its saved
// servers' notices), else each server the app paired.
async fn watch(app: AppHandle) {
    let mut seen: HashMap<String, i64> = HashMap::new();
    loop {
        let hub = hub_of(&app);
        let hubbed = hub.is_some();
        let targets: Vec<(String, String, String)> = match hub {
            Some(h) => vec![(String::new(), h.base, h.token)],
            None => shell(&app)
                .file
                .lock()
                .unwrap()
                .servers
                .iter()
                .map(|s| (s.name.clone(), s.base.clone(), s.token.clone()))
                .collect(),
        };
        for (name, base, token) in targets {
            let Some(j) = get_json(&base, &token, "/v1/notices").await else {
                continue;
            };
            let Ok(list) = serde_json::from_value::<watch::List>(j) else {
                continue;
            };
            let (news, top) = watch::fresh(seen.get(&base).copied(), &list.notices);
            seen.insert(base, top);
            let focused = app
                .get_webview_window("main")
                .and_then(|w| w.is_focused().ok())
                .unwrap_or(false);
            let on = !shell(&app).file.lock().unwrap().quiet;
            for n in news {
                if !watch::native(&n, on, focused) {
                    continue;
                }
                let from = if n.server.is_empty() {
                    name.clone()
                } else {
                    n.server.clone()
                };
                // With no hub the window may be on another server, whose notices have other ids.
                let id = if hubbed { n.id } else { 0 };
                let about = if n.session.is_empty() || n.kind == "decision" || n.kind == "artifact"
                {
                    String::new()
                } else {
                    format!("{from}|{}", n.session)
                };
                notify_about(&app, &watch::title(&from, &n.title), &n.text, id, &about);
            }
        }
        tokio::time::sleep(POLL).await;
    }
}

// add_from_link adds the server a smithy://pair link names and returns its name: saved on the
// hub (which pairs it), else paired and kept by the app.
async fn add_from_link(app: &AppHandle, link: &str) -> Result<String, String> {
    let inv = join::parse(link)?;
    if let Some(h) = hub_of(app) {
        let j = post_json(
            &h.base,
            Some(&h.token),
            "/v1/servers",
            serde_json::json!({ "join": link, "code": "", "name": "" }),
        )
        .await?;
        return Ok(j["name"].as_str().unwrap_or(&inv.name).to_string());
    }
    let mut last = String::from("no route answered");
    for base in &inv.routes {
        match post_json(
            base,
            None,
            "/v1/pair",
            serde_json::json!({ "code": inv.code, "name": device_name() }),
        )
        .await
        {
            Ok(j) => {
                let token = j["token"]
                    .as_str()
                    .ok_or("the server sent no token")?
                    .to_string();
                let st = shell(app);
                let mut f = st.file.lock().unwrap();
                let name = servers::add(
                    &mut f.servers,
                    Server {
                        name: inv.name.clone(),
                        id: inv.id.clone(),
                        base: base.clone(),
                        token,
                    },
                );
                servers::save(&st.path, &f).map_err(|e| e.to_string())?;
                return Ok(name);
            }
            Err(e) => last = e,
        }
    }
    Err(last)
}

// ask_add is the native yes/no before a link adds a server (join::accept); it blocks, so it runs
// off the main thread.
fn ask_add(app: &AppHandle, question: &str) -> bool {
    app.dialog()
        .message(question)
        .title("Add a Smithy server?")
        .kind(MessageDialogKind::Warning)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Add server".into(),
            "Cancel".into(),
        ))
        .blocking_show()
}

fn handle_links(app: &AppHandle, urls: Vec<String>) {
    for u in urls.into_iter().filter(|u| u.starts_with("smithy://pair/")) {
        let app = app.clone();
        tauri::async_runtime::spawn(async move {
            let h = app.clone();
            let link = u.clone();
            let ok = tauri::async_runtime::spawn_blocking(move || {
                join::accept(&link, |q| ask_add(&h, q)).is_some()
            })
            .await
            .unwrap_or(false);
            if !ok {
                return;
            }
            match add_from_link(&app, &u).await {
                Ok(name) => {
                    notify(&app, "Smithy", &format!("Added {name}"));
                    refresh_tray(app.clone()).await;
                    let h = app.clone();
                    let _ = app.run_on_main_thread(move || switch(&h, &name));
                }
                Err(e) => notify(&app, "Smithy could not add the server", &e),
            }
        });
    }
}

// talk_state is Settings > Voice > Talk to type in other apps: whether this app has it (a Mac with a daemon of its
// own, for the sound never leaves the computer), the choice, the keys to pick from, and what macOS does not allow yet.
// forgot is that it did before; asked that it put its question since the app started.
#[tauri::command]
fn talk_state(app: AppHandle) -> serde_json::Value {
    #[cfg(target_os = "macos")]
    let (mac, missing, asked) = (true, talk_missing(&app), talkmac::asked());
    #[cfg(not(target_os = "macos"))]
    let (mac, missing, asked) = (false, "", false);
    let hub = hub_of(&app).is_some();
    let f = shell(&app).file.lock().unwrap().clone();
    let keys = keys::Keys::of(&f.talk_keys);
    #[cfg(target_os = "macos")]
    let warn = talkmac::warning(&keys);
    #[cfg(not(target_os = "macos"))]
    let warn = "";
    let mut pairs: Vec<_> = keys::SUGGESTED
        .iter()
        .map(|id| keys::Keys::of(id))
        .collect();
    if !pairs.contains(&keys) {
        pairs.insert(0, keys.clone());
    }
    let title = |k: &keys::Keys| {
        let n = k.name();
        n[..1].to_uppercase() + &n[1..]
    };
    serde_json::json!({
        "supported": mac && hub,
        "on": f.talk,
        "keys": keys.id(),
        "name": keys.name(),
        "warn": warn,
        "pairs": pairs.iter().map(|k| (k.id(), title(k))).collect::<Vec<_>>(),
        "mode": talk::Mode::of(&f.talk_mode).id(),
        "rest": f.talk_rest,
        "missing": missing,
        "forgot": f.talk_allowed && missing == "accessibility",
        "asked": asked,
    })
}

// talk_missing looks at what macOS allows, and remembers when it does.
#[cfg(target_os = "macos")]
fn talk_missing(app: &AppHandle) -> &'static str {
    if talkmac::ready() && talkmac::trusted() && !shell(app).file.lock().unwrap().talk_allowed {
        let _ = keep(app, |f| f.talk_allowed = true);
    }
    match talkmac::missing() {
        talkmac::Missing::Nothing => "",
        talkmac::Missing::Microphone => "microphone",
        talkmac::Missing::Accessibility => "accessibility",
    }
}

#[cfg(target_os = "macos")]
fn talk_choice(f: &servers::File) -> Option<talkmac::Choice> {
    f.talk.then(|| talkmac::Choice {
        keys: keys::Keys::of(&f.talk_keys),
        mode: talk::Mode::of(&f.talk_mode),
        rest: f.talk_rest,
    })
}

// set_talk turns it on or off and keeps the keys and how they are used; a page from before that says nothing of it. macOS
// asks for its permissions only here, and for the button beside what is missing (permit_talk). Sync commands run on the
// main thread, as the keys and the sign need.
#[tauri::command]
fn set_talk(
    app: AppHandle,
    on: bool,
    keys: String,
    mode: Option<String>,
    rest: Option<bool>,
) -> Result<(), String> {
    keep(&app, |f| {
        (f.talk, f.talk_keys) = (on, keys::Keys::of(&keys).id());
        if let Some(m) = mode {
            f.talk_mode = talk::Mode::of(&m).id().into();
        }
        f.talk_rest = rest.unwrap_or(f.talk_rest);
    })?;
    #[cfg(target_os = "macos")]
    {
        let f = shell(&app).file.lock().unwrap().clone();
        talkmac::set(&app, talk_choice(&f), true);
    }
    Ok(())
}

#[tauri::command]
fn permit_talk(app: AppHandle) {
    #[cfg(target_os = "macos")]
    talkmac::permit(&app);
    #[cfg(not(target_os = "macos"))]
    let _ = app;
}

// record_talk waits for the keys the person presses and gives their id, or why they cannot be used; null when they left
// it, by Escape or by leave_talk.
#[tauri::command]
async fn record_talk(app: AppHandle) -> serde_json::Value {
    #[cfg(target_os = "macos")]
    return match talkmac::choose(&app).await {
        Some(Ok(k)) => serde_json::json!({ "keys": k.id() }),
        Some(Err(why)) => serde_json::json!({ "why": why }),
        None => serde_json::Value::Null,
    };
    #[cfg(not(target_os = "macos"))]
    {
        let _ = app;
        serde_json::Value::Null
    }
}

#[tauri::command]
fn leave_talk() {
    #[cfg(target_os = "macos")]
    talkmac::leave();
}

// talk_seen is whether the keys are seen now, for who tries them in Settings.
#[tauri::command]
fn talk_seen() -> serde_json::Value {
    #[cfg(target_os = "macos")]
    return serde_json::json!(talkmac::seen());
    #[cfg(not(target_os = "macos"))]
    serde_json::Value::Null
}

// mac_speech is the Mac's own recognizer in Settings: what it would do for a language ("" for the system's). ask is that
// the person begins to talk to it, and only then macOS may ask them.
#[tauri::command]
async fn mac_speech(lang: String, ask: bool) -> serde_json::Value {
    #[cfg(target_os = "macos")]
    return serde_json::json!(if ask {
        speech::ready(&lang).await
    } else {
        speech::state(&lang)
    });
    #[cfg(not(target_os = "macos"))]
    {
        let _ = (lang, ask);
        serde_json::json!({ "supported": false })
    }
}

// mac_hear writes down what the page recorded, base64 as the daemon takes it.
#[tauri::command]
async fn mac_hear(sound: String, lang: String) -> Result<String, String> {
    let sound = talk::unbase64(&sound).ok_or("That is not sound.")?;
    #[cfg(target_os = "macos")]
    return speech::hear(&sound, &lang).await;
    #[cfg(not(target_os = "macos"))]
    {
        let _ = (sound, lang);
        Err("The Mac's own recognizer works only on a Mac.".into())
    }
}

// start_talk is set_talk's choice when the app opens. After an update macOS takes a permission back, for the app is not
// signed by a known developer: without a word the keys would just do nothing.
#[cfg(target_os = "macos")]
fn start_talk(app: &AppHandle) {
    let f = shell(app).file.lock().unwrap().clone();
    if !f.talk {
        return;
    }
    talkmac::set(app, talk_choice(&f), false);
    talkmac::learn();
    if !talk_missing(app).is_empty() {
        notify(
            app,
            "Talking to type does not work now",
            "macOS forgets with an update of Smithy that it may. Allow it again in Settings > Voice.",
        );
    }
}

// ART_COUNT is how many Home background paintings ship in the bundle's resources (art/0.jpg ..).
const ART_COUNT: u8 = 20;

// os_notify and set_os_notify are Settings > Notifications' desktop switch, kept in the app's file.
#[tauri::command]
fn os_notify(app: AppHandle) -> bool {
    !shell(&app).file.lock().unwrap().quiet
}

#[tauri::command]
fn set_os_notify(app: AppHandle, on: bool) -> Result<(), String> {
    let st = shell(&app);
    let mut f = st.file.lock().unwrap();
    f.quiet = !on;
    servers::save(&st.path, &f).map_err(|e| e.to_string())
}

// glass_state is Settings > Appearance > Transparency: whether the app offers it, the saved
// choice (absent: the platform default) and whether the window shows the material now.
#[tauri::command]
fn glass_state(app: AppHandle) -> serde_json::Value {
    let st = shell(&app);
    let pref = st.file.lock().unwrap().glass;
    serde_json::json!({
        "supported": glass::supported(glass::OS),
        "on": glass::wanted(pref, glass::OS, false),
        "reduce": glass::reduce_transparency(),
        "active": *st.glass.lock().unwrap(),
    })
}

// set_glass saves the choice and puts the material on the open window or takes it off, live.
// The window is always built transparent where the choice exists, so nothing is rebuilt: a
// restart (0.30.0-r2) relaunched through LaunchServices while this process still held the
// single-instance lock, so the new one handed over to the dying one and quit, and the app was gone.
// A sync command runs on the main thread, where AppKit wants the material changed.
#[tauri::command]
fn set_glass(app: AppHandle, on: bool) -> Result<(), String> {
    let st = shell(&app);
    {
        let mut f = st.file.lock().unwrap();
        f.glass = Some(on);
        servers::save(&st.path, &f).map_err(|e| e.to_string())?;
    }
    let want = glass::wanted(Some(on), glass::OS, glass::reduce_transparency());
    let mut active = st.glass.lock().unwrap();
    if want == *active {
        return Ok(());
    }
    if let Some(w) = app.get_webview_window("main") {
        if want {
            *active = glass::apply(&w);
        } else {
            glass::clear(&w);
            *active = false;
        }
    }
    Ok(())
}

// glass_theme matches the material to the page's light or dark mode, which may differ from the
// system's.
#[tauri::command]
fn glass_theme(app: AppHandle, dark: bool) {
    for w in ["main", small::LABEL] {
        if let Some(w) = app.get_webview_window(w) {
            let _ = w.set_theme(Some(if dark {
                tauri::Theme::Dark
            } else {
                tauri::Theme::Light
            }));
        }
    }
}

// home_art hands the web one Home background painting from the bundle's resources as raw bytes:
// the page makes a same-origin blob of it, so its canvas can read the pixels.
#[tauri::command]
fn home_art(app: AppHandle, n: u8) -> Result<tauri::ipc::Response, String> {
    if n >= ART_COUNT {
        return Err(format!("no painting {n}"));
    }
    let path = app
        .path()
        .resolve(format!("art/{n}.jpg"), tauri::path::BaseDirectory::Resource)
        .map_err(|e| e.to_string())?;
    std::fs::read(path)
        .map(tauri::ipc::Response::new)
        .map_err(|e| e.to_string())
}

// update_app is the version gate's "Update the app" (the daemon runs a newer smithy): the tray's
// Check for updates, started from the page. The app restarts on the new version; an answer means that no
// newer one is out, an error why it did not work.
#[tauri::command]
async fn update_app(app: AppHandle) -> Result<(), String> {
    update(&app).await
}

// quit_app is the last page's button, once smithy removed itself from this computer (Settings > Uninstall):
// what is left of the app goes when it closes.
#[tauri::command]
fn quit_app(app: AppHandle) {
    app.exit(0);
}

pub fn run() {
    let app = tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            stop_daemon,
            local_state,
            check_local,
            set_local,
            use_local,
            target,
            setup_notes,
            use_link,
            home_art,
            os_notify,
            set_os_notify,
            glass_state,
            set_glass,
            glass_theme,
            talk_state,
            set_talk,
            permit_talk,
            record_talk,
            leave_talk,
            talk_seen,
            mac_speech,
            mac_hear,
            small::shrink,
            small::grow,
            small::fit,
            update_app,
            quit_app
        ])
        .plugin(tauri_plugin_single_instance::init(|app, argv, _| {
            let _ = open_main(app);
            handle_links(app, argv.into_iter().skip(1).collect());
        }))
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_http::init())
        .plugin(tauri_plugin_websocket::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .setup(|app| {
            #[cfg(target_os = "macos")]
            {
                let h = app.handle().clone();
                macnotify::init(move |id| {
                    let a = h.clone();
                    let _ = h.run_on_main_thread(move || open_notice(&a, id));
                });
            }
            let path = app.path().app_data_dir()?.join("servers.json");
            let file = servers::load(&path);
            app.manage(Shell {
                file: Mutex::new(file),
                path,
                why: Mutex::default(),
                older: Mutex::default(),
                start: Mutex::new(Start::Looking),
                notes: Mutex::default(),
                hub: Mutex::default(),
                names: Mutex::new(vec![]),
                glass: Mutex::new(false),
                full: Mutex::new(false),
            });
            open_first(app.handle())?;
            #[cfg(target_os = "macos")]
            start_talk(app.handle());
            TrayIconBuilder::with_id("main")
                .icon_templated(tauri::include_image!("icons/tray@2x.png"))
                .tooltip("Smithy")
                .menu(&tray_menu(app.handle())?)
                .on_menu_event(|app, e| match e.id().as_ref() {
                    "show" => {
                        let _ = open_main(app);
                    }
                    // The page knows which server it is on.
                    "small" => {
                        if let Some(w) = app.get_webview_window("main") {
                            let _ = w.eval(hub::SHRINK);
                        }
                    }
                    "quit" => app.exit(0),
                    "update" => {
                        let app = app.clone();
                        tauri::async_runtime::spawn(async move {
                            let why = update(&app).await.err();
                            notify(&app, "Smithy", why.as_deref().unwrap_or(NO_UPDATE));
                        });
                    }
                    id => {
                        if let Some(name) = id.strip_prefix("srv:") {
                            let _ = open_main(app);
                            switch(app, name);
                        }
                    }
                })
                .build(app)?;
            let h = app.handle().clone();
            #[cfg(any(windows, target_os = "linux"))]
            let _ = app.deep_link().register_all();
            if let Ok(Some(urls)) = app.deep_link().get_current() {
                handle_links(&h, urls.into_iter().map(|u| u.to_string()).collect());
            }
            let h2 = h.clone();
            app.deep_link().on_open_url(move |e| {
                handle_links(&h2, e.urls().into_iter().map(|u| u.to_string()).collect())
            });
            tauri::async_runtime::spawn(watch(h));
            Ok(())
        })
        .on_window_event(|w, e| {
            if w.label() == small::LABEL {
                match e {
                    WindowEvent::Moved(_) => small::moved(w.app_handle()),
                    WindowEvent::Destroyed => small::gone(w.app_handle()),
                    _ => {}
                }
            }
            if w.label() != "main" {
                return;
            }
            if let WindowEvent::CloseRequested { api, .. } = e {
                api.prevent_close();
                let _ = w.hide();
            }
        })
        .build(tauri::generate_context!())
        .expect("Smithy desktop failed to start");
    app.run(|app, e| match e {
        RunEvent::ExitRequested {
            code: None, api, ..
        } => api.prevent_exit(),
        #[cfg(target_os = "macos")]
        RunEvent::Reopen { .. } => {
            let _ = open_main(app);
        }
        _ => {}
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_web_and_mail_links_leave_the_app() {
        for (u, ok) in [
            ("https://github.com/a/b/pull/1", true),
            ("http://127.0.0.1:3000/", true),
            ("mailto:a@example.com", true),
            ("file:///etc/passwd", false),
            ("smithy://pair/x", false),
            ("tauri://localhost/", false),
        ] {
            assert_eq!(outside(&u.parse().unwrap()), ok, "{u}");
        }
    }

    #[test]
    fn init_script_sets_the_target_safely() {
        let s = init_script("https://box", "t\"</script>", true);
        assert!(s.starts_with(concat!(
            "if (window === window.top) {\n",
            r#"window.__SMITHY_TARGET__ = {"base":"https://box","token":"t\"</script>"};"#
        )));
        assert!(s.ends_with("\n}"));
        assert!(s.contains("__SMITHY_TRANSPORT__"));
        assert!(s.contains("smithy.zoom"));
        assert!(s.contains(r#""glass":true}"#));
    }

    #[test]
    fn small_script_picks_the_server_safely() {
        let s = small_script("https://box", "t", false, "a'b\"");
        assert!(s.starts_with(&init_script("https://box", "t", false)));
        assert!(s.contains("window.__SMITHY_SMALL__ = true"));
        assert!(s.contains(r#"setItem('smithy.server', "a'b\"")"#));
    }
}
