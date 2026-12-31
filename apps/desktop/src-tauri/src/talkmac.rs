// The Mac under talk.rs. It asks for two permissions, once the person turned it on: the microphone, and
// Accessibility, which is what lets an app both notice two keys elsewhere and type there. It only hears of the keys
// that write nothing (Shift, Option..), never of what is typed, and does not touch the clipboard.
use crate::cue::{self, Cue};
use crate::hotkey::{self, HotKey};
use crate::hub;
use crate::speech;
use crate::talk::{self, Heard, Mac, Pair, Said, Sign, Talk};
use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{AnyObject, Bool};
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, class, define_class, msg_send};
use objc2_app_kit::{
    NSBackingStoreType, NSBezierPath, NSColor, NSEvent, NSEventMask, NSFont, NSPanel,
    NSRunningApplication, NSScreen, NSStatusWindowLevel, NSTextField, NSView,
    NSWindowCollectionBehavior, NSWindowStyleMask, NSWorkspace,
};
use objc2_foundation::{NSDictionary, NSNumber, NSPoint, NSRect, NSSize, NSString, ns_string};
use std::cell::RefCell;
use std::ffi::c_void;
use std::ptr::{NonNull, null, null_mut};
use std::sync::atomic::{AtomicBool, AtomicU32, Ordering};
use std::sync::mpsc::{Sender, channel};
use std::sync::{Arc, Mutex, OnceLock};
use std::time::{Duration, Instant};
use tauri::AppHandle;
use tauri_plugin_http::reqwest;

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

fn trusted() -> bool {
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
        Missing::Accessibility if on() && !ASKED.swap(true, Ordering::Relaxed) => unsafe {
            let yes = NSNumber::new_bool(true);
            let o = NSDictionary::from_slices(&[kAXTrustedCheckOptionPrompt], &[&*yes]);
            AXIsProcessTrustedWithOptions(&*o);
        },
        _ => {}
    }
}

// permit is the button beside what is missing: macOS asks, or, when it did already, its settings open where that is.
pub fn permit(app: &AppHandle) {
    let pane = match missing() {
        Missing::Nothing => return,
        Missing::Microphone if microphone() == 0 => "",
        Missing::Microphone => "Privacy_Microphone",
        Missing::Accessibility if !ASKED.load(Ordering::Relaxed) => "",
        Missing::Accessibility => "Privacy_Accessibility",
    };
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

struct Real {
    app: AppHandle,
    pair: &'static Pair,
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
            return Err("macOS does not let Smithy type in other apps. Settings > Voice says where to allow it.".into());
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
            if open || matches!(sign, Some(Sign::Busy(_))) {
                self.cue = cue::play(open, CUE.load(Ordering::Relaxed));
            }
        }
        let Some(sign) = sign else {
            self.panel = None;
            self.escape.clear();
            return;
        };
        if self.escape.is_empty() {
            self.escape = escape(self.pair);
        }
        self.panel.get_or_insert_with(Panel::new).show(&sign);
    }

    fn held(&self) -> bool {
        unsafe { CGEventSourceFlagsState(SESSION) & self.pair.sides == self.pair.sides }
    }

    fn presses(&self) -> u32 {
        const KEY: u32 = 10;
        const CLICKS: [u32; 2] = [1, 3];
        unsafe {
            CLICKS
                .iter()
                .fold(CGEventSourceCounterForEventType(SESSION, KEY), |n, k| {
                    n.wrapping_add(CGEventSourceCounterForEventType(SESSION, *k))
                })
        }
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

// escape takes Escape for as long as the sign is seen, alone and with the two keys: the app in front gets none of it.
fn escape(pair: &Pair) -> Vec<HotKey> {
    const ESCAPE: u32 = 53;
    thread_local! {
        static CANCEL: hotkey::Does = hotkey::does(|| {
            with(|l| l.talk.cancel(&mut l.mac));
        });
    }
    let with_pair = [
        (talk::COMMAND, hotkey::COMMAND),
        (talk::SHIFT, hotkey::SHIFT),
        (talk::OPTION, hotkey::OPTION),
        (talk::CONTROL, hotkey::CONTROL),
    ]
    .iter()
    .filter(|(k, _)| pair.sides & k != 0)
    .fold(0, |m, (_, carbon)| m | carbon);
    [0, with_pair]
        .into_iter()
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

// ---- The sign: a small panel that never becomes the active window and lets clicks through.

struct Look {
    level: Option<f64>, // none: no bars
    dark: bool,
    still: bool,
}

define_class!(
    #[unsafe(super(NSView))]
    #[thread_kind = MainThreadOnly]
    #[name = "SmithyTalkSign"]
    #[ivars = RefCell<Look>]
    struct Face;

    impl Face {
        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let l = self.ivars().borrow();
            let b = self.bounds();
            let inner = NSRect::new(
                NSPoint::new(0.5, 0.5),
                NSSize::new(b.size.width - 1.0, b.size.height - 1.0),
            );
            // The web's --t-card, --t-line-strong and --t-ember.
            let (card, line) = if l.dark {
                (rgb(0x19191b, 1.0), rgb(0xededed, 0.14))
            } else {
                (rgb(0xffffff, 1.0), rgb(0x171717, 0.16))
            };
            let p = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(inner, 10.0, 10.0);
            card.setFill();
            p.fill();
            line.setStroke();
            p.stroke();
            let Some(level) = l.level else { return };
            for (i, k) in [0.45, 0.75, 1.0, 0.75, 0.45].into_iter().enumerate() {
                // As in the web: without movement the bars stand still and get stronger with the voice.
                let (tall, strong) = if l.still {
                    (k, 0.25 + 0.75 * level)
                } else {
                    (0.2 + 0.8 * level * k, 1.0)
                };
                rgb(if l.dark { 0xf2762e } else { 0xc2410c }, strong).setFill();
                let h = BARS_H * tall;
                let at = NSPoint::new(PAD + 5.0 * i as f64, (b.size.height - h) / 2.0);
                let bar = NSRect::new(at, NSSize::new(3.0, h));
                NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bar, 1.5, 1.5).fill();
            }
        }
    }
);

