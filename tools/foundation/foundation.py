import hashlib
import json
import os
import re
import subprocess
import sys
import unicodedata
from pathlib import PurePath

GIT_TIMEOUT_SECONDS = 120
NO_WINDOW = getattr(subprocess, "CREATE_NO_WINDOW", 0)
USIZE_MAX = 2**64 - 1

HEADERS = {
    "inventory": ["Platform", "Domain", "Atom", "Definition / boundary", "Source evidence"],
    "stage2": [
        "Scope",
        "Domain",
        "Atom",
        "Repository mechanisms",
        "Best observed",
        "Best combined",
        "Rationale / tradeoffs",
        "Source evidence",
    ],
    "stage3": [
        "Scope",
        "Domain",
        "Atom",
        "Current product",
        "Repository mechanisms",
        "Best observed",
        "Best combined",
        "Rationale / tradeoffs",
        "Source evidence",
    ],
    "final": [
        "Scope",
        "Domain",
        "Atom",
        "Best observed",
        "Recommended implementation",
        "Why / tradeoffs",
        "Source evidence",
        "Confidence",
    ],
    "repo-ledger": [
        "Repository",
        "Behavior ID",
        "Platform",
        "Domain hint",
        "Observable behavior",
        "Boundary clues",
        "Production evidence",
        "Live consumer",
        "State / fallback / safeguards",
    ],
    "canon": ["Scope", "Domain", "Atom ID", "Atom", "Boundary", "Repository provenance"],
    "mechanism-cards": [
        "Scope",
        "Domain",
        "Atom ID",
        "Repository",
        "Platform",
        "Status",
        "Production evidence",
        "Live consumer",
        "Mechanism",
        "State / fallback / safeguards",
        "Criteria assessment",
    ],
    "handoff": [
        "Scope",
        "Domain",
        "Atom ID",
        "Deficit",
        "Scope / promotion",
        "Required state / action",
        "Recommended behavior",
        "Reuse disposition",
        "Acceptance / qualification",
        "Source evidence",
    ],
}

FINAL_HISTORICAL_HEADER = [
    "Scope",
    "Domain",
    "Atom ID",
    "Atom",
    "Current product",
    "Best observed",
    "Recommended implementation",
    "Material gap",
    "Why / tradeoffs",
    "Source evidence",
    "Confidence",
]

TABLE_MODES = ("repo-ledger", "canon", "mechanism-cards", "handoff")

FORBIDDEN_EVIDENCE = (
    ".cache/",
    ".right-release/",
    ".fingerprint/",
    "node_modules/",
    "target/debug/",
    "target/release/",
    "deriveddata/",
    "example-app-recording-lifecycle-review/",
)

BOILERPLATE = (
    "combine observed strengths without assuming parity",
    "combine strongest observed mechanism with explicit state",
    "strongest dedicated source match; recovery/persistence depth remains qualified",
    "state/persistence/fallback: unclear unless separately evidenced",
    "keep boundary explicit, observable, and testable",
)

HISTORICAL_BOILERPLATE = (
    "combine observed strengths without assuming parity",
    "combine strongest observed mechanism with explicit state",
    "strongest dedicated source match",
    "keep boundary explicit, observable, and testable",
)

HISTORICAL_FORBIDDEN_PATH_TOKENS = (
    ".cache/",
    ".right-release/",
    ".fingerprint/",
    "node_modules/",
    "target/debug/",
    "target/release/",
    "deriveddata/",
    "build/",
    "dist/",
)
HISTORICAL_FORBIDDEN_SUFFIXES = (".md", ".markdown", ".rst", ".txt")

STATUS_VALUES = ("OBSERVED", "UNCLEAR", "NOT FOUND", "N/A")
PLACEHOLDER_VALUES = ("not found", "unclear", "n/a", "no proven winner")

STAGE_REPEAT_COLUMNS = (
    "Best observed",
    "Best combined",
    "Recommended implementation",
    "Rationale / tradeoffs",
    "Why / tradeoffs",
)
HISTORICAL_REPEAT_COLUMNS = (
    "Observable behavior",
    "Mechanism",
    "Criteria assessment",
    "Best observed",
    "Recommended implementation",
    "Why / tradeoffs",
)

SEMANTIC_SIGNATURES = {
    "pill motion & relocation": (
        ("drag", "snap", "relocat", "move", "position", "anchor"),
        ("screen", "display", "coordinate", "geometry", "position", "anchor"),
    ),
    "spoken send parser": (
        ("parse", "parser", "phrase", "utterance", "intent", "command"),
        ("send", "submit"),
    ),
    "post-insert submit": (
        ("enter", "return", "submit"),
        ("insert", "delivery"),
        ("confirm", "verif", "evidence", "success"),
    ),
    "target snapshot & revalidation": (
        ("target", "focus"),
        ("revalid", "identity", "same target", "snapshot"),
    ),
    "clipboard transaction": (
        ("clipboard",),
        ("snapshot", "preserve", "save"),
        ("restore",),
    ),
    "background model download": (
        ("download", "transfer"),
        ("model", "artifact"),
        ("background", "resume", "resumable", "checkpoint"),
        ("validat", "checksum", "signature", "atomic"),
    ),
    "watchconnectivity bridge": (
        ("wcsession", "watchconnectivity", "watch session"),
        ("message", "applicationcontext", "userinfo", "file transfer", "payload"),
        ("reachab", "ack", "retry", "queue", "dedup"),
    ),
    "watchconnectivity relay": (
        ("wcsession", "watchconnectivity", "watch session"),
        ("message", "applicationcontext", "userinfo", "file transfer", "payload"),
        ("ack", "retry", "queue", "dedup", "idempot"),
    ),
    "forward queue retry": (
        ("queue",),
        ("retry", "backoff"),
        ("idempot", "dedup", "stable id", "operation id"),
    ),
    "device registration": (
        ("device", "identity"),
        ("register", "pair", "token", "credential"),
    ),
    "ime microphone key": (
        ("ime", "keyboard", "input method"),
        ("microphone", "mic"),
        ("start", "stop", "toggle", "capture"),
    ),
    "action_recognize_speech": (
        ("action_recognize_speech", "recognition intent", "recognizer intent"),
        ("result", "caller", "activity result"),
    ),
    "vad/silence endpointing": (
        ("vad", "voice activity", "speech"),
        ("silence", "endpoint"),
    ),
    "verified update install": (
        ("signature", "signed", "checksum", "hash", "verif"),
        ("artifact", "package", "bundle", "release", "update"),
        ("install", "replace", "activate", "relaunch"),
        ("rollback", "last-good", "prior working", "resume"),
    ),
}

SUMMARY_HEADER = [
    "scope",
    "domain",
    "atom_id",
    "atom",
    "observed_repositories",
    "observed_count",
    "unclear_count",
    "not_found_count",
    "sole_provider",
]
CARDS_FILE = "foundation-mechanism-cards.csv"
SUMMARY_FILE = "foundation-atom-summary.csv"
COVERAGE_FILE = "foundation-coverage-matrix.csv"

