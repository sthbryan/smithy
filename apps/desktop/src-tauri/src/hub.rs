// The hub: this machine's daemon, found the way the CLI finds it (daemon.json and daemon.token in
// SMITHY_HOME, else ~/.smithy). With a hub the window shows every saved server through it, as
// `smithy web` does; without one the app talks to the servers it paired itself.
use std::path::{Path, PathBuf};

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Hub {
    pub base: String,
    pub token: String,
}

pub fn smithy_home() -> Option<PathBuf> {
    if let Some(h) = std::env::var_os("SMITHY_HOME").filter(|h| !h.is_empty()) {
        return Some(PathBuf::from(h));
    }
    let home = std::env::var_os("HOME").or_else(|| std::env::var_os("USERPROFILE"))?;
    Some(PathBuf::from(home).join(".smithy"))
}

// hub_from reads daemon.json's loopback addr and the daemon token.
pub fn hub_from(daemon_json: &str, token: &str) -> Option<Hub> {
    let v: serde_json::Value = serde_json::from_str(daemon_json).ok()?;
    let addr = v["addr"].as_str()?.trim();
    let token = token.trim();
    if addr.is_empty() || token.is_empty() || addr.contains('/') {
        return None;
    }
    Some(Hub {
        base: format!("http://{addr}"),
        token: token.to_string(),
    })
}

pub fn read(home: &Path) -> Option<Hub> {
    let j = std::fs::read_to_string(home.join("daemon.json")).ok()?;
    let t = std::fs::read_to_string(home.join("daemon.token")).ok()?;
    hub_from(&j, &t)
}

// smithy_bin finds the smithy binary: the one the app installed (own, from servers.json), then PATH,
// then where install.sh puts it (an app started from Finder or a desktop menu gets a short PATH).
pub fn smithy_bin(own: &str) -> Option<PathBuf> {
    if !own.is_empty() && Path::new(own).is_file() {
        return Some(PathBuf::from(own));
    }
    let home = std::env::var_os("HOME").or_else(|| std::env::var_os("USERPROFILE"));
    let lad = std::env::var_os("LOCALAPPDATA");
    bin_in(
        std::env::var_os("PATH").as_deref(),
        home.as_deref().map(Path::new),
        lad.as_deref().map(Path::new),
        cfg!(windows),
        |p| p.is_file(),
    )
}

// bin_in is the lookup behind smithy_bin, with the environment and the file check passed in.
pub fn bin_in(
    path: Option<&std::ffi::OsStr>,
    home: Option<&Path>,
    local_app_data: Option<&Path>,
    windows: bool,
    exists: impl Fn(&Path) -> bool,
) -> Option<PathBuf> {
    let exe = if windows { "smithy.exe" } else { "smithy" };
    let mut dirs: Vec<PathBuf> = path
        .map(|p| std::env::split_paths(p).collect())
        .unwrap_or_default();
    if let Some(h) = home {
        dirs.extend([h.join(".local/bin"), h.join(".smithy/bin"), h.join("bin")]);
    }
    if let Some(l) = local_app_data {
        dirs.push(l.join("Programs").join("smithy"));
    }
    if !windows {
        dirs.extend(["/opt/homebrew/bin", "/usr/local/bin"].map(PathBuf::from));
    }
    dirs.into_iter().map(|d| d.join(exe)).find(|p| exists(p))
}

// switch_script points the window at a saved server ("" is this machine) the way the web's own
// pickServer does, without a new window.
pub fn switch_script(name: &str) -> String {
    let n = serde_json::Value::String(name.to_string());
    format!(
        "try{{ {n} ? sessionStorage.setItem('smithy.server', {n}) : sessionStorage.removeItem('smithy.server') }}catch(e){{}}; location.hash = '#/new'; location.reload();"
    )
}

// SHRINK has the page of the full window open the small one, on the server it is on (small::shrink).
pub const SHRINK: &str = "window.__TAURI__.core.invoke('shrink', { server: (() => { try { return sessionStorage.getItem('smithy.server') || '' } catch (e) { return '' } })() })";

// found_script hands the page the server it is on now. It runs in the top page alone, the only one that may
// hold the token.
pub fn found_script(base: &str, token: &str) -> String {
    let t = serde_json::json!({ "base": base, "token": token });
    format!("window.__SMITHY_FOUND__ && window.__SMITHY_FOUND__({t})")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn has(want: &'static [&'static str]) -> impl Fn(&Path) -> bool {
        move |p| want.iter().any(|w| p == Path::new(w))
    }

    #[test]
    fn bin_lookup_order() {
        let home = Some(Path::new("/h"));
        let path = std::ffi::OsString::from("/p1:/p2");
        let got = bin_in(
            Some(&path),
            home,
            None,
            false,
            has(&["/p2/smithy", "/h/.local/bin/smithy"]),
        );
        assert_eq!(got, Some(PathBuf::from("/p2/smithy")));
        let got = bin_in(None, home, None, false, has(&["/h/.local/bin/smithy"]));
        assert_eq!(got, Some(PathBuf::from("/h/.local/bin/smithy")));
        let got = bin_in(None, None, None, false, has(&["/opt/homebrew/bin/smithy"]));
        assert_eq!(got, Some(PathBuf::from("/opt/homebrew/bin/smithy")));
        let lad = Some(Path::new("/lad"));
        let got = bin_in(
            None,
            None,
            lad,
            true,
            has(&["/lad/Programs/smithy/smithy.exe"]),
        );
        assert_eq!(got, Some(PathBuf::from("/lad/Programs/smithy/smithy.exe")));
        assert_eq!(bin_in(None, home, lad, false, |_| false), None);
    }

    #[test]
    fn reads_the_daemon_files() {
        assert_eq!(
            hub_from(r#"{"pid":1,"addr":"127.0.0.1:17491"}"#, "tok\n"),
            Some(Hub {
                base: "http://127.0.0.1:17491".into(),
                token: "tok".into()
            })
        );
        assert_eq!(hub_from(r#"{"pid":1}"#, "tok"), None);
        assert_eq!(hub_from(r#"{"addr":"127.0.0.1:1"}"#, " "), None);
        assert_eq!(hub_from("nope", "tok"), None);
    }

    #[test]
    fn reads_from_a_home() {
        let d = std::env::temp_dir().join(format!("smithy-hub-{}", std::process::id()));
        std::fs::create_dir_all(&d).unwrap();
        assert_eq!(read(&d), None);
        std::fs::write(d.join("daemon.json"), r#"{"addr":"127.0.0.1:9"}"#).unwrap();
        std::fs::write(d.join("daemon.token"), "t").unwrap();
        assert_eq!(read(&d).unwrap().base, "http://127.0.0.1:9");
        std::fs::remove_dir_all(d).unwrap();
    }

    #[test]
    fn found_script_quotes_the_token() {
        assert_eq!(
            found_script("http://127.0.0.1:9", "a\"b"),
            r#"window.__SMITHY_FOUND__ && window.__SMITHY_FOUND__({"base":"http://127.0.0.1:9","token":"a\"b"})"#
        );
    }

    #[test]
    fn switch_script_quotes_the_name() {
        let s = switch_script("a'b\"");
        assert!(s.contains(r#""a'b\"""#));
        assert!(switch_script("").starts_with(r#"try{ "" ?"#));
    }
}
