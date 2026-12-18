import os
import re
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "lib"))

import checks
import lg
import store

PREFIX = "[legion rule] "

CATASTROPHIC = [
    (r"\brm\s+(-\w*\s+)*-\w*[rR]\w*\s+(-\w+\s+)*(--no-preserve-root\s+)?(/|/\*|~|~/|\$HOME|\$\{HOME\}|/(etc|usr|var|bin|boot|lib|opt|home|Users))(\s|$|/\s|/\*)",
     "Recursive delete of the filesystem root, home or a system directory."),
    (r"\bmkfs(\.\w+)?\b|\bdd\s+[^|;]*\bof=/dev/(sd|nvme|disk|hd)", "Writes to a raw disk device."),
    (r":\(\)\s*\{\s*:\|:&\s*\};:", "Fork bomb."),
    (r"\bchmod\s+(-\w+\s+)*-R\s+0?777\s+/(\s|$)", "Makes the whole filesystem world-writable."),
    (r">\s*/dev/(sd|nvme|disk)\w*", "Overwrites a disk device."),
    (r"\b(Format-Volume|Clear-Disk|diskpart)\b|(^|[;&|]\s*)format\s+[A-Za-z]:", "Formats or wipes a disk."),
    (r"(?i)\b(Remove-Item|ri|rm|del|erase)\b[^;&|\n]*-Recurse[^;&|\n]*\s['\"]?([A-Za-z]:[\\/]?|[\\/]|~[\\/]?|\$HOME|\$env:(USERPROFILE|SystemRoot|windir))['\"]?(\s|$)",
     "Recursive delete of a drive root, the home directory or a system directory."),
    (r"(?i)\b(rd|rmdir)\s+/s\b[^;&|\n]*\s['\"]?[A-Za-z]:[\\/]?['\"]?(\s|$)", "Recursive delete of a drive root."),
]
HOOK_BYPASS_TEXT = re.compile(r"(?i)\bHUSKY\s*=\s*0\b|\bcore\.hooksPath\b")
HIDDEN = [
    (r"\b(curl|wget|iwr|irm|Invoke-WebRequest|Invoke-RestMethod)\b[^|;\n]*\|\s*(sudo\s+)?((ba|z|da|k)?sh|python3?|node|perl|ruby|iex|Invoke-Expression|pwsh|powershell)\b",
     "Pipes a remote script into an interpreter."),
    (r"\bbase64\s+(-d|--decode|-D)\b[^;&]*\|\s*(sudo\s+)?(ba|z|da)?sh\b|\|\s*(ba|z)?sh\s+-c\s+\"?\$\(", "Runs a decoded command, which hides what runs."),
    (r"\beval\s+[\"']?\$\(.*(base64|xxd|openssl)", "Evaluates decoded text."),
    (r"\bxxd\s+-r[^|;]*\|\s*(sudo\s+)?(ba|z)?sh\b", "Runs a decoded command, which hides what runs."),
    (r"(?i)\b(iex|Invoke-Expression)\b[^;&\n]*(DownloadString|FromBase64String|Invoke-WebRequest|iwr|irm)", "Evaluates downloaded or decoded text."),
    (r"\b(python3?|node|deno|bun|ruby|perl|php)\b[^|;&]*\s(-c|-e|--eval|-r)\s.*(rmtree|os\.remove|os\.unlink|\.unlink\(|unlinkSync|rmSync|rmdirSync|\bfs\.rm\b|rm_rf|FileUtils\.rm|File\.delete|shutil\.move|os\.rename|truncate|DROP\s+TABLE)",
     "Deletes or moves files through an interpreter one-liner."),
]
SYMLINK_TEXT = re.compile(r"(?i)\bmklink\b|-ItemType\s+['\"]?(SymbolicLink|Junction|HardLink)|\bos\.symlink\b|\bsymlinkSync\b|\bln\s+(-\w*s\w*|--symbolic)\b")
POLICY_RX = re.compile(r"(?i)(^|[/\s'\"=~])\.legion[. ]*(/(state|config\.json|tasks)\b|/?$)|\.git/legion\b|(^|/)legion/(state|user)\.db")
READ_EXES = frozenset([
    "cat", "less", "more", "head", "tail", "ls", "stat", "wc", "jq", "grep", "egrep", "fgrep", "rg", "file", "diff", "cmp",
    "sha256sum", "shasum", "md5sum", "md5", "test", "[", "echo", "printf", "pwd", "which", "type", "awk", "sort", "cut", "tr",
    "uniq", "column", "bat", "dir", "get-content", "gc", "select-string", "get-childitem", "gci", "get-item", "gi", "test-path",
    "get-filehash", "findstr", "where", "realpath", "readlink", "basename", "dirname", "true", "false", "cd", "set-location",
])
GIT_READ = frozenset(["add", "commit", "status", "diff", "log", "show", "ls-files", "blame", "grep", "check-ignore", "cat-file", "rev-parse", "rev-list", "show-ref", "branch", "remote", "fetch", "tag", "describe", "config", "ls-tree", "reflog"])
CMDLETS = frozenset(["set-content", "sc", "add-content", "ac", "out-file", "tee-object", "new-item", "ni", "copy-item", "cpi", "move-item", "mi", "rename-item", "ren", "remove-item", "ri", "clear-content"])
ALL_ARGS = frozenset(["tee", "touch", "truncate", "rm", "rmdir", "unlink", "shred", "chmod", "chown", "del", "erase", "rd", "mkdir", "mv", "move"]) | CMDLETS
LAST_ARG = frozenset(["cp", "install", "ln", "rsync", "copy", "xcopy", "robocopy", "scp"])
INTERPRETERS = frozenset(["python", "python3", "py", "node", "deno", "bun", "ruby", "perl", "php", "sh", "bash", "zsh"])
SAFE_RM = frozenset([
    "node_modules", "dist", "build", "out", ".cache", "cache", "target", "__pycache__", "coverage", ".next", ".nuxt", ".turbo",
    ".parcel-cache", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".tox", ".venv", "venv", "tmp", ".tmp", ".gradle", ".dart_tool",
    ".svelte-kit", "storybook-static", ".expo", "logs",
])
RM_EXES = frozenset(["rm", "rmdir", "rd", "del", "erase", "remove-item", "ri"])
NOTES = [
    (r"\b(npm|pnpm|yarn)\s+publish\b|\bcargo\s+publish\b|\btwine\s+upload\b|\bgem\s+push\b|\bgh\s+release\s+create\b", "publishes a release or package, which cannot be undone"),
    (r"\bterraform\s+(apply|destroy)\b|\bpulumi\s+(up|destroy)\b|\bkubectl\s+(delete|drain|apply)\b|\bhelm\s+(uninstall|delete|upgrade)\b", "changes live infrastructure"),
    (r"\b(DROP\s+(TABLE|DATABASE|SCHEMA)|TRUNCATE\s+TABLE|DELETE\s+FROM\s+\w+\s*;?\s*(\"|'|$))", "runs destructive SQL"),
    (r"\bdocker\s+(system|volume)\s+prune\b.*-a|\bdocker\s+volume\s+rm\b", "deletes docker volumes or images"),
    (r"\baws\s+s3\s+(rm|rb)\b.*--recursive|\baws\s+s3\s+sync\b.*--delete|\baws\s+s3\s+rm\b", "deletes cloud storage objects"),
    (r"(^|[;&|]\s*)sudo\b", "runs with root privileges"),
]
DELIVERY = re.compile(
    r"^gh\s+(pr\s+(merge|ready)|release\s+create)\b|^(npm|pnpm|yarn|bun)\s+publish\b|^cargo\s+publish\b|^twine\s+upload\b|^gem\s+push\b|^poetry\s+publish\b")


