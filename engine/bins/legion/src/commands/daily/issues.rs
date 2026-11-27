//! The ledger (`~/.legion/daily/ledger.json`) and the GitHub side: match an open issue by its
//! `Fingerprint:` line, comment with new occurrences, reopen a closed one that recurred, and
//! create only for a fingerprint seen on 2 or more distinct days at least 12 hours apart.
use super::{exec, time};
use rightkit_child_process::command_std;
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::{collections::BTreeMap, ops::RangeBounds};

pub const LEGION: &str = "Orthic-Labs/legion";
pub const MAX_CREATES: usize = 5;

/// One run's counts per fingerprint: (events, first event, last event).
type Run = BTreeMap<String, (u64, i64, i64)>;

/// What each daily run saw (the day counts), the issue each fingerprint owns, and the end of
/// the last saved run (events after it are new).
#[derive(Default, Serialize, Deserialize)]
pub struct Ledger {
    pub runs: BTreeMap<String, Run>,
    pub issues: BTreeMap<String, u64>,
    pub last: i64,
}

impl Ledger {
    fn hits<'a>(&'a self, fp: &'a str) -> impl Iterator<Item = &'a (u64, i64, i64)> {
        self.runs.values().filter_map(move |run| run.get(fp))
    }

    /// Events of `fp` over all runs except the run dated `except`.
    pub fn total(&self, fp: &str, except: &str) -> u64 {
        let runs = self.runs.iter().filter(|(date, _)| date.as_str() != except);
        runs.map(|(_, run)| run.get(fp).map_or(0, |hit| hit.0))
            .sum()
    }

    pub fn days(&self, fp: &str) -> usize {
        self.hits(fp).count()
    }

    /// Seen on 2 or more distinct days at least 12 hours apart.
    pub fn qualifies(&self, fp: &str) -> bool {
        let (last, first) = (
            self.hits(fp).map(|hit| hit.2).max(),
            self.hits(fp).map(|hit| hit.1).min(),
        );
        self.days(fp) >= 2
            && last
                .zip(first)
                .is_some_and(|(last, first)| last - first >= 12 * 3600)
    }

    /// Save this run under its date (a same-day run replaces it) and prune old runs. A run
    /// that missed a host is not saved as a day, so it can never show a false "no recurrence".
    pub fn record(&mut self, date: &str, groups: &[Group], until: i64, complete: bool) {
        self.last = until;
        if complete {
            let mut run = Run::new();
            for g in groups.iter().filter(|g| !g.lines.is_empty()) {
                let (first, last) = (g.lines[0].epoch, g.lines[g.lines.len() - 1].epoch);
                run.insert(g.fp.clone(), (g.lines.len() as u64, first, last));
            }
            self.runs.insert(date.to_owned(), run);
            let cutoff = time::date(until - 120 * time::DAY);
            self.runs.retain(|run_date, _| *run_date >= cutoff);
        }
    }

    /// The bucket's mean events per run over the runs dated in `dates`, and how many runs.
    pub fn rate(&self, bucket: &str, dates: impl RangeBounds<String>) -> Option<(f64, usize)> {
        let prefix = format!("{bucket}/");
        let runs: Vec<&Run> = self.runs.range(dates).map(|(_, run)| run).collect();
        let mut total = 0;
        for run in &runs {
            let hits = run.iter().filter(|(fp, _)| fp.starts_with(&prefix));
            total += hits.map(|(_, hit)| hit.0).sum::<u64>();
        }
        (!runs.is_empty()).then(|| (total as f64 / runs.len() as f64, runs.len()))
    }
}

pub struct Known {
    pub number: u64,
    pub open: bool,
    pub closed_at: Option<i64>,
}

/// Runs `gh` with the arguments, or in a dry run does nothing.
pub type Gh<'a> = &'a mut dyn FnMut(&[&str]) -> Result<String, String>;

pub fn gh(args: &[&str]) -> Result<String, String> {
    exec(command_std("gh").args(args).env("GH_PROMPT_DISABLED", "1"))
}

