// The Mac under talk.rs. It asks for two permissions, once the person turned it on: the microphone, and
// Accessibility, which is what lets an app both notice keys elsewhere and type there. It only hears of the keys
// that write nothing (Shift, Option..) and of the one the person chose, never of what is typed, and does not touch the
// clipboard.
use crate::cue::{self, Cue};
use crate::hotkey::{self, HotKey};
use crate::hub;
use crate::keys::{self, Gesture, Keys, Move, Recorder};
use crate::sign::Panel;
use crate::speech;
use crate::talk::{self, Heard, Mac, Mode, Said, Sign, Talk};
use block2::RcBlock;
use objc2::rc::{Allocated, Retained};
use objc2::runtime::{AnyObject, Bool};
use objc2::{class, msg_send};
use objc2_app_kit::{NSEvent, NSEventMask, NSEventType, NSRunningApplication, NSWorkspace};
use objc2_foundation::{NSDictionary, NSNumber, NSString, ns_string};
use std::cell::{Cell, RefCell};
use std::ffi::c_void;
use std::ptr::{NonNull, null, null_mut};
use std::sync::atomic::{AtomicBool, AtomicU32, Ordering};
use std::sync::mpsc::{Sender, channel};
use std::sync::{Arc, Mutex, OnceLock};
use std::time::{Duration, Instant};
use tauri::AppHandle;
use tauri_plugin_http::reqwest;
use tokio::sync::oneshot;

type Ref = *mut c_void;

#[link(name = "AVFoundation", kind = "framework")]
unsafe extern "C" {}

#[link(name = "ApplicationServices", kind = "framework")]
unsafe extern "C" {
    static kAXTrustedCheckOptionPrompt: &'static NSString;
    fn AXIsProcessTrusted() -> u8;
    fn AXIsProcessTrustedWithOptions(options: *const NSDictionary<NSString, NSNumber>) -> u8;
    fn CFRelease(r: Ref);
    fn CGSessionCopyCurrentDictionary() -> *mut NSDictionary<NSString, AnyObject>;
    fn CGEventSourceFlagsState(state: i32) -> u64;
    fn CGEventSourceCounterForEventType(state: i32, kind: u32) -> u32;
    fn CGEventSourceSecondsSinceLastEventType(state: i32, kind: u32) -> f64;
    fn CGEventSourceKeyState(state: i32, key: u16) -> bool;
    fn CGEventSourceCreate(state: i32) -> Ref;
    fn CGEventCreateKeyboardEvent(source: Ref, key: u16, down: bool) -> Ref;
    fn CGEventKeyboardSetUnicodeString(event: Ref, n: usize, text: *const u16);
    fn CGEventSetFlags(event: Ref, flags: u64);
    fn CGEventPost(tap: u32, event: Ref);
}

#[link(name = "Carbon", kind = "framework")]
unsafe extern "C" {
    fn IsSecureEventInputEnabled() -> u8;
}

const SESSION: i32 = 0; // kCGEventSourceStateCombinedSessionState
const PRIVATE: i32 = -1;

// ---- The microphone: 16 kHz, one channel. The system's audio queue converts what the device gives.

#[repr(C)]
struct Format {
    rate: f64,
    id: u32,
    flags: u32,
    packet_bytes: u32,
    packet_frames: u32,
    frame_bytes: u32,
    channels: u32,
    bits: u32,
    reserved: u32,
}
#[repr(C)]
struct Buffer {
    capacity: u32,
    data: *mut c_void,
    size: u32,
}

#[link(name = "AudioToolbox", kind = "framework")]
unsafe extern "C" {
    fn AudioQueueNewInput(
        format: *const Format,
        take: extern "C" fn(*mut c_void, Ref, *mut Buffer, *const c_void, u32, *const c_void),
        user: *mut c_void,
        run_loop: Ref,
        mode: Ref,
        flags: u32,
        out: *mut Ref,
    ) -> i32;
    fn AudioQueueAllocateBuffer(queue: Ref, size: u32, out: *mut *mut Buffer) -> i32;
    fn AudioQueueEnqueueBuffer(queue: Ref, b: *mut Buffer, n: u32, packets: *const c_void) -> i32;
    fn AudioQueueStart(queue: Ref, at: *const c_void) -> i32;
    fn AudioQueueDispose(queue: Ref, now: u8) -> i32;
}

#[derive(Default)]
struct Sound {
    samples: Vec<i16>,
    level: f32,
    error: Option<String>,
}