def _out(decision, reason, code, context=""):
    out = {"decision": decision, "reason": PREFIX + reason if reason else "", "context": context, "code": code}
    return out


def _git_parts(entry):
    if entry["exe"] != "git":
        return None
    argv = entry["argv"]
    configs = []
    i = 0
    while i < len(argv) and argv[i].startswith("-"):
        flag = argv[i]
        if flag in ("-C", "--git-dir", "--work-tree", "--namespace", "--exec-path"):
            i += 2
            continue
        if flag == "-c" and i + 1 < len(argv):
            configs.append(argv[i + 1])
            i += 2
            continue
        i += 1
    if i >= len(argv):
        return ("", [], configs)
    return (argv[i], argv[i + 1:], configs)


def _lg_tool(entry):
    exe = entry["exe"]
    if exe.startswith("lg-"):
        return exe, entry["argv"]
    if exe in INTERPRETERS or exe == "py":
        for i, word in enumerate(entry["argv"]):
            if word.startswith("-"):
                continue
            base = os.path.basename(word.replace("\\", "/"))
            base = re.sub(r"\.(py|cmd|exe)$", "", base)
            if base.startswith("lg-"):
                return base, entry["argv"][i + 1:]
            break
    return None, None


def _loosen(entries):
    for e in entries:
        tool, args = _lg_tool(e)
        if not tool:
            continue
        words = [a.lower() for a in args]
        sub = next((w for w in words if not w.startswith("-")), "")
        if tool == "lg-guard":
            if sub == "config" and words[words.index("config") + 1:][:1] == ["show"]:
                continue
            if sub in ("unfreeze", "approve", "config", "signer", "reset-failures"):
                return "lg-guard " + sub
            if sub in ("careful", "plan") and "off" in words:
                return "lg-guard %s off" % sub
        elif tool == "lg-task":
            if sub in ("amend", "confirm", "off"):
                return "lg-task " + sub
            if sub == "close" and "--force" in words:
                return "lg-task close --force"
            if sub == "new" and "--replace" in words:
                return "lg-task new --replace"
        elif tool == "lg-install":
            if sub in ("rollback", "uninstall") or "--rollback" in words or "--uninstall" in words:
                return "lg-install " + (sub or "rollback")
    return None


