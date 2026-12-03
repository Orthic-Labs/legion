mod baseline;
mod lex;
mod model;
#[cfg(test)]
mod tests;

use super::{io_error, CommandError, CommandResult};
use baseline::Baseline;
use clap::{Args, Subcommand};
use model::{analyse, code_only, from_lf, is_ps1, language_of, strip_text, to_lf, Group, Rules};
use rightkit_child_process::command_std;
use serde_json::{json, Map, Value};
use std::{
    fs,
    io::Write,
    path::{Path, PathBuf},
};

#[derive(Debug, Args)]
pub struct CommentsArgs {
    #[arg(
        long,
        global = true,
        help = "Repository root; default is the git top-level of the current directory"
    )]
    pub root: Option<PathBuf>,
    #[command(subcommand)]
    pub command: CommentsCommand,
}

#[derive(Debug, Subcommand)]
pub enum CommentsCommand {
    #[command(
        about = "Fail when a file has more comment lines than ci/comment-baseline.json allows"
    )]
    Check {
        #[arg(
            long,
            help = "Lower the baseline to today's counts; never raises a number, never adds a file"
        )]
        update: bool,
    },
    #[command(about = "Print every comment under the paths as JSON lines, for classification")]
    List {
        #[arg(help = "Paths relative to the root; none means every tracked file")]
        paths: Vec<PathBuf>,
    },
    #[command(about = "Delete every comment under the paths that no tool requires")]
    Strip {
        #[arg(help = "Paths relative to the root; none means every tracked file")]
        paths: Vec<PathBuf>,
    },
    #[command(about = "Prove the working files differ from HEAD by comments and layout only")]
    Verify {
        #[arg(help = "Paths relative to the root; none means every tracked file")]
        paths: Vec<PathBuf>,
    },
    #[command(about = "Print the comment lines left, by language")]
    Count,
}

#[derive(Default)]
struct Report {
    out: String,
    err: String,
    code: i32,
}

impl Report {
    fn out_line(&mut self, line: &str) {
        self.out.push_str(line);
        self.out.push('\n');
    }

    fn err_line(&mut self, line: &str) {
        self.err.push_str(line);
        self.err.push('\n');
    }
}

fn emit(report: Report) -> CommandResult {
    let mut stderr = std::io::stderr().lock();
    stderr.write_all(report.err.as_bytes()).map_err(io_error)?;
    stderr.flush().map_err(io_error)?;
    let mut stdout = std::io::stdout().lock();
    stdout.write_all(report.out.as_bytes()).map_err(io_error)?;
    stdout.flush().map_err(io_error)?;
    Ok(json!({"__exit_code": report.code}))
}

pub fn run(args: CommentsArgs) -> CommandResult {
    let root = resolve_root(args.root)?;
    let baseline = Baseline::load(&root)?;
    let outside: &[String] = baseline
        .as_ref()
        .and_then(|b| b.outside.as_deref())
        .unwrap_or(&[]);
    let rules = Rules::new(outside)?;
    let report = match args.command {
        CommentsCommand::List { paths } => list(&root, &rules, &paths)?,
        CommentsCommand::Strip { paths } => strip(&root, &rules, &paths)?,
        CommentsCommand::Verify { paths } => verify(&root, &rules, &paths)?,
        CommentsCommand::Count => count(&root, &rules)?,
        CommentsCommand::Check { update } => check(&root, &rules, baseline.as_ref(), update)?,
    };
    emit(report)
}

fn resolve_root(root: Option<PathBuf>) -> Result<PathBuf, CommandError> {
    if let Some(root) = root {
        return Ok(root);
    }
    let cwd = std::env::current_dir().map_err(io_error)?;
    let output = command_std("git")
        .arg("-C")
        .arg(&cwd)
        .args(["rev-parse", "--show-toplevel"])
        .output()
        .map_err(io_error)?;
    let text = String::from_utf8_lossy(&output.stdout).into_owned();
    let top = text.trim_end_matches(['\n', '\r']);
    if !output.status.success() || top.is_empty() {
        return Err(CommandError::usage(
            "not inside a git repository; pass --root <dir>",
        ));
    }
    Ok(PathBuf::from(top))
}

