#![forbid(unsafe_code)]

//! The one owner of environment reads in the engine.
//!
//! Product code does not call `std::env::var`, `var_os`, `vars` or `vars_os`.
//! The process environment is read once, at first use, into an [`Env`]
//! snapshot, and every question about it goes through a typed accessor here.
//! The engine never mutates its own environment (tests and launchers set
//! variables on child processes), so the snapshot answers exactly what a live
//! read would.
//!
//! - Free functions ([`home`], [`state_root`], [`session_id`], ...) read the
//!   process snapshot from [`global`].
//! - The same accessors are methods on [`Env`], so a test builds its own
//!   environment with [`Env::from_pairs`] and never touches the real one.
//! - A value that is a credential is returned as a [`Secret`], whose `Debug`
//!   and `Display` never print it.
//!
//! Resolution orders, each fixed in one place:
//!
//! - Home: on Windows `USERPROFILE` then `HOME`, elsewhere `HOME` then
//!   `USERPROFILE`. An empty value counts as unset. [`Env::home`] is the first
//!   candidate, for something Legion creates. [`Env::home_dirs`] is every
//!   distinct candidate and [`Env::existing_in_home`] finds a path a user may
//!   already have under any of them, so a state file is found wherever it
//!   already is when the two variables differ.
//! - `Env` never prints its variables: its `Debug` shows only their count.
//! - State root: [`Env::state_root`] is `LEGION_STATE_ROOT` as given;
//!   [`Env::legacy_state_dir`] is `LEGION_STATE_DIR` as given;
//!   [`Env::hook_state_root`] is `LEGION_STATE_DIR`, else
//!   `LEGION_STATE_ROOT/hook-state`, else `<home>/.legion`.
//! - Session id: `CODEX_THREAD_ID`, `CLAUDE_CODE_SESSION_ID`,
//!   `CLAUDE_SESSION_ID`, `CODEX_SESSION_ID`; the first one that is set,
//!   valid UTF-8 and non-empty.

use std::collections::BTreeMap;
use std::ffi::{OsStr, OsString};
use std::fmt;
use std::path::{Path, PathBuf};
use std::sync::OnceLock;

/// Session id variables, in the order they are tried.
const SESSION_ID_VARIABLES: [&str; 4] = [
    "CODEX_THREAD_ID",
    "CLAUDE_CODE_SESSION_ID",
    "CLAUDE_SESSION_ID",
    "CODEX_SESSION_ID",
];

/// A credential read from the environment. It prints as `Secret(<redacted>)`
/// in `Debug` and `<redacted>` in `Display`; the value leaves only through
/// [`Secret::expose`].
#[derive(Clone)]
pub struct Secret(String);

impl Secret {
    /// Wraps a value so that formatting it cannot leak it.
    #[must_use]
    pub fn new(value: String) -> Self {
        Self(value)
    }

    /// The value itself, for the one call that must use it.
    #[must_use]
    pub fn expose(&self) -> &str {
        &self.0
    }

    /// Whether the value is empty.
    #[must_use]
    pub fn is_empty(&self) -> bool {
        self.0.is_empty()
    }
}

impl fmt::Debug for Secret {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("Secret(<redacted>)")
    }
}

impl fmt::Display for Secret {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("<redacted>")
    }
}

/// `AUDIT_PLAN_SIGNING_KEY` is set to a value that is not valid UTF-8. Every
/// reader of the key refuses with this one error, never reading it as absent.
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct PlanKeyNotUtf8;

impl fmt::Display for PlanKeyNotUtf8 {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("AUDIT_PLAN_SIGNING_KEY is set but is not valid UTF-8")
    }
}

impl std::error::Error for PlanKeyNotUtf8 {}

