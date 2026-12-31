// The keys of talking to type in other apps (talk.rs): what can be chosen, how it is kept and named, how it is recorded,
// and what a change of the keyboard means for it. Nothing here needs a Mac.

// The modifiers as macOS reports them (IOLLEvent.h): each side has its own bit, Fn has one.
const L_CONTROL: u64 = 0x1;
const L_SHIFT: u64 = 0x2;
const R_SHIFT: u64 = 0x4;
const L_COMMAND: u64 = 0x8;
const R_COMMAND: u64 = 0x10;
const L_OPTION: u64 = 0x20;
const R_OPTION: u64 = 0x40;
const R_CONTROL: u64 = 0x2000;
pub const FN: u64 = 0x80_0000;

// Either side of one, as every source of events reports it.
pub const SHIFT: u64 = 0x2_0000;
pub const CONTROL: u64 = 0x4_0000;
pub const OPTION: u64 = 0x8_0000;
pub const COMMAND: u64 = 0x10_0000;

// SIDES are the single ones, in the order they are named: bit, either side, id, name.
const SIDES: [(u64, u64, &str, &str); 9] = [
    (FN, FN, "fn", "Fn"),
    (L_CONTROL, CONTROL, "left-control", "left Control"),
    (R_CONTROL, CONTROL, "right-control", "right Control"),
    (L_OPTION, OPTION, "left-option", "left Option"),
    (R_OPTION, OPTION, "right-option", "right Option"),
    (L_SHIFT, SHIFT, "left-shift", "left Shift"),
    (R_SHIFT, SHIFT, "right-shift", "right Shift"),
    (L_COMMAND, COMMAND, "left-command", "left Command"),
    (R_COMMAND, COMMAND, "right-command", "right Command"),
];
const EITHER: [(u64, &str, &str); 4] = [
    (CONTROL, "control", "Control"),
    (OPTION, "option", "Option"),
    (SHIFT, "shift", "Shift"),
    (COMMAND, "command", "Command"),
];

fn all() -> u64 {
    SIDES.iter().fold(0, |m, s| m | s.0)
}

pub const ESCAPE: u16 = 53;
const F_KEYS: [u16; 20] = [
    122, 120, 99, 118, 96, 97, 98, 100, 101, 109, 103, 111, 105, 107, 113, 106, 64, 79, 80, 90,
];
const NAMED: [(u16, &str); 13] = [
    (49, "Space"),
    (36, "Return"),
    (76, "Enter"),
    (48, "Tab"),
    (51, "Delete"),
    (117, "Forward Delete"),
    (123, "Left"),
    (124, "Right"),
    (125, "Down"),
    (126, "Up"),
    (115, "Home"),
    (119, "End"),
    (ESCAPE, "Escape"),
];

// Keys is one choice: modifiers alone, each by its side, which write nothing and so are taken from nobody; or a normal
// key with modifiers of either side, which the app in front then does not get.
#[derive(Debug, Clone, PartialEq)]
pub struct Keys {
    pub mods: u64,
    pub key: Option<(u16, String)>,
}

// SUGGESTED are the ones to pick without pressing them, the first is the default: hardly anything uses it.
pub const SUGGESTED: [&str; 7] = [
    "right-option+right-shift",
    "right-option",
    "right-command",
    "right-shift+right-command",
    "left-control+left-option",
    "fn+left-control",
    "left-shift+right-shift",
];

// OLD are the ids from before one could press keys of one's own.
const OLD: [(&str, &str); 5] = [
    ("right-option-shift", "right-option+right-shift"),
    ("right-command-shift", "right-shift+right-command"),
    ("left-control-option", "left-control+left-option"),
    ("fn-control", "fn+left-control"),
    ("shifts", "left-shift+right-shift"),
];

