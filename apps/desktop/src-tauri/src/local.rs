// smithy on this computer: the CLI the app carries (its resources' cli/ folder, filled by
// scripts/cli.mjs), what its `setup machine` says, and why a daemon did not start.
use serde_json::{Value, json};
use std::io::{BufRead, BufReader, Read};
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::sync::mpsc;
use std::time::{Duration, Instant};

// NO_CLI is what the app says when it was built without the CLI and there is still none to use.
pub const NO_CLI: &str = "smithy is still not installed on this computer.";

// bundled is the CLI in the app's resources; none in an app built without it.
pub fn bundled(resources: &Path) -> Option<PathBuf> {
    let exe = if cfg!(windows) {
        "smithy.exe"
    } else {
        "smithy"
    };
    Some(resources.join("cli").join(exe)).filter(|p| p.is_file())
}

// command runs a smithy binary with no input and, on Windows, without a console window.
pub fn command(bin: &Path) -> Command {
    let mut c = Command::new(bin);
    c.stdin(Stdio::null());
    #[cfg(windows)]
    std::os::windows::process::CommandExt::creation_flags(&mut c, 0x0800_0000);
    c
}

// setup runs the bundled `smithy setup machine --json`, which installs itself on this computer and
// starts its daemon, and gives back the JSON line it prints. It never fails: what went wrong is
// {"ok":false,"error":...}, as the command says it. replace puts it in place of a newer smithy too.
pub fn setup(bin: &Path, force: bool, replace: bool, limit: Duration) -> Value {
    let mut c = command(bin);
    c.args(["setup", "machine", "--json"]);
    if force {
        c.arg("--force");
    }
    if replace {
        c.arg("--replace-newer");
    }
    answer(c, limit)
}

// check is what the bundled smithy says of bin, the one this computer would start, and of what is saved
// here: {"installed","version","older","update","reads"}.
pub fn check(cli: &Path, bin: &Path, limit: Duration) -> Value {
    let mut c = command(cli);
    c.args(["setup", "machine", "--check"]).arg(bin);
    answer(c, limit)
}

// older is check when bin is an older release. The app does not start it then: it could fail as an old
// one did, and it is not the one the app needs. Null for one as new, a development build, or no answer.
pub fn older(cli: &Path, bin: &Path, limit: Duration) -> Value {
    let v = check(cli, bin, limit);
    if v["ok"] == true && v["older"] == true {
        v
    } else {
        Value::Null
    }
}

// answer is the first JSON object c prints. It does not wait for the output to close: a daemon the
// command starts could hold it.
fn answer(mut c: Command, limit: Duration) -> Value {
    let mut child = match c.stdout(Stdio::piped()).stderr(Stdio::piped()).spawn() {
        Ok(child) => child,
        Err(e) => return failed(&format!("smithy could not run: {e}")),
    };
    let (out, err) = (child.stdout.take(), child.stderr.take());
    let (tx, rx) = mpsc::channel();
    let told = std::thread::spawn(move || {
        let mut s = String::new();
        let _ = err.map(|e| e.take(1 << 20).read_to_string(&mut s));
        s
    });
    std::thread::spawn(move || {
        for l in out.into_iter().flat_map(|o| BufReader::new(o).lines()) {
            let Ok(l) = l else { break };
            if let Ok(v @ Value::Object(_)) = serde_json::from_str(&l) {
                let _ = tx.send(v);
                return;
            }
        }
    });
    match rx.recv_timeout(limit) {
        Ok(v) => {
            std::thread::spawn(move || child.wait());
            v
        }
        Err(mpsc::RecvTimeoutError::Timeout) => {
            let _ = child.kill();
            let _ = child.wait();
            failed("Setting up smithy took too long, so it was stopped.")
        }
        Err(mpsc::RecvTimeoutError::Disconnected) => {
            let _ = child.wait();
            let told = told.join().unwrap_or_default();
            failed(last_line(&told).unwrap_or("smithy ended without saying why."))
        }
    }
}