extern "C" fn take(
    user: *mut c_void,
    queue: Ref,
    b: *mut Buffer,
    _: *const c_void,
    _: u32,
    _: *const c_void,
) {
    unsafe {
        let sound = &*(user as *const Mutex<Sound>);
        let new = std::slice::from_raw_parts((*b).data as *const i16, (*b).size as usize / 2);
        {
            let mut s = sound.lock().unwrap();
            s.samples.extend_from_slice(new);
            s.level = new.iter().map(|x| x.unsigned_abs()).max().unwrap_or(0) as f32 / 32768.0;
        }
        AudioQueueEnqueueBuffer(queue, b, 0, null());
    }
}

// record keeps what the microphone gives until the sender goes. Opening one can take a while: it has its own thread.
fn record(sound: Arc<Mutex<Sound>>) -> Sender<()> {
    let (tx, rx) = channel::<()>();
    std::thread::spawn(move || {
        const PART: u32 = 1600; // 50 ms
        let format = Format {
            rate: talk::RATE as f64,
            id: u32::from_be_bytes(*b"lpcm"),
            flags: 4 | 8, // signed, packed
            packet_bytes: 2,
            packet_frames: 1,
            frame_bytes: 2,
            channels: 1,
            bits: 16,
            reserved: 0,
        };
        let mut queue: Ref = null_mut();
        unsafe {
            let user = Arc::as_ptr(&sound) as *mut c_void;
            let mut e =
                AudioQueueNewInput(&format, take, user, null_mut(), null_mut(), 0, &mut queue);
            for _ in 0..3 {
                let mut b = null_mut();
                if e == 0 {
                    e = AudioQueueAllocateBuffer(queue, PART, &mut b);
                }
                if e == 0 {
                    e = AudioQueueEnqueueBuffer(queue, b, 0, null());
                }
            }
            if e == 0 {
                e = AudioQueueStart(queue, null());
            }
            if e == 0 {
                let _ = rx.recv(); // until the sender is dropped
            } else {
                sound.lock().unwrap().error = Some(format!("The microphone did not open ({e})."));
            }
            if !queue.is_null() {
                AudioQueueDispose(queue, 1); // at once: `take` is not called after it
            }
        }
    });
    tx
}

// ---- What macOS allows.

#[derive(Clone, Copy, PartialEq)]
pub enum Missing {
    Nothing,
    Microphone,
    Accessibility,
}

fn audio() -> &'static NSString {
    ns_string!("soun") // AVMediaTypeAudio
}

// microphone is AVAuthorizationStatus: 0 not asked yet, 3 allowed.
fn microphone() -> isize {
    unsafe { msg_send![class!(AVCaptureDevice), authorizationStatusForMediaType: audio()] }
}

pub fn trusted() -> bool {
    unsafe { AXIsProcessTrusted() != 0 }
}

pub fn missing() -> Missing {
    if microphone() != 3 {
        Missing::Microphone
    } else if !trusted() {
        Missing::Accessibility
    } else {
        Missing::Nothing
    }
}

// ASKED is that macOS put its question about Accessibility since the app started, which leads to its settings too.
static ASKED: AtomicBool = AtomicBool::new(false);

pub fn asked() -> bool {
    ASKED.load(Ordering::Relaxed)
}

// ask has macOS put its own question for what is missing, one at a time.
fn ask(app: &AppHandle) {
    match missing() {
        Missing::Microphone if microphone() == 0 => {
            let app = app.clone();
            let done = RcBlock::new(move |_: Bool| {
                let a = app.clone();
                let _ = app.run_on_main_thread(move || ask(&a));
            });
            unsafe {
                let _: () = msg_send![class!(AVCaptureDevice), requestAccessForMediaType: audio(), completionHandler: &*done];
            }
        }
        Missing::Accessibility if on() && !ASKED.swap(true, Ordering::Relaxed) => {
            let app = app.clone();
            std::thread::spawn(move || {
                forget(&app.config().identifier);
                let _ = app.run_on_main_thread(|| unsafe {
                    let yes = NSNumber::new_bool(true);
                    let o = NSDictionary::from_slices(&[kAXTrustedCheckOptionPrompt], &[&*yes]);
                    AXIsProcessTrustedWithOptions(&*o);
                });
            });
        }
        _ => {}
    }
}

// forget takes this app's own old entry out of the list of Accessibility. After an update macOS may still show Smithy
// there as on, though that was for the version before: only a new entry helps, and nobody guesses that. It is done just
// before macOS asks, and never while the permission holds.
fn forget(id: &str) {
    let bundled =
        std::env::current_exe().is_ok_and(|p| p.to_string_lossy().contains(".app/Contents/MacOS/"));
    if !bundled || id.is_empty() || trusted() {
        return; // a build on trial has no entry of its own: it would take the installed app's
    }
    let _ = std::process::Command::new("/usr/bin/tccutil")
        .args(["reset", "Accessibility", id])
        .output();
}

