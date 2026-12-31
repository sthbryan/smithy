// Talking to type in other apps (TK-323): keys pressed anywhere, and what was said is typed where the cursor is. This is the
// part without a Mac in it: the steps from a press to text. keys.rs has the keys, talkmac.rs the Mac; the daemon of this
// computer writes it down (POST /v1/dictation, ADR 0029), or the Mac itself (speech.rs) when the person chose that.
use crate::keys::Keys;
use std::sync::Arc;

pub const RATE: usize = 16000;

// Mode is how the keys are used.
#[derive(Debug, Clone, Copy, PartialEq, Default)]
pub enum Mode {
    #[default]
    Hold,
    Tap,
    Double,
}

impl Mode {
    pub const ALL: [Mode; 3] = [Mode::Hold, Mode::Tap, Mode::Double];

    pub fn id(self) -> &'static str {
        match self {
            Mode::Hold => "hold",
            Mode::Tap => "tap",
            Mode::Double => "double",
        }
    }

    pub fn of(id: &str) -> Mode {
        Mode::ALL
            .into_iter()
            .find(|m| m.id() == id)
            .unwrap_or_default()
    }
}

// HOLD is how long the keys are held before it listens: a shortcut that begins with them is over by then.
const HOLD: u64 = 150;
// HOLD_ALONE is that for one modifier by itself: shortcuts of its kind begin with it, and people look for the letter.
const HOLD_ALONE: u64 = 300;
// TAP is the longest press that still is a tap, and DOUBLE the longest from the first of two to the second.
const TAP: u64 = 400;
const DOUBLE: u64 = 400;
// SHORTCUT is how long another key still says that this was one, and not somebody talking.
const SHORTCUT: u64 = 1000;
// SLIP is that after a tap: the finger is off, and one may soon click where the words shall go.
const SLIP: u64 = 400;
// TAIL is what is still heard after the keys are let go: people let go on their last word.
const TAIL: u64 = 150;
const SILENT: u64 = 3000;
// QUIET ends it when nobody talks and no finger is on the keys: long enough to think, short for an open microphone.
const QUIET: u64 = 20_000;
// SOON is how long before an end of its own the sign says so.
const SOON: u64 = 5000;
// NOTE is how long a word stays, a longer one READ for each letter.
const NOTE: u64 = 4000;
const READ: u64 = 80;
// KEEP is how long what could not be written waits for one more try.
const KEEP: u64 = 30_000;
const LEAST: usize = RATE * 3 / 10;
const MOST: usize = 179 * RATE; // the daemon takes 3 minutes

// Sign is what the person sees while it goes on.
#[derive(Debug, Clone, PartialEq)]
pub enum Sign {
    // more is what to do next, or that it ends soon; free is that no finger holds it on.
    Listening {
        level: f32,
        seconds: usize,
        more: String,
        free: bool,
    },
    Busy(&'static str),
    Note(String),
}

#[derive(Debug, Clone, Default)]
pub struct Heard {
    pub samples: usize,
    pub level: f32,
    pub error: Option<String>,
}

// Said is what came of the sound.
#[derive(Debug, PartialEq)]
pub struct Said {
    pub text: String,
    // note is one more thing to tell the person, after the words are typed.
    pub note: Option<String>,
}

impl From<&str> for Said {
    fn from(text: &str) -> Self {
        Said {
            text: text.into(),
            note: None,
        }
    }
}

// Mac is all it needs of the computer. show(None) takes the sign away; while there is one, Escape comes here.
pub trait Mac {
    // refuse is why nobody can talk now, such as a password field.
    fn refuse(&self) -> Option<String>;
    fn listen(&mut self, turn: u64);
    fn heard(&self) -> Heard;
    fn stop(&mut self) -> Vec<i16>;
    fn send(&mut self, turn: u64, sound: Arc<Vec<i16>>);
    // write types text where the cursor is and says how many keys it pressed for it.
    fn write(&mut self, text: &str) -> Result<u32, String>;
    fn show(&mut self, sign: Option<Sign>);
    // held is a second look at the keys: a password field or a locked screen can swallow that they were let go.
    fn held(&self) -> bool;
    // presses counts the keys and clicks so far, of any app; which ones it never learns. clicks are only those.
    fn presses(&self) -> u32;
    fn clicks(&self) -> u32;
    // typing is that a key went down a moment ago.
    fn typing(&self) -> bool;
    fn front(&self) -> i32;
}

#[derive(Clone)]
enum Kept {
    Sound(Arc<Vec<i16>>),
    Text(String),
}

enum Phase {
    Idle,
    Held {
        at: u64,
        presses: u32,
        kept: Option<Kept>,
    },
    // Tapped is the first of two.
    Tapped {
        at: u64,
        presses: u32,
    },
    Listening {
        at: u64,
        presses: u32,
        samples: usize,
        grew: u64,
        up: Option<u64>,
        voice: Voice,
    },
    Writing {
        sound: Arc<Vec<i16>>,
        again: bool,
    },
    Kept {
        kept: Kept,
        until: u64,
    },
    Note {
        until: u64,
    },
}

// Voice is when somebody was heard last. What the room sounds like by itself is learnt on the way.
struct Voice {
    room: f32,
    last: u64,
    samples: usize,
    ever: bool,
}

impl Voice {
    fn hear(&mut self, level: f32, samples: usize, now: u64) {
        self.room = if level < self.room {
            level
        } else {
            self.room + (level - self.room) * 0.002
        };
        if level > (self.room * 3.0).max(0.015) {
            (self.last, self.samples, self.ever) = (now, samples, true);
        }
    }
}

// Last is where the words before went: what is said next goes on after a space.
struct Last {
    front: i32,
    presses: u32,
    own: u32,
}

// Since is how it was as the keys went down: whether that went on right after the words before.
struct Since {
    joins: bool,
    presses: u32,
    clicks: u32,
}

pub struct Talk {
    phase: Phase,
    turn: u64, // what comes back to an older turn is dropped
    front: i32,
    last: Option<Last>,
    since: Since,
    mode: Mode,
    hold: u64,
    // normal is a normal key among them: it is ours alone, so other keys say nothing about it, and it counts itself.
    normal: bool,
    // press is a tap that may still become one: when, and the keys and clicks until then.
    press: Option<(u64, u32)>,
    more: String,
}

// All times are milliseconds of one clock.
impl Talk {
    // new begins its turns at now, so that no answer to one before it, with other keys, is taken for its own.
    pub fn new(keys: &Keys, mode: Mode, now: u64) -> Self {
        let name = keys.name();
        let mut c = name.chars();
        let name: String = c
            .next()
            .into_iter()
            .flat_map(char::to_uppercase)
            .chain(c)
            .collect();
        Talk {
            phase: Phase::Idle,
            turn: now,
            front: 0,
            last: None,
            since: Since {
                joins: false,
                presses: 0,
                clicks: 0,
            },
            mode,
            hold: if keys.alone() { HOLD_ALONE } else { HOLD },
            normal: keys.key.is_some(),
            press: None,
            more: if mode == Mode::Hold {
                String::new()
            } else {
                format!("{name} to finish, Escape to drop")
            },
        }
    }

