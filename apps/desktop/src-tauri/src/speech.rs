// The Mac's own recognizer (Apple's Speech framework, ADR 0029), for the person who chose it: it writes down on this Mac and
// is told never to send the sound to Apple. It has to be told one language. macOS asks the person once whether Smithy may use it.
use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{AnyObject, Bool};
use objc2::{AnyThread, class, msg_send};
use objc2_foundation::{
    NSArray, NSError, NSLocale, NSOperationQueue, NSSet, NSString, NSURL, ns_string,
};
use std::io::Write;
use std::os::unix::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;
use tokio::sync::oneshot;

#[link(name = "Speech", kind = "framework")]
unsafe extern "C" {}

const NAME: &str = "The Mac's own recognizer";

// USUAL is the country of a language when the person's system does not say one.
const USUAL: [&str; 4] = ["en-US", "es-MX", "it-IT", "pt-BR"];

// locales are the ones to try for a language ("": the system's first that there is), the likeliest first: as the person's
// system has it, then the usual one, then any other country's.
fn locales(want: &str, system: &[String], supported: &[String]) -> Vec<String> {
    let lang = |l: &str| l.split('-').next().unwrap_or_default().to_lowercase();
    let known = |l: &str| supported.iter().any(|s| lang(s) == lang(l));
    let want = match want {
        "" => system
            .iter()
            .find(|l| known(l))
            .map_or("en".into(), |l| lang(l)),
        w => lang(w),
    };
    let mut out: Vec<String> = vec![];
    let usual = USUAL.map(String::from);
    for l in system.iter().chain(&usual).chain(supported) {
        if lang(l) == want && supported.contains(l) && !out.contains(l) {
            out.push(l.clone());
        }
    }
    out
}

// Parts puts together what comes in. After a pause some versions of macOS begin the text anew and others go on with all of
// it, so a part that ended is kept unless what comes later has it too.
#[derive(Default)]
struct Parts {
    ended: Vec<String>,
    last: String,
}

impl Parts {
    fn take(&mut self, text: String, ends: bool) {
        self.last = text;
        if ends && !self.last.is_empty() {
            let whole = self.whole();
            self.ended = vec![whole];
            self.last.clear();
        }
    }

    fn whole(&self) -> String {
        let words = |s: &str| -> Vec<String> {
            let plain = |w: &str| {
                w.chars()
                    .filter(|c| c.is_alphanumeric())
                    .collect::<String>()
            };
            s.split_whitespace()
                .map(|w| plain(w).to_lowercase())
                .collect()
        };
        let before = self.ended.concat();
        let (a, b) = (words(&before), words(&self.last));
        let n = a.len().min(4);
        if b.is_empty() {
            before
        } else if b.len() >= a.len() && a[..n] == b[..n] {
            self.last.clone()
        } else {
            format!("{before} {}", self.last)
        }
    }
}

fn strings(a: &NSArray<NSString>) -> Vec<String> {
    a.iter().map(|s| s.to_string().replace('_', "-")).collect()
}

fn supported() -> Vec<String> {
    let all: Retained<NSSet<NSLocale>> =
        unsafe { msg_send![class!(SFSpeechRecognizer), supportedLocales] };
    let mut l: Vec<String> = all
        .iter()
        .map(|l| l.localeIdentifier().to_string().replace('_', "-"))
        .collect();
    l.sort();
    l
}

fn recognizer(locale: &str) -> Option<Retained<AnyObject>> {
    let l = NSLocale::initWithLocaleIdentifier(NSLocale::alloc(), &NSString::from_str(locale));
    unsafe {
        let r: objc2::rc::Allocated<AnyObject> = msg_send![class!(SFSpeechRecognizer), alloc];
        msg_send![r, initWithLocale: &*l]
    }
}

fn on_device(r: &AnyObject) -> bool {
    let yes: Bool = unsafe { msg_send![r, supportsOnDeviceRecognition] };
    yes.as_bool()
}