// permit is the button beside what is missing: macOS asks, or, when it did already, its settings open where that is.
pub fn permit(app: &AppHandle) {
    let pane = match missing() {
        Missing::Nothing => return,
        Missing::Microphone if microphone() == 0 => "",
        Missing::Microphone => "Privacy_Microphone",
        Missing::Accessibility if !asked() => "",
        Missing::Accessibility => "Privacy_Accessibility",
    };
    wait(app);
    if pane.is_empty() {
        return ask(app);
    }
    let url = format!("x-apple.systempreferences:com.apple.preference.security?{pane}");
    if let Ok(mut c) = std::process::Command::new("open").arg(url).spawn() {
        std::thread::spawn(move || c.wait());
    }
}

// secured is why nothing can be typed now, as in a password field: macOS keeps the keys from everybody then.
fn secured() -> Option<String> {
    if unsafe { IsSecureEventInputEnabled() } == 0 {
        return None;
    }
    let who = unsafe { Retained::from_raw(CGSessionCopyCurrentDictionary()) }
        .and_then(|d| d.objectForKey(ns_string!("kCGSSessionSecureInputPID")))
        .and_then(|p| p.downcast::<NSNumber>().ok())
        .and_then(|p| NSRunningApplication::runningApplicationWithProcessIdentifier(p.intValue()))
        .and_then(|a| a.localizedName());
    Some(match who {
        Some(n) => {
            format!("{n} has secure input on, as for a password, so Smithy does not listen.")
        }
        None => "Secure input is on, as for a password, so Smithy does not listen.".into(),
    })
}

// ---- The Mac that talk.rs asks for.

const NOT_ALLOWED: &str =
    "macOS does not let Smithy type in other apps. Settings > Voice says where to allow it.";
const KEY_DOWN: u32 = 10;
const CLICKS: [u32; 2] = [1, 3];

struct Real {
    app: AppHandle,
    keys: Keys,
    // seen is that the normal key among them was read as held: some keyboards never say so.
    seen: Cell<bool>,
    font: Option<Vec<u8>>,
    rest: bool,
    sound: Arc<Mutex<Sound>>,
    mic: Option<Sender<()>>,
    panel: Option<Panel>,
    escape: Vec<HotKey>,
    // open is that the person heard it begin to listen; cue is the sound that plays.
    open: bool,
    cue: Option<Cue>,
}

impl Mac for Real {
    fn refuse(&self) -> Option<String> {
        if let Some(why) = secured() {
            return Some(why);
        }
        if microphone() != 3 {
            return Some("macOS does not let Smithy use the microphone. Settings > Voice says where to allow it.".into());
        }
        if !trusted() {
            return Some(NOT_ALLOWED.into());
        }
        let mic: *mut AnyObject =
            unsafe { msg_send![class!(AVCaptureDevice), defaultDeviceWithMediaType: audio()] };
        mic.is_null()
            .then(|| "No microphone is connected.".to_string())
    }

    fn listen(&mut self, turn: u64) {
        self.sound = Arc::default();
        self.mic = Some(record(self.sound.clone()));
        let app = self.app.clone();
        tauri::async_runtime::spawn(async move {
            if let Err(why) = warm().await {
                let _ = app.run_on_main_thread(move || {
                    with(|l| l.talk.cannot(&mut l.mac, turn, why, now()));
                });
            }
        });
    }

    fn heard(&self) -> Heard {
        let s = self.sound.lock().unwrap();
        Heard {
            samples: s.samples.len(),
            level: s.level,
            error: s.error.clone(),
        }
    }

    fn stop(&mut self) -> Vec<i16> {
        self.mic = None;
        std::mem::take(&mut self.sound.lock().unwrap().samples)
    }

    fn send(&mut self, turn: u64, sound: Arc<Vec<i16>>) {
        let app = self.app.clone();
        tauri::async_runtime::spawn(async move {
            let said = write_down(&sound).await;
            let _ = app.run_on_main_thread(move || {
                with(|l| l.talk.written(&mut l.mac, turn, said, now()));
            });
        });
    }

    fn write(&mut self, text: &str) -> Result<u32, String> {
        if let Some(why) = secured() {
            return Err(why);
        }
        if !trusted() {
            return Err(NOT_ALLOWED.into());
        }
        let strokes = talk::strokes(text);
        let n = strokes.len() as u32;
        // Some apps lose keys that come all at once.
        std::thread::spawn(move || {
            for s in strokes {
                press(&s);
                std::thread::sleep(Duration::from_millis(5));
            }
        });
        Ok(n)
    }