fn rgb(c: u32, a: f64) -> Retained<NSColor> {
    let p = |s: u32| f64::from(c >> s & 255) / 255.0;
    NSColor::colorWithSRGBRed_green_blue_alpha(p(16), p(8), p(0), a)
}

const PAD: f64 = 14.0;
const BARS_H: f64 = 16.0;
const BARS_W: f64 = 23.0;
const GAP: f64 = 9.0;
const WIDEST: f64 = 380.0;

struct Panel {
    panel: Retained<NSPanel>,
    face: Retained<Face>,
    words: Retained<NSTextField>,
    said: String,
}

impl Drop for Panel {
    fn drop(&mut self) {
        self.panel.orderOut(None);
    }
}

fn is_dark() -> bool {
    let style: Option<Retained<NSString>> = unsafe {
        let d: Retained<AnyObject> = msg_send![class!(NSUserDefaults), standardUserDefaults];
        msg_send![&*d, stringForKey: ns_string!("AppleInterfaceStyle")]
    };
    style.is_some_and(|s| s.to_string() == "Dark")
}

impl Panel {
    fn new() -> Self {
        let mtm = MainThreadMarker::new().expect("the sign is drawn on the main thread");
        let zero = NSRect::new(NSPoint::new(0.0, 0.0), NSSize::new(10.0, 10.0));
        let panel = NSPanel::initWithContentRect_styleMask_backing_defer(
            NSPanel::alloc(mtm),
            zero,
            NSWindowStyleMask::Borderless | NSWindowStyleMask::NonactivatingPanel,
            NSBackingStoreType::Buffered,
            false,
        );
        unsafe { panel.setReleasedWhenClosed(false) };
        panel.setLevel(NSStatusWindowLevel);
        panel.setCollectionBehavior(
            NSWindowCollectionBehavior::CanJoinAllSpaces
                | NSWindowCollectionBehavior::FullScreenAuxiliary
                | NSWindowCollectionBehavior::Stationary
                | NSWindowCollectionBehavior::IgnoresCycle,
        );
        panel.setHidesOnDeactivate(false);
        panel.setIgnoresMouseEvents(true);
        panel.setOpaque(false);
        panel.setBackgroundColor(Some(&NSColor::clearColor()));
        panel.setHasShadow(true);
        let dark = is_dark();
        let face = Face::alloc(mtm).set_ivars(RefCell::new(Look {
            level: None,
            dark,
            still: NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceMotion(),
        }));
        let face: Retained<Face> = unsafe { msg_send![super(face), initWithFrame: zero] };
        let words = NSTextField::wrappingLabelWithString(ns_string!(""), mtm);
        words.setFont(Some(&NSFont::monospacedDigitSystemFontOfSize_weight(
            13.0, 0.0,
        )));
        words.setTextColor(Some(&rgb(if dark { 0xededed } else { 0x18181a }, 1.0)));
        words.setSelectable(false);
        face.addSubview(&words);
        panel.setContentView(Some(&face));
        Panel {
            panel,
            face,
            words,
            said: String::new(),
        }
    }