/// Every issue of `repo` (open and closed) with a `Fingerprint:` line; an open one wins, else
/// the newest.
pub fn list(repo: &str) -> Result<BTreeMap<String, Known>, String> {
    let fields = "number,state,closedAt,body";
    let out = gh(&[
        "issue", "list", "-R", repo, "--state", "all", "--limit", "1000", "--json", fields,
    ])?;
    let items: Vec<Value> =
        serde_json::from_str(&out).map_err(|e| format!("gh list {repo}: {e}"))?;
    let mut found: BTreeMap<String, Known> = BTreeMap::new();
    for item in &items {
        let body = item["body"].as_str().unwrap_or("");
        let line = body
            .lines()
            .find_map(|l| l.trim().strip_prefix("Fingerprint:"));
        let Some(line) = line else { continue };
        let fp = line.trim().trim_matches('`').to_owned();
        let number = item["number"].as_u64().unwrap_or(0);
        let open = item["state"] == "OPEN";
        let old = found.get(&fp).map_or((false, 0), |k| (k.open, k.number));
        if (open, number) > old {
            let closed_at = item["closedAt"].as_str().and_then(time::parse);
            found.insert(
                fp,
                Known {
                    number,
                    open,
                    closed_at,
                },
            );
        }
    }
    Ok(found)
}

/// Closed issues of `repo` with 7 or more saved runs since the day they closed and no
/// recurrence in any, as `repo#number fingerprint`.
pub fn fixed(repo: &str, known: &BTreeMap<String, Known>, ledger: &Ledger) -> Vec<String> {
    let mut fixed = Vec::new();
    for (fp, issue) in known.iter().filter(|(_, issue)| !issue.open) {
        let Some(closed) = issue.closed_at else {
            continue;
        };
        let after = ledger.runs.range(time::date(closed + time::DAY)..);
        let runs: Vec<&Run> = after.map(|(_, run)| run).collect();
        if runs.len() >= 7 && runs.iter().all(|run| !run.contains_key(fp)) {
            fixed.push(format!("{repo}#{} {fp}", issue.number));
        }
    }
    fixed
}

pub struct Line {
    pub epoch: i64,
    pub new: bool,
    pub text: String,
}

/// One fingerprint seen in this scan, and the repository that owns it.
pub struct Group {
    pub fp: String,
    pub repo: &'static str,
    pub title: String,
    pub lines: Vec<Line>,
    /// Occurrences in earlier runs; 0 means a new failure.
    pub before: u64,
}

impl Group {
    pub fn new(
        fp: &str,
        repo: &'static str,
        title: String,
        lines: impl IntoIterator<Item = (i64, bool, String)>,
        ledger: &Ledger,
        today: &str,
    ) -> Group {
        let lines = lines
            .into_iter()
            .map(|(epoch, new, text)| Line { epoch, new, text });
        Group {
            fp: fp.to_owned(),
            repo,
            title,
            lines: lines.collect(),
            before: ledger.total(fp, today),
        }
    }

    /// The count of lines after `after` (or the new ones when `None`), and the newest 8 of
    /// them as bullets. Lines are in time order.
    fn quoted(&self, after: Option<i64>) -> (usize, String) {
        let keep = |line: &&Line| after.map_or(line.new, |at| line.epoch > at);
        let kept: Vec<&Line> = self.lines.iter().rev().filter(keep).collect();
        let mut bullets = String::new();
        for line in kept.iter().take(8) {
            bullets += &format!("- {}\n", line.text);
        }
        (kept.len(), bullets)
    }
}

/// `summary`, or `FAILED <summary>: <error>`.
fn outcome(summary: String, result: &Result<String, String>) -> String {
    match result {
        Ok(_) => summary,
        Err(e) => format!("FAILED {summary}: {e}"),
    }
}

/// Comment on an open issue with its new occurrences, or reopen a closed one that recurred.
fn follow_up(g: &Group, issue: &Known, gh: Gh) -> Option<String> {
    let (count, quoted) = g.quoted(if issue.open {
        None
    } else {
        Some(issue.closed_at.unwrap_or(0))
    });
    let (verb, flag, what) = match issue.open {
        true => ("comment", "--body", "new occurrence(s) of"),
        false => ("reopen", "--comment", "fix did not work: recurrence(s) of"),
    };
    let (number, body) = (
        issue.number.to_string(),
        format!("Daily scan: {count} {what} {}\n\n{quoted}", g.fp),
    );
    let args: [&str; 7] = ["issue", verb, &number, "-R", g.repo, flag, &body];
    (count > 0).then(|| outcome(format!("{verb} {}#{number} ({})", g.repo, g.fp), &gh(&args)))
}