    fn show(&mut self, sign: Option<Sign>) {
        let open = matches!(sign, Some(Sign::Listening { .. }));
        if open != self.open {
            self.open = open;
            if open || sign.is_some() {
                self.cue = cue::play(open, CUE.load(Ordering::Relaxed));
            }
        }
        if sign.is_none() {
            self.escape.clear();
            if !self.rest || !trusted() {
                self.panel = None;
                return;
            }
        } else if self.escape.is_empty() {
            self.escape = escape(self.keys.either());
        }
        self.panel
            .get_or_insert_with(|| Panel::new(self.font.as_deref()))
            .show(sign.as_ref(), now());
    }

    fn held(&self) -> bool {
        if let Some((key, _)) = &self.keys.key {
            let down = unsafe { CGEventSourceKeyState(SESSION, *key) };
            self.seen.set(self.seen.get() || down);
            return down || !self.seen.get();
        }
        let mods = self.keys.either();
        unsafe { CGEventSourceFlagsState(SESSION) & mods == mods }
    }

    fn presses(&self) -> u32 {
        let keys = unsafe { CGEventSourceCounterForEventType(SESSION, KEY_DOWN) };
        keys.wrapping_add(self.clicks())
    }

    fn clicks(&self) -> u32 {
        CLICKS.iter().fold(0, |n, k| {
            n.wrapping_add(unsafe { CGEventSourceCounterForEventType(SESSION, *k) })
        })
    }

    fn typing(&self) -> bool {
        unsafe { CGEventSourceSecondsSinceLastEventType(SESSION, KEY_DOWN) < 0.15 }
    }

    fn front(&self) -> i32 {
        NSWorkspace::sharedWorkspace()
            .frontmostApplication()
            .map_or(0, |a| a.processIdentifier())
    }
}

// stroke is one key going down or up that carries text of its own, whatever keys are really held.
fn stroke(text: &[u16], down: bool) -> Ref {
    unsafe {
        let source = CGEventSourceCreate(PRIVATE);
        let e = CGEventCreateKeyboardEvent(source, 0, down);
        if !source.is_null() {
            CFRelease(source);
        }
        if !e.is_null() {
            CGEventKeyboardSetUnicodeString(e, text.len(), text.as_ptr());
            CGEventSetFlags(e, 0);
        }
        e
    }
}

fn press(text: &[u16]) {
    for down in [true, false] {
        let e = stroke(text, down);
        if !e.is_null() {
            unsafe {
                CGEventPost(0, e); // where the keyboard's own come in
                CFRelease(e);
            }
        }
    }
}

// carbon is modifiers of either side as hotkey.rs takes them.
const CARBON: [(u64, u32); 4] = [
    (keys::COMMAND, hotkey::COMMAND),
    (keys::SHIFT, hotkey::SHIFT),
    (keys::OPTION, hotkey::OPTION),
    (keys::CONTROL, hotkey::CONTROL),
];

fn carbon(mods: u64) -> u32 {
    CARBON
        .iter()
        .filter(|(k, _)| mods & k != 0)
        .fold(0, |m, (_, c)| m | c)
}

// warn is what macOS or Smithy has of its own on these keys, "" when nothing is known.
fn warn(k: &Keys) -> String {
    let system: Vec<_> = hotkey::system()
        .into_iter()
        .map(|(key, mods)| {
            let of = |m, (k, c): &(u64, u32)| if mods & c != 0 { m | k } else { m };
            (key, CARBON.iter().fold(0, of))
        })
        .collect();
    k.warn(&system, fn_used())
}

// fn_used is whether macOS does something on Fn alone: 0 is nothing, and what is not set is not nothing.
fn fn_used() -> bool {
    unsafe {
        let d: Allocated<AnyObject> = msg_send![class!(NSUserDefaults), alloc];
        let d: Option<Retained<AnyObject>> =
            msg_send![d, initWithSuiteName: ns_string!("com.apple.HIToolbox")];
        let n: Option<Retained<AnyObject>> =
            d.and_then(|d| msg_send![&*d, objectForKey: ns_string!("AppleFnUsageType")]);
        n.and_then(|n| n.downcast::<NSNumber>().ok())
            .is_none_or(|n| n.as_i64() != 0)
    }
}

// escape takes Escape for as long as the sign is seen, alone and with the keys: the app in front gets none of it.
fn escape(mods: u64) -> Vec<HotKey> {
    const ESCAPE: u32 = keys::ESCAPE as u32;
    thread_local! {
        static CANCEL: hotkey::Does = hotkey::does(|| {
            with(|l| l.talk.cancel(&mut l.mac));
        });
    }
    let mut all = vec![0, carbon(mods)];
    all.dedup();
    all.into_iter()
        .filter_map(|m| hotkey::take(ESCAPE, m, CANCEL.with(|c| *c)))
        .collect()
}