    pub fn idle(&self) -> bool {
        matches!(self.phase, Phase::Idle)
    }

    // doing is what Settings shows while one tries the keys.
    pub fn doing(&self) -> &'static str {
        match self.phase {
            Phase::Idle | Phase::Held { .. } | Phase::Tapped { .. } => "",
            Phase::Listening { .. } => "listening",
            Phase::Writing { .. } => "writing",
            Phase::Kept { .. } | Phase::Note { .. } => "note",
        }
    }

    pub fn down(&mut self, m: &mut dyn Mac, now: u64) {
        if !matches!(
            self.phase,
            Phase::Listening { .. } | Phase::Writing { .. } | Phase::Tapped { .. }
        ) {
            let presses = m.presses();
            self.since = Since {
                joins: self.last.as_ref().is_some_and(|l| {
                    let n = presses.wrapping_sub(l.presses);
                    l.front == m.front() && (n == 0 || n == l.own || self.normal && n == l.own + 1)
                }),
                presses,
                clicks: m.clicks(),
            };
        }
        if self.mode != Mode::Hold {
            if self.normal {
                self.tapped(m, now);
            } else {
                self.press = (!m.typing()).then(|| (now, m.presses()));
            }
            return;
        }
        let kept = match std::mem::replace(&mut self.phase, Phase::Idle) {
            Phase::Idle | Phase::Note { .. } => None,
            Phase::Kept { kept, .. } => Some(kept),
            other => {
                self.phase = other;
                return;
            }
        };
        self.phase = Phase::Held {
            at: now,
            presses: m.presses(),
            kept,
        };
    }

    pub fn up(&mut self, m: &mut dyn Mac, now: u64) {
        if self.mode != Mode::Hold {
            if let Some((at, presses)) = self.press.take()
                && now <= at + TAP
                && m.presses() == presses
            {
                self.tapped(m, now);
            }
            return;
        }
        match &mut self.phase {
            Phase::Held { kept, .. } => match kept.take() {
                None => self.end(m),
                Some(kept) => self.once_more(m, kept, now),
            },
            Phase::Listening { up, .. } => {
                up.get_or_insert(now);
            }
            _ => {}
        }
    }

    // other is that another modifier came to ours: it was a shortcut.
    pub fn other(&mut self, m: &mut dyn Mac, now: u64) {
        self.press = None;
        match &self.phase {
            Phase::Held { .. } => self.not_ours(m, now),
            Phase::Tapped { .. } => self.end(m),
            Phase::Listening { at, .. } if now < at + self.slip() => self.cancel(m),
            _ => {}
        }
    }

    fn slip(&self) -> u64 {
        match self.mode {
            _ if self.normal => 0,
            Mode::Hold => SHORTCUT,
            _ => SLIP,
        }
    }

    fn not_ours(&mut self, m: &mut dyn Mac, now: u64) {
        match std::mem::replace(&mut self.phase, Phase::Idle) {
            Phase::Held {
                kept: Some(kept), ..
            } => {
                let until = now + KEEP;
                self.phase = Phase::Kept { kept, until };
            }
            _ => self.end(m),
        }
    }

    // tapped is one whole tap.
    fn tapped(&mut self, m: &mut dyn Mac, now: u64) {
        let first = Phase::Tapped {
            at: now,
            presses: m.presses(),
        };
        match &mut self.phase {
            Phase::Idle | Phase::Note { .. } if self.mode == Mode::Double => self.phase = first,
            Phase::Idle | Phase::Note { .. } => self.begin(m, now),
            Phase::Tapped { at, .. } if now <= *at + DOUBLE => self.begin(m, now),
            Phase::Tapped { .. } => self.phase = first,
            // One tap too many right after it began finishes nothing.
            Phase::Listening { at, up, .. } if now >= *at + DOUBLE => {
                up.get_or_insert(now);
            }
            Phase::Kept { kept, .. } => {
                let kept = kept.clone();
                self.once_more(m, kept, now);
            }
            _ => {}
        }
    }