impl Keys {
    // of reads what id wrote. Anything else, and what is refused, is the default.
    pub fn of(id: &str) -> Keys {
        let id = OLD.iter().find(|o| o.0 == id).map_or(id, |o| o.1);
        Keys::read(id)
            .filter(|k| k.refuse().is_none())
            .unwrap_or_else(|| Keys::read(SUGGESTED[0]).expect("the default reads"))
    }

    fn read(id: &str) -> Option<Keys> {
        let (id, name) = id.split_once(':').unwrap_or((id, ""));
        let mut k = Keys { mods: 0, key: None };
        for part in id.split('+') {
            if let Some(code) = part.strip_prefix('k').and_then(|c| c.parse().ok()) {
                let name = match name {
                    "" => format!("Key {code}"),
                    n => n.chars().take(20).collect(),
                };
                k.key = Some((code, name));
            } else if let Some(s) = SIDES.iter().find(|s| s.2 == part) {
                k.mods |= s.0;
            } else {
                k.mods |= EITHER.iter().find(|e| e.1 == part)?.0;
            }
        }
        // One kind or the other: sides without a key, either side with one.
        let fits = if k.key.is_some() { !all() } else { all() };
        (k.mods & !fits == 0 && !(k.mods == 0 && k.key.is_none())).then_some(k)
    }

    pub fn id(&self) -> String {
        let mut p: Vec<String> = vec![];
        match &self.key {
            None => p.extend(self.sides().map(|s| s.2.into())),
            Some((code, name)) => {
                p.extend(self.eithers().map(|e| e.1.into()));
                p.push(format!("k{code}:{name}"));
            }
        }
        p.join("+")
    }

    // name is as it stands in the middle of a sentence.
    pub fn name(&self) -> String {
        if let Some((_, key)) = &self.key {
            let mut p: Vec<&str> = self.eithers().map(|e| e.2).collect();
            p.push(key);
            return p.join("+");
        }
        if let Some(e) = EITHER.iter().find(|e| {
            let both = SIDES.iter().filter(|s| s.1 == e.0).fold(0, |m, s| m | s.0);
            self.mods == both
        }) {
            return format!("both {} keys", e.2);
        }
        let mut p: Vec<&str> = self.sides().map(|s| s.3).collect();
        let last = p.pop().unwrap_or_default();
        if p.is_empty() {
            last.into()
        } else {
            format!("{} and {last}", p.join(", "))
        }
    }

    fn sides(&self) -> impl Iterator<Item = &(u64, u64, &'static str, &'static str)> {
        SIDES.iter().filter(|s| self.mods & s.0 != 0)
    }

    fn eithers(&self) -> impl Iterator<Item = &(u64, &'static str, &'static str)> {
        EITHER.iter().filter(|e| self.either() & e.0 != 0)
    }

    // either is its modifiers whatever the side.
    pub fn either(&self) -> u64 {
        if self.key.is_some() {
            return self.mods;
        }
        self.sides().fold(0, |m, s| m | s.1)
    }

    // alone is one modifier by itself: every shortcut of that kind begins with it.
    pub fn alone(&self) -> bool {
        self.key.is_none() && self.mods.count_ones() == 1
    }

    // refuse is why these cannot be used at all: one could not write any more, or not give up.
    pub fn refuse(&self) -> Option<String> {
        let m = self.either();
        if m & COMMAND != 0 && m & OPTION != 0 {
            return Some(
                "Escape gives up, and with Command and Option it opens Force Quit. Leave one of them out."
                    .into(),
            );
        }
        let Some((code, name)) = &self.key else {
            return match self.mods.count_ones() {
                1 if m == SHIFT => {
                    Some("Shift alone is for capitals. Add another key to it.".into())
                }
                1..=3 => None,
                _ => Some("Three keys at most.".into()),
            };
        };
        if *code == ESCAPE {
            return Some("Escape is the key that gives up.".into());
        }
        if m & !SHIFT == 0 && !F_KEYS.contains(code) {
            return Some(format!(
                "{} is for writing. Hold Control, Option or Command with it.",
                self.name()
            ));
        }
        let every = "ACFNOPQSTVWXZ";
        if m == COMMAND && name.len() == 1 && every.contains(name.as_str()) {
            return Some(format!(
                "Every app needs {}. Add Control or Shift to it.",
                self.name()
            ));
        }
        None
    }