STABLE_ID = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:-]*")
EVIDENCE_PAIR = re.compile(r"(?:^|;\s*)([^:;]+):\s*`([^`]+)`")
LEDGER_PROSE = re.compile(
    r"\b(best observed|winner|outperform(?:s|ed|ing)?|better than)\b"
    r"|\b(?:versus|compared (?:to|with))\s+(?:another|other|repository|repo)\b|★"
)
WINNER_PROSE = re.compile(r"\b(best observed|winner|outperform(?:s|ed|ing)?)\b|★")
COMMITTED_PROMOTION = re.compile(r"promotion=(?:promote|yes|committed)")

VALIDATE_USAGE = (
    "usage: lg-foundation validate-atom-report <report> --mode "
    "<inventory|stage2|stage3|final|repo-ledger|canon|mechanism-cards|handoff> "
    "[--expected-rows N] [--max-repeat N] [--manifest <path>] [--require-revisions] "
    "[--repository <name>] [--canon <canon.md>] [--ledgers <ledger.md> ...] "
    "[--write-receipt <path>]"
)
EXPORT_USAGE = (
    "usage: lg-foundation export-analytics --canon <canon.md> "
    "--cards <card.md> [<card.md> ...] --out-dir <dir>"
)
USAGE = VALIDATE_USAGE + "\n" + EXPORT_USAGE


class ReportError(Exception):
    pass


class ReadError(ReportError):
    pass


class TableError(ReportError):
    pass


class ManifestError(ReportError):
    pass


class SnapshotError(ReportError):
    pass


class Manifest:
    def __init__(self, product, repo_roots, scope_repos, repo_targets, repo_revisions):
        self.product = product
        self.repo_roots = repo_roots
        self.scope_repos = scope_repos
        self.repo_targets = repo_targets
        self.repo_revisions = repo_revisions
        self.product_root_declared = False


class Options:
    def __init__(
        self,
        expected_rows=None,
        max_repeat=8,
        manifest=None,
        repository=None,
        canon=None,
        ledgers=None,
        require_revisions=False,
    ):
        self.expected_rows = expected_rows
        self.max_repeat = max_repeat
        self.manifest = manifest
        self.repository = repository
        self.canon = canon
        self.ledgers = ledgers
        self.require_revisions = require_revisions


class Binding:
    def __init__(self):
        self.errors = []
        self.revision_bound = False
        self.declared = {}
        self.observed = {}


def io_message(exc):
    if isinstance(exc, UnicodeDecodeError):
        return "stream did not contain valid UTF-8"
    if isinstance(exc, OSError) and exc.errno is not None:
        code = getattr(exc, "winerror", None) or exc.errno
        return f"{exc.strerror} (os error {code})"
    return str(exc)


def read_bytes(path):
    try:
        with open(path, "rb") as handle:
            return handle.read()
    except OSError as exc:
        raise ReadError(io_message(exc)) from None


def read_text(path):
    data = read_bytes(path)
    try:
        return data.decode("utf-8")
    except UnicodeDecodeError as exc:
        raise ReadError(io_message(exc)) from None


def sha256_file(path):
    return hashlib.sha256(read_bytes(path)).hexdigest()


def debug_str(value):
    out = ['"']
    for ch in value:
        if ch == "\t":
            out.append("\\t")
        elif ch == "\r":
            out.append("\\r")
        elif ch == "\n":
            out.append("\\n")
        elif ch == "\\":
            out.append("\\\\")
        elif ch == '"':
            out.append('\\"')
        elif ch == "\0":
            out.append("\\0")
        elif unicodedata.category(ch) in ("Mn", "Me") or not ch.isprintable():
            out.append("\\u{%x}" % ord(ch))
        else:
            out.append(ch)
    out.append('"')
    return "".join(out)


def py_tuple(items):
    return "(" + ", ".join(f"'{item}'" for item in items) + ")"


def split_lines(text):
    parts = text.split("\n")
    last = len(parts) - 1
    lines = [part[:-1] if index < last and part.endswith("\r") else part for index, part in enumerate(parts)]
    if lines and lines[-1] == "":
        lines.pop()
    return lines


def split_cells(raw):
    return [cell.strip() for cell in raw.strip().strip("|").split("|")]


def parse_table(text, header):
    rows = []
    in_table = False
    for number, raw in enumerate(split_lines(text), 1):
        if not raw.startswith("|"):
            continue
        cells = split_cells(raw)
        if cells == header:
            in_table = True
            continue
        if in_table and all(cell and set(cell) <= {"-", ":"} for cell in cells):
            continue
        if in_table:
            if len(cells) != len(header):
                raise TableError(f"line {number}: expected {len(header)} cells, got {len(cells)}")
            rows.append((number, cells))
    if not in_table:
        raise TableError("missing table header: " + " | ".join(header))
    return rows


def has_table_header(text, header):
    for raw in split_lines(text):
        if raw.startswith("|") and split_cells(raw) == header:
            return True
    return False


def effective_header(report_text, mode):
    if mode == "final" and has_table_header(report_text, FINAL_HISTORICAL_HEADER):
        return FINAL_HISTORICAL_HEADER
    return HEADERS.get(mode)


def read_table_file(path, header):
    return parse_table(read_text(path), header)


def resolve_path(path):
    return os.path.realpath(path)


def path_within(candidate, root):
    candidate_path = PurePath(candidate)
    root_path = PurePath(root)
    return candidate_path == root_path or root_path in candidate_path.parents


def join_root(root, relative):
    base = root.replace("\\", "/") if os.name == "nt" else root
    return base.rstrip("/") + "/" + relative


def run_git(root, args):
    env = {k: v for k, v in os.environ.items() if k not in ("GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE")}
    try:
        return subprocess.run(
            ["git", "--no-optional-locks", "-C", root] + args,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            timeout=GIT_TIMEOUT_SECONDS,
            env=env,
            creationflags=NO_WINDOW,
        )
    except subprocess.TimeoutExpired:
        raise SnapshotError(f"git {args[0]} timed out") from None
    except OSError as exc:
        raise SnapshotError(io_message(exc)) from None
    except subprocess.SubprocessError as exc:
        raise SnapshotError(str(exc)) from None


def valid_commit_id(commit):
    return len(commit) in (40, 64) and all(ch in "0123456789abcdef" for ch in commit)