    fn once_more(&mut self, m: &mut dyn Mac, kept: Kept, now: u64) {
        self.front = m.front();
        match kept {
            Kept::Sound(s) => self.send(m, s, true),
            Kept::Text(t) => self.put(m, t, true, now),
        }
    }

    // cancel is Escape, and the keys changed or turned off: nothing comes out after it.
    pub fn cancel(&mut self, m: &mut dyn Mac) {
        if let Phase::Listening { .. } = self.phase {
            m.stop();
        }
        self.end(m);
    }

    // tell shows a word when nothing else goes on.
    pub fn tell(&mut self, m: &mut dyn Mac, what: String, now: u64) {
        if self.idle() {
            self.note(m, what, now);
        }
    }

    // tick is called every few hundredths of a second until it is idle.
    pub fn tick(&mut self, m: &mut dyn Mac, now: u64) {
        let (slip, free) = (self.slip(), self.mode != Mode::Hold);
        match &mut self.phase {
            Phase::Idle | Phase::Writing { .. } => {}
            Phase::Held { at, presses, kept } => {
                if !self.normal && m.presses() != *presses {
                    self.not_ours(m, now);
                } else if !m.held() {
                    self.up(m, now);
                } else if kept.is_none() && now >= *at + self.hold {
                    self.begin(m, now);
                }
            }
            Phase::Tapped { at, presses } => {
                if now > *at + DOUBLE || !self.normal && m.presses() != *presses {
                    self.end(m);
                }
            }
            Phase::Listening {
                at,
                presses,
                samples,
                grew,
                up,
                voice,
            } => {
                let h = m.heard();
                if let Some(why) = h.error {
                    m.stop();
                    return self.note(m, why, now);
                }
                if now < *at + slip && m.presses() != *presses {
                    return self.cancel(m);
                }
                if h.samples > *samples {
                    (*samples, *grew) = (h.samples, now);
                    voice.hear(h.level, h.samples, now);
                }
                if !free && up.is_none() && !m.held() {
                    *up = Some(now);
                }
                let silent = now >= *grew + SILENT;
                if silent && h.samples == 0 {
                    m.stop();
                    let why = "The microphone does not answer. Another app may be using it.";
                    return self.note(m, why.into(), now);
                }
                let quiet = free && now >= voice.last + QUIET;
                if quiet && !voice.ever {
                    m.stop();
                    let why = format!(
                        "Nothing was heard for {} seconds, so Smithy stopped listening.",
                        QUIET / 1000
                    );
                    return self.note(m, why, now);
                }
                if quiet || silent || h.samples >= MOST || up.is_some_and(|t| now >= t + TAIL) {
                    let mut sound = m.stop();
                    if quiet {
                        sound.truncate(voice.samples + RATE); // the silence says nothing
                    }
                    if sound.len() < LEAST {
                        return self.end(m);
                    }
                    self.front = m.front();
                    return self.send(m, Arc::new(sound), false);
                }
                if h.samples > 0 {
                    let left = ((MOST - h.samples) / (RATE / 1000)) as u64;
                    let calm = (voice.last + QUIET).saturating_sub(now);
                    let more = if free && calm <= SOON {
                        format!("Nothing heard, ends in {}", calm.div_ceil(1000))
                    } else if left <= 2 * SOON {
                        format!("Ends in {}", left.div_ceil(1000))
                    } else {
                        self.more.clone()
                    };
                    m.show(Some(Sign::Listening {
                        level: h.level,
                        seconds: h.samples / RATE,
                        more,
                        free,
                    }));
                }
            }
            Phase::Kept { until, .. } | Phase::Note { until } => {
                if now >= *until {
                    self.end(m);
                }
            }
        }
    }

    // cannot is that nothing can write it down, known while the person still talks.
    pub fn cannot(&mut self, m: &mut dyn Mac, turn: u64, why: String, now: u64) {
        if turn == self.turn && matches!(self.phase, Phase::Listening { .. }) {
            m.stop();
            self.note(m, why, now);
        }
    }

    // written is the answer to send.
    pub fn written(&mut self, m: &mut dyn Mac, turn: u64, answer: Result<Said, String>, now: u64) {
        let Phase::Writing { sound, again } = &self.phase else {
            return;
        };
        if turn != self.turn {
            return;
        }
        let (sound, again) = (sound.clone(), *again);
        match answer {
            Ok(s) if s.text.is_empty() => self.note(m, "No words were heard.".into(), now),
            Ok(s) => {
                self.put(m, s.text, again, now);
                if let (true, Some(note)) = (self.idle(), s.note) {
                    self.note(m, note, now);
                }
            }
            Err(why) => self.keep(m, Kept::Sound(sound), again, why, now),
        }
    }

    fn begin(&mut self, m: &mut dyn Mac, now: u64) {
        if let Some(why) = m.refuse() {
            return self.note(m, why, now);
        }
        self.turn += 1;
        m.listen(self.turn);
        m.show(Some(Sign::Busy("One moment")));
        self.phase = Phase::Listening {
            at: now,
            presses: m.presses(),
            samples: 0,
            grew: now,
            up: None,
            voice: Voice {
                room: 0.01, // who talks at once is not the room
                last: now,
                samples: 0,
                ever: false,
            },
        };
    }