    // warn is what else these keys do, "" when nothing is known. system are the shortcuts macOS has on, as a key and the
    // modifiers of either side; fn_used is that it does something of its own on Fn.
    pub fn warn(&self, system: &[(u16, u64)], fn_used: bool) -> String {
        let n = self.name();
        let Some((code, name)) = &self.key else {
            return if self.mods & FN != 0 && fn_used {
                "macOS may do something of its own on Fn. System Settings > Keyboard has it: set the globe key to do nothing.".into()
            } else {
                String::new()
            };
        };
        if (*code, self.mods) == (1, OPTION | SHIFT) {
            return format!("Smithy uses {n} too, to come back from the small window.");
        }
        if system.contains(&(*code, self.mods)) {
            return format!(
                "macOS uses {n} itself. Turn that off in System Settings > Keyboard > Keyboard Shortcuts, or choose others."
            );
        }
        if self.mods & !(OPTION | SHIFT) == 0
            && self.mods & OPTION != 0
            && name.chars().count() == 1
        {
            return format!(
                "On many keyboards {n} writes a character. You cannot write it while this is on."
            );
        }
        String::new()
    }
}

// Recorder takes the keys a person presses to choose them. Modifiers alone count once all are let go.
#[derive(Default)]
pub struct Recorder {
    most: u64,
}

impl Recorder {
    pub fn flags(&mut self, flags: u64) -> Option<Keys> {
        let f = flags & all();
        if f == 0 && self.most != 0 {
            let mods = std::mem::take(&mut self.most);
            return Some(Keys { mods, key: None });
        }
        self.most |= f;
        None
    }

    // key is a normal key going down; text is what it says on this keyboard. None is Escape: the person leaves it.
    pub fn key(&mut self, code: u16, flags: u64, text: &str) -> Option<Keys> {
        // Fn is part of how some keyboards reach F5 or Home, so it says nothing here.
        let mods = flags & (SHIFT | CONTROL | OPTION | COMMAND);
        if code == ESCAPE && mods == 0 {
            return None;
        }
        let name = if let Some(i) = F_KEYS.iter().position(|c| *c == code) {
            format!("F{}", i + 1)
        } else if let Some(n) = NAMED.iter().find(|n| n.0 == code) {
            n.1.into()
        } else {
            let t = text.trim().to_uppercase();
            if t.is_empty() || t.chars().any(char::is_control) {
                format!("Key {code}")
            } else {
                t
            }
        };
        Some(Keys {
            mods,
            key: Some((code, name)),
        })
    }
}

// Move is what a change of the modifiers means for the chosen ones.
#[derive(Debug, Clone, Copy, PartialEq)]
pub enum Move {
    Down,
    Up,
    // Other is another modifier: this is somebody's shortcut.
    Other,
}

// Gesture follows the modifiers. After another one was held, nothing counts until all are let go.
pub struct Gesture {
    want: u64,
    down: bool,
    spoiled: bool,
}

impl Gesture {
    // held is that some modifier is held now: what goes on already is not for us.
    pub fn new(keys: &Keys, held: bool) -> Self {
        Gesture {
            want: if keys.key.is_none() { keys.mods } else { 0 },
            down: false,
            spoiled: held,
        }
    }