def revision_snapshot(root):
    head = run_git(root, ["rev-parse", "HEAD"])
    if head.returncode != 0:
        raise SnapshotError("git rev-parse HEAD failed")
    commit = head.stdout.decode("utf-8", "replace").strip()
    if not valid_commit_id(commit.lower()):
        raise SnapshotError("git returned an invalid full commit ID")
    try:
        root_path = os.path.realpath(root, strict=True)
    except OSError as exc:
        raise SnapshotError(io_message(exc)) from None
    top = run_git(root, ["rev-parse", "--show-toplevel"])
    if top.returncode != 0:
        raise SnapshotError("git rev-parse --show-toplevel failed")
    top_text = top.stdout.decode("utf-8", "replace").strip()
    try:
        top_path = os.path.realpath(top_text, strict=True)
    except OSError as exc:
        raise SnapshotError(io_message(exc)) from None
    if os.path.normcase(root_path) != os.path.normcase(top_path):
        raise SnapshotError("declared source root is not the repository root")
    status = run_git(root, ["status", "--porcelain", "--untracked-files=all"])
    if status.returncode != 0:
        raise SnapshotError("git status --porcelain failed")
    return commit, len(status.stdout) == 0


def parse_revision_map(value):
    if not isinstance(value, dict):
        raise ManifestError("REVISION_UNPROVEN: repo_revisions must be an object")
    parsed = {}
    for repo in sorted(value):
        revision = value[repo]
        if not isinstance(revision, str) or not revision.strip():
            raise ManifestError(f"REVISION_UNPROVEN: repo_revisions.{repo} must be a non-empty commit ID string")
        parsed[repo] = revision
    return parsed


def platforms_nonempty(manifest, repo, scope):
    platforms = manifest.repo_targets.get(repo, {}).get(scope)
    return bool(platforms) and all(p.strip() for p in platforms)


def finish_manifest(manifest, current_product_root):
    declared = current_product_root is not None
    if declared:
        manifest.repo_roots[manifest.product] = current_product_root
        manifest.product_root_declared = True
    for repo in sorted(manifest.repo_revisions):
        revision = manifest.repo_revisions[repo]
        if repo not in manifest.repo_roots:
            raise ManifestError(f"REVISION_UNPROVEN: repo_revisions references unknown repository `{repo}`")
        if not valid_commit_id(revision):
            raise ManifestError(f"REVISION_UNPROVEN: repo_revisions has invalid full commit ID for `{repo}`")
    for scope in sorted(manifest.scope_repos):
        for repo in manifest.scope_repos[scope]:
            if repo not in manifest.repo_roots:
                raise ManifestError(f"scope `{scope}` references unknown repository `{repo}`")
            if not platforms_nonempty(manifest, repo, scope):
                raise ManifestError(f"repo_targets lacks non-empty `{repo}` / `{scope}` platform list")
        if declared and not platforms_nonempty(manifest, manifest.product, scope):
            raise ManifestError(f"repo_targets lacks non-empty `{manifest.product}` / `{scope}` platform list")
    return manifest


def load_manifest(path):
    try:
        text = read_text(path)
    except ReadError as exc:
        raise ManifestError(f"invalid manifest: {exc}") from None
    try:
        value = json.loads(text)
    except ValueError as exc:
        raise ManifestError(f"invalid manifest: {exc}") from None
    document = value if isinstance(value, dict) else {}
    roots = document.get("repo_roots")
    repo_roots = {k: v for k, v in roots.items() if isinstance(v, str)} if isinstance(roots, dict) else {}
    scopes = document.get("scope_repos")
    scope_repos = {}
    if isinstance(scopes, dict):
        for scope, repos in scopes.items():
            if isinstance(repos, list):
                scope_repos[scope] = [r for r in repos if isinstance(r, str)]
    repo_revisions = parse_revision_map(document["repo_revisions"]) if "repo_revisions" in document else {}
    for key in ("repo_roots", "scope_repos", "repo_targets"):
        if key not in document:
            raise ManifestError(f"invalid manifest: '{key}'")
    targets = document["repo_targets"]
    if not isinstance(targets, dict):
        raise ManifestError("invalid manifest: repo_targets must be an object")
    repo_targets = {}
    for repo, per_scope in targets.items():
        entry = {}
        if isinstance(per_scope, dict):
            for scope, platforms in per_scope.items():
                entry[scope] = [p if isinstance(p, str) else "" for p in platforms] if isinstance(platforms, list) else []
        repo_targets[repo] = entry
    product = document.get("product")
    product = product.strip() if isinstance(product, str) else "Current product"
    product_root = document.get("current_product_root")
    if not isinstance(product_root, str) or not product_root:
        product_root = None
    return finish_manifest(Manifest(product, repo_roots, scope_repos, repo_targets, repo_revisions), product_root)


def extract_backticked(text):
    out = []
    start = None
    for index, ch in enumerate(text):
        if ch == "`":
            if start is None:
                start = index + 1
            else:
                out.append(text[start:index])
                start = None
    return out


def extract_evidence_citations(cell):
    out = []
    for segment in cell.split(";"):
        segment = segment.lstrip()
        colon = segment.find(":")
        if colon < 0:
            continue
        repo_part = segment[:colon]
        rest = segment[colon + 1 :].lstrip()
        if rest.startswith("`"):
            end = rest.find("`", 1)
            if end >= 0:
                out.append((repo_part.strip(), rest[1:end]))
    return out


def evidence_pairs(cell):
    return [(match.group(1).strip(), match.group(2)) for match in EVIDENCE_PAIR.finditer(cell)]


def provenance_entries(cell):
    return cell.split("<br>")


def split_entry(entry):
    repo, _, behavior = entry.partition(":")
    return repo.strip(), behavior.strip()


def is_stable_id(value):
    return STABLE_ID.fullmatch(value) is not None


def manifest_root(opts, repo):
    if opts.manifest is None:
        return None
    return opts.manifest.repo_roots.get(repo)


def manifest_product(opts):
    return opts.manifest.product if opts.manifest is not None else "Current product"


def repeat_errors(rows, index, columns, max_repeat, ordered):
    errors = []
    for name in columns:
        if name not in index:
            continue
        counts = {}
        for _, cells in rows:
            value = cells[index[name]].strip()
            counts[value] = counts.get(value, 0) + 1
        items = sorted(counts.items()) if ordered else list(counts.items())
        for value, count in items:
            if not value or value.lower() in PLACEHOLDER_VALUES:
                continue
            if count > max_repeat:
                sample = value[:100].replace("\n", " ")
                errors.append(f"column `{name}` repeats {count} times: {debug_str(sample)}")
    return errors


def validate_stage_evidence(errors, line, repo, cited, root):
    relative = cited.split("#", 1)[0]
    normalized = relative.replace("\\", "/")
    candidate = resolve_path(join_root(root, normalized))
    if not path_within(candidate, resolve_path(root)):
        errors.append(f"line {line}: evidence path escapes `{repo}` root: {relative}")
        return
    if not os.path.isfile(candidate):
        errors.append(f"line {line}: missing evidence file for `{repo}`: {relative}")