/// The CI signals Legion reads. Each field is the variable's value when it is
/// set and valid UTF-8.
#[derive(Clone, Debug, Default, Eq, PartialEq)]
pub struct CiSignals {
    /// `GITHUB_ACTIONS`.
    pub github_actions: Option<String>,
    /// `GITHUB_RUN_ID`.
    pub github_run_id: Option<String>,
    /// `RUNNER_OS`.
    pub runner_os: Option<String>,
    /// `RUNNER_TEMP`.
    pub runner_temp: Option<String>,
}

impl CiSignals {
    /// True when running inside GitHub Actions (`GITHUB_ACTIONS=true`).
    #[must_use]
    pub fn is_github_actions(&self) -> bool {
        self.github_actions.as_deref() == Some("true")
    }
}

/// A snapshot of an environment: the process's, or one a test supplies.
#[derive(Clone)]
pub struct Env {
    windows: bool,
    // Normalized name -> (original name, value). Normalization is ASCII
    // upper-casing on Windows, where names are case-insensitive, and identity
    // elsewhere.
    vars: BTreeMap<OsString, (OsString, OsString)>,
}

impl fmt::Debug for Env {
    /// Prints the number of variables and nothing else: the values can be
    /// credentials.
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("Env")
            .field("variables", &self.vars.len())
            .finish()
    }
}

impl Env {
    /// An environment holding exactly `pairs`, with the platform's own
    /// conventions. Later pairs replace earlier ones of the same name.
    pub fn from_pairs<K, V>(pairs: impl IntoIterator<Item = (K, V)>) -> Self
    where
        K: Into<OsString>,
        V: Into<OsString>,
    {
        Self::from_pairs_for(cfg!(windows), pairs)
    }

    /// Like [`Env::from_pairs`], with the platform convention stated: `windows`
    /// selects the home order and case-insensitive names.
    pub fn from_pairs_for<K, V>(windows: bool, pairs: impl IntoIterator<Item = (K, V)>) -> Self
    where
        K: Into<OsString>,
        V: Into<OsString>,
    {
        let mut vars = BTreeMap::new();
        for (name, value) in pairs {
            let name = name.into();
            vars.insert(normalize(windows, &name), (name, value.into()));
        }
        Self { windows, vars }
    }

    fn capture() -> Self {
        Self::from_pairs(std::env::vars_os())
    }

    /// The raw value of `name`, if set.
    #[must_use]
    pub fn value_os(&self, name: &str) -> Option<&OsStr> {
        self.vars
            .get(&normalize(self.windows, OsStr::new(name)))
            .map(|(_, value)| value.as_os_str())
    }

    /// The value of `name`, if set and valid UTF-8.
    #[must_use]
    pub fn value(&self, name: &str) -> Option<&str> {
        self.value_os(name).and_then(OsStr::to_str)
    }

    /// The value of `name` when it is set, valid UTF-8 and non-empty.
    #[must_use]
    pub fn non_empty(&self, name: &str) -> Option<&str> {
        self.value(name).filter(|value| !value.is_empty())
    }

    /// Whether `name` is set at all, empty or not.
    #[must_use]
    pub fn is_set(&self, name: &str) -> bool {
        self.value_os(name).is_some()
    }

    /// Whether `name` is set to a non-empty value.
    #[must_use]
    pub fn flag(&self, name: &str) -> bool {
        self.value_os(name).is_some_and(|value| !value.is_empty())
    }

    /// The value of `name` as a [`Secret`], when set, valid UTF-8 and non-empty.
    #[must_use]
    pub fn secret(&self, name: &str) -> Option<Secret> {
        self.non_empty(name)
            .map(|value| Secret::new(value.to_owned()))
    }

    /// Every variable, with its original name, for forwarding to a child.
    pub fn all(&self) -> impl Iterator<Item = (&OsStr, &OsStr)> {
        self.vars
            .values()
            .map(|(name, value)| (name.as_os_str(), value.as_os_str()))
    }

    /// Every variable whose name and value are valid UTF-8, sorted by
    /// normalized name.
    pub fn all_utf8(&self) -> impl Iterator<Item = (&str, &str)> {
        self.vars
            .values()
            .filter_map(|(name, value)| Some((name.to_str()?, value.to_str()?)))
    }