// allowed is SFSpeechRecognizerAuthorizationStatus: 0 not asked yet, 1 the person said no, 2 this Mac forbids it, 3 yes.
fn allowed() -> isize {
    unsafe { msg_send![class!(SFSpeechRecognizer), authorizationStatus] }
}

// ask has macOS put its question, once; later it answers by itself.
async fn ask() -> isize {
    if allowed() != 0 {
        return allowed();
    }
    let (tx, rx) = oneshot::channel();
    {
        let tx = Mutex::new(Some(tx));
        let done = RcBlock::new(move |status: isize| {
            if let Some(tx) = tx.lock().unwrap().take() {
                let _ = tx.send(status);
            }
        });
        let _: () = unsafe { msg_send![class!(SFSpeechRecognizer), requestAuthorization: &*done] };
    }
    rx.await.unwrap_or(0)
}

#[derive(serde::Serialize)]
pub struct State {
    pub supported: bool,
    // language is the one it takes, as people call it.
    pub language: String,
    // why is what keeps it from writing, "" when nothing does.
    pub why: String,
    #[serde(skip)]
    locale: String,
}

// state is what it would do for lang ("" for the system's), without asking the person anything.
pub fn state(lang: &str) -> State {
    let system = strings(&NSLocale::preferredLanguages());
    let all = locales(lang, &system, &supported());
    let ready = |l: &&String| recognizer(l).is_some_and(|r| on_device(&r));
    let locale = all.iter().find(ready);
    let shown = locale.or(all.first()).cloned().unwrap_or(lang.to_string());
    let english = NSLocale::initWithLocaleIdentifier(NSLocale::alloc(), ns_string!("en_US"));
    let language = english
        .localizedStringForLocaleIdentifier(&NSString::from_str(&shown))
        .to_string();
    let why = if allowed() == 1 || allowed() == 2 {
        "macOS does not let Smithy use it. Allow it in System Settings, Privacy & Security, Speech Recognition.".into()
    } else if locale.is_none() {
        format!(
            "macOS has no speech model for {language} on this Mac. Turn Dictation on in System Settings, Keyboard, and add {language} there: macOS then downloads it."
        )
    } else {
        String::new()
    };
    State {
        supported: true,
        language,
        why,
        locale: shown,
    }
}

// ready is state, after macOS asked the person if it did not yet.
pub async fn ready(lang: &str) -> State {
    ask().await;
    state(lang)
}

// Temp is the sound in a file only this user can read, gone when it is written down.
struct Temp(PathBuf);

impl Temp {
    fn new(wav: &[u8]) -> std::io::Result<Temp> {
        static N: AtomicU64 = AtomicU64::new(0);
        let n = N.fetch_add(1, Ordering::Relaxed);
        let t = Temp(
            std::env::temp_dir().join(format!("smithy-speech-{}-{n}.wav", std::process::id())),
        );
        let _ = std::fs::remove_file(&t.0);
        std::fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .mode(0o600)
            .open(&t.0)?
            .write_all(wav)?;
        Ok(t)
    }
}

impl Drop for Temp {
    fn drop(&mut self) {
        let _ = std::fs::remove_file(&self.0);
    }
}

pub fn wav(sound: &[i16]) -> Vec<u8> {
    let (rate, n) = (crate::talk::RATE as u32, sound.len() as u32 * 2);
    let mut b = Vec::with_capacity(44 + sound.len() * 2);
    b.extend(b"RIFF");
    b.extend((36 + n).to_le_bytes());
    b.extend(b"WAVEfmt ");
    b.extend(16u32.to_le_bytes());
    b.extend([1, 0, 1, 0]); // PCM, one channel
    b.extend(rate.to_le_bytes());
    b.extend((rate * 2).to_le_bytes());
    b.extend([2, 0, 16, 0]);
    b.extend(b"data");
    b.extend(n.to_le_bytes());
    b.extend(sound.iter().flat_map(|x| x.to_le_bytes()));
    b
}

type Answer = Result<String, String>;