def _write_targets(entry):
    exe = entry["exe"]
    argv = entry["argv"]
    plain = [a for a in argv if not a.startswith("-")]
    out = list(entry["redirs"])
    if exe in ALL_ARGS:
        out.extend(plain)
    elif exe in LAST_ARG and plain:
        out.append(plain[-1])
    elif exe == "sed" and any(a == "-i" or a.startswith("-i") or a == "--in-place" for a in argv):
        out.extend(plain)
    elif exe == "dd":
        out.extend(a[3:] for a in argv if a.startswith("of="))
    elif exe == "git" and _git_parts(entry) and _git_parts(entry)[0] in ("checkout", "restore", "mv", "rm", "apply"):
        out.extend(_git_parts(entry)[1])
    return out


def _entry_writes(entry):
    if entry["redirs"]:
        return True
    exe = entry["exe"]
    if exe.startswith("lg-"):
        return False
    if exe == "git":
        parts = _git_parts(entry)
        if parts and parts[0] in GIT_READ:
            return False
        return True
    if exe == "sed":
        return any(a == "-i" or a.startswith("-i") or a == "--in-place" for a in entry["argv"])
    if exe == "find":
        return any(a in ("-delete", "-exec", "-fprint", "-fprintf", "-ok") for a in entry["argv"])
    return exe not in READ_EXES


def _policy_hit(token, proj, cfg):
    t = token.replace("\\", "/")
    if "legion" not in t.lower():
        return False
    if POLICY_RX.search(t):
        return True
    state, _rel = checks.path_state(t, proj, cfg)
    return state in ("policy", "escape")


def _protected_write(entries, proj, cfg):
    for e in entries:
        tokens = list(e["words"][1:]) + list(e["redirs"])
        if _entry_writes(e):
            tokens.extend(t for t in re.split(r"[\s'\"`,;|&()]+", e.get("text") or "") if "\\" in t)
        if _entry_writes(e) and any(_policy_hit(t, proj, cfg) for t in tokens):
            return e, None
        for t in _write_targets(e):
            if not t or t.startswith("-"):
                continue
            state, rel = checks.path_state(t.replace("\\", "/"), proj, cfg)
            if state in ("policy", "protected", "escape", "frozen"):
                return e, (rel if state == "frozen" else None)
    return None


def _hook_bypass(entries, text):
    if HOOK_BYPASS_TEXT.search(text):
        m = re.search(r"(?i)\bHUSKY\s*=\s*0\b|\bcore\.hooksPath\b", text)
        if m and (m.group(0).upper().startswith("HUSKY") or re.search(r"(?i)\bgit\b[^;&|\n]*\b(config|-c)\b", text)):
            return "Hook bypass."
    for e in entries:
        parts = _git_parts(e)
        if not parts:
            continue
        sub, args, configs = parts
        if any(re.match(r"(?i)core\.hookspath\s*=", c) for c in configs):
            return "Changes the hooks path for one command."
        if sub == "config" and any(a.lower() == "core.hookspath" for a in args):
            return "Changes the hooks path."
        if sub in ("commit", "push", "merge", "am", "rebase", "cherry-pick"):
            if "--no-verify" in args:
                return "Skips the git hooks."
            if sub == "commit":
                skip = False
                for a in args:
                    if skip:
                        skip = False
                        continue
                    if a in ("-m", "-F", "-C", "-c", "-t", "--message", "--file", "--author", "--date", "--reuse-message", "--reedit-message"):
                        skip = True
                        continue
                    if re.match(r"^-[a-zA-Z]*n[a-zA-Z]*$", a):
                        return "Skips the git hooks."
    return None


