import json
import os
import sys
import time

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import signer
import store

RULES = [
    "Smallest diff that solves it; delete before adding; no drive-by edits, new dependencies or abstraction layers the task does not need (the stop gate lists them).",
    "Evidence before 'done': `lg-verify --status` shows what is proven for this tree and what is not; the stop gate reads the same record.",
    "Report every check as pass / fail / blocked / not-run. Never present an unrun check as passing.",
    "Ask the user only about choices that cannot be undone or that conflict; otherwise decide, and write the assumption down (plan file or final message).",
    "A blocked or 'ask' command means: ask the user. Never route around it with a script, alias, encoding or another tool.",
    "Bulk reading and searching goes to a cheap subagent where the tool has one; keep this thread for decisions.",
    "Pre-digested tools beat raw output: lg-ctx, lg-hunks, lg-risk, lg-ci, lg-files. Big outputs are auto-squeezed.",
    "Ground material claims in live source, records or version-pinned docs; fetch a missing fact, never guess.",
    "Test a decisive assumption once; settle a contradiction before using either side.",
    "Before replying, reread the request; finish what is in scope; name what is undone.",
]
KEYS = ("SCALEDOWN_API_KEY", "SUBQ_API_KEY", "TYPESAFE_API_KEY", "OPENROUTER_API_KEY")


def export_plugin_keys(cfg):
    env_file = os.environ.get("CLAUDE_ENV_FILE")
    backend, _model = lg._resolve_backend(cfg)
    if not env_file or not backend:
        return
    lines = []
    for k in KEYS + ("DECIDE_BACKEND",):
        v = os.environ.get("CLAUDE_PLUGIN_OPTION_" + k)
        name = "LEGION_DECIDE_BACKEND" if k == "DECIDE_BACKEND" else k
        if v and not os.environ.get(name):
            lines.append("export %s='%s'\n" % (name, v.replace("'", "'\\''")))
    if lines:
        try:
            with open(env_file, "a") as f:
                f.writelines(lines)
        except OSError:
            pass


def hook_error_count(proj, hours=24):
    st = store.try_user()
    if st is None:
        return 0
    try:
        return int(st.scalar("SELECT COUNT(*) FROM hook_errors WHERE repo = ? AND ts >= ?", (store.hook_error_repo(proj), int(time.time()) - hours * 3600), 0))
    except Exception:
        return 0
    finally:
        st.close()


def hooks_path_problem(proj):
    common = store.git_common_dir(proj)
    if not common:
        return None
    ours = os.path.join(common, "legion", "hooks")
    if not os.path.exists(os.path.join(ours, "chain.json")):
        return None
    current = lg._git("config", "--get", "core.hooksPath", cwd=proj).strip()
    base = current if os.path.isabs(current) else os.path.join(proj, current) if current else ""
    if base and os.path.normcase(os.path.normpath(base)) == os.path.normcase(os.path.normpath(ours)):
        return None
    return "!! core.hooksPath no longer points at Legion's git hooks (now: %s), so commit and push checks are off. `lg-install git --repair` restores them." % (current or "unset")


def guards_line(proj):
    st = store.existing_repo(proj)
    if st is None:
        return None
    try:
        rows = dict((r["key"], r["value"]) for r in st.rows("SELECT key, value FROM guards"))
    except Exception:
        return None
    finally:
        st.close()
    if not (rows.get("freeze") or rows.get("plan") or rows.get("careful") or rows.get("lane")):
        return None
    out = "guards: freeze=%s careful=%s active-plan=%s" % (rows.get("freeze") or "off", "on" if rows.get("careful") else "off", rows.get("plan") or "none")
    if rows.get("lane"):
        out += " lane=%s" % rows["lane"]
    return out


def latest_files(proj):
    out = []
    for sub, label in (("handoff", "handoff"), ("plans", "plan")):
        d = os.path.join(proj, ".legion", sub)
        if not os.path.isdir(d):
            continue
        files = sorted((f for f in os.listdir(d) if f.endswith(".md")), key=lambda f: os.path.getmtime(os.path.join(d, f)))
        if files:
            out.append("latest %s: .legion/%s/%s%s" % (label, sub, files[-1], " (read it first if continuing)" if label == "handoff" else ""))
    return out


def repo_lines(event, cfg, proj):
    branch = lg._current_branch(proj)
    base = lg._base_branch(proj)
    counts = (lg._git("rev-list", "--left-right", "--count", "%s...HEAD" % base, cwd=proj).split() + ["?", "?"])
    dirty = len(lg._git("status", "--porcelain", cwd=proj).splitlines())
    task = lg.active_task(proj)
    state = (task or {}).get("state") or "none"
    depth = max(int((task or {}).get("depth") or 0), checks.worktree_depth(proj, cfg)) if task or dirty else 0
    required = checks.required_rungs(cfg, depth, proj=proj)
    view = checks.evidence_view(proj, cfg)
    status = checks.status_text(view, required)
    lines = ["[legion] %s @ %s (vs %s: +%s -%s) dirty=%d lifecycle=%s evidence=%s" % (os.path.basename(proj), branch, base, counts[1], counts[0], dirty, state, status)]
    if task and state in ("failed", "halted", "blocked", "implemented") and dirty:
        lines.append("!! task %s is %s (%s). Resolve that before new work, or tell the user. `lg-verify --status`." % (task["id"], state.upper(), status))
    if task:
        lines.append("active task %s: %s (%d acceptance criteria; `lg-task show`)" % (task["id"], task["title"], len(task.get("criteria") or [])))
    errs = hook_error_count(proj)
    if errs:
        lines.append("!! %d Legion hook error(s) in the last 24h (hooks fail open, so those checks did not run). `lg-doctor` lists them." % errs)
    problem = hooks_path_problem(proj)
    if problem:
        lines.append(problem)
    guards = guards_line(proj)
    if guards:
        lines.append(guards)
    lines.extend(latest_files(proj))
    if event.get("source") == "compact":
        lines.append("context was just compacted: re-read the plan and the latest handoff before continuing.")
    return lines


def handle(event, cfg):
    proj = event["proj"]
    if event.get("harness") == "claude":
        export_plugin_keys(cfg)
    lines = []
    if lg._is_git(proj):
        lines.extend(repo_lines(event, cfg, proj))
        user = store.try_user()
        repo = store.existing_repo(proj)
        try:
            store.apply_retention(repo, user)
        finally:
            for s in (repo, user):
                if s is not None:
                    s.close()
    else:
        lines.append("[legion] %s (not a git repo: the stop gate and diff checks are off)" % os.path.basename(proj))
    if event.get("harness") != "claude":
        bin_dir = os.path.join(os.path.dirname(lg._PLUGIN_ROOT), "bin")
        lines.append("legion tools: %s (if `lg-verify` is not found, call it by that path, or have the user run `lg-install path` once)" % bin_dir.replace("\\", "/"))
    backend, model = lg._resolve_backend(cfg)
    lines.append("decision model: %s" % (("%s/%s" % (backend, model)) if backend else "off (rules only)"))
    if event.get("harness") in ("codex", "agy"):
        lines.append("approvals: commands that need the user's OK are blocked; the user runs `lg-guard approve <key>` in their own terminal, then you retry.")
    out = {"context": "\n".join(lines + ["rules: " + " ".join("(%d) %s" % (i + 1, r) for i, r in enumerate(RULES))])}
    if lg.signer_mode(cfg) == "unsigned":
        out["context"] += "\n" + signer.UNSIGNED_NOTICE
        out["user_message"] = ""
    return out