// said is what an error of Speech means. No words are no error.
fn said(domain: &str, code: isize, words: &str) -> Answer {
    match (domain, code) {
        ("kAFAssistantErrorDomain", 1110) => Ok(String::new()),
        ("kLSRErrorDomain", 201) => {
            Err("Dictation is off on this Mac. Turn it on in System Settings, Keyboard.".into())
        }
        _ => Err(format!(
            "{} ({domain} {code}).",
            words.trim_end_matches('.')
        )),
    }
}

// Run is one recognition. What it holds is only let go of here, and Speech works on a queue of its own.
struct Run {
    task: Retained<AnyObject>,
    _recognizer: Retained<AnyObject>,
    _queue: Retained<NSOperationQueue>,
}
unsafe impl Send for Run {}

impl Drop for Run {
    fn drop(&mut self) {
        let _: () = unsafe { msg_send![&*self.task, cancel] }; // nothing, when it is over
    }
}

fn start(file: &Path, locale: &str) -> Result<(Run, oneshot::Receiver<Answer>), String> {
    let r = recognizer(locale).ok_or("macOS does not know that language.")?;
    let (tx, rx) = oneshot::channel();
    let heard = Arc::new(Mutex::new((Parts::default(), Some(tx))));
    let got = RcBlock::new(move |result: *mut AnyObject, error: *mut NSError| {
        let mut h = heard.lock().unwrap();
        let mut over = None;
        if let Some(result) = unsafe { result.as_ref() } {
            let (text, last, ends): (Retained<NSString>, Bool, bool) = unsafe {
                let best: Retained<AnyObject> = msg_send![result, bestTranscription];
                let about: Option<Retained<AnyObject>> =
                    msg_send![result, speechRecognitionMetadata];
                (
                    msg_send![&*best, formattedString],
                    msg_send![result, isFinal],
                    about.is_some(),
                )
            };
            h.0.take(text.to_string(), ends || last.as_bool());
            if last.as_bool() {
                over = Some(Ok(h.0.whole()));
            }
        }
        if let Some(e) = unsafe { error.as_ref() } {
            let answer = said(
                &e.domain().to_string(),
                e.code(),
                &e.localizedDescription().to_string(),
            );
            over = Some(answer.map(|_| h.0.whole()));
        }
        if let Some(answer) = over
            && let Some(tx) = h.1.take()
        {
            let _ = tx.send(answer);
        }
    });
    let queue = NSOperationQueue::new();
    let task = unsafe {
        let url = NSURL::fileURLWithPath(&NSString::from_str(&file.to_string_lossy()));
        let q: objc2::rc::Allocated<AnyObject> =
            msg_send![class!(SFSpeechURLRecognitionRequest), alloc];
        let q: Retained<AnyObject> = msg_send![q, initWithURL: &*url];
        let _: () = msg_send![&*q, setRequiresOnDeviceRecognition: true];
        let _: () = msg_send![&*q, setShouldReportPartialResults: true]; // or a pause can lose what was before it
        let _: () = msg_send![&*q, setAddsPunctuation: true];
        let _: () = msg_send![&*q, setTaskHint: 1isize]; // dictation
        let _: () = msg_send![&*r, setQueue: &*queue];
        msg_send![&*r, recognitionTaskWithRequest: &*q, resultHandler: &*got]
    };
    let run = Run {
        task,
        _recognizer: r,
        _queue: queue,
    };
    Ok((run, rx))
}