def validate(rows, header, opts):
    errors = []
    index = {name: position for position, name in enumerate(header)}
    if opts.expected_rows is not None and len(rows) != opts.expected_rows:
        errors.append(f"expected {opts.expected_rows} rows, found {len(rows)}")
    scope_name = "Scope" if "Scope" in index else "Platform"
    seen = {}
    if "Best combined" in index:
        recommendation_name = "Best combined"
    elif "Recommended implementation" in index:
        recommendation_name = "Recommended implementation"
    else:
        recommendation_name = None
    stage_header = header == HEADERS["stage2"] or header == HEADERS["stage3"]
    stage_manifest = opts.manifest if opts.manifest is not None and opts.manifest.scope_repos else None

    for line, cells in rows:
        key = (cells[index[scope_name]], cells[index["Domain"]], cells[index["Atom"]])
        if key in seen:
            errors.append(f"line {line}: duplicate atom tuple; first at line {seen[key]}")
        else:
            seen[key] = line

        evidence = cells[index["Source evidence"]].lower().replace("\\", "/")
        for token in FORBIDDEN_EVIDENCE:
            if token in evidence:
                errors.append(f"line {line}: forbidden evidence path `{token}`")

        joined = " ".join(cells).lower()
        for phrase in BOILERPLATE:
            if phrase in joined:
                errors.append(f"line {line}: prohibited boilerplate `{phrase}`")

        atom_raw = cells[index["Atom"]]
        atom_key = atom_raw.strip().lower()
        groups = SEMANTIC_SIGNATURES.get(atom_key)
        if recommendation_name is not None and groups is not None:
            body = cells[index[recommendation_name]].strip().lower()
            prefix = f"{atom_key}:"
            if body.startswith(prefix):
                body = body[len(prefix) :].strip()
            body = body.replace(atom_key, "")
            missing = ["/".join(group) for group in groups if not any(token in body for token in group)]
            if missing:
                errors.append(
                    f"line {line}: `{atom_raw}` recommendation lacks semantic signature: {' + '.join(missing)}"
                )

        if stage_header and stage_manifest is not None:
            scope = cells[index["Scope"]]
            expected_repos = stage_manifest.scope_repos.get(scope)
            if expected_repos is None:
                errors.append(f"line {line}: scope `{scope}` missing from manifest")
                continue
            entries = cells[index["Repository mechanisms"]].split("<br>")
            for repo in expected_repos:
                matches = [entry for entry in entries if entry.startswith(f"{repo}:")]
                if len(matches) != 1:
                    errors.append(
                        f"line {line}: expected exactly one `{repo}:` mechanism entry, found {len(matches)}"
                    )
                    continue
                entry = matches[0]
                if ": Observed " in entry:
                    if not extract_backticked(entry):
                        errors.append(
                            f"line {line}: `{repo}` Observed entry lacks backticked production path/symbol"
                        )
                    if repo not in cells[index["Source evidence"]]:
                        errors.append(f"line {line}: `{repo}` Observed entry missing source-evidence entry")
            for repo, cited in extract_evidence_citations(cells[index["Source evidence"]]):
                root = stage_manifest.repo_roots.get(repo)
                if root is None:
                    errors.append(f"line {line}: evidence repository `{repo}` missing from manifest roots")
                    continue
                validate_stage_evidence(errors, line, repo, cited, root)

    errors.extend(repeat_errors(rows, index, STAGE_REPEAT_COLUMNS, opts.max_repeat, False))
    return errors


def validate_citation(errors, line, repo, cited, root):
    if "#" in cited:
        raw_relative, _, symbol = cited.partition("#")
        symbol = symbol.strip()
    else:
        raw_relative, symbol = cited, ""
    if not symbol:
        errors.append(f"line {line}: evidence for `{repo}` lacks path#symbol: {cited}")
    relative = raw_relative.replace("\\", "/")
    lowered = relative.lower()
    if any(token in lowered for token in HISTORICAL_FORBIDDEN_PATH_TOKENS):
        errors.append(f"line {line}: forbidden evidence path for `{repo}`: {relative}")
    if any(lowered.endswith(suffix) for suffix in HISTORICAL_FORBIDDEN_SUFFIXES):
        errors.append(f"line {line}: prose evidence is forbidden for `{repo}`: {relative}")
    candidate = resolve_path(join_root(root, relative))
    if not path_within(candidate, resolve_path(root)):
        errors.append(f"line {line}: evidence path escapes `{repo}` root: {relative}")
        return
    if not os.path.isfile(candidate):
        errors.append(f"line {line}: missing evidence file for `{repo}`: {relative}")
        return
    if not symbol:
        return
    try:
        content = read_text(candidate)
    except ReadError as exc:
        errors.append(f"line {line}: unreadable evidence file for `{repo}`: {exc}")
        return
    if symbol not in content:
        errors.append(f"line {line}: symbol `{symbol}` not found for `{repo}` in {relative}")


def require_citations(errors, line, repo, root, cell_text, label):
    found = extract_backticked(cell_text)
    if not found:
        errors.append(f"line {line}: `{repo}` {label} lacks backticked path#symbol")
        return
    for cited in found:
        validate_citation(errors, line, repo, cited, root)


def expected_card_keys(canon_rows, manifest, repository):
    header = HEADERS["canon"]
    scope_at = header.index("Scope")
    domain_at = header.index("Domain")
    atom_at = header.index("Atom ID")
    base = set()
    exact = set()
    for _, cells in canon_rows:
        scope, domain, atom = cells[scope_at], cells[domain_at], cells[atom_at]
        candidates = [manifest.product] + list(manifest.scope_repos.get(scope, []))
        if repository is not None:
            candidates = [name for name in candidates if name == repository]
        for repo in candidates:
            base.add((scope, domain, atom, repo))
            for platform in manifest.repo_targets.get(repo, {}).get(scope, []):
                exact.add((scope, domain, atom, repo, platform))
    return base, exact


def load_ledger_behaviors(errors, opts):
    behaviors = set()
    if opts.ledgers is None:
        errors.append("canon mode requires --ledgers")
        return behaviors
    header = HEADERS["repo-ledger"]
    repo_at = header.index("Repository")
    behavior_at = header.index("Behavior ID")
    for ledger in opts.ledgers:
        try:
            ledger_rows = read_table_file(ledger, header)
        except ReportError as exc:
            errors.append(f"invalid repo ledger: {exc}")
            break
        for _, cells in ledger_rows:
            key = (cells[repo_at], cells[behavior_at])
            if key in behaviors:
                errors.append(f"duplicate repo-ledger behavior: {py_tuple(key)}")
            behaviors.add(key)
    return behaviors