// ---- The daemon of this computer. Its address is read each time: it may have started again elsewhere.

const NO_DAEMON: &str = "Smithy is not running on this computer.";

async fn post(
    path: &str,
    body: String,
    limit: Duration,
) -> Result<(u16, serde_json::Value), String> {
    let h = hub::smithy_home()
        .and_then(|d| hub::read(&d))
        .ok_or(NO_DAEMON)?;
    let r = reqwest::Client::new()
        .post(format!("{}/v1/dictation{path}", h.base))
        .bearer_auth(&h.token)
        .header("Content-Type", "application/json")
        .timeout(limit)
        .body(body)
        .send()
        .await
        .map_err(|e| {
            if e.is_timeout() {
                "Writing it down took too long."
            } else {
                NO_DAEMON
            }
        })?;
    let status = r.status().as_u16();
    let b = r.bytes().await.map_err(|_| NO_DAEMON)?;
    Ok((status, serde_json::from_slice(&b).unwrap_or_default()))
}

const NO_ENGINE: &str = "The speech engine is not downloaded yet. Settings > Voice has it.";

// Way is who writes it down: the daemon, or this Mac itself in a language ("" for the system's).
enum Way {
    Daemon,
    Mac(String),
}

fn way(d: &serde_json::Value) -> Result<Way, String> {
    let is = |k: &str| d[k].as_str().unwrap_or_default();
    if d["on"] != true {
        return Err("Voice input is off in Settings.".into());
    }
    match d["next"].as_str() {
        Some("mac") => Ok(Way::Mac(
            if is("language") == "auto" {
                is("speaks")
            } else {
                is("language")
            }
            .into(),
        )),
        Some("") if is("engine") == "hex" && d["hex_why"] == "" => {
            Err("Hex is not on this computer. Settings > Voice has others.".into())
        }
        Some("") if is("engine") == "hex" => Err(is("hex_why").into()),
        Some("") => Err(NO_ENGINE.into()),
        None if d["hex"] != true && d["ready"] != true => Err(NO_ENGINE.into()), // an older daemon
        _ => Ok(Way::Daemon),
    }
}

// warm has the engine load while the person talks, and says why nothing could write it down.
async fn warm() -> Result<Way, String> {
    let (status, d) = post("/warm", "{}".into(), Duration::from_secs(5)).await?;
    if status != 200 {
        return Ok(Way::Daemon); // the sound itself gets the answer
    }
    keep_cue(&d);
    let way = way(&d)?;
    if let Way::Mac(lang) = &way {
        let s = speech::ready(lang).await;
        if !s.why.is_empty() {
            return Err(s.why);
        }
    }
    Ok(way)
}

// CUE is how loud the person has the microphone's sounds, as the daemon said last: they do not wait for its answer.
static CUE: AtomicU32 = AtomicU32::new(50);

fn keep_cue(d: &serde_json::Value) {
    if let Some(v) = d["cue"].as_u64() {
        CUE.store(v.min(100) as u32, Ordering::Relaxed);
    }
}

// learn asks the daemon for it before the first time. Only that: warming up could have macOS put a question.
pub fn learn() {
    tauri::async_runtime::spawn(async {
        for _ in 0..10 {
            if let Some(h) = hub::smithy_home().and_then(|d| hub::read(&d))
                && let Ok(r) = reqwest::Client::new()
                    .get(format!("{}/v1/dictation", h.base))
                    .bearer_auth(&h.token)
                    .timeout(Duration::from_secs(5))
                    .send()
                    .await
                && let Ok(b) = r.bytes().await
            {
                return keep_cue(&serde_json::from_slice(&b).unwrap_or_default());
            }
            tokio::time::sleep(Duration::from_secs(3)).await; // it starts with the app
        }
    });
}

// TOLD is that the person knows another engine stepped in: once is enough while the app runs.
static TOLD: AtomicBool = AtomicBool::new(false);

async fn write_down(sound: &[i16]) -> Result<Said, String> {
    if let Way::Mac(lang) = warm().await? {
        let text = speech::hear(sound, &lang).await?;
        return Ok(Said { text, note: None });
    }
    let body = serde_json::json!({ "sound": talk::base64(sound) }).to_string();
    let (status, j) = post("", body, Duration::from_secs(130)).await?;
    let is = |k: &str| j[k].as_str().unwrap_or_default().to_string();
    match status {
        200 => Ok(Said {
            text: is("text"),
            note: Some(is("note")).filter(|n| !n.is_empty() && !TOLD.swap(true, Ordering::Relaxed)),
        }),
        409 => Err(NO_ENGINE.into()),
        _ if is("error").is_empty() => Err("It was not written down.".into()),
        _ => Err(format!("{}.", is("error").trim_end_matches('.'))),
    }
}

