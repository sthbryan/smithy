// The small window: it floats over the other apps in place of the full one, which is only hidden and so stays as it
// was. One of the two is on screen at a time (open_main puts this one away). The page is the web app's shell/small. This
// half is the window: where it was on each display, and as high as what it shows.
use crate::{glass, glass_wanted, keep, open_main, shell, small_script, target_of};
use serde::{Deserialize, Serialize};
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::Duration;
use tauri::{
    AppHandle, LogicalSize, Manager, Monitor, WebviewUrl, WebviewWindow, WebviewWindowBuilder,
};

pub const LABEL: &str = "small";
const WIDTH: f64 = 300.0;
// HEIGHT is its height until the page says how much it shows (fit).
const HEIGHT: f64 = 120.0;
const GAP: f64 = 16.0;
// OUT is how long a window takes to come out of full screen.
const OUT: Duration = Duration::from_millis(1000);

// Spot is a place on a display: how far the window is from the two sides it is nearest to. So it stays in its corner
// when the display changes its size, and grows away from it.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub struct Spot {
    pub x: i32,
    pub y: i32,
    pub right: bool,
    pub bottom: bool,
}

// Where it is the first time: the top right corner, below the menu bar.
const FIRST: Spot = Spot {
    x: GAP as i32,
    y: GAP as i32,
    right: true,
    bottom: false,
};

// Rect is in logical points, a display's without the menu bar and the Dock.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Rect {
    pub x: f64,
    pub y: f64,
    pub w: f64,
    pub h: f64,
}

pub fn spot(win: Rect, area: Rect) -> Spot {
    let near = |at: f64, len: f64, from: f64, room: f64| {
        let (before, after) = (at - from, from + room - at - len);
        (before.min(after).round() as i32, after < before)
    };
    let (x, right) = near(win.x, win.w, area.x, area.w);
    let (y, bottom) = near(win.y, win.h, area.y, area.h);
    Spot {
        x,
        y,
        right,
        bottom,
    }
}

// place is where a window of that size goes, always whole on the display.
pub fn place(s: Spot, (w, h): (f64, f64), area: Rect) -> (f64, f64) {
    let at = |off: i32, far: bool, len: f64, from: f64, room: f64| {
        let off = f64::from(off);
        let at = if far {
            from + room - len - off
        } else {
            from + off
        };
        at.min(from + room - len).max(from)
    };
    (
        at(s.x, s.right, w, area.x, area.w),
        at(s.y, s.bottom, h, area.y, area.h),
    )
}

// display names a monitor in the app's file: two of the same model are told apart by their size, if by anything.
fn display(m: &Monitor) -> String {
    let s = m.size();
    let name = m.name().map(String::as_str).unwrap_or_default();
    format!("{name} {}x{}", s.width, s.height)
}

fn area(m: &Monitor) -> Rect {
    let (a, z) = (m.work_area(), m.scale_factor());
    Rect {
        x: f64::from(a.position.x) / z,
        y: f64::from(a.position.y) / z,
        w: f64::from(a.size.width) / z,
        h: f64::from(a.size.height) / z,
    }
}

fn rect(w: &WebviewWindow, m: &Monitor) -> tauri::Result<Rect> {
    let (at, size, z) = (w.outer_position()?, w.outer_size()?, m.scale_factor());
    Ok(Rect {
        x: f64::from(at.x) / z,
        y: f64::from(at.y) / z,
        w: f64::from(size.width) / z,
        h: f64::from(size.height) / z,
    })
}

// put gives the window that size and place on m. macOS counts in points across displays, the others in pixels.
fn put(w: &WebviewWindow, m: &Monitor, s: Spot, size: (f64, f64)) -> tauri::Result<()> {
    let (x, y) = place(s, size, area(m));
    w.set_size(LogicalSize::new(size.0, size.1))?;
    if cfg!(target_os = "macos") {
        return w.set_position(tauri::LogicalPosition::new(x, y));
    }
    let z = m.scale_factor();
    w.set_position(tauri::PhysicalPosition::new(
        (x * z).round() as i32,
        (y * z).round() as i32,
    ))
}

// shrink opens it on the display the full window is on, and hides that one. server is the one the full window is on
// ("": this machine, or the one the app is on).
#[tauri::command]
pub async fn shrink(app: AppHandle, server: String) -> Result<(), String> {
    open(&app, &server).await.map_err(|e| e.to_string())
}