// told runs c to its end and gives back whether it worked and what it wrote as errors. macOS can hold a
// program before it starts, for good and without a word, so nothing here waits without a limit.
pub fn told(mut c: Command, limit: Duration) -> Result<(bool, String), String> {
    let mut child = c
        .stdout(Stdio::null())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|e| format!("smithy could not run: {e}"))?;
    let err = child.stderr.take();
    let (tx, rx) = mpsc::channel();
    std::thread::spawn(move || {
        let mut s = String::new();
        let _ = err.map(|e| e.take(1 << 20).read_to_string(&mut s));
        let _ = tx.send(s);
    });
    let end = Instant::now() + limit;
    loop {
        if let Some(st) = child.try_wait().map_err(|e| e.to_string())? {
            // The end of its output, unless something it started still holds it.
            let said = rx.recv_timeout(Duration::from_secs(1)).unwrap_or_default();
            return Ok((st.success(), said));
        }
        if Instant::now() >= end {
            let _ = child.kill();
            let _ = child.wait();
            return Err("smithy did not answer in time, so it was stopped.".into());
        }
        std::thread::sleep(Duration::from_millis(50));
    }
}

pub fn failed(why: &str) -> Value {
    json!({ "ok": false, "error": why })
}

// last_line is a log's last line with something in it.
pub fn last_line(log: &str) -> Option<&str> {
    log.lines().map(str::trim).rfind(|l| !l.is_empty())
}

// log_size is where the daemon's log ends now, for why_not after a start.
pub fn log_size(home: &Path) -> u64 {
    std::fs::metadata(home.join("daemon.log")).map_or(0, |m| m.len())
}