    /// The home directory. Windows tries `USERPROFILE` then `HOME`; other
    /// platforms try `HOME` then `USERPROFILE`. Empty values are skipped.
    #[must_use]
    pub fn home(&self) -> Option<PathBuf> {
        self.home_dirs().into_iter().next()
    }

    /// The home directory the host clients (Claude, Codex, Devin) read and
    /// write under: [`Env::home`], else on Windows `HOMEDRIVE` joined with
    /// `HOMEPATH`. `None` when neither exists, or when the result is not an
    /// absolute path free of `.` and `..` components, so detection and writing
    /// of a client's files can never resolve against the working directory.
    #[must_use]
    pub fn host_client_home(&self) -> Option<PathBuf> {
        let home = self.home().or_else(|| {
            if !self.windows {
                return None;
            }
            let drive = self.value_os("HOMEDRIVE").filter(|v| !v.is_empty())?;
            let path = self.value_os("HOMEPATH").filter(|v| !v.is_empty())?;
            Some(PathBuf::from(drive).join(path))
        })?;
        let plain = home.is_absolute()
            && !home.components().any(|component| {
                matches!(
                    component,
                    std::path::Component::ParentDir | std::path::Component::CurDir
                )
            });
        plain.then_some(home)
    }

    /// Every distinct non-empty home candidate, in the platform order (Windows
    /// `USERPROFILE` then `HOME`; elsewhere `HOME` then `USERPROFILE`).
    #[must_use]
    pub fn home_dirs(&self) -> Vec<PathBuf> {
        let order = if self.windows {
            ["USERPROFILE", "HOME"]
        } else {
            ["HOME", "USERPROFILE"]
        };
        let mut dirs: Vec<PathBuf> = Vec::new();
        for candidate in order.into_iter().filter_map(|name| self.path(name)) {
            if !dirs.contains(&candidate) {
                dirs.push(candidate);
            }
        }
        dirs
    }

    /// `relative` under the first home candidate that already holds it. When no
    /// candidate holds it, `relative` under the first candidate, which is where
    /// something new belongs. `None` when there is no home. Use it wherever the
    /// path holds state a user may already have; use [`Env::home`] where Legion
    /// only creates something.
    #[must_use]
    pub fn existing_in_home(&self, relative: &Path) -> Option<PathBuf> {
        let dirs = self.home_dirs();
        dirs.iter()
            .map(|dir| dir.join(relative))
            .find(|candidate| candidate.exists())
            .or_else(|| dirs.first().map(|dir| dir.join(relative)))
    }

    /// `PATH`, as given.
    #[must_use]
    pub fn path_os(&self) -> Option<&OsStr> {
        self.value_os("PATH")
    }

    /// `LEGION_STATE_ROOT`, as given (not validated).
    #[must_use]
    pub fn state_root(&self) -> Option<PathBuf> {
        self.value_os("LEGION_STATE_ROOT").map(PathBuf::from)
    }

    /// `LEGION_STATE_DIR`, as given. It is the older variable that the daily
    /// and sweep commands read; it is kept apart from [`Env::state_root`].
    #[must_use]
    pub fn legacy_state_dir(&self) -> Option<PathBuf> {
        self.value_os("LEGION_STATE_DIR").map(PathBuf::from)
    }

    /// The hook's state root: a non-empty `LEGION_STATE_DIR`, else a non-empty
    /// `LEGION_STATE_ROOT` joined with `hook-state`, else `<home>/.legion`.
    #[must_use]
    pub fn hook_state_root(&self) -> Option<PathBuf> {
        self.path("LEGION_STATE_DIR")
            .or_else(|| {
                self.path("LEGION_STATE_ROOT")
                    .map(|root| root.join("hook-state"))
            })
            .or_else(|| self.existing_in_home(Path::new(".legion")))
    }