async fn open(app: &AppHandle, server: &str) -> tauri::Result<()> {
    let main = app.get_webview_window("main");
    let full = main
        .as_ref()
        .is_some_and(|m| m.is_fullscreen().unwrap_or(false));
    if let (true, Some(m)) = (full, &main) {
        // A window that is hidden in full screen leaves a black one behind: it comes out first.
        m.set_fullscreen(false)?;
        tokio::time::sleep(OUT).await;
    }
    if app.get_webview_window(LABEL).is_none() {
        let from = match &main {
            Some(m) => m.current_monitor()?,
            None => None,
        };
        let m = match from {
            Some(m) => Some(m),
            None => app.primary_monitor()?,
        };
        let w = build(app, server)?;
        if let Some(m) = m {
            let was = shell(app)
                .file
                .lock()
                .unwrap()
                .small
                .get(&display(&m))
                .copied();
            put(&w, &m, was.unwrap_or(FIRST), (WIDTH, HEIGHT))?;
        }
        w.show()?;
        w.set_focus()?;
        let a = app.clone();
        app.run_on_main_thread(move || key(&a, true))?;
        *shell(app).full.lock().unwrap() = full;
    }
    let Some(main) = main else { return Ok(()) };
    main.hide()?;
    // Coming out of full screen shows the window once more at its end, whenever that is.
    for _ in 0..if full { 20 } else { 0 } {
        tokio::time::sleep(Duration::from_millis(100)).await;
        if app.get_webview_window(LABEL).is_none() {
            break;
        }
        if main.is_visible()? {
            main.hide()?;
        }
    }
    Ok(())
}

fn build(app: &AppHandle, server: &str) -> tauri::Result<WebviewWindow> {
    let (base, token) = target_of(app);
    let want = glass_wanted(app);
    let w = WebviewWindowBuilder::new(app, LABEL, WebviewUrl::App("index.html".into()))
        .title("Smithy")
        .inner_size(WIDTH, HEIGHT)
        .visible(false)
        .resizable(false)
        .maximizable(false)
        .minimizable(false)
        .always_on_top(true)
        .visible_on_all_workspaces(true)
        .skip_taskbar(true)
        .accept_first_mouse(true)
        .transparent(glass::supported(glass::OS))
        .on_new_window(|_, _| tauri::webview::NewWindowResponse::Deny)
        .initialization_script(small_script(&base, &token, want, server));
    // macOS: the system's own corners and shadow, without its three buttons.
    #[cfg(target_os = "macos")]
    let w = w
        .title_bar_style(tauri::TitleBarStyle::Overlay)
        .hidden_title(true);
    #[cfg(not(target_os = "macos"))]
    let w = w.decorations(false);
    let w = w.build()?;
    #[cfg(target_os = "macos")]
    {
        let w = w.clone();
        app.run_on_main_thread(move || no_buttons(&w))?;
    }
    if want {
        let w = w.clone();
        app.run_on_main_thread(move || {
            glass::apply(&w);
        })?;
    }
    Ok(w)
}

#[cfg(target_os = "macos")]
fn no_buttons(w: &WebviewWindow) {
    use objc2::msg_send;
    use objc2::runtime::AnyObject;
    let Ok(ns) = w.ns_window() else { return };
    let ns: *mut AnyObject = ns.cast();
    for b in 0..3usize {
        unsafe {
            let b: *mut AnyObject = msg_send![ns, standardWindowButton: b];
            if !b.is_null() {
                let _: () = msg_send![b, setHidden: true];
            }
        }
    }
}

// key: while the small window floats, the page's own key (lib/small) works from every app, to come back with. It is not
// taken from them the rest of the time.
fn key(app: &AppHandle, on: bool) {
    #[cfg(target_os = "macos")]
    {
        use crate::hotkey::{self, HotKey, OPTION, SHIFT};
        use std::cell::{OnceCell, RefCell};
        thread_local! {
            static DOES: OnceCell<hotkey::Does> = const { OnceCell::new() };
            static KEY: RefCell<Option<HotKey>> = const { RefCell::new(None) };
        }
        const S: u32 = 1;
        let does = DOES.with(|d| {
            *d.get_or_init(|| {
                let app = app.clone();
                hotkey::does(move || {
                    // After the key is done with: opening the window lets go of it.
                    let a = app.clone();
                    std::thread::spawn(move || {
                        let b = a.clone();
                        let _ = a.run_on_main_thread(move || {
                            let _ = open_main(&b);
                        });
                    });
                })
            })
        });
        KEY.set(None);
        if on {
            KEY.set(hotkey::take(S, OPTION | SHIFT, does));
        }
    }
    #[cfg(not(target_os = "macos"))]
    let _ = (app, on);
}