    pub fn flags(&mut self, flags: u64) -> Option<Move> {
        let f = flags & all();
        if self.want == 0 {
            return None; // a normal key: the system tells of it (hotkey.rs)
        }
        let full = f & self.want == self.want;
        if self.down && !full {
            self.down = false;
            self.spoiled = f != 0 && (self.spoiled || f & !self.want != 0);
            return Some(Move::Up);
        }
        if f & !self.want != 0 {
            let new = !self.spoiled;
            self.spoiled = true;
            return new.then_some(Move::Other);
        }
        if self.spoiled {
            self.spoiled = f != 0;
            return None;
        }
        if full && !self.down {
            self.down = true;
            return Some(Move::Down);
        }
        None
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn keyed(mods: u64, code: u16, name: &str) -> Keys {
        Keys {
            mods,
            key: Some((code, name.into())),
        }
    }

    #[test]
    fn what_was_chosen_before_keeps_working() {
        for (old, name) in [
            ("right-option-shift", "right Option and right Shift"),
            ("right-command-shift", "right Shift and right Command"),
            ("left-control-option", "left Control and left Option"),
            ("fn-control", "Fn and left Control"),
            ("shifts", "both Shift keys"),
            ("", "right Option and right Shift"),
            ("nonsense", "right Option and right Shift"),
            ("option+k49", "Option+Key 49"),
        ] {
            assert_eq!(Keys::of(old).name(), name, "{old}");
        }
    }

    #[test]
    fn they_are_kept_and_named() {
        for (k, id, name) in [
            (
                Keys {
                    mods: R_OPTION,
                    key: None,
                },
                "right-option",
                "right Option",
            ),
            (
                Keys {
                    mods: FN,
                    key: None,
                },
                "fn",
                "Fn",
            ),
            (
                Keys {
                    mods: L_CONTROL | L_OPTION | L_SHIFT,
                    key: None,
                },
                "left-control+left-option+left-shift",
                "left Control, left Option and left Shift",
            ),
            (
                keyed(OPTION, 49, "Space"),
                "option+k49:Space",
                "Option+Space",
            ),
            (keyed(0, 96, "F5"), "k96:F5", "F5"),
            (keyed(CONTROL, 69, "+"), "control+k69:+", "Control++"),
            (keyed(CONTROL, 41, ":"), "control+k41::", "Control+:"),
        ] {
            assert_eq!((k.id().as_str(), k.name().as_str()), (id, name));
            assert_eq!(Keys::of(id), k);
        }
        for s in SUGGESTED {
            assert_eq!(Keys::of(s).id(), s);
            assert_eq!(Keys::of(s).warn(&[], false), "");
        }
        // What is refused does not come in by the file or a command either.
        for bad in [
            "right-shift",
            "k0:A",
            "k49:Space",
            "option",
            "right-option+k49:Space",
            "k",
            ":",
            "+",
        ] {
            assert_eq!(Keys::of(bad).id(), SUGGESTED[0], "{bad}");
        }
    }

    #[test]
    fn keys_that_break_writing_are_refused() {
        let no = |k: Keys, why: &str| {
            let got = k.refuse().unwrap_or_default();
            assert!(got.contains(why), "{}: {got}", k.name());
        };
        no(
            Keys {
                mods: R_SHIFT,
                key: None,
            },
            "capitals",
        );
        no(keyed(0, 0, "A"), "A is for writing");
        no(keyed(SHIFT, 0, "A"), "Shift+A is for writing");
        no(keyed(0, 49, "Space"), "Space is for writing");
        no(keyed(COMMAND, 8, "C"), "Every app needs Command+C");
        no(keyed(CONTROL, ESCAPE, "Escape"), "gives up");
        no(keyed(COMMAND | OPTION, 49, "Space"), "Force Quit");
        no(
            Keys {
                mods: L_COMMAND | R_OPTION,
                key: None,
            },
            "Force Quit",
        );
        no(
            Keys {
                mods: L_CONTROL | L_SHIFT | L_COMMAND | FN,
                key: None,
            },
            "Three",
        );
        for k in [
            Keys {
                mods: FN,
                key: None,
            },
            Keys {
                mods: R_COMMAND,
                key: None,
            },
            keyed(OPTION, 49, "Space"),
            keyed(0, 96, "F5"),
            keyed(COMMAND | SHIFT, 2, "D"),
        ] {
            assert_eq!(k.refuse(), None, "{}", k.name());
        }
    }

    #[test]
    fn what_else_uses_them_is_said() {
        let system = [(49, COMMAND), (49, CONTROL)];
        let warn = |k: Keys| k.warn(&system, true);
        assert!(warn(keyed(CONTROL, 49, "Space")).starts_with("macOS uses Control+Space"));
        assert!(warn(keyed(OPTION | SHIFT, 1, "S")).starts_with("Smithy uses"));
        assert!(warn(keyed(OPTION, 12, "Q")).contains("writes a character"));
        assert!(
            warn(Keys {
                mods: FN,
                key: None
            })
            .contains("globe key")
        );
        assert_eq!(warn(keyed(OPTION, 49, "Space")), "");
        assert_eq!(
            warn(Keys {
                mods: R_OPTION,
                key: None
            }),
            ""
        );
        assert_eq!(Keys::of("fn").warn(&system, false), "");
    }

    #[test]
    fn keys_are_recorded_as_they_are_pressed() {
        let mut r = Recorder::default();
        assert_eq!(r.flags(0), None);
        assert_eq!(r.flags(R_OPTION | OPTION | 0x100), None);
        assert_eq!(r.flags(R_OPTION | R_SHIFT | OPTION | SHIFT), None);
        assert_eq!(r.flags(R_SHIFT | SHIFT), None, "one is still held");
        assert_eq!(r.flags(0x1_0100).unwrap().id(), SUGGESTED[0]);
        r.flags(L_OPTION | OPTION);
        assert_eq!(
            r.key(49, L_OPTION | OPTION, "\u{a0}").unwrap().name(),
            "Option+Space"
        );
        let mut r = Recorder::default();
        assert_eq!(r.key(96, FN, "\u{f708}").unwrap().name(), "F5");
        assert_eq!(r.key(12, CONTROL, "q").unwrap().name(), "Control+Q");
        assert_eq!(r.key(93, CONTROL, "").unwrap().name(), "Control+Key 93");
        assert_eq!(r.key(ESCAPE, 0, "\u{1b}"), None);
    }

    #[test]
    fn only_these_and_from_nothing() {
        let k = Keys::of("right-option");
        let mut g = Gesture::new(&k, false);
        let caps = 0x1_0000;
        assert_eq!(g.flags(R_OPTION | OPTION | caps | 0x100), Some(Move::Down));
        assert_eq!(g.flags(R_OPTION | OPTION), None);
        assert_eq!(g.flags(caps), Some(Move::Up));
        assert_eq!(
            g.flags(L_OPTION | OPTION),
            Some(Move::Other),
            "the other side"
        );
        assert_eq!(g.flags(0), None);
        // Option, then Shift with it: a shortcut, also while Shift is let go first.
        assert_eq!(g.flags(R_OPTION), Some(Move::Down));
        assert_eq!(g.flags(R_OPTION | R_SHIFT), Some(Move::Other));
        assert_eq!(g.flags(R_OPTION), None);
        assert_eq!(g.flags(0), Some(Move::Up));
        assert_eq!(g.flags(R_OPTION), Some(Move::Down), "it did not begin anew");
        // Held since before.
        let mut g = Gesture::new(&k, true);
        assert_eq!(g.flags(R_OPTION), None);
        assert_eq!(g.flags(0), None);
        assert_eq!(g.flags(R_OPTION), Some(Move::Down));
    }

    #[test]
    fn two_keys_in_any_order() {
        for (first, then) in [(R_OPTION, R_SHIFT), (R_SHIFT, R_OPTION)] {
            for up in [R_OPTION, R_SHIFT] {
                let mut g = Gesture::new(&Keys::of(""), false);
                assert_eq!(g.flags(first), None);
                assert_eq!(g.flags(first | then), Some(Move::Down));
                assert_eq!(g.flags(up), Some(Move::Up));
                assert_eq!(g.flags(0), None);
                assert_eq!(g.flags(first | then), Some(Move::Down));
            }
        }
    }
}