    fn send(&mut self, m: &mut dyn Mac, sound: Arc<Vec<i16>>, again: bool) {
        self.turn += 1;
        m.show(Some(Sign::Busy("Writing it down")));
        m.send(self.turn, sound.clone());
        self.phase = Phase::Writing { sound, again };
    }

    fn put(&mut self, m: &mut dyn Mac, text: String, again: bool, now: u64) {
        let front = m.front();
        if front != self.front {
            let why = "You went to another app.".into();
            return self.keep(m, Kept::Text(text), again, why, now);
        }
        let presses = m.presses();
        // Nothing was typed or clicked since the keys went down. A normal key repeats while it is held.
        let still = if self.normal {
            m.clicks() == self.since.clicks
        } else {
            presses == self.since.presses
        };
        let said = if still && self.since.joins {
            format!(" {text}")
        } else {
            text.clone()
        };
        match m.write(&said) {
            Ok(own) => {
                self.last = Some(Last {
                    front,
                    presses,
                    own,
                });
                self.end(m);
            }
            Err(why) => self.keep(m, Kept::Text(text), again, why, now),
        }
    }

    // keep holds on to it for one more try, and only one.
    fn keep(&mut self, m: &mut dyn Mac, kept: Kept, again: bool, why: String, now: u64) {
        if again {
            return self.note(m, why, now);
        }
        let todo = match kept {
            Kept::Sound(_) => "try again",
            Kept::Text(_) => "write it here",
        };
        m.show(Some(Sign::Note(format!(
            "{why} Press the keys to {todo}, Escape to drop it."
        ))));
        self.phase = Phase::Kept {
            kept,
            until: now + KEEP,
        };
    }

    fn note(&mut self, m: &mut dyn Mac, why: String, now: u64) {
        self.turn += 1;
        let until = now + NOTE.max(why.chars().count() as u64 * READ);
        m.show(Some(Sign::Note(why)));
        self.phase = Phase::Note { until };
    }

    fn end(&mut self, m: &mut dyn Mac) {
        self.turn += 1;
        m.show(None);
        self.phase = Phase::Idle;
    }
}

// strokes is text in the parts one key press can carry: 20 units of UTF-16, never half a character.
pub fn strokes(text: &str) -> Vec<Vec<u16>> {
    let mut out: Vec<Vec<u16>> = vec![];
    for c in text.chars() {
        let mut b = [0; 2];
        let u = c.encode_utf16(&mut b);
        match out.last_mut() {
            Some(l) if l.len() + u.len() <= 20 => l.extend_from_slice(u),
            _ => out.push(u.to_vec()),
        }
    }
    out
}

// base64 is samples as the daemon takes them: 16 bits, the low byte first.
pub fn base64(sound: &[i16]) -> String {
    const ABC: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    let bytes: Vec<u8> = sound.iter().flat_map(|x| x.to_le_bytes()).collect();
    let mut out = String::with_capacity(bytes.len().div_ceil(3) * 4);
    for c in bytes.chunks(3) {
        let n = (c[0] as usize) << 16
            | (*c.get(1).unwrap_or(&0) as usize) << 8
            | *c.get(2).unwrap_or(&0) as usize;
        for i in 0..4 {
            if i <= c.len() {
                out.push(ABC[n >> (18 - 6 * i) & 63] as char);
            } else {
                out.push('=');
            }
        }
    }
    out
}