def check_repo_ledger_row(errors, line, c, opts):
    repo = c("Repository")
    if opts.repository != repo:
        errors.append(
            f"line {line}: ledger repository `{repo}` does not match "
            f"`{opts.repository if opts.repository is not None else 'None'}`"
        )
    behavior_id = c("Behavior ID")
    if not is_stable_id(behavior_id):
        errors.append(f"line {line}: invalid behavior ID `{behavior_id}`")
    root = manifest_root(opts, repo)
    if root is None:
        errors.append(f"line {line}: repository `{repo}` missing from manifest roots")
    else:
        require_citations(errors, line, repo, root, c("Production evidence"), "production evidence")
        require_citations(errors, line, repo, root, c("Live consumer"), "live consumer")
    for name in ("Platform", "Observable behavior", "Boundary clues", "State / fallback / safeguards"):
        if not c(name):
            errors.append(f"line {line}: `{name}` is empty")
    discovery = " ".join([c("Observable behavior"), c("Boundary clues"), c("State / fallback / safeguards")]).lower()
    if LEDGER_PROSE.search(discovery):
        errors.append(f"line {line}: repo ledger contains ranking/comparison prose")


def check_canon_row(errors, line, c, opts, ledger_behaviors, used_behaviors):
    scope = c("Scope")
    if opts.manifest is None or scope not in opts.manifest.scope_repos:
        errors.append(f"line {line}: scope `{scope}` missing from manifest")
    atom_id = c("Atom ID")
    if not is_stable_id(atom_id):
        errors.append(f"line {line}: invalid atom ID `{atom_id}`")
    entries = provenance_entries(c("Repository provenance"))
    if any(":" not in entry for entry in entries):
        errors.append(f"line {line}: repository provenance lacks `Repository:Behavior ID`")
    for entry in entries:
        repo, behavior_id = split_entry(entry)
        provenance_key = (repo, behavior_id)
        used_behaviors.add(provenance_key)
        if manifest_root(opts, repo) is None:
            errors.append(f"line {line}: provenance repository `{repo}` is unknown")
        if not is_stable_id(behavior_id):
            errors.append(f"line {line}: invalid provenance behavior ID `{behavior_id}`")
        if ledger_behaviors and provenance_key not in ledger_behaviors:
            errors.append(f"line {line}: provenance behavior not found in ledgers: {py_tuple(provenance_key)}")


def check_card_row(errors, line, c, opts, product, repository, actual_base, actual_exact):
    repo = c("Repository")
    scope = c("Scope")
    if repository is not None and repo != repository:
        errors.append(f"line {line}: card repository `{repo}` does not match `{repository}`")
    status_raw = c("Status")
    status = status_raw.upper()
    actual_base.add((scope, c("Domain"), c("Atom ID"), repo))
    actual_exact.add((scope, c("Domain"), c("Atom ID"), repo, c("Platform")))
    if status not in STATUS_VALUES:
        errors.append(f"line {line}: invalid mechanism status `{status_raw}`")
    applicable = repo == product or (
        opts.manifest is not None and repo in opts.manifest.scope_repos.get(scope, [])
    )
    if not applicable:
        errors.append(f"line {line}: `{repo}` is not applicable to scope `{scope}`")
    root = manifest_root(opts, repo)
    if root is None:
        errors.append(f"line {line}: repository `{repo}` missing from manifest roots")
    elif status == "OBSERVED":
        require_citations(errors, line, repo, root, c("Production evidence"), "production evidence")
        require_citations(errors, line, repo, root, c("Live consumer"), "live consumer")
        for name in ("Mechanism", "State / fallback / safeguards", "Criteria assessment"):
            value = c(name)
            if not value or value.lower() in PLACEHOLDER_VALUES:
                errors.append(f"line {line}: Observed card lacks `{name}`")
    else:
        if not c("Criteria assessment"):
            errors.append(f"line {line}: non-Observed card lacks reason")
        for name in ("Production evidence", "Live consumer"):
            for cited in extract_backticked(c(name)):
                validate_citation(errors, line, repo, cited, root)
    narrative = f"{c('Mechanism')} {c('Criteria assessment')}".lower()
    if WINNER_PROSE.search(narrative):
        errors.append(f"line {line}: mechanism card contains winner prose")


def check_handoff_row(errors, line, c):
    atom_id = c("Atom ID")
    if not is_stable_id(atom_id):
        errors.append(f"line {line}: invalid stable atom ID `{atom_id}`")
    state_action = c("Required state / action").lower()
    for token in ("implementation=", "verification=", "qualification=", "delivery=", "action="):
        if token not in state_action:
            errors.append(f"line {line}: required state/action lacks `{token}`")
    promotion = c("Scope / promotion").lower()
    for token in ("scope=", "promotion="):
        if token not in promotion:
            errors.append(f"line {line}: scope/promotion lacks `{token}`")
    if COMMITTED_PROMOTION.search(promotion) and "authority=" not in promotion:
        errors.append(f"line {line}: committed promotion lacks `authority=`")


def check_final_row(errors, line, c, opts, product, actual_final_keys):
    actual_final_keys.add((c("Scope"), c("Domain"), c("Atom ID")))
    baseline = c("Current product").lower()
    for token in ("implementation=", "verification=", "qualification=", "delivery="):
        if token not in baseline:
            errors.append(f"line {line}: current-product baseline lacks `{token}`")
    pairs = evidence_pairs(c("Source evidence"))
    evidence_repos = {repo for repo, _ in pairs}
    if product not in evidence_repos:
        errors.append(f"line {line}: current-product evidence lacks `{product}:` entry")
    for repo, cited in pairs:
        root = manifest_root(opts, repo)
        if root is None:
            errors.append(f"line {line}: evidence repository `{repo}` is unknown")
        else:
            validate_citation(errors, line, repo, cited, root)
    gap = c("Material gap").upper()
    if gap not in ("YES", "NO", "UNRESOLVED"):
        errors.append(f"line {line}: material gap must be YES, NO, or UNRESOLVED")
    if gap == "YES":
        best = c("Best observed").lower()
        if not best or best in PLACEHOLDER_VALUES:
            errors.append(f"line {line}: material gap YES requires a proven winner")
        if not any(repo != product for repo in evidence_repos):
            errors.append(f"line {line}: material gap YES lacks donor evidence")


def check_card_coverage(errors, opts, actual_base, actual_exact):
    if opts.canon is None:
        errors.append("mechanism-cards mode requires --canon")
        return
    if opts.manifest is None:
        return
    try:
        canon_rows = read_table_file(opts.canon, HEADERS["canon"])
    except ReportError as exc:
        errors.append(f"invalid canon: {exc}")
        return
    expected_base, expected_exact = expected_card_keys(canon_rows, opts.manifest, opts.repository)
    for item in sorted(expected_base - actual_base):
        errors.append(f"missing mechanism card: {py_tuple(item)}")
    for item in sorted(expected_exact - actual_exact):
        errors.append(f"missing mechanism card: {py_tuple(item)}")
    for item in sorted(actual_base - expected_base):
        errors.append(f"unexpected mechanism card: {py_tuple(item)}")
    configured = {item[:4] for item in expected_exact}
    for item in sorted(actual_exact):
        if item[:4] in configured and item not in expected_exact:
            errors.append(f"unexpected mechanism card: {py_tuple(item)}")