// ---- Turned on and off.

struct Live {
    talk: Talk,
    mac: Real,
    gesture: Gesture,
    _here: Option<Monitor>,
    there: Option<Monitor>, // once macOS allows it
    normal: Option<HotKey>,
    record: Option<Record>,
    // times is how often the keys were seen, and down that they are held now, for who tries them in Settings.
    times: u32,
    down: bool,
}

// Monitor hears of keys for as long as it lives.
struct Monitor(Retained<AnyObject>);

impl Drop for Monitor {
    fn drop(&mut self) {
        unsafe { NSEvent::removeMonitor(&self.0) };
    }
}

// Record is the person pressing the keys they want. Its end is told once, None when they left it.
struct Record {
    keys: Recorder,
    done: Option<oneshot::Sender<Option<Keys>>>,
    _monitor: Option<Monitor>,
}

thread_local!(static LIVE: RefCell<Option<Live>> = const { RefCell::new(None) });

fn now() -> u64 {
    static START: OnceLock<Instant> = OnceLock::new();
    START.get_or_init(Instant::now).elapsed().as_millis() as u64
}

fn on() -> bool {
    LIVE.with_borrow(|l| l.is_some())
}

// with is f on what is on, on the main thread; it says whether something goes on, which then ticks.
fn with(f: impl FnOnce(&mut Live)) -> bool {
    LIVE.with(|l| {
        let Ok(mut l) = l.try_borrow_mut() else {
            return false;
        };
        let Some(l) = l.as_mut() else { return false };
        f(l);
        if let Some(p) = &l.mac.panel {
            p.wave(now());
        }
        let busy = !l.talk.idle();
        if busy {
            tick(&l.mac.app);
        }
        busy
    })
}

async fn on_main<T: Send + 'static>(
    app: &AppHandle,
    f: impl FnOnce() -> T + Send + 'static,
) -> Option<T> {
    let (tx, rx) = oneshot::channel();
    let _ = app.run_on_main_thread(move || {
        let _ = tx.send(f());
    });
    rx.await.ok()
}

static TICKS: AtomicBool = AtomicBool::new(false);

// tick keeps the clock of talk.rs while something goes on; else nothing runs.
fn tick(app: &AppHandle) {
    if TICKS.swap(true, Ordering::Relaxed) {
        return;
    }
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        loop {
            tokio::time::sleep(Duration::from_millis(50)).await;
            let busy = on_main(&app, || {
                let busy = with(|l| l.talk.tick(&mut l.mac, now()));
                TICKS.store(busy, Ordering::Relaxed);
                busy
            });
            if busy.await != Some(true) {
                break;
            }
        }
    });
}

// moved is what a press or a release means, and nothing while the person chooses other keys.
fn moved(l: &mut Live, m: Move) {
    if l.record.is_some() {
        return;
    }
    if m != Move::Other {
        l.down = m == Move::Down;
        l.times += u32::from(l.down);
    }
    // Without the permission these keys are heard only in Smithy itself: then they are shown in Settings and do nothing.
    if l.there.is_none() && l.mac.keys.key.is_none() {
        return;
    }
    match m {
        Move::Down => {
            l.mac.seen.set(false);
            l.talk.down(&mut l.mac, now());
        }
        Move::Up => l.talk.up(&mut l.mac, now()),
        Move::Other => l.talk.other(&mut l.mac, now()),
    }
}

fn flags(flags: u64) {
    with(|l| {
        if let Some(m) = l.gesture.flags(flags) {
            moved(l, m);
        }
    });
}

// there hears of the modifiers in every other app. Before macOS allows it, it would hear nothing for good.
fn there() -> Option<Monitor> {
    let f =
        RcBlock::new(|e: NonNull<NSEvent>| flags(unsafe { e.as_ref() }.modifierFlags().0 as u64));
    NSEvent::addGlobalMonitorForEventsMatchingMask_handler(NSEventMask::FlagsChanged, &f)
        .map(Monitor)
}

// here hears of them in Smithy itself, which needs no permission.
fn here() -> Option<Monitor> {
    let f = RcBlock::new(|e: NonNull<NSEvent>| {
        flags(unsafe { e.as_ref() }.modifierFlags().0 as u64);
        e.as_ptr()
    });
    unsafe { NSEvent::addLocalMonitorForEventsMatchingMask_handler(NSEventMask::FlagsChanged, &f) }
        .map(Monitor)
}