// unbase64 is samples as a page sends them, none when it is something else.
pub fn unbase64(text: &str) -> Option<Vec<i16>> {
    let text = text.trim_end_matches('=').as_bytes();
    let mut out = Vec::with_capacity(text.len() * 3 / 4);
    for c in text.chunks(4) {
        let mut n = 0u32;
        for i in 0..4 {
            let v = match c.get(i).copied() {
                None => 0,
                Some(x @ b'A'..=b'Z') => x - b'A',
                Some(x @ b'a'..=b'z') => x - b'a' + 26,
                Some(x @ b'0'..=b'9') => x - b'0' + 52,
                Some(b'+') => 62,
                Some(b'/') => 63,
                Some(_) => return None,
            };
            n = n << 6 | u32::from(v);
        }
        out.extend_from_slice(&n.to_be_bytes()[1..c.len()]);
    }
    let pairs = out.chunks_exact(2);
    pairs
        .remainder()
        .is_empty()
        .then(|| pairs.map(|b| i16::from_le_bytes([b[0], b[1]])).collect())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[derive(Default)]
    struct Fake {
        refuse: Option<String>,
        heard: Heard,
        on: bool,
        sent: Vec<(u64, usize)>,
        typed: Vec<String>,
        cannot_type: Option<String>,
        sign: Option<Sign>,
        released: bool,
        presses: u32,
        clicks: u32,
        typing: bool,
        front: i32,
    }
    impl Mac for Fake {
        fn refuse(&self) -> Option<String> {
            self.refuse.clone()
        }
        fn listen(&mut self, _: u64) {
            self.on = true;
            self.heard = Heard::default();
        }
        fn heard(&self) -> Heard {
            self.heard.clone()
        }
        fn stop(&mut self) -> Vec<i16> {
            self.on = false;
            vec![1; self.heard.samples]
        }
        fn send(&mut self, turn: u64, sound: Arc<Vec<i16>>) {
            self.sent.push((turn, sound.len()));
        }
        fn write(&mut self, text: &str) -> Result<u32, String> {
            if let Some(why) = self.cannot_type.take() {
                return Err(why);
            }
            self.typed.push(text.into());
            let n = strokes(text).len() as u32;
            self.presses += n;
            Ok(n)
        }
        fn show(&mut self, sign: Option<Sign>) {
            self.sign = sign;
        }
        fn held(&self) -> bool {
            !self.released
        }
        fn presses(&self) -> u32 {
            self.presses + self.clicks
        }
        fn clicks(&self) -> u32 {
            self.clicks
        }
        fn typing(&self) -> bool {
            self.typing
        }
        fn front(&self) -> i32 {
            self.front
        }
    }

    fn talk(keys: &str, mode: Mode) -> Talk {
        Talk::new(&Keys::of(keys), mode, 0)
    }

    fn hold() -> Talk {
        talk("", Mode::Hold)
    }

    // said holds the keys for two seconds of talk from `at` on and lets go; the sound is sent when it returns.
    fn said(t: &mut Talk, m: &mut Fake, at: u64) -> u64 {
        t.down(m, at);
        t.tick(m, at + 200);
        assert!(m.on, "it does not listen: {:?}", m.sign);
        m.heard = Heard {
            samples: 2 * RATE,
            level: 0.5,
            error: None,
        };
        t.tick(m, at + 2200);
        assert_eq!(
            m.sign,
            Some(Sign::Listening {
                level: 0.5,
                seconds: 2,
                more: String::new(),
                free: false,
            })
        );
        t.up(m, at + 2300);
        t.tick(m, at + 2400);
        assert!(m.on, "the last word is cut off");
        t.tick(m, at + 2500);
        assert!(!m.on);
        assert_eq!(m.sign, Some(Sign::Busy("Writing it down")));
        m.sent.last().unwrap().0
    }

    fn note(m: &Fake) -> String {
        match &m.sign {
            Some(Sign::Note(s)) => s.clone(),
            s => panic!("no note but {s:?}"),
        }
    }

    #[test]
    fn what_is_said_is_typed() {
        let (mut t, mut m) = (hold(), Fake::default());
        let turn = said(&mut t, &mut m, 0);
        t.written(&mut m, turn, Ok("Hello there.".into()), 3000);
        assert_eq!(m.typed, ["Hello there."]);
        assert!(t.idle() && m.sign.is_none());
        // More of it goes on after a space, until the person types or clicks, or is in another app.
        let turn = said(&mut t, &mut m, 5000);
        t.written(&mut m, turn, Ok("And more.".into()), 8000);
        assert_eq!(m.typed[1], " And more.");
        m.presses += 1;
        let turn = said(&mut t, &mut m, 10_000);
        t.written(&mut m, turn, Ok("New.".into()), 13_000);
        assert_eq!(m.typed[2], "New.");
        m.front = 9;
        let turn = said(&mut t, &mut m, 15_000);
        t.written(&mut m, turn, Ok("There.".into()), 18_000);
        assert_eq!(m.typed[3], "There.");
    }

    #[test]
    fn a_shortcut_is_not_talk() {
        let (mut t, mut m) = (hold(), Fake::default());
        t.down(&mut m, 0);
        t.up(&mut m, 100);
        assert!(t.idle() && !m.on);
        t.down(&mut m, 1000);
        m.presses += 1;
        t.tick(&mut m, 1200);
        assert!(t.idle() && !m.on);
        // A key soon after it began to listen, and one much later.
        t.down(&mut m, 2000);
        t.tick(&mut m, 2200);
        assert!(m.on);
        m.presses += 1;
        t.tick(&mut m, 2800);
        assert!(t.idle() && !m.on && m.sent.is_empty());
        t.down(&mut m, 4000);
        t.tick(&mut m, 4200);
        t.tick(&mut m, 5300);
        m.presses += 1;
        t.tick(&mut m, 5400);
        assert!(m.on, "an elbow on the keyboard threw it away");
    }

    #[test]
    fn a_tap_sends_nothing() {
        let (mut t, mut m) = (hold(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        m.heard.samples = LEAST - 1;
        t.up(&mut m, 210);
        t.tick(&mut m, 400);
        assert!(t.idle() && !m.on && m.sent.is_empty() && m.sign.is_none());
    }

    #[test]
    fn escape_gives_up_at_any_moment() {
        let (mut t, mut m) = (hold(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        t.cancel(&mut m);
        assert!(t.idle() && !m.on && m.sign.is_none());
        let turn = said(&mut t, &mut m, 1000);
        t.cancel(&mut m);
        t.written(&mut m, turn, Ok("late".into()), 4000);
        // The answer to a turn that was given up does not end up in the next one.
        let next = said(&mut t, &mut m, 5000);
        t.written(&mut m, turn, Ok("late".into()), 8000);
        assert!(m.typed.is_empty() && !t.idle());
        t.written(&mut m, next, Ok("now".into()), 8000);
        assert_eq!(m.typed, ["now"]);
    }

    #[test]
    fn a_password_field_is_left_alone() {
        let mut m = Fake {
            refuse: Some("A password field is open.".into()),
            ..Default::default()
        };
        let mut t = hold();
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        assert!(!m.on);
        assert_eq!(note(&m), "A password field is open.");
        t.tick(&mut m, 200 + NOTE);
        assert!(t.idle() && m.sign.is_none());
    }

    #[test]
    fn what_failed_can_be_tried_once_more() {
        let (mut t, mut m) = (hold(), Fake::default());
        let turn = said(&mut t, &mut m, 0);
        t.written(&mut m, turn, Err("No answer.".into()), 3000);
        assert!(note(&m).starts_with("No answer. Press the keys"));
        t.down(&mut m, 4000);
        t.tick(&mut m, 5000);
        assert!(!m.on, "it listens instead of trying again");
        t.up(&mut m, 5100);
        assert_eq!(m.sent.len(), 2);
        assert_eq!(m.sent[0].1, m.sent[1].1);
        let again = m.sent[1].0;
        t.written(&mut m, again, Err("No answer.".into()), 6000);
        assert_eq!(note(&m), "No answer.");
        // It was let go: the keys listen again.
        said(&mut t, &mut m, 7000);
        // What nobody asks for again goes too.
        t.written(&mut m, t.turn, Err("No answer.".into()), 10_000);
        t.tick(&mut m, 10_000 + KEEP);
        assert!(t.idle());
    }

    #[test]
    fn words_do_not_land_in_another_app() {
        let (mut t, mut m) = (hold(), Fake::default());
        let turn = said(&mut t, &mut m, 0);
        m.front = 7;
        t.written(&mut m, turn, Ok("Secret plan.".into()), 3000);
        assert!(m.typed.is_empty());
        t.down(&mut m, 4000);
        t.up(&mut m, 4100);
        assert_eq!(m.typed, ["Secret plan."]);
        // The same for text that could not be typed.
        let turn = said(&mut t, &mut m, 5000);
        m.cannot_type = Some("A password field is open.".into());
        t.written(&mut m, turn, Ok("Go on.".into()), 8000);
        assert!(note(&m).starts_with("A password field is open. Press"));
        t.down(&mut m, 9000);
        t.up(&mut m, 9100);
        assert_eq!(m.typed[1], " Go on.");
    }

    #[test]
    fn a_microphone_that_fails_or_says_nothing() {
        let (mut t, mut m) = (hold(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        m.heard.error = Some("No microphone is connected.".into());
        t.tick(&mut m, 250);
        assert!(!m.on && note(&m).starts_with("No microphone"));
        t.down(&mut m, 5000);
        t.tick(&mut m, 5200);
        t.tick(&mut m, 5200 + SILENT);
        assert!(!m.on && note(&m).starts_with("The microphone does not answer"));
    }

    #[test]
    fn keys_let_go_unseen_and_the_longest_talk() {
        let (mut t, mut m) = (hold(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        m.heard.samples = RATE;
        m.released = true;
        t.tick(&mut m, 1200);
        t.tick(&mut m, 1400);
        assert_eq!(m.sent.len(), 1);
        t.cancel(&mut m);
        m.released = false;
        t.down(&mut m, 2000);
        t.tick(&mut m, 2200);
        m.heard.samples = MOST;
        t.tick(&mut m, 2300);
        assert_eq!(m.sent.len(), 2);
    }

    #[test]
    fn nothing_to_write_it_down_with() {
        let (mut t, mut m) = (hold(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        t.cannot(&mut m, t.turn + 1, "old".into(), 250);
        assert!(m.on);
        t.cannot(&mut m, t.turn, "No engine.".into(), 300);
        assert!(!m.on);
        assert_eq!(note(&m), "No engine.");
    }

    fn tap(t: &mut Talk, m: &mut Fake, at: u64) {
        t.down(m, at);
        t.up(m, at + 80);
    }

    // hears is some seconds of sound of one level, as many ticks as there are.
    fn hears(t: &mut Talk, m: &mut Fake, from: u64, seconds: u64, level: f32) -> u64 {
        for i in 1..=seconds * 20 {
            m.heard.samples += RATE / 20;
            m.heard.level = level;
            t.tick(m, from + i * 50);
        }
        from + seconds * 1000
    }

    fn more(m: &Fake) -> String {
        match &m.sign {
            Some(Sign::Listening { more, .. }) => more.clone(),
            s => panic!("it does not listen but {s:?}"),
        }
    }

    #[test]
    fn a_tap_begins_and_a_tap_ends() {
        let (mut t, mut m) = (talk("right-option", Mode::Tap), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 60);
        assert!(!m.on, "it begins before the key is let go");
        t.up(&mut m, 100);
        assert!(m.on);
        m.released = true; // no finger is on it
        let now = hears(&mut t, &mut m, 100, 3, 0.4);
        assert_eq!(more(&m), "Right Option to finish, Escape to drop");
        assert!(matches!(m.sign, Some(Sign::Listening { free: true, .. })));
        tap(&mut t, &mut m, now);
        t.tick(&mut m, now + 80 + TAIL);
        assert!(!m.on);
        assert_eq!(m.sent[0].1, 3 * RATE);
        let turn = m.sent[0].0;
        t.written(&mut m, turn, Ok("Hi.".into()), now + 900);
        assert_eq!(m.typed, ["Hi."]);
        assert!(t.idle());
    }

    #[test]
    fn a_tap_is_no_shortcut() {
        for mode in [Mode::Tap, Mode::Double] {
            let (mut t, mut m) = (talk("right-option", mode), Fake::default());
            let quiet = |t: &mut Talk, m: &mut Fake, now: u64, what: &str| {
                t.tick(m, now);
                assert!(!m.on, "{what}: {mode:?}");
            };
            for i in 0..2 {
                let at = 1000 + i * 200;
                t.down(&mut m, at);
                m.presses += 1;
                t.up(&mut m, at + 90);
            }
            quiet(&mut t, &mut m, 1300, "Option with a letter, twice");
            t.down(&mut m, 5000);
            t.up(&mut m, 5000 + TAP + 1);
            quiet(&mut t, &mut m, 5500, "held and thought better of it");
            for i in 0..2 {
                let at = 10_000 + i * 200;
                t.down(&mut m, at);
                t.other(&mut m, at + 20);
                t.up(&mut m, at + 90);
            }
            quiet(&mut t, &mut m, 10_300, "Option with Shift");
            m.typing = true;
            tap(&mut t, &mut m, 15_000);
            tap(&mut t, &mut m, 15_150);
            quiet(&mut t, &mut m, 15_300, "brushed while typing");
            m.typing = false;
            tap(&mut t, &mut m, 20_000);
            if mode == Mode::Double {
                tap(&mut t, &mut m, 20_150);
            }
            assert!(m.on, "{mode:?}");
            m.presses += 1;
            quiet(&mut t, &mut m, 20_400, "the letter came right after");
            assert!(t.idle() && m.sent.is_empty() && m.sign.is_none());
        }
    }

    #[test]
    fn a_click_after_the_tap_chooses_where_it_goes() {
        let (mut t, mut m) = (talk("right-option", Mode::Tap), Fake::default());
        tap(&mut t, &mut m, 0);
        t.tick(&mut m, 80 + SLIP);
        m.clicks += 1;
        t.tick(&mut m, 80 + SLIP + 50);
        assert!(m.on);
    }

    #[test]
    fn twice_and_quickly() {
        let (mut t, mut m) = (talk("right-option", Mode::Double), Fake::default());
        tap(&mut t, &mut m, 0);
        assert!(!m.on && !t.idle());
        tap(&mut t, &mut m, 80 + DOUBLE - 80);
        assert!(m.on);
        // A third one of the same burst does not end it, one later does.
        tap(&mut t, &mut m, 600);
        let now = hears(&mut t, &mut m, 700, 2, 0.4);
        assert!(m.on);
        tap(&mut t, &mut m, now);
        t.tick(&mut m, now + 80 + TAIL);
        assert_eq!(m.sent.len(), 1);
        t.cancel(&mut m);
        // Too slow is twice a first one.
        tap(&mut t, &mut m, 10_000);
        t.tick(&mut m, 10_081 + DOUBLE);
        assert!(t.idle());
        tap(&mut t, &mut m, 11_000);
        tap(&mut t, &mut m, 11_001 + DOUBLE);
        assert!(!m.on);
        // Something typed between the two.
        tap(&mut t, &mut m, 20_000);
        m.presses += 1;
        t.tick(&mut m, 20_100);
        tap(&mut t, &mut m, 20_200);
        assert!(!m.on);
    }

    #[test]
    fn silence_ends_what_nobody_holds() {
        let (mut t, mut m) = (talk("right-option", Mode::Tap), Fake::default());
        tap(&mut t, &mut m, 0);
        let now = hears(&mut t, &mut m, 80, 4, 0.3);
        // A quiet room is not silence to a machine.
        let now = hears(&mut t, &mut m, now, 16, 0.01);
        assert_eq!(more(&m), "Nothing heard, ends in 4");
        hears(&mut t, &mut m, now, 4, 0.01);
        assert!(!m.on);
        assert_eq!(m.sent[0].1, 5 * RATE, "the silence was sent too");
        t.cancel(&mut m);
        // Nobody said a word.
        tap(&mut t, &mut m, 100_000);
        hears(&mut t, &mut m, 100_080, QUIET / 1000, 0.01);
        assert!(!m.on && note(&m).starts_with("Nothing was heard for 20 seconds"));
        assert_eq!(m.sent.len(), 1);
        // A room with a fan: the voice still stands out of it, and its end is seen.
        t.cancel(&mut m);
        tap(&mut t, &mut m, 200_000);
        let now = hears(&mut t, &mut m, 200_080, 1, 0.05);
        let now = hears(&mut t, &mut m, now, 5, 0.4);
        hears(&mut t, &mut m, now, QUIET / 1000, 0.05);
        assert_eq!(m.sent.len(), 2);
        // Who holds the keys may be silent.
        let (mut t, mut m) = (hold(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        hears(&mut t, &mut m, 200, 60, 0.0);
        assert!(m.on);
    }

    #[test]
    fn the_longest_talk_says_that_it_ends() {
        for mode in Mode::ALL {
            let (mut t, mut m) = (talk("option+k49:Space", mode), Fake::default());
            t.down(&mut m, 0);
            t.down(&mut m, 100);
            t.tick(&mut m, 200);
            assert!(m.on, "{mode:?}");
            m.heard = Heard {
                samples: MOST - 8 * RATE,
                level: 0.4,
                error: None,
            };
            t.tick(&mut m, 2000);
            assert_eq!(more(&m), "Ends in 8");
            m.heard.samples = MOST;
            t.tick(&mut m, 2100);
            assert_eq!(m.sent.len(), 1);
        }
    }

    #[test]
    fn a_normal_key_is_ours_alone() {
        // Its own presses and repeats are counted as any other's.
        let (mut t, mut m) = (talk("option+k49:Space", Mode::Hold), Fake::default());
        for i in 0..2 {
            let at = i * 10_000;
            m.presses += 1;
            t.down(&mut m, at);
            t.tick(&mut m, at + 200);
            m.presses += 9;
            hears(&mut t, &mut m, at + 200, 2, 0.4);
            assert!(m.on);
            t.up(&mut m, at + 2300);
            t.tick(&mut m, at + 2500);
            let turn = m.sent.last().unwrap().0;
            t.written(&mut m, turn, Ok("So.".into()), at + 3000);
        }
        assert_eq!(m.typed, ["So.", " So."]);
        // By taps it begins as it goes down.
        let (mut t, mut m) = (talk("k96:F5", Mode::Tap), Fake::default());
        t.down(&mut m, 0);
        assert!(m.on);
        m.presses += 1;
        t.up(&mut m, 900);
        let now = hears(&mut t, &mut m, 900, 2, 0.4);
        t.down(&mut m, now);
        t.tick(&mut m, now + TAIL);
        assert_eq!(m.sent.len(), 1);
    }

    #[test]
    fn one_modifier_waits_longer_for_its_letter() {
        let (mut t, mut m) = (talk("right-command", Mode::Hold), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, HOLD_ALONE - 10);
        assert!(!m.on);
        t.tick(&mut m, HOLD_ALONE);
        assert!(m.on);
        t.other(&mut m, 600);
        assert!(!m.on && t.idle());
        t.down(&mut m, 2000);
        t.tick(&mut m, 2300);
        t.other(&mut m, 2300 + SHORTCUT);
        assert!(m.on, "Shift after a second threw it away");
    }

    #[test]
    fn a_tap_tries_again_too() {
        for mode in [Mode::Tap, Mode::Double] {
            let (mut t, mut m) = (talk("right-option", mode), Fake::default());
            tap(&mut t, &mut m, 0);
            tap(&mut t, &mut m, 150);
            let now = hears(&mut t, &mut m, 700, 2, 0.4);
            tap(&mut t, &mut m, now);
            t.tick(&mut m, now + 80 + TAIL);
            t.written(&mut m, t.turn, Err("No answer.".into()), 4000);
            assert!(note(&m).contains("Press the keys to try again"));
            tap(&mut t, &mut m, 5000);
            assert_eq!(m.sent.len(), 2, "{mode:?}");
        }
    }

    #[test]
    fn other_keys_or_another_way_while_it_runs() {
        let mut m = Fake::default();
        let mut t = hold();
        let old = said(&mut t, &mut m, 0);
        t.cancel(&mut m);
        let mut t = Talk::new(&Keys::of("right-option"), Mode::Tap, 3000);
        assert!(!m.on && m.sign.is_none());
        tap(&mut t, &mut m, 3000);
        let now = hears(&mut t, &mut m, 3080, 2, 0.4);
        tap(&mut t, &mut m, now);
        t.tick(&mut m, now + 80 + TAIL);
        t.written(&mut m, old, Ok("late".into()), now + 300);
        assert!(m.typed.is_empty(), "the answer to the old keys was typed");
        // It listens as they change.
        t.cancel(&mut m);
        tap(&mut t, &mut m, 20_000);
        assert!(m.on);
        t.cancel(&mut m);
        assert!(!m.on && m.sign.is_none() && t.idle());
    }

    #[test]
    fn a_word_waits_for_nothing_and_disturbs_nothing() {
        let (mut t, mut m) = (hold(), Fake::default());
        let long = "x".repeat(100);
        t.tell(&mut m, long.clone(), 0);
        t.tick(&mut m, 100 * READ - 1);
        assert_eq!(note(&m), long);
        t.tick(&mut m, 100 * READ);
        assert!(t.idle());
        t.down(&mut m, 10_000);
        t.tick(&mut m, 10_200);
        t.tell(&mut m, "Allowed.".into(), 10_300);
        assert!(m.on);
        for mode in Mode::ALL {
            assert_eq!(Mode::of(mode.id()), mode);
        }
        assert_eq!(Mode::of(""), Mode::Hold);
    }

    #[test]
    fn strokes_keep_characters_whole() {
        let text = "Mañana 🙂 ".repeat(9);
        let s = strokes(&text);
        assert!(s.iter().all(|p| p.len() <= 20));
        let back: String = s
            .iter()
            .map(|p| String::from_utf16(p).expect("half a character"))
            .collect();
        assert_eq!(back, text);
        assert!(strokes("").is_empty());
    }

    #[test]
    fn a_note_comes_after_the_words() {
        let (mut t, mut m) = (hold(), Fake::default());
        let turn = said(&mut t, &mut m, 0);
        let answer = Said {
            text: "Hello.".into(),
            note: Some("Hex could not. TinyASR did.".into()),
        };
        t.written(&mut m, turn, Ok(answer), 3000);
        assert_eq!(
            (m.typed.len(), note(&m)),
            (1, "Hex could not. TinyASR did.".into())
        );
        t.tick(&mut m, 3000 + NOTE);
        assert!(t.idle());
    }

    #[test]
    fn base64_comes_back() {
        for sound in [vec![], vec![1], vec![1, -2], vec![i16::MIN, 256, i16::MAX]] {
            assert_eq!(unbase64(&base64(&sound)), Some(sound));
        }
        assert_eq!((unbase64("AA=="), unbase64("A*AA")), (None, None));
    }

    #[test]
    fn base64_as_the_daemon_reads_it() {
        assert_eq!(base64(&[]), "");
        assert_eq!(base64(&[1]), "AQA=");
        assert_eq!(base64(&[1, -2]), "AQD+/w==");
        assert_eq!(base64(&[1, -2, 256]), "AQD+/wAB");
    }
}