// grow goes back to the full window, on path (a page of the web app, "#/s/..") when it is given.
#[tauri::command]
pub async fn grow(app: AppHandle, path: String) -> Result<(), String> {
    let a = app.clone();
    app.run_on_main_thread(move || {
        let _ = open_main(&a);
        if path.starts_with("#/")
            && let Some(w) = a.get_webview_window("main")
        {
            let _ = w.eval(format!("location.hash = {}", serde_json::json!(path)));
        }
    })
    .map_err(|e| e.to_string())
}

// close puts it away. The full window is on screen again, as it was.
pub fn close(app: &AppHandle) {
    let Some(w) = app.get_webview_window(LABEL) else {
        return;
    };
    let _ = w.destroy();
    if std::mem::take(&mut *shell(app).full.lock().unwrap())
        && let Some(m) = app.get_webview_window("main")
    {
        let _ = m.set_fullscreen(true);
    }
}

// gone is that it closed, by whatever way.
pub fn gone(app: &AppHandle) {
    key(app, false);
}

// fit is the page saying how high it is, and how much larger than usual it is drawn (zoom.js).
#[tauri::command]
pub async fn fit(app: AppHandle, height: f64, zoom: f64) -> Result<(), String> {
    let Some(w) = app.get_webview_window(LABEL) else {
        return Ok(());
    };
    let zoom = zoom.clamp(0.5, 2.0);
    let go = || -> tauri::Result<()> {
        let Some(m) = w.current_monitor()? else {
            return Ok(());
        };
        let a = area(&m);
        let size = (
            WIDTH * zoom,
            (height * zoom).ceil().clamp(40.0, a.h.max(40.0)),
        );
        put(&w, &m, spot(rect(&w, &m)?, a), size)
    };
    go().map_err(|e| e.to_string())
}

// moved keeps where it is now, once it has been still for a moment.
pub fn moved(app: &AppHandle) {
    static LAST: AtomicU64 = AtomicU64::new(0);
    let n = LAST.fetch_add(1, Ordering::Relaxed) + 1;
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        tokio::time::sleep(Duration::from_millis(400)).await;
        if LAST.load(Ordering::Relaxed) != n {
            return;
        }
        let Some(w) = app.get_webview_window(LABEL) else {
            return;
        };
        let (Ok(Some(m)), true) = (w.current_monitor(), w.is_visible().unwrap_or(false)) else {
            return;
        };
        let Ok(r) = rect(&w, &m) else { return };
        let (name, at) = (display(&m), spot(r, area(&m)));
        if shell(&app).file.lock().unwrap().small.get(&name) != Some(&at) {
            let _ = keep(&app, |f| {
                f.small.insert(name, at);
            });
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    const AREA: Rect = Rect {
        x: -1000.0,
        y: 25.0,
        w: 1000.0,
        h: 800.0,
    };

    fn at(x: f64, y: f64, h: f64) -> Rect {
        Rect { x, y, w: 300.0, h }
    }

    #[test]
    fn it_comes_back_where_it_was() {
        for (x, y) in [
            (-984.0, 41.0),
            (-316.0, 41.0),
            (-700.0, 600.0),
            (-316.0, 700.0),
        ] {
            let r = at(x, y, 120.0);
            assert_eq!(place(spot(r, AREA), (r.w, r.h), AREA), (x, y));
        }
    }

    #[test]
    fn it_grows_away_from_the_side_it_is_at() {
        let top = spot(at(-316.0, 41.0, 120.0), AREA);
        assert_eq!(place(top, (300.0, 400.0), AREA), (-316.0, 41.0));
        let low = spot(at(-316.0, 689.0, 120.0), AREA);
        assert_eq!(place(low, (300.0, 400.0), AREA), (-316.0, 409.0));
        // and back
        let grown = spot(at(-316.0, 409.0, 400.0), AREA);
        assert_eq!(place(low, (300.0, 120.0), AREA), (-316.0, 689.0));
        assert_eq!(grown.y, low.y);
    }

    #[test]
    fn it_is_always_whole_on_the_display() {
        let out = spot(at(-1200.0, -50.0, 120.0), AREA);
        assert_eq!(place(out, (300.0, 120.0), AREA), (-1000.0, 25.0));
        let far = Spot {
            x: 5000,
            y: 5000,
            right: true,
            bottom: true,
        };
        assert_eq!(place(far, (300.0, 120.0), AREA), (-1000.0, 25.0));
        assert_eq!(place(FIRST, (300.0, 120.0), AREA), (-316.0, 41.0));
    }

    #[test]
    fn a_smaller_display_keeps_it_in_its_corner() {
        let corner = spot(at(-316.0, 689.0, 120.0), AREA);
        let small = Rect {
            x: 0.0,
            y: 0.0,
            w: 600.0,
            h: 500.0,
        };
        assert_eq!(place(corner, (300.0, 120.0), small), (284.0, 364.0));
    }
}