// normal takes the normal key among the chosen ones, if there is one.
fn normal(k: &Keys) -> Option<HotKey> {
    thread_local! {
        static TALK: hotkey::Does = hotkey::does_both(|down| {
            with(|l| moved(l, if down { Move::Down } else { Move::Up }));
        });
    }
    let (key, _) = k.key.as_ref()?;
    hotkey::take(u32::from(*key), carbon(k.mods), TALK.with(|t| *t))
}

// choose waits for the person to press the keys they want, in Smithy, and gives them or why not; None when they left it.
// Nothing they press then reaches the page or a menu.
pub async fn choose(app: &AppHandle) -> Option<Result<Keys, String>> {
    let (tx, rx) = oneshot::channel();
    on_main(app, move || {
        with(|l| {
            l.talk.cancel(&mut l.mac);
            l.normal = None; // the present one may be pressed too
            l.record = Some(Record {
                keys: Recorder::default(),
                done: Some(tx),
                _monitor: pressed(),
            });
        });
    })
    .await;
    let got = rx.await.ok().flatten();
    on_main(app, move || {
        let why = got.as_ref().and_then(|k| {
            k.refuse().or_else(|| {
                (k.key.is_some() && normal(k).is_none())
                    .then(|| format!("macOS does not give Smithy {}. Choose others.", k.name()))
            })
        });
        leave();
        got.map(|k| why.map_or(Ok(k), Err))
    })
    .await
    .flatten()
}

fn pressed() -> Option<Monitor> {
    let f = RcBlock::new(|e: NonNull<NSEvent>| {
        let e = unsafe { e.as_ref() };
        let flags = e.modifierFlags().0 as u64;
        with(|l| {
            let Some(r) = &mut l.record else { return };
            let got = if e.r#type() == NSEventType::KeyDown {
                let text = e.charactersIgnoringModifiers();
                Some(r.keys.key(
                    e.keyCode(),
                    flags,
                    &text.map_or(String::new(), |t| t.to_string()),
                ))
            } else {
                r.keys.flags(flags).map(Some)
            };
            if let Some(got) = got
                && let Some(done) = r.done.take()
            {
                let _ = done.send(got);
            }
        });
        null_mut()
    });
    let mask = NSEventMask::FlagsChanged | NSEventMask::KeyDown;
    unsafe { NSEvent::addLocalMonitorForEventsMatchingMask_handler(mask, &f) }.map(Monitor)
}

// leave ends choosing keys, and the present ones work again. It runs on the main thread.
pub fn leave() {
    with(|l| {
        if l.record.take().is_some() {
            l.normal = normal(&l.mac.keys);
            l.gesture = Gesture::new(&l.mac.keys, held_any());
        }
    });
}

fn held_any() -> bool {
    let any = keys::SHIFT | keys::CONTROL | keys::OPTION | keys::COMMAND | keys::FN;
    unsafe { CGEventSourceFlagsState(SESSION) & any != 0 }
}

// Choice is all the person sets of it.
#[derive(Clone)]
pub struct Choice {
    pub keys: Keys,
    pub mode: Mode,
    pub rest: bool,
}

// set turns it on, or off (none). It runs on the main thread. first is that the person did it now: macOS may ask them.
pub fn set(app: &AppHandle, choice: Option<Choice>, first: bool) {
    let on = choice.is_some();
    LIVE.with_borrow_mut(|l| {
        if let Some(mut old) = l.take() {
            old.mac.rest = false;
            old.talk.cancel(&mut old.mac);
        }
        *l = choice.map(|c| Live {
            talk: Talk::new(&c.keys, c.mode, now()),
            gesture: Gesture::new(&c.keys, held_any()),
            _here: here(),
            there: None,
            normal: normal(&c.keys),
            record: None,
            times: 0,
            down: false,
            mac: Real {
                app: app.clone(),
                keys: c.keys,
                seen: Cell::new(false),
                font: font(app),
                rest: c.rest,
                sound: Arc::default(),
                mic: None,
                panel: None,
                escape: vec![],
                open: false,
                cue: None,
            },
        });
    });
    if !on {
        return;
    }
    if first {
        ask(app);
    }
    if !ready() {
        wait(app);
    }
}

// font is Smithy's own type, which the app has for its pages.
fn font(app: &AppHandle) -> Option<Vec<u8>> {
    let files = app.asset_resolver();
    let name = files
        .iter()
        .find(|(f, _)| f.contains("geist-latin-wght-normal") && f.ends_with(".woff2"))?
        .0
        .to_string();
    files.get(name).map(|a| a.bytes)
}

