// The sign of talking to type in other apps: a small capsule low on the screen that has the pointer, over everything. It
// never becomes the active window and lets clicks through.
use crate::talk::Sign;
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, class, define_class, msg_send};
use objc2_app_kit::{
    NSBackingStoreType, NSBezierPath, NSColor, NSEvent, NSFont, NSPanel, NSScreen,
    NSStatusWindowLevel, NSTextField, NSView, NSWindowAnimationBehavior,
    NSWindowCollectionBehavior, NSWindowStyleMask, NSWorkspace,
};
use objc2_foundation::{NSData, NSPoint, NSRect, NSSize, NSString, ns_string};
use std::cell::RefCell;
use std::ffi::c_void;
use std::ptr::null;

#[link(name = "CoreText", kind = "framework")]
unsafe extern "C" {
    fn CTFontManagerCreateFontDescriptorFromData(data: &NSData) -> *mut c_void;
    fn CTFontCreateWithFontDescriptor(d: *mut c_void, size: f64, m: *const c_void) -> *mut NSFont;
    fn CFRelease(r: *mut c_void);
}

// letters is Smithy's own type from the web app's file, else the system's.
fn letters(file: Option<&[u8]>) -> Retained<NSFont> {
    const SIZE: f64 = 13.0;
    file.and_then(|f| unsafe {
        let d = CTFontManagerCreateFontDescriptorFromData(&NSData::with_bytes(f));
        if d.is_null() {
            return None;
        }
        let font = CTFontCreateWithFontDescriptor(d, SIZE, null());
        CFRelease(d);
        Retained::from_raw(font)
    })
    .unwrap_or_else(|| NSFont::systemFontOfSize(SIZE))
}

const PAD: f64 = 16.0;
const TALL: f64 = 40.0;
const BARS: usize = 11;
const BAR: f64 = 3.0;
const STEP: f64 = 5.0;
const BARS_H: f64 = 18.0;
const BARS_W: f64 = STEP * BARS as f64 - (STEP - BAR);
const GAP: f64 = 11.0;
const WIDEST: f64 = 380.0;
const REST: NSSize = NSSize {
    width: 44.0,
    height: 10.0,
};

// Bars is what stands before the words.
#[derive(Clone, Copy, PartialEq)]
enum Bars {
    None,
    Voice([f64; BARS]), // the newest is the last
    Wave(u64),          // it writes: a slow wave, at this millisecond
    Rest,               // nothing goes on: the capsule is a reminder
}

struct Look {
    bars: Bars,
    free: bool,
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
            // The web's --t-card, --t-line-strong, --t-ember and --t-text-3.
            let (card, line, ember, dim) = if l.dark {
                (rgb(0x19191b, 1.0), rgb(0xededed, 0.14), 0xf2762e, 0x9b9ba1)
            } else {
                (rgb(0xffffff, 1.0), rgb(0x171717, 0.16), 0xc2410c, 0x6b6b70)
            };
            // Nobody holds it: the edge says too that the microphone is open.
            let edge = if l.free { 2.0 } else { 1.0 };
            let inner = NSRect::new(
                NSPoint::new(edge / 2.0, edge / 2.0),
                NSSize::new(b.size.width - edge, b.size.height - edge),
            );
            let round = (inner.size.height / 2.0).min(TALL / 2.0);
            let p = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(inner, round, round);
            card.setFill();
            p.fill();
            if l.free { rgb(ember, 1.0) } else { line }.setStroke();
            p.setLineWidth(edge);
            p.stroke();
            let bar = |x: f64, w: f64, h: f64| {
                let at = NSPoint::new(x, (b.size.height - h) / 2.0);
                NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(
                    NSRect::new(at, NSSize::new(w, h)),
                    1.5,
                    1.5,
                )
                .fill();
            };
            match l.bars {
                Bars::None => {}
                Bars::Rest => {
                    rgb(dim, 0.9).setFill();
                    bar((b.size.width - 16.0) / 2.0, 16.0, 3.0);
                }
                Bars::Voice(v) => {
                    for (i, level) in v.into_iter().enumerate() {
                        // As in the web: without movement the bars stand still and get stronger with the voice.
                        let (tall, strong) = if l.still {
                            let k = 1.0 - (i as f64 - 5.0).abs() / 7.0;
                            (k, 0.25 + 0.75 * v[BARS - 1])
                        } else {
                            (0.17 + 0.83 * level, 1.0)
                        };
                        rgb(ember, strong).setFill();
                        bar(PAD + STEP * i as f64, BAR, BARS_H * tall);
                    }
                }
                Bars::Wave(ms) => {
                    for i in 0..BARS {
                        let t = ms as f64 / 1400.0 - i as f64 / BARS as f64;
                        let up = if l.still {
                            0.3
                        } else {
                            (std::f64::consts::TAU * t).sin().max(0.0)
                        };
                        rgb(dim, 0.5 + 0.5 * up).setFill();
                        bar(PAD + STEP * i as f64, BAR, BARS_H * (0.17 + 0.3 * up));
                    }
                }
            }
        }
    }
);