/// Issues anyone filed on the same failure: a title search over open and closed issues.
fn similar(g: &Group, gh: Gh) -> Result<Vec<u64>, String> {
    let out = gh(&[
        "issue", "list", "-R", g.repo, "--state", "all", "--search", &g.title, "--limit", "5",
        "--json", "number",
    ])?;
    let items: Vec<Value> =
        serde_json::from_str(&out).map_err(|e| format!("gh search {}: {e}", g.repo))?;
    Ok(items.iter().filter_map(|i| i["number"].as_u64()).collect())
}

/// File a new issue and note it in the ledger, unless a search finds one already: then comment
/// there instead. A failed search files nothing.
fn create(g: &Group, ledger: &mut Ledger, gh: Gh) -> String {
    match similar(g, gh) {
        Err(e) => return format!("FAILED search before create {}: {e}", g.repo),
        Ok(hits) if !hits.is_empty() => {
            let number = hits[0].to_string();
            let body = format!(
                "Daily scan: {} looks like this issue (title search).\n\nFingerprint: {}\n\n{}",
                g.title,
                g.fp,
                g.quoted(Some(i64::MIN)).1
            );
            let args: [&str; 7] = ["issue", "comment", &number, "-R", g.repo, "--body", &body];
            let done = gh(&args);
            if done.is_ok() {
                ledger.issues.insert(g.fp.clone(), hits[0]);
            }
            return outcome(
                format!("comment {}#{number} (found by search)", g.repo),
                &done,
            );
        }
        Ok(_) => {}
    }
    let body = format!(
        "{}\n\nFingerprint: {}\n\
         Checked: scanned Mac and Dell transcripts and broker receipts; {} events on {} days, \
         no open or closed issue carries this fingerprint and a title search found none.\n\n\
         Occurrences in the last run (newest first):\n{}\n\nFiled by `legion daily`.",
        g.title,
        g.fp,
        ledger.total(&g.fp, ""),
        ledger.days(&g.fp),
        g.quoted(Some(i64::MIN)).1,
    );
    let args: [&str; 8] = [
        "issue", "create", "-R", g.repo, "--title", &g.title, "--body", &body,
    ];
    let made = gh(&args);
    let url = made.as_ref().map_or("", |url| url.trim());
    if let Some(number) = url.rsplit('/').next().and_then(|n| n.parse().ok()) {
        ledger.issues.insert(g.fp.clone(), number);
    }
    outcome(format!("create {}: {}", g.repo, g.title), &made)
}

/// Do what GitHub needs, one line per action. `known` holds a repo only when its listing
/// worked; a repo without one is never written to. `ledger` already holds this run. An
/// unclassified fingerprint is too broad to file, and one the ledger already filed is not
/// filed twice (a fresh issue may not be in the listing yet).
pub fn sync(
    groups: &[Group],
    known: &BTreeMap<&str, BTreeMap<String, Known>>,
    ledger: &mut Ledger,
    gh: Gh,
) -> Vec<String> {
    let (mut done, mut creates) = (Vec::new(), 0);
    let mut order: Vec<&Group> = groups.iter().collect();
    order.sort_by_key(|group| std::cmp::Reverse(group.lines.len()));
    for g in order {
        let fp = &g.fp;
        match known.get(g.repo).map(|issues| issues.get(fp)) {
            Some(Some(issue)) => done.extend(follow_up(g, issue, gh)),
            Some(None)
                if !ledger.issues.contains_key(fp)
                    && ledger.qualifies(fp)
                    && creates < MAX_CREATES
                    && !fp.ends_with("/unclassified") =>
            {
                creates += 1;
                done.push(create(g, ledger, gh));
            }
            _ => {}
        }
    }
    done
}