def _hidden(text, entries):
    for rx, why in HIDDEN:
        if re.search(rx, text, re.I | re.S):
            return why
    if checks.undecodable_encoded(text):
        return "An encoded command that cannot be decoded hides what runs."
    return None


def _symlink(entries, text):
    for e in entries:
        if e["exe"] == "ln" and any(a == "--symbolic" or re.match(r"^-[a-zA-Z]*s[a-zA-Z]*$", a) for a in e["argv"]):
            return True
        if e["exe"] == "mklink":
            return True
    return bool(SYMLINK_TEXT.search(text))


def _rules(cfg, owner):
    for rule in (cfg.get("gate") or {}).get("rules") or []:
        if not isinstance(rule, dict):
            continue
        if rule.get("owner") == "build" and owner == "build-control-policy":
            continue
        yield rule


def _protected_branch_push(target, branch, protected):
    if not target["force"]:
        return False
    names = []
    for spec in target["refspecs"]:
        names.append(spec.lstrip("+").split(":")[-1])
    if not names:
        names = [branch]
    return any(n in protected for n in names)


def _is_recursive(entry):
    argv = [a.lower() for a in entry["argv"]]
    exe = entry["exe"]
    if exe == "rm":
        return any(re.match(r"^-[a-z]*r[a-z]*$", a) or a == "--recursive" for a in argv)
    if exe in ("rd", "rmdir", "del", "erase"):
        return "/s" in argv
    if exe in ("remove-item", "ri"):
        return any(a in ("-recurse", "-r") for a in argv)
    return False


def _safe_target(t):
    t2 = t.replace("\\", "/").rstrip("/")
    base = os.path.basename(t2)
    return base in SAFE_RM or t2.startswith(("/tmp/", "$TMPDIR", "${TMPDIR")) or "/tmp/" in t2 or base.endswith((".log", ".tmp", ".pyc")) or base.startswith("tmp")


def _destroys(entries, proj, text):
    tracked = untracked = None

    def status():
        nonlocal tracked, untracked
        if tracked is None:
            tracked, untracked = checks.tree_status(proj)
        return tracked, untracked

    for e in entries:
        parts = _git_parts(e)
        if parts:
            sub, args, _configs = parts
            plain = [a for a in args if not a.startswith("-")]
            flags = [a for a in args if a.startswith("-")]
            if sub == "reset" and "--hard" in flags:
                if status()[0]:
                    return "Discards uncommitted changes to tracked files."
            elif sub == "clean" and any(re.match(r"^-[a-zA-Z]*f", f) or f == "--force" for f in flags):
                if any(f in ("-n", "--dry-run") or re.match(r"^-[a-zA-Z]*n", f) for f in flags):
                    continue
                if status()[1]:
                    return "Deletes untracked files that are not committed."
            elif sub in ("checkout", "restore"):
                paths = plain
                if sub == "checkout" and "--" in args:
                    paths = args[args.index("--") + 1:]
                elif sub == "checkout" and not any(p in (".", ":/") or "/" in p or os.path.exists(os.path.join(proj, p)) for p in plain):
                    paths = []
                if not paths and not (sub == "restore" and plain == []):
                    continue
                dirty = status()[0]
                if any(p in (".", ":/") for p in paths) and dirty:
                    return "Overwrites uncommitted changes."
                for p in paths:
                    rel = p.replace("\\", "/").lstrip("./") if p not in (".",) else ""
                    if any(checks.under(d, rel) for d in dirty):
                        return "Overwrites uncommitted changes to %s." % p
            continue
        if e["exe"] in RM_EXES and _is_recursive(e):
            targets = [a for a in e["argv"] if not a.startswith("-") and not (e["exe"] != "rm" and re.match(r"^/[A-Za-z]$", a))]
            for t in targets:
                if not t or _safe_target(t):
                    continue
                state, rel = checks.path_state(t.replace("\\", "/"), proj, {})
                if rel is None:
                    continue
                tr, un = status()
                if any(checks.under(d, rel) for d in tr + un):
                    return "Recursively deletes %s, which holds uncommitted work." % t
            continue
        if e["exe"] == "find" and any(a == "-delete" for a in e["argv"]):
            tr, un = status()
            if tr or un:
                return "Bulk delete in a tree that has uncommitted work."
        if re.search(r"\bxargs\b[^|;&]*\brm\b", text):
            tr, un = status()
            if tr or un:
                return "Bulk delete in a tree that has uncommitted work."
    return None


