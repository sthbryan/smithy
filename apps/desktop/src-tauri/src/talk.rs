// Talking to type in other apps (TK-323): two keys held down anywhere, and what was said is typed where the cursor is. This is
// the part without a Mac in it: which keys, and the steps from a press to text. talkmac.rs is the Mac; the daemon of
// this computer writes it down (POST /v1/dictation, ADR 0029), or the Mac itself (speech.rs) when the person chose that.
use std::sync::Arc;

pub const RATE: usize = 16000;

// The keys as macOS reports them (IOLLEvent.h): each side has its own bit, fn has one.
const L_CONTROL: u64 = 0x1;
const L_SHIFT: u64 = 0x2;
const R_SHIFT: u64 = 0x4;
const L_COMMAND: u64 = 0x8;
const R_COMMAND: u64 = 0x10;
const L_OPTION: u64 = 0x20;
const R_OPTION: u64 = 0x40;
const R_CONTROL: u64 = 0x2000;
const FN: u64 = 0x80_0000;
const ALL: u64 =
    L_CONTROL | L_SHIFT | R_SHIFT | L_COMMAND | R_COMMAND | L_OPTION | R_OPTION | R_CONTROL | FN;

// Either side of a key, as every source of events reports it.
pub const SHIFT: u64 = 0x2_0000;
pub const CONTROL: u64 = 0x4_0000;
pub const OPTION: u64 = 0x8_0000;
pub const COMMAND: u64 = 0x10_0000;

// Pair is two keys that write nothing by themselves, so nothing has to be kept from the app in front.
#[derive(Debug, PartialEq)]
pub struct Pair {
    pub id: &'static str,
    pub name: &'static str,
    keys: u64,
    pub sides: u64,
}

// PAIRS are the ones to choose from, the first is the default: hardly anything uses it. Command with Option is not
// among them: Escape gives up, and with those two it opens Force Quit.
pub const PAIRS: [Pair; 5] = [
    Pair {
        id: "right-option-shift",
        name: "Right Option and right Shift",
        keys: R_OPTION | R_SHIFT,
        sides: OPTION | SHIFT,
    },
    Pair {
        id: "right-command-shift",
        name: "Right Command and right Shift",
        keys: R_COMMAND | R_SHIFT,
        sides: COMMAND | SHIFT,
    },
    Pair {
        id: "left-control-option",
        name: "Left Control and left Option",
        keys: L_CONTROL | L_OPTION,
        sides: CONTROL | OPTION,
    },
    Pair {
        id: "fn-control",
        name: "Fn and left Control",
        keys: FN | L_CONTROL,
        sides: FN | CONTROL,
    },
    Pair {
        id: "shifts",
        name: "Both Shift keys",
        keys: L_SHIFT | R_SHIFT,
        sides: SHIFT,
    },
];

pub fn pair(id: &str) -> &'static Pair {
    PAIRS.iter().find(|p| p.id == id).unwrap_or(&PAIRS[0])
}

impl Pair {
    // down is whether these two are held and no other of their kind, which would be somebody's shortcut.
    pub fn down(&self, flags: u64) -> bool {
        flags & ALL == self.keys
    }
}

// HOLD is how long the keys are held before it listens: a shortcut that begins with them is over by then.
const HOLD: u64 = 150;
// SHORTCUT is how long another key still says that this was one, and not somebody talking.
const SHORTCUT: u64 = 1000;
// TAIL is what is still heard after the keys are let go: people let go on their last word.
const TAIL: u64 = 150;
const SILENT: u64 = 3000;
const NOTE: u64 = 4000;
// KEEP is how long what could not be written waits for one more try.
const KEEP: u64 = 30_000;
const LEAST: usize = RATE * 3 / 10;
const MOST: usize = 179 * RATE; // the daemon takes 3 minutes