    /// `CODEX_HOME`, as given.
    #[must_use]
    pub fn codex_home(&self) -> Option<PathBuf> {
        self.value_os("CODEX_HOME").map(PathBuf::from)
    }

    /// `CLAUDE_CONFIG_DIR`, as given.
    #[must_use]
    pub fn claude_config_dir(&self) -> Option<PathBuf> {
        self.value_os("CLAUDE_CONFIG_DIR").map(PathBuf::from)
    }

    /// `ARCANE_KEY_DIR`, as given.
    #[must_use]
    pub fn arcane_key_dir(&self) -> Option<PathBuf> {
        self.value_os("ARCANE_KEY_DIR").map(PathBuf::from)
    }

    /// `AUDIT_PLAN_SIGNING_KEY` as a [`Secret`], when non-empty.
    #[must_use]
    pub fn plan_signing_key(&self) -> Option<Secret> {
        self.secret("AUDIT_PLAN_SIGNING_KEY")
    }

    /// `AUDIT_PLAN_SIGNING_KEY` for a caller that must fail closed: `Ok(None)`
    /// when unset or empty, `Ok(Some(..))` when valid UTF-8, and
    /// `Err(PlanKeyNotUtf8)` when it is set to a value that is not UTF-8.
    ///
    /// # Errors
    /// [`PlanKeyNotUtf8`] when the variable is set, non-empty and not UTF-8.
    pub fn plan_signing_key_checked(&self) -> Result<Option<Secret>, PlanKeyNotUtf8> {
        match self.value_os("AUDIT_PLAN_SIGNING_KEY") {
            None => Ok(None),
            Some(value) if value.is_empty() => Ok(None),
            Some(value) => value
                .to_str()
                .map(|text| Some(Secret::new(text.to_owned())))
                .ok_or(PlanKeyNotUtf8),
        }
    }

    /// The host session id: the first of `CODEX_THREAD_ID`,
    /// `CLAUDE_CODE_SESSION_ID`, `CLAUDE_SESSION_ID`, `CODEX_SESSION_ID` that is
    /// set and non-empty. An empty earlier variable does not hide a later one.
    #[must_use]
    pub fn session_id(&self) -> Option<String> {
        SESSION_ID_VARIABLES
            .into_iter()
            .find_map(|name| self.non_empty(name))
            .map(str::to_owned)
    }

    /// The CI signals.
    #[must_use]
    pub fn ci(&self) -> CiSignals {
        let get = |name: &str| self.value(name).map(str::to_owned);
        CiSignals {
            github_actions: get("GITHUB_ACTIONS"),
            github_run_id: get("GITHUB_RUN_ID"),
            runner_os: get("RUNNER_OS"),
            runner_temp: get("RUNNER_TEMP"),
        }
    }

    fn path(&self, name: &str) -> Option<PathBuf> {
        self.value_os(name)
            .filter(|value| !value.is_empty())
            .map(PathBuf::from)
    }
}

fn normalize(windows: bool, name: &OsStr) -> OsString {
    if windows {
        name.to_ascii_uppercase()
    } else {
        name.to_os_string()
    }
}

static GLOBAL: OnceLock<Env> = OnceLock::new();

/// The process environment, captured on first use and never again.
pub fn global() -> &'static Env {
    GLOBAL.get_or_init(Env::capture)
}

/// The raw value of `name` in the process environment.
#[must_use]
pub fn value_os(name: &str) -> Option<&'static OsStr> {
    global().value_os(name)
}

/// The value of `name` in the process environment, when valid UTF-8.
#[must_use]
pub fn value(name: &str) -> Option<&'static str> {
    global().value(name)
}

/// The value of `name` when set, valid UTF-8 and non-empty.
#[must_use]
pub fn non_empty(name: &str) -> Option<&'static str> {
    global().non_empty(name)
}

/// Whether `name` is set at all.
#[must_use]
pub fn is_set(name: &str) -> bool {
    global().is_set(name)
}

/// Whether `name` is set to a non-empty value.
#[must_use]
pub fn flag(name: &str) -> bool {
    global().flag(name)
}