    fn show(&mut self, sign: &Sign) {
        let (level, said) = match sign {
            Sign::Listening { level, seconds } => (
                Some(f64::from(level.sqrt())),
                format!("Listening  {}:{:02}", seconds / 60, seconds % 60),
            ),
            Sign::Busy(s) => (None, s.to_string()),
            Sign::Note(s) => (None, s.clone()),
        };
        {
            let mut l = self.face.ivars().borrow_mut();
            // A voice comes and goes faster than the eye likes.
            l.level = level.map(|n| (l.level.unwrap_or(0.0) + n) / 2.0);
        }
        self.face.setNeedsDisplay(true);
        if said == self.said {
            return;
        }
        self.words.setStringValue(&NSString::from_str(&said));
        self.said = said;
        self.place(if level.is_some() { BARS_W + GAP } else { 0.0 });
    }

    // place fits the panel around its words, low in the middle of the screen that has the keyboard.
    fn place(&self, left: f64) {
        let fit = self.words.sizeThatFits(NSSize::new(WIDEST, 400.0));
        let (w, h) = (fit.width.ceil(), fit.height.ceil());
        let size = NSSize::new(w + left + 2.0 * PAD, (h + 18.0).max(36.0));
        self.words.setFrame(NSRect::new(
            NSPoint::new(PAD + left, (size.height - h) / 2.0),
            NSSize::new(w, h),
        ));
        let mtm = MainThreadMarker::from(&*self.panel);
        if let Some(s) = NSScreen::mainScreen(mtm) {
            let v = s.visibleFrame();
            let at = NSPoint::new(
                (v.origin.x + (v.size.width - size.width) / 2.0).round(),
                v.origin.y + 24.0,
            );
            self.panel.setFrame_display(NSRect::new(at, size), true);
        }
        self.panel.invalidateShadow();
        self.panel.orderFrontRegardless();
    }
}

// ---- Turned on and off.

struct Live {
    talk: Talk,
    mac: Real,
    watch: Vec<Retained<AnyObject>>, // the monitors of the keys, once macOS allows them
    down: bool,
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
    let (tx, rx) = tokio::sync::oneshot::channel();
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

fn keys(flags: u64) {
    with(|l| {
        let down = l.mac.pair.down(flags);
        if down != l.down {
            l.down = down;
            if down {
                l.talk.down(&mut l.mac, now());
            } else {
                l.talk.up(&mut l.mac, now());
            }
        }
    });
}

// watch hears of the two keys, here and in every other app. Before macOS allows it, it would hear nothing for good.
fn watch() -> Vec<Retained<AnyObject>> {
    let mask = NSEventMask::FlagsChanged;
    let flags = |e: NonNull<NSEvent>| keys(unsafe { e.as_ref() }.modifierFlags().0 as u64);
    let there = RcBlock::new(flags);
    let here = RcBlock::new(move |e: NonNull<NSEvent>| {
        flags(e);
        e.as_ptr()
    });
    [
        NSEvent::addGlobalMonitorForEventsMatchingMask_handler(mask, &there),
        unsafe { NSEvent::addLocalMonitorForEventsMatchingMask_handler(mask, &here) },
    ]
    .into_iter()
    .flatten()
    .collect()
}

// set turns it on with these keys, or off (none). It runs on the main thread. first is that the person did it now:
// macOS may ask them.
pub fn set(app: &AppHandle, pair: Option<&'static Pair>, first: bool) {
    LIVE.with_borrow_mut(|l| {
        if let Some(mut old) = l.take() {
            old.talk.cancel(&mut old.mac);
            for w in &old.watch {
                unsafe { NSEvent::removeMonitor(w) };
            }
        }
        *l = pair.map(|pair| Live {
            talk: Talk::default(),
            mac: Real {
                app: app.clone(),
                pair,
                sound: Arc::default(),
                mic: None,
                panel: None,
                escape: vec![],
                open: false,
                cue: None,
            },
            watch: vec![],
            down: false,
        });
    });
    if pair.is_none() {
        return;
    }
    if first {
        ask(app);
    }
    if !ready() {
        wait(app);
    }
}

// ready begins to hear of the keys as soon as macOS allows it. It runs on the main thread.
pub fn ready() -> bool {
    LIVE.with_borrow_mut(|l| {
        let Some(l) = l else { return true };
        if l.watch.is_empty() && trusted() {
            l.watch = watch();
        }
        !l.watch.is_empty()
    })
}

// wait looks for that every two seconds for ten minutes, in which the person is in System Settings.
fn wait(app: &AppHandle) {
    static WAITS: AtomicBool = AtomicBool::new(false);
    if WAITS.swap(true, Ordering::Relaxed) {
        return;
    }
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        for _ in 0..300 {
            tokio::time::sleep(Duration::from_secs(2)).await;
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