def _branch_delete(entries, proj):
    for e in entries:
        parts = _git_parts(e)
        if not parts or parts[0] != "branch":
            continue
        args = parts[1]
        force = any(re.match(r"^-[a-zA-Z]*D", a) for a in args) or ("--delete" in args and "--force" in args) or ("-d" in args and "--force" in args)
        if not force:
            continue
        for name in [a for a in args if not a.startswith("-")]:
            if checks.branch_unpushed(proj, name):
                return name
    return None


def _history_rewrite(entries, proj, branch):
    seen_rewrite = False
    for e in entries:
        parts = _git_parts(e)
        if not parts:
            continue
        sub, args, _c = parts
        if sub in ("filter-branch", "filter-repo"):
            return "Rewrites history."
        if sub == "rebase" or (sub == "commit" and "--amend" in args):
            seen_rewrite = True
        if sub == "push":
            target = checks.push_target(e, proj)
            if target["delete"] and not target["tags"]:
                return "Deletes a branch on the remote."
            if seen_rewrite:
                return "Pushes a rebased or amended branch."
    return None


def _note_context(text):
    notes = [why for rx, why in NOTES if re.search(rx, text, re.I)]
    if not notes:
        return ""
    return "legion: this command %s; the harness's own permission decides." % " and ".join(notes[:2])


def _log(event, proj, decision, reason, code):
    try:
        store.append_event(proj, "gate", {"decision": decision, "code": code, "cmd": ((event.get("tool") or {}).get("command") or "")[:200]},
                           session=event.get("session"), harness=event.get("harness"))
    except Exception:
        pass


def _deny(event, proj, reason, code, why=""):
    _log(event, proj, "deny", reason, code)
    return _out("deny", reason + (" " + why if why else ""), code)