// why_not says why a start left no daemon: the last line its log got since (from is its size
// before), else the last thing the command said.
pub fn why_not(home: &Path, from: u64, stderr: &str) -> String {
    let log = std::fs::read(home.join("daemon.log")).unwrap_or_default();
    let new = log.get(from as usize..).unwrap_or(&log);
    let new = String::from_utf8_lossy(new);
    last_line(&new)
        .or(last_line(stderr))
        .unwrap_or("The daemon started but does not answer.")
        .to_string()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn an_app_without_the_cli_says_so() {
        let d = std::env::temp_dir().join(format!("smithy-cli-{}", std::process::id()));
        std::fs::create_dir_all(d.join("cli")).unwrap();
        std::fs::write(d.join("cli/README.md"), "").unwrap();
        assert_eq!(bundled(&d), None);
        let exe = d.join(if cfg!(windows) {
            "cli/smithy.exe"
        } else {
            "cli/smithy"
        });
        std::fs::write(&exe, "").unwrap();
        assert_eq!(bundled(&d), Some(exe));
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn why_a_daemon_did_not_start() {
        let d = std::env::temp_dir().join(format!("smithy-why-{}", std::process::id()));
        std::fs::create_dir_all(&d).unwrap();
        assert_eq!(log_size(&d), 0);
        assert_eq!(
            why_not(&d, 0, ""),
            "The daemon started but does not answer."
        );
        assert_eq!(why_not(&d, 0, "a\nno room \n"), "no room");
        std::fs::write(d.join("daemon.log"), "an old line\n").unwrap();
        let from = log_size(&d);
        assert_eq!(why_not(&d, from, "no room"), "no room");
        std::fs::write(d.join("daemon.log"), "an old line\nport 1 is taken\n\n").unwrap();
        assert_eq!(
            why_not(&d, from, "it exited; see the log"),
            "port 1 is taken"
        );
        // A log that was started over.
        std::fs::write(d.join("daemon.log"), "new\n").unwrap();
        assert_eq!(why_not(&d, from, ""), "new");
        std::fs::remove_dir_all(d).unwrap();
    }

    #[cfg(unix)]
    fn sh(script: &str, limit: u64) -> Value {
        let mut c = command(Path::new("/bin/sh"));
        c.args(["-c", script]);
        answer(c, Duration::from_millis(limit))
    }

    #[cfg(unix)]
    #[test]
    fn reads_the_commands_answer() {
        let v = sh(
            "echo progress; echo '{\"ok\":true,\"version\":\"1.2.3\"}'",
            5000,
        );
        assert_eq!(v["version"], "1.2.3");
        // A daemon left behind holds the output open; the answer is not kept waiting.
        let t = std::time::Instant::now();
        let v = sh("sleep 5 & echo '{\"ok\":false,\"busy\":2}'; exit 1", 5000);
        assert_eq!(v["busy"], 2);
        assert!(t.elapsed() < Duration::from_secs(3));
    }

    #[cfg(unix)]
    #[test]
    fn a_command_that_hangs_is_stopped() {
        let sh = |script: &str, limit| {
            let mut c = command(Path::new("/bin/sh"));
            c.args(["-c", script]);
            told(c, Duration::from_millis(limit))
        };
        assert_eq!(
            sh("echo no >&2; exit 3", 5000),
            Ok((false, "no\n".to_string()))
        );
        assert_eq!(sh("echo out", 5000), Ok((true, String::new())));
        let t = Instant::now();
        assert!(sh("exec sleep 5", 200).is_err());
        assert!(t.elapsed() < Duration::from_secs(3));
    }

    #[cfg(unix)]
    #[test]
    fn only_an_older_smithy_is_older() {
        let d = std::env::temp_dir().join(format!("smithy-older-{}", std::process::id()));
        std::fs::create_dir_all(&d).unwrap();
        // Stands in for the bundled smithy: it answers with the version of the one it is given.
        let cli = d.join("cli");
        std::fs::write(
            &cli,
            "#!/bin/sh\n[ \"$1 $2 $3\" = 'setup machine --check' ] || exit 2\ncase $4 in */old) o=true ;; */new) o=false ;; *) exit 1 ;; esac\necho \"{\\\"ok\\\":true,\\\"installed\\\":\\\"0.31.0\\\",\\\"older\\\":$o}\"\n",
        )
        .unwrap();
        std::process::Command::new("chmod")
            .arg("755")
            .arg(&cli)
            .status()
            .unwrap();
        let ask = |bin: &str| older(&cli, Path::new(bin), Duration::from_secs(5));
        assert_eq!(ask("/x/old")["installed"], "0.31.0");
        assert_eq!(ask("/x/new"), Value::Null);
        assert_eq!(ask("/x/broken"), Value::Null);
        assert_eq!(
            older(
                Path::new("/nowhere"),
                Path::new("/x/old"),
                Duration::from_secs(1)
            ),
            Value::Null
        );
        std::fs::remove_dir_all(d).unwrap();
    }

    #[cfg(unix)]
    #[test]
    fn a_newer_smithy_is_replaced_only_when_asked() {
        let d = std::env::temp_dir().join(format!("smithy-replace-{}", std::process::id()));
        std::fs::create_dir_all(&d).unwrap();
        let cli = d.join("cli");
        std::fs::write(&cli, "#!/bin/sh\necho \"{\\\"args\\\":\\\"$*\\\"}\"\n").unwrap();
        std::process::Command::new("chmod")
            .arg("755")
            .arg(&cli)
            .status()
            .unwrap();
        let args = |force, replace| {
            let v = setup(&cli, force, replace, Duration::from_secs(5));
            v["args"].as_str().unwrap().to_string()
        };
        assert_eq!(args(false, false), "setup machine --json");
        assert_eq!(args(true, false), "setup machine --json --force");
        assert_eq!(
            args(true, true),
            "setup machine --json --force --replace-newer"
        );
        std::fs::remove_dir_all(d).unwrap();
    }

    #[cfg(unix)]
    #[test]
    fn a_command_that_says_nothing_still_has_a_reason() {
        assert_eq!(
            sh("echo 'unknown command setup' >&2; exit 2", 5000)["error"],
            "unknown command setup"
        );
        assert_eq!(
            sh("exit 1", 5000)["error"],
            "smithy ended without saying why."
        );
        assert_eq!(sh("sleep 5", 100)["ok"], false);
        let v = setup(
            Path::new("/nowhere/smithy"),
            true,
            false,
            Duration::from_secs(1),
        );
        assert!(
            v["error"]
                .as_str()
                .unwrap()
                .starts_with("smithy could not run")
        );
    }
}