// Sign is what the person sees while it goes on.
#[derive(Debug, Clone, PartialEq)]
pub enum Sign {
    Listening { level: f32, seconds: usize },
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
    // presses counts the keys and clicks so far, of any app; which ones it never learns.
    fn presses(&self) -> u32;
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
    Listening {
        at: u64,
        presses: u32,
        samples: usize,
        grew: u64,
        up: Option<u64>,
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

// Last is where the words before went: what is said next goes on after a space.
struct Last {
    front: i32,
    presses: u32,
    own: u32,
}

pub struct Talk {
    phase: Phase,
    turn: u64, // what comes back to an older turn is dropped
    front: i32,
    last: Option<Last>,
}

impl Default for Talk {
    fn default() -> Self {
        Talk {
            phase: Phase::Idle,
            turn: 0,
            front: 0,
            last: None,
        }
    }
}

// All times are milliseconds of one clock.
impl Talk {
    pub fn idle(&self) -> bool {
        matches!(self.phase, Phase::Idle)
    }

    pub fn down(&mut self, m: &mut dyn Mac, now: u64) {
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
        match &mut self.phase {
            Phase::Held { kept, .. } => match kept.take() {
                None => self.end(m),
                Some(Kept::Sound(s)) => {
                    self.front = m.front();
                    self.send(m, s, true);
                }
                Some(Kept::Text(t)) => {
                    self.front = m.front();
                    self.put(m, t, true, now);
                }
            },
            Phase::Listening { up, .. } => {
                up.get_or_insert(now);
            }
            _ => {}
        }
    }

    // cancel is Escape, and the setting turned off: nothing comes out after it.
    pub fn cancel(&mut self, m: &mut dyn Mac) {
        if let Phase::Listening { .. } = self.phase {
            m.stop();
        }
        self.end(m);
    }

    // tick is called every few hundredths of a second until it is idle.
    pub fn tick(&mut self, m: &mut dyn Mac, now: u64) {
        match &mut self.phase {
            Phase::Idle | Phase::Writing { .. } => {}
            Phase::Held { at, presses, kept } => {
                if m.presses() != *presses {
                    match kept.take() {
                        None => self.end(m),
                        Some(kept) => {
                            let until = now + KEEP;
                            self.phase = Phase::Kept { kept, until };
                        }
                    }
                } else if !m.held() {
                    self.up(m, now);
                } else if kept.is_none() && now >= *at + HOLD {
                    self.begin(m, now);
                }
            }
            Phase::Listening {
                at,
                presses,
                samples,
                grew,
                up,
            } => {
                let h = m.heard();
                if let Some(why) = h.error {
                    m.stop();
                    return self.note(m, why, now);
                }
                if now < *at + SHORTCUT && m.presses() != *presses {
                    return self.cancel(m);
                }
                if h.samples > *samples {
                    (*samples, *grew) = (h.samples, now);
                }
                if up.is_none() && !m.held() {
                    *up = Some(now);
                }
                let silent = now >= *grew + SILENT;
                if silent && h.samples == 0 {
                    m.stop();
                    let why = "The microphone does not answer. Another app may be using it.";
                    return self.note(m, why.into(), now);
                }
                if silent || h.samples >= MOST || up.is_some_and(|t| now >= t + TAIL) {
                    let sound = m.stop();
                    if sound.len() < LEAST {
                        return self.end(m);
                    }
                    self.front = m.front();
                    return self.send(m, Arc::new(sound), false);
                }
                if h.samples > 0 {
                    m.show(Some(Sign::Listening {
                        level: h.level,
                        seconds: h.samples / RATE,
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
        let joins = self.last.as_ref().is_some_and(|l| {
            let since = presses.wrapping_sub(l.presses);
            l.front == front && (since == 0 || since == l.own)
        });
        let said = if joins {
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
        m.show(Some(Sign::Note(why)));
        self.phase = Phase::Note { until: now + NOTE };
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
            self.presses
        }
        fn front(&self) -> i32 {
            self.front
        }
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
                seconds: 2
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        m.heard.samples = LEAST - 1;
        t.up(&mut m, 210);
        t.tick(&mut m, 400);
        assert!(t.idle() && !m.on && m.sent.is_empty() && m.sign.is_none());
    }

    #[test]
    fn escape_gives_up_at_any_moment() {
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
        let mut t = Talk::default();
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        assert!(!m.on);
        assert_eq!(note(&m), "A password field is open.");
        t.tick(&mut m, 200 + NOTE);
        assert!(t.idle() && m.sign.is_none());
    }

    #[test]
    fn what_failed_can_be_tried_once_more() {
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
        t.down(&mut m, 0);
        t.tick(&mut m, 200);
        t.cannot(&mut m, t.turn + 1, "old".into(), 250);
        assert!(m.on);
        t.cannot(&mut m, t.turn, "No engine.".into(), 300);
        assert!(!m.on);
        assert_eq!(note(&m), "No engine.");
    }

    #[test]
    fn only_these_two_keys() {
        let p = pair("");
        assert_eq!(p, &PAIRS[0]);
        let caps = 0x1_0000;
        assert!(p.down(R_OPTION | R_SHIFT | OPTION | SHIFT | caps | 0x100));
        assert!(!p.down(R_OPTION | OPTION));
        assert!(!p.down(L_OPTION | R_SHIFT | OPTION | SHIFT));
        assert!(!p.down(R_OPTION | R_SHIFT | R_COMMAND));
        assert!(pair("fn-control").down(FN | L_CONTROL | CONTROL));
        for p in &PAIRS {
            assert_eq!(pair(p.id), p);
            assert_ne!(
                p.sides & (COMMAND | OPTION),
                COMMAND | OPTION,
                "Escape is Force Quit"
            );
        }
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
        let (mut t, mut m) = (Talk::default(), Fake::default());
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