/// The value of `name` as a [`Secret`].
#[must_use]
pub fn secret(name: &str) -> Option<Secret> {
    global().secret(name)
}

/// The home directory; see [`Env::home`].
#[must_use]
pub fn home() -> Option<PathBuf> {
    global().home()
}

/// The home directory the host clients use; see [`Env::host_client_home`].
#[must_use]
pub fn host_client_home() -> Option<PathBuf> {
    global().host_client_home()
}

/// Every distinct home candidate; see [`Env::home_dirs`].
#[must_use]
pub fn home_dirs() -> Vec<PathBuf> {
    global().home_dirs()
}

/// `relative` under the home that already holds it; see [`Env::existing_in_home`].
#[must_use]
pub fn existing_in_home(relative: &Path) -> Option<PathBuf> {
    global().existing_in_home(relative)
}

/// `PATH`; see [`Env::path_os`].
#[must_use]
pub fn path_os() -> Option<&'static OsStr> {
    global().path_os()
}

/// `LEGION_STATE_ROOT`; see [`Env::state_root`].
#[must_use]
pub fn state_root() -> Option<PathBuf> {
    global().state_root()
}

/// `LEGION_STATE_DIR`; see [`Env::legacy_state_dir`].
#[must_use]
pub fn legacy_state_dir() -> Option<PathBuf> {
    global().legacy_state_dir()
}

/// The hook's state root; see [`Env::hook_state_root`].
#[must_use]
pub fn hook_state_root() -> Option<PathBuf> {
    global().hook_state_root()
}

/// `CODEX_HOME`; see [`Env::codex_home`].
#[must_use]
pub fn codex_home() -> Option<PathBuf> {
    global().codex_home()
}

/// `CLAUDE_CONFIG_DIR`; see [`Env::claude_config_dir`].
#[must_use]
pub fn claude_config_dir() -> Option<PathBuf> {
    global().claude_config_dir()
}

/// `ARCANE_KEY_DIR`; see [`Env::arcane_key_dir`].
#[must_use]
pub fn arcane_key_dir() -> Option<PathBuf> {
    global().arcane_key_dir()
}

/// `AUDIT_PLAN_SIGNING_KEY`; see [`Env::plan_signing_key`].
#[must_use]
pub fn plan_signing_key() -> Option<Secret> {
    global().plan_signing_key()
}

/// `AUDIT_PLAN_SIGNING_KEY`, refusing a non-UTF-8 value; see
/// [`Env::plan_signing_key_checked`].
///
/// # Errors
/// [`PlanKeyNotUtf8`] when the variable is set, non-empty and not UTF-8.
pub fn plan_signing_key_checked() -> Result<Option<Secret>, PlanKeyNotUtf8> {
    global().plan_signing_key_checked()
}

/// The host session id; see [`Env::session_id`].
#[must_use]
pub fn session_id() -> Option<String> {
    global().session_id()
}

/// The CI signals; see [`Env::ci`].
#[must_use]
pub fn ci() -> CiSignals {
    global().ci()
}

/// Every process variable, for forwarding to a child.
pub fn all() -> impl Iterator<Item = (&'static OsStr, &'static OsStr)> {
    global().all()
}

