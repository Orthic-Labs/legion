#![forbid(unsafe_code)]

//! The one owner of timer waits in the engine.
//!
//! Product code may not call `std::thread::sleep` or `tokio::time::sleep`. A
//! bare sleep hides what is being waited for and for how long at most. Every
//! wait goes through this crate, which makes the caller name it:
//!
//! ```
//! use std::time::{Duration, Instant};
//! let ready = legion_wait::named("lock file released").poll_until(
//!     Instant::now() + Duration::from_millis(5),
//!     Duration::from_millis(1),
//!     || Some(()),
//! );
//! assert!(ready.is_some());
//! ```
//!
//! - [`Wait::poll_until`] waits for a condition, checking it every `step`, and
//!   gives up at `deadline`. Use it whenever the code is waiting for state.
//! - [`Wait::settle`] is for an outside system that gives no signal at all (a
//!   browser finishing a paint, a fixed frame interval). The name says what is
//!   settling, so the wait can be found and replaced by a signal.

use std::thread;
use std::time::{Duration, Instant};

/// A wait with a name. Build one with [`named`].
#[derive(Clone, Copy, Debug)]
pub struct Wait {
    what: &'static str,
}

/// Name what is being waited for.
pub fn named(what: &'static str) -> Wait {
    Wait { what }
}

impl Wait {
    /// What this wait is for.
    pub fn what(&self) -> &'static str {
        self.what
    }

    /// Check `check` now and then every `step` until it yields a value or
    /// `deadline` passes. The check runs at least once, and once more at the
    /// deadline, so a condition that became true during the last step is seen.
    pub fn poll_until<T>(
        &self,
        deadline: Instant,
        step: Duration,
        mut check: impl FnMut() -> Option<T>,
    ) -> Option<T> {
        loop {
            if let Some(value) = check() {
                return Some(value);
            }
            let now = Instant::now();
            if now >= deadline {
                return None;
            }
            thread::sleep(step.min(deadline - now));
        }
    }

    /// Wait a fixed time for something that gives no signal to wait on.
    pub fn settle(&self, duration: Duration) {
        thread::sleep(duration);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn returns_as_soon_as_the_condition_holds() {
        let mut calls = 0;
        let found = named("third call").poll_until(
            Instant::now() + Duration::from_secs(5),
            Duration::from_millis(1),
            || {
                calls += 1;
                (calls == 3).then_some(calls)
            },
        );
        assert_eq!(found, Some(3));
    }

    #[test]
    fn gives_up_at_the_deadline() {
        let started = Instant::now();
        let found: Option<()> = named("never").poll_until(
            started + Duration::from_millis(20),
            Duration::from_millis(5),
            || None,
        );
        assert_eq!(found, None);
        assert!(started.elapsed() >= Duration::from_millis(20));
    }

    #[test]
    fn keeps_its_name() {
        assert_eq!(named("browser paint").what(), "browser paint");
    }
}
