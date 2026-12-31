// The sound as the microphone begins to listen, and as it stops, for talking to type in other apps: there is no page to
// play the web's own (apps/web lib/sound.ts), so the same two notes of a struck bar are made here.
use objc2::rc::{Allocated, Retained};
use objc2::runtime::AnyObject;
use objc2::{class, msg_send};
use objc2_foundation::NSData;

const RATE: f32 = 16000.0;

// Cue is a sound that plays: it ends when this goes.
pub type Cue = Retained<AnyObject>;

// notes is one of the two: up as it begins to listen, down as it stops. volume is 0 to 100.
fn notes(up: bool, volume: u32) -> Vec<i16> {
    let (first, then) = if up { (440.0, 587.3) } else { (587.3, 440.0) };
    let loud = (volume.min(100) as f32 / 100.0).powf(1.6) * 0.3;
    let mut out = vec![0f32; (RATE * 0.2) as usize];
    // Each: its pitch, when, how long, how strong. Then the overtones of the bar.
    for (f, at, len, g) in [(first, 0.0, 0.09, 0.5), (then, 0.06, 0.12, 0.6)] {
        for (ratio, level, life) in [(1.0, 1.0, 1.0), (2.756, 0.18, 0.45)] {
            let (from, n) = ((at * RATE) as usize, (len * life * RATE) as usize);
            for i in 0..n {
                let t = i as f32 / RATE;
                let rise = (t / 0.006).min(1.0);
                let fall = (-6.0 * i as f32 / n as f32).exp() * (1.0 - i as f32 / n as f32);
                out[from + i] +=
                    (std::f32::consts::TAU * f * ratio * t).sin() * g * level * rise * fall;
            }
        }
    }
    out.iter().map(|x| (x * loud * 32767.0) as i16).collect()
}

// play begins one of them, none at no volume. The caller keeps what it gets while it sounds.
pub fn play(up: bool, volume: u32) -> Option<Cue> {
    if volume == 0 {
        return None;
    }
    let data = NSData::with_bytes(&crate::speech::wav(&notes(up, volume)));
    unsafe {
        let s: Allocated<AnyObject> = msg_send![class!(NSSound), alloc];
        let s: Option<Retained<AnyObject>> = msg_send![s, initWithData: &*data];
        let s = s?;
        let _: bool = msg_send![&*s, play];
        Some(s)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn two_sounds_that_are_heard_and_do_not_click() {
        let (up, down) = (notes(true, 50), notes(false, 50));
        assert_ne!(up, down);
        for s in [&up, &down] {
            let peak = s.iter().map(|x| x.unsigned_abs()).max().unwrap();
            assert!((500..12000).contains(&peak), "peak {peak}");
            assert!(s[0].abs() < 50 && s[s.len() - 1].abs() < 50);
        }
        assert!(notes(true, 0).iter().all(|x| *x == 0));
    }

    #[test]
    fn macos_takes_it() {
        assert!(play(true, 0).is_none());
        assert!(play(true, 1).is_some(), "NSSound cannot read it");
    }
}