fn rgb(c: u32, a: f64) -> Retained<NSColor> {
    let p = |s: u32| f64::from(c >> s & 255) / 255.0;
    NSColor::colorWithSRGBRed_green_blue_alpha(p(16), p(8), p(0), a)
}

// View is what is in the capsule.
struct View {
    face: Retained<Face>,
    words: Retained<NSTextField>,
    more: Retained<NSTextField>,
    said: Option<(String, String)>,
}

impl View {
    fn new(mtm: MainThreadMarker, font: Option<&[u8]>) -> Self {
        let zero = NSRect::new(NSPoint::new(0.0, 0.0), REST);
        let face = Face::alloc(mtm).set_ivars(RefCell::new(Look {
            bars: Bars::Rest,
            free: false,
            dark: false,
            still: false,
        }));
        let face: Retained<Face> = unsafe { msg_send![super(face), initWithFrame: zero] };
        let font = letters(font);
        let field = || {
            let f = NSTextField::wrappingLabelWithString(ns_string!(""), mtm);
            f.setFont(Some(&font));
            f.setSelectable(false);
            face.addSubview(&f);
            f
        };
        let (words, more) = (field(), field());
        View {
            face,
            words,
            more,
            said: None,
        }
    }

    fn colors(&self, dark: bool, still: bool) {
        {
            let mut l = self.face.ivars().borrow_mut();
            (l.dark, l.still) = (dark, still);
        }
        let (text, dim) = if dark {
            (0xededed, 0x9b9ba1)
        } else {
            (0x18181a, 0x6b6b70)
        };
        self.words.setTextColor(Some(&rgb(text, 1.0)));
        self.more.setTextColor(Some(&rgb(dim, 1.0)));
    }

    // set puts sign in it, none for the reminder, and says how big it is when that is new.
    fn set(&mut self, sign: Option<&Sign>, now: u64) -> Option<NSSize> {
        let (words, more) = match sign {
            None => (String::new(), String::new()),
            Some(Sign::Listening { seconds, more, .. }) => (
                format!("Listening {}:{:02}", seconds / 60, seconds % 60),
                more.clone(),
            ),
            Some(Sign::Busy(s)) => (s.to_string(), String::new()),
            Some(Sign::Note(s)) => (s.clone(), String::new()),
        };
        let bars = {
            let mut l = self.face.ivars().borrow_mut();
            l.free = matches!(sign, Some(Sign::Listening { free: true, .. }));
            l.bars = match sign {
                None => Bars::Rest,
                Some(Sign::Note(_)) => Bars::None,
                Some(Sign::Busy(_)) => Bars::Wave(now),
                Some(Sign::Listening { level, .. }) => {
                    let mut v = match l.bars {
                        Bars::Voice(v) => v,
                        _ => [0.0; BARS],
                    };
                    v.rotate_left(1);
                    v[BARS - 1] = f64::from(level.clamp(0.0, 1.0).sqrt());
                    Bars::Voice(v)
                }
            };
            l.bars
        };
        self.face.setNeedsDisplay(true);
        let said = Some((words, more));
        if said == self.said {
            return None;
        }
        self.said = said;
        let (words, more) = self.said.as_ref()?;
        Some(self.lay(words, more, bars))
    }

    fn wave(&self, now: u64) {
        let mut l = self.face.ivars().borrow_mut();
        if let (Bars::Wave(_), false) = (l.bars, l.still) {
            l.bars = Bars::Wave(now);
            self.face.setNeedsDisplay(true);
        }
    }