def handle(event, cfg):
    tool = event.get("tool") or {}
    if tool.get("kind") != "shell":
        return None
    cmd = (tool.get("command") or "").strip()
    if not cmd:
        return None
    gate = cfg.get("gate") or {}
    if gate.get("enabled") is False:
        return None
    proj = event.get("proj") or lg.project_root(event.get("cwd"))
    text = cmd.replace("\r", "")
    entries = checks.parse_shell(text)

    for rx, why in CATASTROPHIC:
        if re.search(rx, text, re.I):
            return _deny(event, proj, why + " Blocked by policy; ask the owner to run it themselves if it is truly intended.", "destructive")

    why = _hook_bypass(entries, text)
    if why:
        return _deny(event, proj, why + " Fix the hook failure instead of bypassing the hook.", "hook_bypass")

    why = _hidden(text, entries)
    if why:
        return _deny(event, proj, why + " Do not hide the command in an encoding, a pipe or a one-liner; write the plain command.", "hidden_exec")

    if _symlink(entries, text):
        return _deny(event, proj, "Symbolic links, junctions and hard links are not allowed in this workspace.", "symlink")

    loosening = _loosen(entries)
    if loosening:
        return _deny(event, proj, "`%s` loosens a guard or approves a blocked call. Only the owner does that: from their own terminal, or through the enrolled signer (rule changes)." % loosening, "loosen")

    hit = _protected_write(entries, proj, cfg)
    if hit and hit[1]:
        return _deny(event, proj, checks.frozen_reason(hit[1], proj), "frozen_path")
    if hit:
        return _deny(event, proj, "This command writes Legion's own state, policy or a protected file. Only Legion's tools write the state; ask the owner to change policy.", "protected")

    owner = checks.raw_owner(cfg)
    for rule in _rules(cfg, owner):
        try:
            matched = re.search(rule.get("match") or "(?!)", text)
        except re.error:
            continue
        if matched:
            decision = "deny" if rule.get("decision") == "deny" else "ask"
            reason = rule.get("reason") or "Matches the repository rule `%s`." % rule.get("match")
            _log(event, proj, decision, reason, "gate_rule")
            return _out(decision, reason, "gate_rule")

    branch = lg._current_branch(proj)
    protected = gate.get("protected_branches") or []
    for e in entries:
        parts = _git_parts(e)
        if parts and parts[0] == "push":
            target = checks.push_target(e, proj)
            if _protected_branch_push(target, branch, protected):
                return _deny(event, proj, "Force push to a protected branch (%s). Push a feature branch and open a pull request instead." % ", ".join(protected), "protected_branch")
            if target["force"] and not target["delete"]:
                _log(event, proj, "ask", "force push", "rewrites_pushed")
                return _out("ask", "Force push rewrites shared history. Use --force-with-lease on your own branch.", "rewrites_pushed")

    if gate.get("secret_scan_on_commit", True):
        for e in entries:
            parts = _git_parts(e)
            if parts and parts[0] == "commit":
                found = checks.staged_secret(proj, text, entries, event.get("cwd") or "")
                if found:
                    return _deny(event, proj, "This commit would include a likely %s (%s). Remove it, move it to an environment variable or secret store, and ignore the file." % found, "secret_scan")
                break

    for e in entries:
        parts = _git_parts(e)
        if parts and parts[0] == "commit":
            problem = checks.staged_scope_problem(proj, cfg, text)
            if problem:
                return _deny(event, proj, problem["reason"], problem["code"])
            break

    if gate.get("require_verified_delivery", True):
        for e in entries:
            if DELIVERY.search(e["text"]):
                problem = checks.delivery_problem(proj, cfg)
                if problem:
                    return _deny(event, proj, problem["reason"][len(PREFIX):] if problem["reason"].startswith(PREFIX) else problem["reason"], problem["code"])
                break
        for e in entries:
            parts = _git_parts(e)
            if parts and parts[0] == "push":
                problem = checks.push_problem(proj, cfg, e)
                if problem:
                    return _deny(event, proj, problem["reason"][len(PREFIX):] if problem["reason"].startswith(PREFIX) else problem["reason"], problem["code"])

    if owner == "legion":
        problem = checks.go_qa_problem(proj, cfg, entries)
        if problem:
            return _deny(event, proj, problem, "build_admission")

    kind, how = checks.command_kind(text, cfg, entries)
    r0 = ((cfg.get("ladder") or {}).get("R0") or {}).get("cmd")
    class_a = bool(r0 and text.strip() == r0.strip()) or any(checks.CLASS_A.search(e["text"]) for e in entries)
    if kind and not class_a:
        if how == "build" and owner == "legion":
            _log(event, proj, "deny", "build_admission", "build_admission")
            return _out("deny", "A raw build or test command is refused here: it bypasses the build broker, so its result cannot be recorded. Builds go through the repository's broker, not through this shell.", "build_admission")
        if how == "build":
            store.append_event(proj, "raw_build_seen", {"kind": kind}, session=event.get("session"), harness=event.get("harness"))
        root = checks.command_root(proj, cfg, entries) if how == "build" else proj
        work = checks.expensive_work(cfg, entries) if how == "build" else None
        if root and (how != "build" or work) and (cfg.get("budget") or {}).get("dedupe", True) is not False:
            key = checks.key_for(root, cfg, kind, place=None if root == proj else root, work=work)
            blocked = checks.dedupe_blocked(proj, cfg, kind, key, session=event.get("session"))
            if blocked:
                return _deny(event, proj, blocked, "dedupe")

    reason = _history_rewrite(entries, proj, branch)
    if reason:
        _log(event, proj, "ask", reason, "rewrites_pushed")
        return _out("ask", reason + " That rewrites history that others may have pulled.", "rewrites_pushed")

    name = _branch_delete(entries, proj)
    if name:
        _log(event, proj, "ask", "branch delete", "deletes_unpushed_branch")
        return _out("ask", "Branch `%s` has commits that no remote branch contains; deleting it loses them." % name, "deletes_unpushed_branch")

    reason = _destroys(entries, proj, text)
    if reason:
        _log(event, proj, "ask", reason, "destroys_uncommitted")
        return _out("ask", reason, "destroys_uncommitted")

    context = _note_context(text)
    if context:
        return {"context": context}
    return None