def check_final_coverage(errors, opts, actual_final_keys):
    if opts.canon is None:
        errors.append("final mode requires --canon")
        return
    header = HEADERS["canon"]
    try:
        canon_rows = read_table_file(opts.canon, header)
    except ReportError as exc:
        errors.append(f"invalid canon: {exc}")
        return
    scope_at = header.index("Scope")
    domain_at = header.index("Domain")
    atom_at = header.index("Atom ID")
    expected = {(cells[scope_at], cells[domain_at], cells[atom_at]) for _, cells in canon_rows}
    for item in sorted(expected - actual_final_keys):
        errors.append(f"final report missing canon atom: {py_tuple(item)}")
    for item in sorted(actual_final_keys - expected):
        errors.append(f"final report contains unexpected atom: {py_tuple(item)}")


def validate_table_mode(mode, rows, header, opts):
    errors = []
    index = {name: position for position, name in enumerate(header)}
    if mode in ("repo-ledger", "canon", "mechanism-cards", "final") and opts.manifest is None:
        errors.append(f"mode `{mode}` requires --manifest")
    if not rows:
        errors.append("table has no data rows")
    if opts.expected_rows is not None and len(rows) != opts.expected_rows:
        errors.append(f"expected {opts.expected_rows} rows, found {len(rows)}")
    repository = opts.repository if opts.repository else None
    if mode == "repo-ledger" and repository is None:
        errors.append("repo-ledger mode requires --repository")
    if repository is not None and manifest_root(opts, repository) is None:
        errors.append(f"repository `{repository}` missing from manifest roots")
    product = manifest_product(opts)
    ledger_behaviors = set()
    used_behaviors = set()
    actual_base = set()
    actual_exact = set()
    actual_final_keys = set()
    if mode == "canon":
        ledger_behaviors = load_ledger_behaviors(errors, opts)

    seen = {}
    for line, cells in rows:
        def c(name, cells=cells):
            return cells[index[name]].strip()

        joined = " ".join(cells).lower()
        for phrase in HISTORICAL_BOILERPLATE:
            if phrase in joined:
                errors.append(f"line {line}: prohibited boilerplate `{phrase}`")
        if mode == "repo-ledger":
            key = (c("Repository"), c("Behavior ID"))
        elif mode == "mechanism-cards":
            key = (c("Scope"), c("Domain"), c("Atom ID"), c("Repository"), c("Platform"))
        else:
            key = (c("Scope"), c("Domain"), c("Atom ID"))
        if key in seen:
            errors.append(f"line {line}: duplicate row key; first at line {seen[key]}")
        else:
            seen[key] = line

        if mode == "repo-ledger":
            check_repo_ledger_row(errors, line, c, opts)
        elif mode == "canon":
            check_canon_row(errors, line, c, opts, ledger_behaviors, used_behaviors)
        elif mode == "mechanism-cards":
            check_card_row(errors, line, c, opts, product, repository, actual_base, actual_exact)
        elif mode == "handoff":
            check_handoff_row(errors, line, c)
        elif mode == "final":
            check_final_row(errors, line, c, opts, product, actual_final_keys)

    if mode == "mechanism-cards":
        check_card_coverage(errors, opts, actual_base, actual_exact)
    if mode == "final":
        check_final_coverage(errors, opts, actual_final_keys)
    if mode == "canon":
        for item in sorted(ledger_behaviors - used_behaviors):
            errors.append(f"repo-ledger behavior missing from canon provenance: {py_tuple(item)}")
    errors.extend(repeat_errors(rows, index, HISTORICAL_REPEAT_COLUMNS, opts.max_repeat, True))
    return errors


def collect_referenced_roots(rows, header, manifest, roots):
    if "Repository" in header:
        column = header.index("Repository")
        for _, cells in rows:
            repo = cells[column].strip()
            if repo in manifest.repo_roots:
                roots.add(repo)
    if "Source evidence" in header:
        column = header.index("Source evidence")
        for _, cells in rows:
            for repo, _ in extract_evidence_citations(cells[column]):
                if repo in manifest.repo_roots:
                    roots.add(repo)
    if "Repository provenance" in header:
        column = header.index("Repository provenance")
        for _, cells in rows:
            for entry in provenance_entries(cells[column]):
                if ":" in entry:
                    repo = entry.partition(":")[0].strip()
                    if repo in manifest.repo_roots:
                        roots.add(repo)


def revision_unproven(reason):
    return f"REVISION_UNPROVEN: {reason}"


def collect_scope_roots(rows, header, manifest, strict, binding, roots):
    complete = True
    scope_column = None
    for position, name in enumerate(header):
        if name in ("Scope", "Platform"):
            scope_column = position
            break
    if scope_column is None:
        return complete
    for _, cells in rows:
        scope = cells[scope_column]
        repositories = manifest.scope_repos.get(scope)
        if repositories:
            roots.update(repositories)
        elif repositories is not None:
            complete = False
            if strict:
                binding.errors.append(
                    revision_unproven(f"manifest has no source repositories for report scope `{scope}`")
                )
        else:
            complete = False
            if strict:
                binding.errors.append(
                    revision_unproven(f"manifest lacks source repository mapping for report scope `{scope}`")
                )
    return complete