    fn lay(&self, words: &str, more: &str, bars: Bars) -> NSSize {
        // The seconds do not move what is around them: all digits are as wide as the widest.
        let wide = |f: &NSTextField, s: &str| {
            let zeros: String = s
                .chars()
                .map(|c| if c.is_ascii_digit() { '0' } else { c })
                .collect();
            f.setStringValue(&NSString::from_str(&zeros));
            let z = f.sizeThatFits(NSSize::new(WIDEST, 400.0));
            f.setStringValue(&NSString::from_str(s));
            NSSize::new(z.width.ceil() + 1.0, z.height.ceil())
        };
        if bars == Bars::Rest {
            self.words.setHidden(true);
            self.more.setHidden(true);
            return REST;
        }
        let (a, b) = (wide(&self.words, words), wide(&self.more, more));
        self.words.setHidden(false);
        self.more.setHidden(more.is_empty());
        let left = PAD
            + if bars == Bars::None {
                0.0
            } else {
                BARS_W + GAP
            };
        let high = (a.height + 20.0).max(TALL);
        let at = |x: f64, z: NSSize| NSRect::new(NSPoint::new(x, (high - z.height) / 2.0), z);
        self.words.setFrame(at(left, a));
        let mut end = left + a.width;
        if !more.is_empty() {
            self.more.setFrame(at(end + GAP, b));
            end += GAP + b.width;
        }
        NSSize::new(end + PAD, high)
    }
}