fn tracked(root: &Path, rules: &Rules, paths: &[PathBuf]) -> Result<Vec<String>, CommandError> {
    let output = command_std("git")
        .arg("-C")
        .arg(root)
        .args(["-c", "core.quotepath=off", "ls-files", "--"])
        .args(paths)
        .output()
        .map_err(io_error)?;
    if !output.status.success() {
        return Err(CommandError::incomplete(format!(
            "git ls-files failed: {}",
            String::from_utf8_lossy(&output.stderr).trim()
        )));
    }
    let listing = String::from_utf8_lossy(&output.stdout).into_owned();
    Ok(listing
        .split('\n')
        .filter(|f| {
            !f.is_empty()
                && language_of(f).is_some()
                && !rules.is_outside(f)
                && root.join(f).exists()
        })
        .map(str::to_string)
        .collect())
}

struct Measured {
    analysis: model::Analysis,
    crlf: bool,
    text: String,
}

fn measure(root: &Path, rules: &Rules, file: &str) -> Result<Option<Measured>, CommandError> {
    let Some(lang) = language_of(file) else {
        return Ok(None);
    };
    let bytes = fs::read(root.join(file)).map_err(io_error)?;
    let (text, crlf) = to_lf(&String::from_utf8_lossy(&bytes));
    let analysis = analyse(rules, lang, is_ps1(file), &text);
    Ok(Some(Measured {
        analysis,
        crlf,
        text,
    }))
}

fn list_line(file: &str, group: &Group, required: Option<&str>) -> Result<String, CommandError> {
    let mut object = Map::new();
    object.insert(
        "id".into(),
        json!(format!("{file}:{}", group.first_line + 1)),
    );
    object.insert(
        "lines".into(),
        json!(group.last_line - group.first_line + 1),
    );
    object.insert("ownLine".into(), json!(group.own_line));
    object.insert(
        "required".into(),
        match required {
            Some(why) => json!(why),
            None => Value::Null,
        },
    );
    object.insert("text".into(), json!(group.text));
    object.insert("next".into(), json!(group.next));
    serde_json::to_string(&Value::Object(object)).map_err(io_error)
}

fn list(root: &Path, rules: &Rules, paths: &[PathBuf]) -> Result<Report, CommandError> {
    let mut report = Report::default();
    for file in tracked(root, rules, paths)? {
        let Some(lang) = language_of(&file) else {
            continue;
        };
        let Some(measured) = measure(root, rules, &file)? else {
            continue;
        };
        for group in &measured.analysis.groups {
            let line = list_line(&file, group, rules.required_by(lang, group))?;
            report.out_line(&line);
        }
    }
    Ok(report)
}

fn strip(root: &Path, rules: &Rules, paths: &[PathBuf]) -> Result<Report, CommandError> {
    let mut report = Report::default();
    let mut total = 0usize;
    for file in tracked(root, rules, paths)? {
        let Some(lang) = language_of(&file) else {
            continue;
        };
        let Some(measured) = measure(root, rules, &file)? else {
            continue;
        };
        let doomed = measured
            .analysis
            .groups
            .iter()
            .any(|g| rules.required_by(lang, g).is_none());
        if !doomed {
            continue;
        }
        let (text, removed) = strip_text(rules, lang, is_ps1(&file), &measured.text);
        fs::write(root.join(&file), from_lf(&text, measured.crlf)).map_err(io_error)?;
        if removed > 0 {
            total += removed;
            report.out_line(&format!("{removed}\t{file}"));
        }
    }
    report.out_line(&format!("{total} lines removed"));
    Ok(report)
}

fn head_text(root: &Path, file: &str) -> Option<String> {
    let output = command_std("git")
        .arg("-C")
        .arg(root)
        .arg("show")
        .arg(format!("HEAD:{file}"))
        .output()
        .ok()?;
    if !output.status.success() {
        return None;
    }
    Some(to_lf(&String::from_utf8_lossy(&output.stdout)).0)
}