def bind_report_revisions(rows, header, mode, opts):
    binding = Binding()
    manifest = opts.manifest
    if manifest is None:
        if opts.require_revisions:
            binding.errors.append(revision_unproven("--require-revisions requires --manifest"))
        return binding

    strict = opts.require_revisions
    roots = set()
    scope_mapping_complete = True
    if mode == "repo-ledger":
        if opts.repository is not None:
            roots.add(opts.repository)
    else:
        scope_mapping_complete = collect_scope_roots(rows, header, manifest, strict, binding, roots)
    if manifest.product_root_declared:
        roots.add(manifest.product)
    collect_referenced_roots(rows, header, manifest, roots)

    if mode == "canon" and opts.ledgers is not None:
        ledger_header = HEADERS["repo-ledger"]
        for ledger in opts.ledgers:
            try:
                ledger_rows = read_table_file(ledger, ledger_header)
            except ReportError:
                continue
            collect_referenced_roots(ledger_rows, ledger_header, manifest, roots)
    elif mode in ("mechanism-cards", "final") and opts.canon is not None:
        canon_header = HEADERS["canon"]
        try:
            canon_rows = read_table_file(opts.canon, canon_header)
        except ReportError:
            canon_rows = None
        if canon_rows is not None:
            collect_referenced_roots(canon_rows, canon_header, manifest, roots)

    if strict and not roots:
        binding.errors.append(revision_unproven("--require-revisions found no source roots used by the report"))
        return binding

    all_bound = bool(roots) and scope_mapping_complete
    for repo in sorted(roots):
        root = manifest.repo_roots.get(repo)
        declared = manifest.repo_revisions.get(repo)
        if declared is None:
            if strict:
                binding.errors.append(revision_unproven(f"manifest lacks exact repository revision for `{repo}`"))
            all_bound = False
            continue
        binding.declared[repo] = declared
        if not valid_commit_id(declared):
            binding.errors.append(revision_unproven(f"manifest has invalid full commit ID for `{repo}`"))
            all_bound = False
            continue
        if root is None:
            binding.errors.append(
                revision_unproven(f"manifest lacks source root for revision-bound repository `{repo}`")
            )
            all_bound = False
            continue
        try:
            commit, clean = revision_snapshot(root)
        except SnapshotError as exc:
            binding.errors.append(
                revision_unproven(f"could not inspect repository snapshot for `{repo}`: {exc}")
            )
            all_bound = False
            continue
        binding.observed[repo] = (commit, clean)
        if not valid_commit_id(commit.lower()):
            binding.errors.append(
                revision_unproven(f"source snapshot returned invalid full commit ID for `{repo}`")
            )
            all_bound = False
            continue
        if commit.lower() != declared.lower():
            binding.errors.append(
                revision_unproven(
                    f"repository `{repo}` revision mismatch: manifest declares {declared}, source is {commit}"
                )
            )
            all_bound = False
        if not clean:
            if strict:
                binding.errors.append(
                    revision_unproven(f"repository `{repo}` source snapshot has tracked or untracked changes")
                )
            all_bound = False
    binding.revision_bound = all_bound and not binding.errors
    return binding


def run_validation(report_text, mode, opts, report_path):
    header = effective_header(report_text, mode)
    if header is None:
        return f"FAIL: unknown mode `{mode}`", 1, Binding(), 0
    try:
        rows = parse_table(report_text, header)
    except TableError as exc:
        return f"FAIL: {exc}", 1, Binding(), 0
    binding = bind_report_revisions(rows, header, mode, opts)
    historical_final = mode == "final" and header == FINAL_HISTORICAL_HEADER
    if mode in TABLE_MODES or historical_final:
        errors = validate_table_mode(mode, rows, header, opts)
    else:
        errors = validate(rows, header, opts)
    errors.extend(binding.errors)
    if errors:
        text = f"FAIL: {len(errors)} issue(s)\n" + "".join(f"- {issue}\n" for issue in errors)
        return text.rstrip(), 1, binding, len(rows)
    return f"PASS: {report_path} ({len(rows)} rows, mode={mode})", 0, binding, len(rows)


def parse_usize(text):
    if text is None or re.fullmatch(r"\+?[0-9]+", text) is None:
        return None
    value = int(text)
    return value if value <= USIZE_MAX else None


def option_value(args, position):
    return args[position + 1] if position + 1 < len(args) else None


def parse_validate_args(args):
    parsed = {
        "report": None,
        "mode": None,
        "expected_rows": None,
        "max_repeat": 8,
        "manifest": None,
        "write_receipt": None,
        "repository": None,
        "canon": None,
        "ledgers": None,
        "require_revisions": False,
    }
    i = 0
    while i < len(args):
        arg = args[i]
        if arg == "--mode":
            parsed["mode"] = option_value(args, i)
            i += 2
        elif arg == "--expected-rows":
            parsed["expected_rows"] = parse_usize(option_value(args, i))
            i += 2
        elif arg == "--max-repeat":
            value = parse_usize(option_value(args, i))
            if value is not None:
                parsed["max_repeat"] = value
            i += 2
        elif arg == "--manifest":
            parsed["manifest"] = option_value(args, i)
            i += 2
        elif arg == "--repository":
            parsed["repository"] = option_value(args, i)
            i += 2
        elif arg == "--canon":
            parsed["canon"] = option_value(args, i)
            i += 2
        elif arg == "--ledgers":
            paths = []
            i += 1
            while i < len(args) and not args[i].startswith("--"):
                paths.append(args[i])
                i += 1
            parsed["ledgers"] = paths or None
        elif arg == "--write-receipt":
            parsed["write_receipt"] = option_value(args, i)
            i += 2
        elif arg == "--require-revisions":
            parsed["require_revisions"] = True
            i += 1
        else:
            if parsed["report"] is None and not arg.startswith("--"):
                parsed["report"] = arg
            i += 1
    return parsed


def emit(text):
    sys.stdout.write(text + "\n")


def emit_error(text):
    sys.stderr.write(text + "\n")


def write_receipt(path, parsed, args, output, binding, actual_rows):
    report = parsed["report"]
    manifest_path = parsed["manifest"]
    manifest_entry = None
    if manifest_path is not None:
        manifest_entry = {"path": manifest_path, "sha256": sha256_file(manifest_path)}
    receipt = {
        "schema_version": 1,
        "producer": "lg-foundation validate-atom-report",
        "result": "PASS",
        "output": output,
        "mode": parsed["mode"],
        "expected_rows": parsed["expected_rows"],
        "actual_rows": actual_rows,
        "report": {"path": report, "sha256": sha256_file(report)},
        "manifest": manifest_entry,
        "revisionBound": binding.revision_bound,
        "declaredRevisions": {repo: binding.declared[repo] for repo in sorted(binding.declared)},
        "observedRevisions": {
            repo: {"commit": binding.observed[repo][0], "clean": binding.observed[repo][1]}
            for repo in sorted(binding.observed)
        },
        "argv": list(args),
    }
    with open(path, "wb") as handle:
        handle.write((json.dumps(receipt, indent=2, ensure_ascii=False) + "\n").encode("utf-8"))


def validate_command(args):
    parsed = parse_validate_args(args)
    report = parsed["report"]
    mode = parsed["mode"]
    if report is None or mode is None:
        emit_error(VALIDATE_USAGE)
        return 1
    try:
        report_text = read_text(report)
    except ReadError as exc:
        emit(f"FAIL: {exc}")
        return 1
    manifest = None
    if parsed["manifest"] is not None:
        try:
            manifest = load_manifest(parsed["manifest"])
        except ManifestError as exc:
            emit(f"FAIL: {exc}")
            return 1
    opts = Options(
        expected_rows=parsed["expected_rows"],
        max_repeat=parsed["max_repeat"],
        manifest=manifest,
        repository=parsed["repository"],
        canon=parsed["canon"],
        ledgers=parsed["ledgers"],
        require_revisions=parsed["require_revisions"],
    )
    output, code, binding, actual_rows = run_validation(report_text, mode, opts, report)
    emit(output)
    if code == 0 and parsed["write_receipt"] is not None:
        receipt_path = parsed["write_receipt"]
        try:
            write_receipt(receipt_path, parsed, args, output, binding, actual_rows)
        except (OSError, ReadError) as exc:
            message = str(exc) if isinstance(exc, ReadError) else io_message(exc)
            emit(f"FAIL: could not write PASS receipt: {message}")
            return 1
        emit(f"RECEIPT: {receipt_path}")
    return code