/// Every process variable whose name and value are valid UTF-8.
pub fn all_utf8() -> impl Iterator<Item = (&'static str, &'static str)> {
    global().all_utf8()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn env(windows: bool, pairs: &[(&str, &str)]) -> Env {
        Env::from_pairs_for(windows, pairs.iter().copied())
    }

    #[test]
    fn home_order_on_windows_prefers_userprofile() {
        let both = env(true, &[("HOME", "/h"), ("USERPROFILE", "C:\\u")]);
        assert_eq!(both.home(), Some(PathBuf::from("C:\\u")));
        let only_home = env(true, &[("HOME", "/h")]);
        assert_eq!(only_home.home(), Some(PathBuf::from("/h")));
    }

    fn absolute(unix: &str, windows: &str) -> String {
        let chosen = if cfg!(windows) { windows } else { unix };
        chosen.to_string()
    }

    #[test]
    fn host_client_home_is_home_when_absolute() {
        let home = absolute("/u", "C:\\u");
        let e = env(
            cfg!(windows),
            &[("HOME", home.as_str()), ("USERPROFILE", home.as_str())],
        );
        assert_eq!(e.host_client_home(), Some(PathBuf::from(&home)));
    }

    #[test]
    fn host_client_home_refuses_a_relative_or_dotted_home() {
        for bad in ["relative/home", ".", "..", "rel"] {
            let e = env(false, &[("HOME", bad)]);
            assert_eq!(e.host_client_home(), None, "{bad}");
        }
        let dotted = absolute("/u/../v", "C:\\u\\..\\v");
        let e = env(cfg!(windows), &[("HOME", dotted.as_str())]);
        assert_eq!(e.host_client_home(), None);
        assert_eq!(env(false, &[]).host_client_home(), None);
    }

    #[test]
    fn host_client_home_falls_back_to_homedrive_on_windows_only() {
        let drive = absolute("/d", "C:");
        let path = absolute("/p", "\\Users\\a");
        let pairs = [("HOMEDRIVE", drive.as_str()), ("HOMEPATH", path.as_str())];
        let expected = PathBuf::from(&drive).join(&path);
        assert_eq!(env(true, &pairs).host_client_home(), Some(expected));
        assert_eq!(env(false, &pairs).host_client_home(), None);
        let missing_path = [("HOMEDRIVE", drive.as_str())];
        assert_eq!(env(true, &missing_path).host_client_home(), None);
    }

    #[test]
    fn home_order_elsewhere_prefers_home() {
        let both = env(false, &[("HOME", "/h"), ("USERPROFILE", "/u")]);
        assert_eq!(both.home(), Some(PathBuf::from("/h")));
        let only_profile = env(false, &[("USERPROFILE", "/u")]);
        assert_eq!(only_profile.home(), Some(PathBuf::from("/u")));
    }

    #[test]
    fn empty_home_counts_as_unset() {
        let empty_first = env(false, &[("HOME", ""), ("USERPROFILE", "/u")]);
        assert_eq!(empty_first.home(), Some(PathBuf::from("/u")));
        assert_eq!(env(false, &[("HOME", "")]).home(), None);
        assert_eq!(env(false, &[]).home(), None);
    }

    #[test]
    fn home_dirs_lists_distinct_candidates_in_platform_order() {
        let both = env(false, &[("HOME", "/h"), ("USERPROFILE", "/u")]);
        assert_eq!(
            both.home_dirs(),
            vec![PathBuf::from("/h"), PathBuf::from("/u")]
        );
        let windows = env(true, &[("HOME", "/h"), ("USERPROFILE", "C:\\u")]);
        assert_eq!(
            windows.home_dirs(),
            vec![PathBuf::from("C:\\u"), PathBuf::from("/h")]
        );
        let same = env(false, &[("HOME", "/h"), ("USERPROFILE", "/h")]);
        assert_eq!(same.home_dirs(), vec![PathBuf::from("/h")]);
        let empty = env(false, &[("HOME", ""), ("USERPROFILE", "/u")]);
        assert_eq!(empty.home_dirs(), vec![PathBuf::from("/u")]);
        assert!(env(false, &[]).home_dirs().is_empty());
    }

    fn scratch_dir(name: &str) -> PathBuf {
        let dir =
            std::env::temp_dir().join(format!("legion-env-test-{name}-{}", std::process::id()));
        std::fs::create_dir_all(&dir).expect("scratch directory is created");
        dir
    }

    #[test]
    fn existing_in_home_finds_the_candidate_that_holds_the_path() {
        let first = scratch_dir("first");
        let second = scratch_dir("second");
        let relative = Path::new(".legion-state-test");
        std::fs::write(second.join(relative), b"x").expect("fixture is written");
        let e = Env::from_pairs_for(
            false,
            [
                ("HOME", first.as_os_str().to_owned()),
                ("USERPROFILE", second.as_os_str().to_owned()),
            ],
        );
        assert_eq!(e.existing_in_home(relative), Some(second.join(relative)));
        // Present under both: the platform order wins.
        std::fs::write(first.join(relative), b"y").expect("fixture is written");
        assert_eq!(e.existing_in_home(relative), Some(first.join(relative)));
        // Present under neither: the first candidate, where it would be created.
        let missing = Path::new("absent-entry");
        assert_eq!(e.existing_in_home(missing), Some(first.join(missing)));
        assert_eq!(env(false, &[]).existing_in_home(missing), None);
        for dir in [first, second] {
            std::fs::remove_file(dir.join(relative)).expect("fixture is removed");
            std::fs::remove_dir(&dir).expect("scratch directory is removed");
        }
    }

    #[test]
    fn debug_prints_the_count_and_never_a_value() {
        let e = env(
            false,
            &[("AUDIT_PLAN_SIGNING_KEY", "hunter2"), ("HOME", "/h")],
        );
        let printed = format!("{e:?}");
        assert!(!printed.contains("hunter2"));
        assert!(!printed.contains("AUDIT_PLAN_SIGNING_KEY"));
        assert!(!printed.contains("/h"));
        assert!(printed.contains('2'));
    }

    #[test]
    fn state_root_and_legacy_dir_are_separate_variables() {
        let e = env(
            false,
            &[("LEGION_STATE_ROOT", "/r"), ("LEGION_STATE_DIR", "/d")],
        );
        assert_eq!(e.state_root(), Some(PathBuf::from("/r")));
        assert_eq!(e.legacy_state_dir(), Some(PathBuf::from("/d")));
        assert_eq!(env(false, &[]).state_root(), None);
    }

    #[test]
    fn hook_state_root_order() {
        let all = env(
            false,
            &[
                ("HOME", "/h"),
                ("LEGION_STATE_ROOT", "/r"),
                ("LEGION_STATE_DIR", "/d"),
            ],
        );
        assert_eq!(all.hook_state_root(), Some(PathBuf::from("/d")));
        let root = env(false, &[("HOME", "/h"), ("LEGION_STATE_ROOT", "/r")]);
        assert_eq!(
            root.hook_state_root(),
            Some(PathBuf::from("/r").join("hook-state"))
        );
        let home = env(false, &[("HOME", "/h")]);
        assert_eq!(
            home.hook_state_root(),
            Some(PathBuf::from("/h").join(".legion"))
        );
        let skips_empty = env(false, &[("HOME", "/h"), ("LEGION_STATE_DIR", "")]);
        assert_eq!(
            skips_empty.hook_state_root(),
            Some(PathBuf::from("/h").join(".legion"))
        );
        assert_eq!(env(false, &[]).hook_state_root(), None);
    }

    #[test]
    fn session_id_order_and_empty_skipping() {
        let all = env(
            false,
            &[
                ("CODEX_SESSION_ID", "d"),
                ("CLAUDE_SESSION_ID", "c"),
                ("CLAUDE_CODE_SESSION_ID", "b"),
                ("CODEX_THREAD_ID", "a"),
            ],
        );
        assert_eq!(all.session_id().as_deref(), Some("a"));
        let skips_empty = env(
            false,
            &[("CODEX_THREAD_ID", ""), ("CLAUDE_SESSION_ID", "c")],
        );
        assert_eq!(skips_empty.session_id().as_deref(), Some("c"));
        let last = env(false, &[("CODEX_SESSION_ID", "d")]);
        assert_eq!(last.session_id().as_deref(), Some("d"));
        assert_eq!(env(false, &[]).session_id(), None);
    }

    #[test]
    fn secret_never_prints_its_value() {
        let e = env(false, &[("AUDIT_PLAN_SIGNING_KEY", "hunter2")]);
        let secret = e.plan_signing_key().expect("plan signing key is present");
        assert_eq!(secret.expose(), "hunter2");
        assert!(!format!("{secret:?}").contains("hunter2"));
        assert!(!format!("{secret}").contains("hunter2"));
        assert!(!format!("{:?}", e.secret("AUDIT_PLAN_SIGNING_KEY")).contains("hunter2"));
        let empty = env(false, &[("AUDIT_PLAN_SIGNING_KEY", "")]);
        assert!(empty.plan_signing_key().is_none());
    }

    #[test]
    fn checked_plan_key_refuses_a_value_that_is_not_utf8() {
        assert_eq!(
            env(false, &[])
                .plan_signing_key_checked()
                .map(|k| k.is_some()),
            Ok(false)
        );
        let empty = env(false, &[("AUDIT_PLAN_SIGNING_KEY", "")]);
        assert!(matches!(empty.plan_signing_key_checked(), Ok(None)));
        let set = env(false, &[("AUDIT_PLAN_SIGNING_KEY", "hunter2")]);
        let key = set.plan_signing_key_checked().expect("valid key");
        assert_eq!(key.expect("key present").expose(), "hunter2");
        let mut bytes = b"k".to_vec();
        bytes.push(0xff);
        let invalid = Env::from_pairs_for(
            false,
            [(
                OsString::from("AUDIT_PLAN_SIGNING_KEY"),
                bytes_to_os(&bytes),
            )],
        );
        assert!(invalid.plan_signing_key().is_none());
        assert_eq!(
            invalid.plan_signing_key_checked().err(),
            Some(PlanKeyNotUtf8)
        );
    }

    #[cfg(unix)]
    fn bytes_to_os(bytes: &[u8]) -> OsString {
        use std::os::unix::ffi::OsStringExt;
        OsString::from_vec(bytes.to_vec())
    }

    #[cfg(windows)]
    fn bytes_to_os(bytes: &[u8]) -> OsString {
        use std::os::windows::ffi::OsStringExt;
        // 0xD800 is an unpaired surrogate: valid WTF-8 for Windows, not UTF-8.
        let mut units: Vec<u16> = bytes.iter().map(|byte| u16::from(*byte)).collect();
        units.push(0xD800);
        OsString::from_wide(&units)
    }

    #[test]
    fn windows_names_are_case_insensitive_others_are_not() {
        let windows = env(true, &[("Path", "p")]);
        assert_eq!(windows.path_os(), Some(OsStr::new("p")));
        assert_eq!(
            windows.all().next(),
            Some((OsStr::new("Path"), OsStr::new("p")))
        );
        let unix = env(false, &[("Path", "p")]);
        assert_eq!(unix.path_os(), None);
    }

    #[test]
    fn flag_value_and_ci() {
        let e = env(
            false,
            &[
                ("A", ""),
                ("B", "x"),
                ("GITHUB_ACTIONS", "true"),
                ("GITHUB_RUN_ID", "9"),
            ],
        );
        assert!(!e.flag("A") && e.is_set("A"));
        assert!(e.flag("B") && !e.flag("C") && !e.is_set("C"));
        assert_eq!(e.value("B"), Some("x"));
        assert_eq!(e.non_empty("A"), None);
        let ci = e.ci();
        assert!(ci.is_github_actions());
        assert_eq!(ci.github_run_id.as_deref(), Some("9"));
        assert_eq!(ci.runner_os, None);
        assert!(!env(false, &[("GITHUB_ACTIONS", "1")])
            .ci()
            .is_github_actions());
    }

    #[test]
    fn later_pair_replaces_earlier() {
        let e = env(false, &[("K", "1"), ("K", "2")]);
        assert_eq!(e.value("K"), Some("2"));
        assert_eq!(e.all().count(), 1);
    }

    #[test]
    fn process_snapshot_is_stable() {
        assert!(std::ptr::eq(global(), global()));
    }
}