fn verify(root: &Path, rules: &Rules, paths: &[PathBuf]) -> Result<Report, CommandError> {
    let mut report = Report::default();
    let mut bad = 0usize;
    let mut seen = 0usize;
    for file in tracked(root, rules, paths)? {
        let Some(before) = head_text(root, &file) else {
            continue;
        };
        let bytes = fs::read(root.join(&file)).map_err(io_error)?;
        let after = to_lf(&String::from_utf8_lossy(&bytes)).0;
        if before == after {
            continue;
        }
        seen += 1;
        if code_only(&file, &before) != code_only(&file, &after) {
            bad += 1;
            report.err_line(&format!("CODE CHANGED {file}"));
        }
    }
    report.out_line(&format!(
        "{seen} changed file(s), {bad} with a change that is not a comment or layout"
    ));
    report.code = if bad > 0 { 1 } else { 0 };
    Ok(report)
}

struct Counts {
    files: Vec<(String, usize)>,
    by_language: Vec<(&'static str, usize)>,
    total: usize,
}

fn gather(root: &Path, rules: &Rules) -> Result<Counts, CommandError> {
    let mut files = Vec::new();
    let mut by_language: Vec<(&'static str, usize)> = Vec::new();
    for file in tracked(root, rules, &[])? {
        let Some(lang) = language_of(&file) else {
            continue;
        };
        let lines = match measure(root, rules, &file)? {
            Some(measured) => measured.analysis.lines,
            None => 0,
        };
        if lines > 0 {
            files.push((file.clone(), lines));
        }
        match by_language
            .iter_mut()
            .find(|(name, _)| *name == lang.name())
        {
            Some(entry) => entry.1 += lines,
            None => by_language.push((lang.name(), lines)),
        }
    }
    let total = files.iter().map(|(_, n)| *n).sum();
    Ok(Counts {
        files,
        by_language,
        total,
    })
}

fn count(root: &Path, rules: &Rules) -> Result<Report, CommandError> {
    let counts = gather(root, rules)?;
    let mut report = Report::default();
    let mut languages = counts.by_language;
    languages.sort_by_key(|a| std::cmp::Reverse(a.1));
    for (name, n) in languages {
        report.out_line(&format!("{n}\t{name}"));
    }
    report.out_line(&format!(
        "{}\tcomment lines in {} files",
        counts.total,
        counts.files.len()
    ));
    Ok(report)
}

fn check(
    root: &Path,
    rules: &Rules,
    baseline: Option<&Baseline>,
    update: bool,
) -> Result<Report, CommandError> {
    let counts = gather(root, rules)?;
    let mut report = Report::default();
    let first = baseline.is_none();
    let allowed = baseline.map(Baseline::allowed).unwrap_or_default();
    let over: Vec<&(String, usize)> = counts
        .files
        .iter()
        .filter(|(file, n)| *n > allowed.get(file.as_str()).copied().unwrap_or(0))
        .collect();
    if update {
        if !first && !over.is_empty() {
            for (file, n) in &over {
                report.err_line(&format!(
                    "RAISED {file}: {} allowed, {n} found",
                    allowed.get(file.as_str()).copied().unwrap_or(0)
                ));
            }
            report.err_line("the baseline only goes down; delete the new comments first");
            report.code = 1;
            return Ok(report);
        }
        let outside = baseline.and_then(|b| b.outside.as_deref());
        baseline::write(root, counts.total, &counts.files, outside)?;
        report.out_line(&format!(
            "baseline written: {} comment lines in {} files",
            counts.total,
            counts.files.len()
        ));
        return Ok(report);
    }
    if first {
        report.err_line("no ci/comment-baseline.json; run check --update once");
        report.code = 1;
        return Ok(report);
    }
    for (file, n) in &over {
        report.err_line(&format!(
            "COMMENT {file}: {} allowed, {n} found",
            allowed.get(file.as_str()).copied().unwrap_or(0)
        ));
    }
    let allowed_total = baseline.map(Baseline::sum).unwrap_or(0);
    report.out_line(&format!(
        "{} comment lines; the baseline allows {allowed_total}",
        counts.total
    ));
    if !over.is_empty() {
        report.err_line(&format!(
            "{} file(s) gained comments. Code carries no comments: put a decision in an ADR and a shortcut in an issue.",
            over.len()
        ));
        report.code = 1;
    }
    Ok(report)
}