def csv_line(fields):
    parts = []
    for field in fields:
        if any(ch in field for ch in ',"\r\n'):
            parts.append('"' + field.replace('"', '""') + '"')
        else:
            parts.append(field)
    return ",".join(parts) + "\r\n"


def csv_text(header, rows):
    return csv_line(header) + "".join(csv_line(row) for row in rows)


def export_tables(canon_text, card_texts):
    canon_header = HEADERS["canon"]
    card_header = HEADERS["mechanism-cards"]
    canon = [cells for _, cells in parse_table(canon_text, canon_header)]
    cards = []
    for text in card_texts:
        cards.extend(cells for _, cells in parse_table(text, card_header))
    if not canon or not cards:
        raise ReportError("ERROR: canon & mechanism cards must contain data rows")

    canon_scope = canon_header.index("Scope")
    canon_domain = canon_header.index("Domain")
    canon_atom_id = canon_header.index("Atom ID")
    canon_atom = canon_header.index("Atom")
    card_scope = card_header.index("Scope")
    card_domain = card_header.index("Domain")
    card_atom_id = card_header.index("Atom ID")
    card_repo = card_header.index("Repository")
    card_platform = card_header.index("Platform")
    card_status = card_header.index("Status")

    canon_keys = set()
    for row in canon:
        key = (row[canon_scope], row[canon_domain], row[canon_atom_id])
        if key in canon_keys:
            raise ReportError("ERROR: duplicate canon tuple")
        canon_keys.add(key)

    card_keys = set()
    for row in cards:
        atom_key = (row[card_scope], row[card_domain], row[card_atom_id])
        if atom_key not in canon_keys:
            raise ReportError(f"ERROR: card references unknown canon tuple: {py_tuple(atom_key)}")
        card_key = atom_key + (row[card_repo], row[card_platform])
        if card_key in card_keys:
            raise ReportError(f"ERROR: duplicate mechanism card: {py_tuple(card_key)}")
        card_keys.add(card_key)

    def status_of(row):
        return row[card_status].upper()

    summary_rows = []
    sole_provider_count = 0
    for atom in canon:
        atom_cards = [
            row
            for row in cards
            if row[card_scope] == atom[canon_scope]
            and row[card_domain] == atom[canon_domain]
            and row[card_atom_id] == atom[canon_atom_id]
        ]
        observed = sorted({row[card_repo] for row in atom_cards if status_of(row) == "OBSERVED"})
        unclear = sum(1 for row in atom_cards if status_of(row) == "UNCLEAR")
        not_found = sum(1 for row in atom_cards if status_of(row) == "NOT FOUND")
        sole = observed[0] if len(observed) == 1 else ""
        if sole:
            sole_provider_count += 1
        summary_rows.append(
            [
                atom[canon_scope],
                atom[canon_domain],
                atom[canon_atom_id],
                atom[canon_atom],
                ";".join(observed),
                str(len(observed)),
                str(unclear),
                str(not_found),
                sole,
            ]
        )

    domain_keys = sorted({(row[canon_scope], row[canon_domain]) for row in canon})
    repositories = sorted({row[card_repo] for row in cards})
    coverage_rows = []
    for repo in repositories:
        values = [repo]
        for scope, domain in domain_keys:
            matching = [
                row
                for row in cards
                if row[card_repo] == repo and row[card_scope] == scope and row[card_domain] == domain
            ]
            values.append(str(sum(1 for row in matching if status_of(row) == "OBSERVED")))
            values.append(str(sum(1 for row in matching if status_of(row) == "UNCLEAR")))
        coverage_rows.append(values)
    coverage_header = ["repository"]
    for scope, domain in domain_keys:
        coverage_header.append(f"{scope} :: {domain} observed")
        coverage_header.append(f"{scope} :: {domain} unresolved")

    files = [
        (CARDS_FILE, csv_text(card_header, cards)),
        (SUMMARY_FILE, csv_text(SUMMARY_HEADER, summary_rows)),
        (COVERAGE_FILE, csv_text(coverage_header, coverage_rows)),
    ]
    return files, len(cards), len(canon), sole_provider_count


def parse_export_args(args):
    canon = None
    out_dir = None
    cards = []
    i = 0
    while i < len(args):
        arg = args[i]
        if arg == "--canon":
            canon = option_value(args, i)
            i += 2
        elif arg == "--out-dir":
            out_dir = option_value(args, i)
            i += 2
        elif arg == "--cards":
            i += 1
            while i < len(args) and not args[i].startswith("--"):
                cards.append(args[i])
                i += 1
        else:
            return None, f"error: unrecognized argument: {arg}"
    return (canon, out_dir, cards), None


def export_command(args):
    parsed, problem = parse_export_args(args)
    if problem is not None:
        emit_error(problem)
        emit_error(EXPORT_USAGE)
        return 2
    canon, out_dir, cards = parsed
    if canon is None or out_dir is None or not cards:
        emit_error(EXPORT_USAGE)
        return 2
    try:
        canon_text = read_text(canon)
    except ReadError as exc:
        emit_error(f"ERROR: cannot read canon {canon}: {exc}")
        return 1
    card_texts = []
    for path in cards:
        try:
            card_texts.append(read_text(path))
        except ReadError as exc:
            emit_error(f"ERROR: cannot read cards {path}: {exc}")
            return 1
    try:
        files, card_count, atom_count, sole_count = export_tables(canon_text, card_texts)
    except ReportError as exc:
        emit_error(str(exc))
        return 1
    try:
        os.makedirs(out_dir, exist_ok=True)
    except OSError as exc:
        emit_error(f"ERROR: cannot create {out_dir}: {io_message(exc)}")
        return 1
    for name, content in files:
        try:
            with open(os.path.join(out_dir, name), "wb") as handle:
                handle.write(content.encode("utf-8"))
        except OSError as exc:
            emit_error(f"ERROR: cannot write {name}: {io_message(exc)}")
            return 1
    emit(f"PASS: exported {card_count} cards, {atom_count} atoms, {sole_count} sole-provider atoms to {out_dir}")
    return 0


def configure_streams():
    for stream in (sys.stdout, sys.stderr):
        try:
            stream.reconfigure(encoding="utf-8")
        except (AttributeError, ValueError):
            pass


def main(argv):
    configure_streams()
    if not argv:
        emit_error(USAGE)
        return 2
    command = argv[0]
    if command in ("-h", "--help", "help"):
        emit(USAGE)
        return 0
    if command == "validate-atom-report":
        return validate_command(argv[1:])
    if command == "export-analytics":
        return export_command(argv[1:])
    emit_error(f"lg-foundation: unknown command `{command}`")
    emit_error(USAGE)
    return 2