// hear writes sound down in lang ("" for the system's language). The answer that is not words is a whole sentence.
pub async fn hear(sound: &[i16], lang: &str) -> Answer {
    let failed = |why: String| format!("{NAME} could not write it down: {why}");
    let s = ready(lang).await;
    if !s.why.is_empty() {
        return Err(failed(s.why));
    }
    let file = Temp::new(&wav(sound)).map_err(|e| failed(format!("{e}.")))?;
    let (run, rx) = start(&file.0, &s.locale).map_err(failed)?;
    let answer = tokio::time::timeout(Duration::from_secs(120), rx).await;
    drop(run);
    match answer {
        Ok(Ok(a)) => a.map_err(failed),
        Ok(Err(_)) => Err(failed("it gave no answer.".into())),
        Err(_) => Err(failed("it took too long.".into())),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn list(s: &str) -> Vec<String> {
        s.split_whitespace().map(String::from).collect()
    }

    #[test]
    fn a_language_becomes_the_persons_own_kind_of_it() {
        let all = list("en-GB en-US es-ES es-MX fr-FR pt-BR pt-PT");
        let first = |want, system| locales(want, &list(system), &all).first().cloned();
        assert_eq!(first("es", "en-GB es-ES"), Some("es-ES".into()));
        assert_eq!(first("es", "es-419 en-MX"), Some("es-MX".into()));
        assert_eq!(first("en", "es-419 en-MX"), Some("en-US".into()));
        assert_eq!(first("", "ca-ES fr-FR en-US"), Some("fr-FR".into()));
        assert_eq!(first("", "ca-ES"), Some("en-US".into()));
        assert_eq!(first("it", "it-IT"), None);
        assert_eq!(locales("es", &[], &all), list("es-MX es-ES"));
    }

    #[test]
    fn nothing_is_lost_or_said_twice_after_a_pause() {
        let mut p = Parts::default();
        for (text, ends) in [("Fix", false), ("Fix the test.", true), ("Then", false)] {
            p.take(text.into(), ends);
        }
        assert_eq!(p.whole(), "Fix the test. Then");
        p.take("Then open a PR.".into(), true);
        p.take("Go.".into(), true);
        assert_eq!(p.whole(), "Fix the test. Then open a PR. Go.");

        let mut p = Parts::default(); // the other kind of macOS
        p.take("Fix the test".into(), true);
        p.take("Fix the test, then open a PR.".into(), true);
        p.take("Fix the test, then open a PR.".into(), true);
        assert_eq!(p.whole(), "Fix the test, then open a PR.");
        assert_eq!(Parts::default().whole(), "");
    }

    #[test]
    fn errors_say_what_to_do() {
        assert_eq!(
            said("kAFAssistantErrorDomain", 1110, "No speech"),
            Ok("".into())
        );
        assert!(
            said("kLSRErrorDomain", 201, "x")
                .unwrap_err()
                .contains("Keyboard")
        );
        assert_eq!(said("d", 7, "It broke."), Err("It broke (d 7).".into()));
    }

    #[test]
    fn the_sound_is_private_and_goes() {
        use std::os::unix::fs::PermissionsExt;
        let w = wav(&[1, -2]);
        assert_eq!(
            (w.len(), &w[..4], &w[44..]),
            (48, &b"RIFF"[..], &[1, 0, 254, 255][..])
        );
        let t = Temp::new(&w).unwrap();
        let p = t.0.clone();
        assert_eq!(
            std::fs::metadata(&p).unwrap().permissions().mode() & 0o777,
            0o600
        );
        drop(t);
        assert!(!p.exists());
    }

    // What this Mac has, without a question to the person: it only must not fail. `cargo test -- --nocapture this_mac` shows it.
    #[test]
    fn this_mac() {
        for lang in ["", "en", "es", "it", "pt"] {
            let s = state(lang);
            println!(
                "{lang:?}: {} {:?}, {:?}, allowed {}",
                s.locale,
                s.language,
                s.why,
                allowed()
            );
            assert!(!s.language.is_empty());
        }
    }

    // SMITHY_SPEECH_WAV is a sound (16 kHz, mono, a header of 44 bytes) to hear for real, in SMITHY_SPEECH_LANG. It puts no question: a
    // program macOS did not allow yet gets its refusal.
    #[test]
    fn the_real_one() {
        let Ok(file) = std::env::var("SMITHY_SPEECH_WAV") else {
            return;
        };
        let lang = std::env::var("SMITHY_SPEECH_LANG").unwrap_or("en".into());
        let begun = std::time::Instant::now();
        let (run, rx) = start(Path::new(&file), &state(&lang).locale).unwrap();
        println!("{:?} in {:?}", rx.blocking_recv(), begun.elapsed());
        drop(run);
    }
}