pub struct Panel {
    panel: Retained<NSPanel>,
    view: View,
    size: NSSize,
    screen: Option<NSRect>,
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

// spot is where a sign of this size stands on a screen, of which the Dock and the menu bar are not part.
fn spot(screen: NSRect, size: NSSize) -> NSPoint {
    NSPoint::new(
        (screen.origin.x + (screen.size.width - size.width) / 2.0).round(),
        screen.origin.y + 24.0,
    )
}

fn has(r: NSRect, p: NSPoint) -> bool {
    p.x >= r.origin.x
        && p.x < r.origin.x + r.size.width
        && p.y >= r.origin.y
        && p.y < r.origin.y + r.size.height
}

impl Panel {
    pub fn new(font: Option<&[u8]>) -> Self {
        let mtm = MainThreadMarker::new().expect("the sign is drawn on the main thread");
        let panel = NSPanel::initWithContentRect_styleMask_backing_defer(
            NSPanel::alloc(mtm),
            NSRect::new(NSPoint::new(0.0, 0.0), REST),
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
        let view = View::new(mtm, font);
        panel.setContentView(Some(&view.face));
        Panel {
            panel,
            view,
            size: REST,
            screen: None,
        }
    }

    // show is sign, or the reminder that rests there while nothing goes on.
    pub fn show(&mut self, sign: Option<&Sign>, now: u64) {
        let new = self.view.set(sign, now);
        if new.is_some() {
            // A theme or a choice of the person may have changed since.
            let still = NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceMotion();
            self.view.colors(is_dark(), still);
            self.panel.setAnimationBehavior(if still {
                NSWindowAnimationBehavior::None
            } else {
                NSWindowAnimationBehavior::UtilityWindow // it fades in and out
            });
        }
        let mtm = MainThreadMarker::from(&*self.panel);
        let p = NSEvent::mouseLocation();
        let screen = NSScreen::screens(mtm)
            .iter()
            .find(|s| has(s.frame(), p))
            .or_else(|| NSScreen::mainScreen(mtm))
            .map(|s| s.visibleFrame());
        if new.is_none() && screen == self.screen {
            return;
        }
        self.size = new.unwrap_or(self.size);
        self.screen = screen;
        if let Some(s) = screen {
            let at = spot(s, self.size);
            self.panel
                .setFrame_display(NSRect::new(at, self.size), true);
        }
        self.panel.invalidateShadow();
        self.panel.orderFrontRegardless();
    }

    // wave moves it on while it writes, which nothing else tells of.
    pub fn wave(&self, now: u64) {
        self.view.wave(now);
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use objc2::rc::Allocated;
    use std::ptr::null_mut;

    #[test]
    fn it_stands_low_in_the_middle_of_that_screen() {
        let left = NSRect::new(NSPoint::new(-1920.0, 200.0), NSSize::new(1920.0, 1055.0));
        let p = spot(left, NSSize::new(300.0, 40.0));
        assert_eq!((p.x, p.y), (-1110.0, 224.0));
        assert!(has(left, p) && !has(left, NSPoint::new(0.0, 300.0)));
    }

    // twice is an empty picture of that size with two dots to a point.
    unsafe fn twice(size: NSSize) -> Retained<AnyObject> {
        let (w, h) = (size.width as isize * 2, size.height as isize * 2);
        unsafe {
            let r: Allocated<AnyObject> = msg_send![class!(NSBitmapImageRep), alloc];
            let r: Retained<AnyObject> = msg_send![r, initWithBitmapDataPlanes: null_mut::<*mut u8>(), pixelsWide: w, pixelsHigh: h, bitsPerSample: 8isize, samplesPerPixel: 4isize, hasAlpha: true, isPlanar: false, colorSpaceName: ns_string!("NSCalibratedRGBColorSpace"), bytesPerRow: 0isize, bitsPerPixel: 0isize];
            let _: () = msg_send![&*r, setSize: size];
            r
        }
    }

    // The sign in each of its states as pictures, to look at:
    // SMITHY_SIGN_SHOTS=<folder> SMITHY_SIGN_FONT=<woff2> cargo test the_sign
    #[test]
    fn the_sign() {
        let Ok(dir) = std::env::var("SMITHY_SIGN_SHOTS") else {
            return;
        };
        // Tests have no main thread. Views, unlike windows, are drawn on any one, and nobody else has these.
        let mtm = unsafe { MainThreadMarker::new_unchecked() };
        let font = std::env::var("SMITHY_SIGN_FONT")
            .ok()
            .and_then(|f| std::fs::read(f).ok());
        let listen = |more: &str, free: bool| {
            let more = more.to_string();
            move |level: f32| Sign::Listening {
                level,
                seconds: 7,
                more: more.clone(),
                free,
            }
        };
        let hint = "Right Option to finish, Escape to drop";
        type Of = Box<dyn Fn(f32) -> Sign>;
        let states: Vec<(&str, Option<Of>)> = vec![
            ("rest", None),
            ("open", Some(Box::new(|_| Sign::Busy("One moment")))),
            ("hold", Some(Box::new(listen("", false)))),
            ("tap", Some(Box::new(listen(hint, true)))),
            (
                "silent",
                Some(Box::new(listen("Nothing heard, ends in 4", true))),
            ),
            ("ends", Some(Box::new(listen("Ends in 8", false)))),
            ("writing", Some(Box::new(|_| Sign::Busy("Writing it down")))),
            (
                "short",
                Some(Box::new(|_| Sign::Note("No words were heard.".into()))),
            ),
            (
                "error",
                Some(Box::new(|_| {
                    Sign::Note("Hex 4.0.0 could not write it down: invalid model. Press the keys to try again, Escape to drop it.".into())
                })),
            ),
        ];
        for dark in [true, false] {
            for still in [false, true] {
                for (name, sign) in &states {
                    let mut v = View::new(mtm, font.as_deref());
                    v.colors(dark, still);
                    let mut size = REST;
                    for (i, level) in [
                        0.02, 0.1, 0.4, 0.2, 0.05, 0.3, 0.6, 0.35, 0.1, 0.02, 0.25, 0.5,
                    ]
                    .into_iter()
                    .enumerate()
                    {
                        let s = sign.as_ref().map(|f| f(level));
                        size = v.set(s.as_ref(), 60 * i as u64).unwrap_or(size);
                    }
                    let r = NSRect::new(NSPoint::new(0.0, 0.0), size);
                    v.face.setFrame(r);
                    let png: Retained<NSData> = unsafe {
                        let rep = twice(size);
                        let _: () =
                            msg_send![&*v.face, cacheDisplayInRect: r, toBitmapImageRep: &*rep];
                        let none: Retained<AnyObject> = msg_send![class!(NSDictionary), dictionary];
                        msg_send![&*rep, representationUsingType: 4usize, properties: &*none]
                    };
                    let f = format!(
                        "{dir}/sign-{name}-{}{}.png",
                        if dark { "dark" } else { "light" },
                        if still { "-still" } else { "" }
                    );
                    std::fs::write(f, png.to_vec()).unwrap();
                }
            }
        }
    }
}