// ready begins to hear of the keys as soon as macOS allows it, and stops when it no longer does. It runs on the main
// thread.
pub fn ready() -> bool {
    let mut busy = None;
    let ready = LIVE.with(|l| {
        let Ok(mut l) = l.try_borrow_mut() else {
            return false;
        };
        let Some(l) = l.as_mut() else { return true };
        if !trusted() {
            l.there = None;
            return false;
        }
        if l.there.is_none() {
            l.there = there();
            if WAITS.load(Ordering::Relaxed) && missing() == Missing::Nothing {
                // The person is in System Settings: the sign tells them, and shows itself.
                let name = l.mac.keys.name();
                let what = format!("macOS allows it now. Try {name} in any app.");
                l.talk.tell(&mut l.mac, what, now());
                busy = Some(l.mac.app.clone());
            } else if l.mac.rest && l.talk.idle() {
                l.mac.show(None);
            }
        }
        l.there.is_some()
    });
    if let Some(app) = busy {
        tick(&app);
    }
    ready
}

// Seen is what Settings shows while one tries the keys.
#[derive(serde::Serialize, Default)]
pub struct Seen {
    down: bool,
    times: u32,
    doing: &'static str,
}

pub fn seen() -> Seen {
    LIVE.with(|l| {
        let l = l.try_borrow();
        l.ok().and_then(|l| {
            l.as_ref().map(|l| Seen {
                down: l.down,
                times: l.times,
                doing: l.talk.doing(),
            })
        })
    })
    .unwrap_or_default()
}

// warning is what is known against the keys that are on, "" when nothing is.
pub fn warning(k: &Keys) -> String {
    thread_local!(static KNOWN: RefCell<Option<(Keys, String)>> = const { RefCell::new(None) });
    KNOWN.with_borrow_mut(|w| {
        if w.as_ref().is_none_or(|w| w.0 != *k) {
            *w = Some((k.clone(), warn(k)));
        }
        w.as_ref().map(|w| w.1.clone()).unwrap_or_default()
    })
}

static WAITS: AtomicBool = AtomicBool::new(false);

// wait looks for that every second for ten minutes, in which the person is in System Settings.
fn wait(app: &AppHandle) {
    if WAITS.swap(true, Ordering::Relaxed) {
        return;
    }
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        for _ in 0..600 {
            tokio::time::sleep(Duration::from_secs(1)).await;
            if on_main(&app, ready).await != Some(false) {
                break;
            }
        }
        WAITS.store(false, Ordering::Relaxed);
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn who_writes_it_down() {
        let of = |d: serde_json::Value| match way(&d) {
            Ok(Way::Daemon) => "daemon".to_string(),
            Ok(Way::Mac(l)) => format!("mac {l}"),
            Err(why) => why,
        };
        let d = |next: &str, engine: &str, language: &str, why: &str| serde_json::json!({"on": true, "next": next, "engine": engine, "language": language, "speaks": "es", "hex_why": why});
        assert_eq!(of(d("hex", "auto", "auto", "")), "daemon");
        assert_eq!(of(d("mac", "mac", "auto", "")), "mac es");
        assert_eq!(of(d("mac", "mac", "it", "")), "mac it");
        assert_eq!(of(d("", "auto", "auto", "")), NO_ENGINE);
        assert_eq!(of(d("", "hex", "auto", "No model.")), "No model.");
        assert!(of(d("", "hex", "auto", "")).starts_with("Hex is not"));
        assert_eq!(of(serde_json::json!({"on": true, "hex": true})), "daemon");
        assert_eq!(of(serde_json::json!({"on": true, "hex": false})), NO_ENGINE);
        assert!(of(serde_json::json!({"on": false})).contains("off"));
    }

    unsafe extern "C" {
        fn CGEventKeyboardGetUnicodeString(event: Ref, most: usize, n: *mut usize, out: *mut u16);
        fn CGEventGetFlags(event: Ref) -> u64;
    }

    #[test]
    fn a_stroke_carries_its_text_and_no_other_key() {
        let text = "¡Mañana corro 🙂 it!";
        let s: Vec<u16> = text.encode_utf16().collect();
        for down in [true, false] {
            let (mut n, mut got) = (0, [0; 40]);
            let e = stroke(&s, down);
            unsafe {
                CGEventKeyboardGetUnicodeString(e, 40, &mut n, got.as_mut_ptr());
                assert_eq!(CGEventGetFlags(e), 0);
                CFRelease(e);
            }
            assert_eq!(String::from_utf16_lossy(&got[..n]), text);
        }
    }
}
