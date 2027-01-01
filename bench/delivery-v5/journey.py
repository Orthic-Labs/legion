#!/usr/bin/env python3
"""Offline Delivery V1 journey for a Gate-produced Legion CLI.

This script is intentionally disposable. It creates a temporary Git repository,
uses the installed CLI for Workorder inspect/freeze and Delivery start/status,
and removes all state on exit. It never runs Go directly, touches the caller's
checkout, invokes a model, or spends a paid-call budget.

Usage:
    python3 bench/delivery-v5/journey.py /absolute/path/to/legion
    python3 bench/delivery-v5/journey.py /absolute/path/to/legion --platform-only

The default runs the full offline qualification. The platform-only selector
runs the detached-supervisor interruption/recovery and active cancellation
fixture against the actual supplied runtime, with no other benchmark stages.
"""

from __future__ import annotations

import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from typing import Any


TIMEOUT_SECONDS = 30.0
AUTHORITY = "delivery-v5-journey"
TARGET = "local"
HOST = "local"


class JourneyError(RuntimeError):
    """Raised when a required offline journey assertion fails."""


def command(argv: list[str], cwd: Path, *, timeout: float = 20.0) -> subprocess.CompletedProcess[str]:
    """Run a fixed local command and retain output for diagnostics."""
    try:
        return subprocess.run(
            argv,
            cwd=cwd,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
            timeout=timeout,
        )
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise JourneyError(f"command failed to start or timed out: {' '.join(argv)}: {exc}") from exc


def git(repo: Path, *args: str) -> str:
    result = command(["git", *args], repo)
    if result.returncode != 0:
        raise JourneyError(f"git {' '.join(args)} failed:\n{result.stderr.strip()}")
    return result.stdout


def cli(binary: Path, repo: Path, *args: str, expected: int = 0) -> dict[str, Any]:
    result = command([str(binary), *args], repo)
    if result.returncode != expected:
        raise JourneyError(
            f"CLI {' '.join(args)} returned {result.returncode}, expected {expected}:\n"
            f"stdout={result.stdout}\nstderr={result.stderr}"
        )
    if not result.stdout.strip():
        return {}
    try:
        value = json.loads(result.stdout)
    except json.JSONDecodeError as exc:
        raise JourneyError(f"CLI emitted invalid JSON for {' '.join(args)}: {result.stdout}") from exc
    if not isinstance(value, dict):
        raise JourneyError(f"CLI result for {' '.join(args)} is not an object")
    return value


def write_json(path: Path, value: Any) -> None:
    path.write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")


def digest(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def make_repo(root: Path) -> tuple[Path, str, str]:
    repo = root / "owner-repo"
    repo.mkdir()
    git(repo, "init", "--quiet")
    git(repo, "config", "user.name", "delivery-v5-journey")
    git(repo, "config", "user.email", "delivery-v5-journey@example.invalid")
    git(repo, "config", "core.autocrlf", "false")
    # The checked-in attributes apply in disposable successor clones as well.
    # Hashes in the fixture refer to these LF bytes, not native text encoding.
    (repo / ".gitattributes").write_bytes(b"*.txt text eol=lf\n")
    (repo / "first.txt").write_bytes(b"first-base\n")
    (repo / "second.txt").write_bytes(b"second-base\n")
    git(repo, "add", ".gitattributes", "first.txt", "second.txt")
    git(repo, "commit", "--quiet", "-m", "synthetic base")
    commit = git(repo, "rev-parse", "HEAD").strip()
    tree = git(repo, "rev-parse", "HEAD^{tree}").strip()
    return repo, commit, tree


def make_patch(repo: Path, relative: str, replacement: str) -> tuple[bytes, str]:
    path = repo / relative
    original = path.read_bytes()
    path.write_bytes(replacement.encode("utf-8"))
    try:
        patch = git(repo, "diff", "--binary", "--", relative).encode("utf-8")
    finally:
        path.write_bytes(original)
    if not patch or not patch.startswith(b"diff --git "):
        raise JourneyError(f"Git did not produce a patch for {relative}")
    if git(repo, "status", "--porcelain") != "":
        raise JourneyError(f"patch generation left owner tree dirty for {relative}")
    return patch, digest(patch)


def evidence_id(evidence: dict[str, Any]) -> str:
    # workorder uses encoding/json on the Evidence struct. The inspect output
    # preserves that field order, and compact UTF-8 JSON has the same digest.
    raw = json.dumps(evidence, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    return "sha256:" + digest(raw)


def inspect(binary: Path, repo: Path) -> dict[str, Any]:
    result = cli(binary, repo, "workorder", "inspect", "journey", "synthetic-files")
    evidence = result.get("evidence")
    if not isinstance(evidence, dict):
        raise JourneyError("workorder inspect did not return evidence")
    if evidence.get("commit") != git(repo, "rev-parse", "HEAD").strip():
        raise JourneyError("inspect evidence commit is not current base")
    if evidence.get("tree") != git(repo, "rev-parse", "HEAD^{tree}").strip():
        raise JourneyError("inspect evidence tree is not current base")
    return evidence


def check(relative: str, expected_file: bytes) -> dict[str, str]:
    return {
        "id": f"sha256-{relative.replace('/', '-')}",
        "kind": "sha256",
        "command": f"{digest(expected_file)} {relative}",
        "target": TARGET,
    }


def order(
    identifier: str,
    relative: str,
    patch_hash: str,
    expected_file: bytes,
    commit: str,
    *,
    check_override: str | None = None,
    hold: str | None = None,
) -> dict[str, Any]:
    check_value = check(relative, expected_file)
    if check_override is not None:
        check_value["command"] = f"{check_override} {relative}"
    value = {
        "id": identifier,
        "revision": 1,
        "goal": f"apply synthetic {relative} patch",
        "scope": relative,
        "base": commit,
        "ref": identifier,
        "target": TARGET,
        "host": HOST,
        "allowed_files": [relative],
        "method": {"type": "patch", "input_hash": "sha256:" + patch_hash},
        "acceptance": [check_value],
        "resources": {"cpu_seconds": 1, "memory_mb": 32, "disk_mb": 32, "compile_slots": 0},
        "time": {"soft_seconds": 5, "hard_seconds": 20, "no_progress_seconds": 10},
        "cost": {"estimated": 0, "maximum": 0, "per_attempt_estimated": 0, "per_attempt_maximum": 0},
        "attempts": {
            "max_attempts": 1,
            "cost": {"estimated": 0, "maximum": 0, "per_attempt_estimated": 0, "per_attempt_maximum": 0},
            "time": {"soft_seconds": 5, "hard_seconds": 20, "no_progress_seconds": 10},
        },
        "priority": 1,
        "authority": AUTHORITY,
        "requirements": [identifier],
        "source": [relative],
        "writes": [relative],
        "check": f"sha256 {relative}",
        "fallback": "synthetic fixture has no live Blueprint or Gate service",
    }
    if hold is not None:
        value["hold"] = hold
    return value


def draft(
    evidence: dict[str, Any],
    batch: str,
    orders: list[dict[str, Any]],
) -> dict[str, Any]:
    commit = evidence["commit"]
    tree = evidence["tree"]
    return {
        "schema": "legion.workorder.v1",
        "batch": batch,
        "revision": 1,
        "target": TARGET,
        "host": HOST,
        "mode": "scratch",
        "authority": AUTHORITY,
        "source_commit": commit,
        "source_tree": tree,
        "resources": {"cpu_seconds": 2, "memory_mb": 64, "disk_mb": 128, "compile_slots": 0},
        "time": {"soft_seconds": 10, "hard_seconds": 40, "no_progress_seconds": 20},
        "cost": {"estimated": 0, "maximum": 0, "per_attempt_estimated": 0, "per_attempt_maximum": 0},
        "evidence_id": evidence_id(evidence),
        "requirements": [item["id"] for item in orders],
        "orders": orders,
    }


def freeze(binary: Path, repo: Path, draft_path: Path) -> dict[str, Any]:
    result = cli(binary, repo, "workorder", "freeze", "journey", "synthetic-files", str(draft_path))
    if result.get("schema") != "legion.workorder.v1":
        raise JourneyError("workorder freeze did not return a V1 graph")
    return result


def save_input(coordinator: Path, patch: bytes, filename_hash: str | None = None) -> str:
    input_dir = coordinator / "inputs"
    input_dir.mkdir(parents=True, exist_ok=True)
    name = filename_hash or digest(patch)
    (input_dir / f"{name}.patch").write_bytes(patch)
    return name


def start(binary: Path, repo: Path, graph: Path, coordinator: Path, request: str) -> dict[str, Any]:
    return cli(
        binary,
        repo,
        "delivery",
        "start",
        str(graph),
        "--request",
        request,
        "--authority",
        AUTHORITY,
        "--budget-micros",
        "0",
        "--dir",
        str(coordinator),
    )


def control(binary: Path, repo: Path, action: str, run_id: str, coordinator: Path) -> dict[str, Any]:
    return cli(binary, repo, "delivery", action, run_id, "--dir", str(coordinator))


def amend(binary: Path, repo: Path, run_id: str, graph: Path, coordinator: Path) -> dict[str, Any]:
    return cli(
        binary,
        repo,
        "delivery",
        "amend",
        run_id,
        "--graph",
        str(graph),
        "--expected",
        "1",
        "--authority",
        AUTHORITY,
        "--dir",
        str(coordinator),
    )


def supervise(binary: Path, repo: Path, run_id: str, coordinator: Path) -> dict[str, Any]:
    return cli(binary, repo, "delivery", "supervise", run_id, "--dir", str(coordinator))


def windows_argv(command_line: str) -> list[str]:
    """Use Windows' own quoting rules, not POSIX shell splitting."""
    import ctypes
    from ctypes import wintypes

    parse = ctypes.windll.shell32.CommandLineToArgvW
    parse.argtypes = [wintypes.LPCWSTR, ctypes.POINTER(ctypes.c_int)]
    parse.restype = ctypes.POINTER(wintypes.LPWSTR)
    free = ctypes.windll.kernel32.LocalFree
    free.argtypes = [ctypes.c_void_p]
    free.restype = ctypes.c_void_p
    count = ctypes.c_int()
    argv = parse(command_line, ctypes.byref(count))
    if not argv:
        raise JourneyError("BLOCKED: Windows command-line identity unavailable")
    try:
        return [argv[i] for i in range(count.value)]
    finally:
        free(argv)


def windows_supervisors(binary: Path, run_id: str, coordinator: Path, *,
                        verbs: tuple[str, ...] = ("supervise",),
                        timeout: float = 10) -> list[dict[str, Any]]:
    """Read only candidates whose exact executable and unique run ID match."""
    shell = shutil.which("powershell.exe")
    if not shell:
        raise JourneyError("BLOCKED: Windows process identity requires PowerShell CIM")
    env = dict(os.environ, LEGION_FIXTURE_BINARY=str(binary), LEGION_FIXTURE_RUN=run_id)
    result = subprocess.run(
        [shell, "-NoProfile", "-NonInteractive", "-Command",
         "$ErrorActionPreference='Stop';"
         "$name=[IO.Path]::GetFileName($env:LEGION_FIXTURE_BINARY);"
         "$filter=\"Name='$name'\";"
         "$rows=@(Get-CimInstance Win32_Process -Filter $filter | Where-Object {"
         "$_.ExecutablePath -ieq $env:LEGION_FIXTURE_BINARY -and "
         "$_.CommandLine -and $_.CommandLine.Contains($env:LEGION_FIXTURE_RUN)"
         "} | ForEach-Object { @{pid=$_.ProcessId; command=$_.CommandLine;"
         "created=[string]$_.CreationDate.ToFileTimeUtc()} });"
         "ConvertTo-Json -InputObject $rows -Compress"],
        text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        check=False, timeout=timeout, env=env,
    )
    if result.returncode != 0:
        raise JourneyError(f"BLOCKED: Windows supervisor identity inspection failed: {result.stderr.strip()}")
    try:
        rows = json.loads(result.stdout)
    except json.JSONDecodeError as exc:
        raise JourneyError("BLOCKED: Windows process identity response unavailable") from exc
    found = []
    for row in rows:
        argv = windows_argv(row["command"])
        if (len(argv) == 6 and Path(argv[0]).resolve() == binary
                and argv[1] == "delivery" and argv[2] in verbs and argv[3] == run_id
                and argv[4] == "--dir" and Path(argv[5]).resolve() == coordinator.resolve()):
            found.append(row)
    return found


def windows_db_released(path: Path) -> bool:
    """Nonmutating exclusive-open probe: sharing violations are not success."""
    import ctypes
    from ctypes import wintypes

    k32 = ctypes.WinDLL("kernel32", use_last_error=True)
    open_file = k32.CreateFileW
    open_file.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD,
                          ctypes.c_void_p, wintypes.DWORD, wintypes.DWORD, wintypes.HANDLE]
    open_file.restype = wintypes.HANDLE
    k32.CloseHandle.argtypes = [wintypes.HANDLE]
    k32.CloseHandle.restype = wintypes.BOOL
    # GENERIC_READ, no sharing, OPEN_EXISTING; do not change the DB or its data.
    handle = open_file(str(path), 0x80000000, 0, None, 3, 0x80, None)
    if handle == ctypes.c_void_p(-1).value:
        code = ctypes.get_last_error()
        if code in (32, 33):  # ERROR_SHARING_VIOLATION / ERROR_LOCK_VIOLATION
            return False
        raise JourneyError(f"cannot verify fixture DB release: Windows error {code}")
    if not k32.CloseHandle(handle):
        raise JourneyError("cannot close fixture DB release probe")
    return True


def wait_windows_fixture_exit(binary: Path, run_id: str, coordinator: Path) -> None:
    """Terminal SQL state may precede watcher exit and Windows handle release."""
    if os.name != "nt":
        return
    deadline = time.monotonic() + 10
    last = []
    while time.monotonic() < deadline:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            break
        try:
            # The watcher can spawn one replacement supervisor. Wait for both,
            # matched by exact binary, command, run ID and fixture directory.
            last = windows_supervisors(binary, run_id, coordinator,
                                       verbs=("watch", "supervise"), timeout=remaining)
        except subprocess.TimeoutExpired as exc:
            raise JourneyError("fixture watcher/supervisor exit inspection timed out") from exc
        if not last and windows_db_released(coordinator / "delivery.db"):
            return
        time.sleep(min(0.05, max(0, deadline - time.monotonic())))
    raise JourneyError(f"fixture watcher/supervisor or DB handle did not exit/release: {last}")


class WindowsOwnedProcess:
    """Hold a native process handle after verifying image and creation identity."""

    def __init__(self, pid: int, image: Path, created: int, *, terminate: bool, tolerance: int = 0):
        import ctypes
        from ctypes import wintypes

        self.ctypes = ctypes
        self.k32 = ctypes.WinDLL("kernel32", use_last_error=True)
        k = self.k32
        k.OpenProcess.argtypes = [wintypes.DWORD, wintypes.BOOL, wintypes.DWORD]
        k.OpenProcess.restype = wintypes.HANDLE
        k.CloseHandle.argtypes = [wintypes.HANDLE]
        k.CloseHandle.restype = wintypes.BOOL
        k.GetProcessTimes.argtypes = [wintypes.HANDLE] + [ctypes.POINTER(wintypes.FILETIME)] * 4
        k.GetProcessTimes.restype = wintypes.BOOL
        k.QueryFullProcessImageNameW.argtypes = [wintypes.HANDLE, wintypes.DWORD,
                                                 wintypes.LPWSTR, ctypes.POINTER(wintypes.DWORD)]
        k.QueryFullProcessImageNameW.restype = wintypes.BOOL
        k.TerminateProcess.argtypes = [wintypes.HANDLE, wintypes.UINT]
        k.TerminateProcess.restype = wintypes.BOOL
        k.WaitForSingleObject.argtypes = [wintypes.HANDLE, wintypes.DWORD]
        k.WaitForSingleObject.restype = wintypes.DWORD
        rights = 0x1000 | 0x100000 | (0x0001 if terminate else 0)
        self.handle = k.OpenProcess(rights, False, pid)
        if not self.handle:
            raise JourneyError("BLOCKED: cannot open fixture-owned process handle")
        try:
            times = [wintypes.FILETIME() for _ in range(4)]
            if not k.GetProcessTimes(self.handle, *(ctypes.byref(t) for t in times)):
                raise JourneyError("BLOCKED: cannot verify process creation identity")
            actual = (times[0].dwHighDateTime << 32) | times[0].dwLowDateTime
            length = wintypes.DWORD(32768)
            buffer = ctypes.create_unicode_buffer(length.value)
            if not k.QueryFullProcessImageNameW(self.handle, 0, buffer, ctypes.byref(length)):
                raise JourneyError("BLOCKED: cannot verify process image")
            if abs(actual - created) > tolerance or Path(buffer.value).resolve() != image.resolve():
                raise JourneyError("BLOCKED: fixture process identity changed; no signal sent")
            if self.exited(0):
                raise JourneyError("fixture process exited before interruption")
        except BaseException:
            self.close()
            raise

    def exited(self, milliseconds: int) -> bool:
        return self.k32.WaitForSingleObject(self.handle, milliseconds) == 0

    def kill(self) -> None:
        # 137 is distinguishable from the watcher's normal refuse (1/2).
        if not self.k32.TerminateProcess(self.handle, 137) or not self.exited(5000):
            raise JourneyError("fixture process did not terminate")

    def close(self) -> None:
        if self.handle:
            self.k32.CloseHandle(self.handle)
            self.handle = None

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        self.close()


def supervisor_pids(binary: Path, run_id: str, coordinator: Path) -> list[int]:
    """Return only detached supervisors for this fixture run."""
    result = subprocess.run(
        ["ps", "-axww", "-o", "pid=,command="],
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
        timeout=5,
    )
    if result.returncode != 0:
        raise JourneyError(f"cannot inspect detached supervisor: {result.stderr.strip()}")
    pids: list[int] = []
    for line in result.stdout.splitlines():
        fields = line.strip().split(None, 1)
        if len(fields) != 2:
            continue
        pid_text, command_line = fields
        if command_line != f"{binary} delivery supervise {run_id} --dir {coordinator}":
            continue
        try:
            pids.append(int(pid_text))
        except ValueError:
            continue
    return pids


def kill_fixture_supervisors(binary: Path, run_id: str, coordinator: Path) -> list[int]:
    if os.name == "nt":
        rows = windows_supervisors(binary, run_id, coordinator)
        if len(rows) != 1:
            raise JourneyError("BLOCKED: cannot identify exactly one detached Windows fixture supervisor")
        row = rows[0]
        pid = int(row["pid"])
        # CIM timestamps may be rounded to a microsecond; the kernel process
        # handle checks that creation time (within one microsecond) and exact
        # executable before a signal is sent. The handle pins the identity.
        with WindowsOwnedProcess(pid, binary, int(row["created"]), terminate=True, tolerance=10) as process:
            process.kill()
        return [pid]

    pids = supervisor_pids(binary, run_id, coordinator)
    if len(pids) != 1:
        raise JourneyError(
            "could not observe a detached supervisor for the leased fixture run; "
            "the run may have completed before interruption"
        )
    pid = pids[0]
    # Recheck the exact unique fixture identity immediately before signalling.
    if supervisor_pids(binary, run_id, coordinator) != pids:
        raise JourneyError("fixture supervisor identity changed before interruption")
    try:
        os.kill(pid, signal.SIGKILL)
    except ProcessLookupError as exc:
        raise JourneyError("fixture supervisor exited before interruption") from exc
    deadline = time.monotonic() + 5
    while time.monotonic() < deadline and pid in supervisor_pids(binary, run_id, coordinator):
        time.sleep(0.02)
    remaining = supervisor_pids(binary, run_id, coordinator)
    if pid in remaining:
        raise JourneyError(f"detached supervisor did not stop after SIGKILL: {remaining}")
    return pids


def status(binary: Path, repo: Path, run_id: str, coordinator: Path) -> dict[str, Any]:
    return cli(binary, repo, "delivery", "status", run_id, "--dir", str(coordinator))


def wait_for(binary: Path, repo: Path, run_id: str, coordinator: Path, predicate: Any) -> dict[str, Any]:
    deadline = time.monotonic() + TIMEOUT_SECONDS
    last: dict[str, Any] = {}
    while time.monotonic() < deadline:
        last = status(binary, repo, run_id, coordinator)
        if predicate(last):
            return last
        time.sleep(0.1)
    raise JourneyError(f"timed out waiting for run {run_id}: {json.dumps(last, sort_keys=True)}")


def cancel(binary: Path, repo: Path, run_id: str, coordinator: Path) -> None:
    cli(binary, repo, "delivery", "cancel", run_id, "--dir", str(coordinator))
    wait_for(binary, repo, run_id, coordinator, lambda report: report.get("run", {}).get("status") == "cancelled")


def assert_owner_unchanged(repo: Path, commit: str) -> None:
    if git(repo, "status", "--porcelain") != "":
        raise JourneyError("owner checkout became dirty")
    if git(repo, "rev-parse", "HEAD").strip() != commit:
        raise JourneyError("owner HEAD changed")


def assert_closed_with_two_proofs(report: dict[str, Any]) -> None:
    run = report.get("run", {})
    orders = report.get("orders", [])
    if run.get("status") != "closed" or len(orders) != 2:
        raise JourneyError(f"successful journey did not close with two orders: {json.dumps(report, sort_keys=True)}")
    for item in orders:
        if item.get("status") != "passed" or item.get("proved") != "integrated" or not item.get("proof") or not item.get("receipt"):
            raise JourneyError(f"order lacks integrated proof: {json.dumps(item, sort_keys=True)}")


def assert_failed_closed(report: dict[str, Any], order_id: str) -> None:
    run = report.get("run", {})
    orders = {item.get("id"): item for item in report.get("orders", [])}
    item = orders.get(order_id, {})
    if run.get("status") == "closed" or item.get("status") == "passed":
        raise JourneyError(f"failed independent proof was accepted: {json.dumps(report, sort_keys=True)}")
    if item.get("status") != "refused":
        raise JourneyError(f"failed independent proof did not fail closed: {json.dumps(report, sort_keys=True)}")


def run_operator_controls(
    binary: Path,
    repo: Path,
    root: Path,
    evidence: dict[str, Any],
    commit: str,
    first_patch: bytes,
    first_hash: str,
) -> None:
    """Exercise pause, amend, resume, cancel and explicit supervisor replay."""
    held_draft = root / "controls-held-draft.json"
    held_document = draft(
        evidence,
        "delivery-v5-controls",
        [order("controlled", "first.txt", first_hash, b"first-good\n", commit, hold="operator hold")],
    )
    write_json(held_draft, held_document)
    held_graph = root / "controls-held-graph.json"
    write_json(held_graph, freeze(binary, repo, held_draft))

    coordinator = root / "coordinator-controls"
    save_input(coordinator, first_patch)
    started = start(binary, repo, held_graph, coordinator, "delivery-v5-controls-request")
    run_id = started.get("run", {}).get("id")
    if not run_id:
        raise JourneyError("operator-control start did not return a run ID")

    paused = control(binary, repo, "pause", run_id, coordinator)
    if paused.get("run", {}).get("status") != "paused":
        raise JourneyError(f"pause did not persist paused state: {json.dumps(paused, sort_keys=True)}")

    amended_document = json.loads(json.dumps(held_document))
    amended_document["revision"] = 2
    amended_document["orders"][0]["revision"] = 2
    amended_document["orders"][0].pop("hold", None)
    amended_draft = root / "controls-amended-draft.json"
    write_json(amended_draft, amended_document)
    amended_graph = root / "controls-amended-graph.json"
    write_json(amended_graph, freeze(binary, repo, amended_draft))
    amended = amend(binary, repo, run_id, amended_graph, coordinator)
    if amended.get("run", {}).get("planRevision") != 2:
        raise JourneyError(f"amend did not advance plan revision: {json.dumps(amended, sort_keys=True)}")
    resumed = control(binary, repo, "resume", run_id, coordinator)
    if resumed.get("run", {}).get("status") not in {"ready", "running", "closed"}:
        raise JourneyError(f"resume did not reopen run: {json.dumps(resumed, sort_keys=True)}")
    closed = wait_for(binary, repo, run_id, coordinator, lambda report: report.get("run", {}).get("status") == "closed")
    if closed.get("run", {}).get("status") != "closed" or not closed.get("orders"):
        raise JourneyError(f"amended run did not close: {json.dumps(closed, sort_keys=True)}")
    if closed["orders"][0].get("status") != "passed" or closed["orders"][0].get("proved") != "integrated":
        raise JourneyError(f"amended order lacks integrated proof: {json.dumps(closed, sort_keys=True)}")

    replay_before = status(binary, repo, run_id, coordinator)
    replay_after = supervise(binary, repo, run_id, coordinator)
    if replay_after.get("run", {}).get("status") != "closed" or replay_after.get("run", {}).get("id") != run_id:
        raise JourneyError(f"supervisor replay changed closed run: {json.dumps(replay_after, sort_keys=True)}")
    if replay_after.get("orders") != replay_before.get("orders"):
        raise JourneyError("supervisor replay changed terminal receipts")

    cancel_coordinator = root / "coordinator-cancel"
    cancel_start = start(binary, repo, held_graph, cancel_coordinator, "delivery-v5-cancel-request")
    cancel_id = cancel_start.get("run", {}).get("id")
    if not cancel_id:
        raise JourneyError("cancel-control start did not return a run ID")
    cancel_report = control(binary, repo, "cancel", cancel_id, cancel_coordinator)
    if cancel_report.get("run", {}).get("status") not in {"cancel_pending", "cancelled"}:
        raise JourneyError(f"cancel did not persist cancellation state: {json.dumps(cancel_report, sort_keys=True)}")
    cancelled = wait_for(binary, repo, cancel_id, cancel_coordinator, lambda report: report.get("run", {}).get("status") == "cancelled")
    if any(item.get("status") == "passed" for item in cancelled.get("orders", [])):
        raise JourneyError(f"cancelled run accepted an order: {json.dumps(cancelled, sort_keys=True)}")
    cancelled_replay = supervise(binary, repo, cancel_id, cancel_coordinator)
    if cancelled_replay.get("run", {}).get("status") != "cancelled":
        raise JourneyError(f"cancelled replay changed terminal state: {json.dumps(cancelled_replay, sort_keys=True)}")


def windows_delay_wrapper(root: Path, tools: Path, marker: Path, repo: Path, real_git: str) -> None:
    """Use an already installed console launcher; no tool install or compile."""
    try:
        from pip._vendor.distlib.scripts import ScriptMaker
    except ImportError as exc:
        raise JourneyError("BLOCKED: installed Python has no Windows console launcher for the fixture") from exc
    # Go's direct process launcher needs an executable, not a .cmd wrapper.
    # The vendored console stub starts this synthetic Python script in its
    # own child process; its exact creation identity is recorded before waiting.
    source = root / "git.py"
    source.write_bytes((
        "#!/usr/bin/env python3\n"
        "import ctypes, json, os, subprocess, sys, time\n"
        "from ctypes import wintypes\n"
        "from pathlib import Path\n"
        f"ROOT = Path({str(root)!r})\n"
        f"MARKER = Path({str(marker)!r})\n"
        f"REPO = Path({str(repo)!r})\n"
        f"GIT = {real_git!r}\n"
        "args = sys.argv[1:]\n"
        "if 'clone' in args and len(args) >= 3 and Path(args[-2]).resolve() == REPO.resolve() "
        "and Path(args[-1]).resolve().is_relative_to(ROOT.resolve()):\n"
        "    try:\n"
        "        MARKER.mkdir()\n"
        "    except FileExistsError:\n"
        "        pass\n"
        "    else:\n"
        "        k32 = ctypes.WinDLL('kernel32', use_last_error=True)\n"
        "        k32.GetCurrentProcess.restype = wintypes.HANDLE\n"
        "        k32.GetProcessTimes.argtypes = [wintypes.HANDLE] + [ctypes.POINTER(wintypes.FILETIME)] * 4\n"
        "        k32.GetProcessTimes.restype = wintypes.BOOL\n"
        "        times = [wintypes.FILETIME() for _ in range(4)]\n"
        "        if not k32.GetProcessTimes(k32.GetCurrentProcess(), *(ctypes.byref(t) for t in times)):\n"
        "            sys.exit(2)\n"
        "        created = (times[0].dwHighDateTime << 32) | times[0].dwLowDateTime\n"
        "        tmp = MARKER / 'owned.tmp'\n"
        "        tmp.write_text(json.dumps({'pid': os.getpid(), 'created': created, 'image': sys.executable, "
        "'source': args[-2], 'destination': args[-1]}), encoding='utf-8')\n"
        "        tmp.replace(MARKER / 'owned.json')\n"
        "        time.sleep(60)\n"
        "        sys.exit(1)\n"
        "sys.exit(subprocess.call([GIT, *args]))\n"
    ).encode("utf-8"))
    maker = ScriptMaker(str(root), str(tools))
    maker.executable = sys.executable
    try:
        maker.make(source.name)
    except Exception as exc:
        raise JourneyError("BLOCKED: Windows fixture console launcher generation failed") from exc
    exe = tools / "git.exe"
    if not exe.is_file():
        raise JourneyError("BLOCKED: Windows fixture console launcher was not produced")


def marker_ready(marker: Path) -> bool:
    return (marker / "owned.json").is_file() if os.name == "nt" else marker.exists()


@contextmanager
def observe_owned_windows_clone(marker: Path, repo: Path, root: Path):
    if os.name != "nt":
        yield
        return
    try:
        record = json.loads((marker / "owned.json").read_text(encoding="utf-8"))
        image = Path(record["image"]).resolve()
        if (image != Path(sys.executable).resolve()
                or Path(record["source"]).resolve() != repo.resolve()
                or not Path(record["destination"]).resolve().is_relative_to(root.resolve())):
            raise JourneyError("BLOCKED: interrupted clone does not identify the synthetic fixture")
        process = WindowsOwnedProcess(int(record["pid"]), image, int(record["created"]), terminate=True)
    except (OSError, ValueError, KeyError) as exc:
        raise JourneyError("BLOCKED: cannot verify the exact delayed Windows clone child") from exc
    with process:
        started_at = time.monotonic()
        try:
            yield
            # The worker deadline is 20s and the shim sleeps for 60s. A
            # timeout or normal sleep exit cannot count as prompt cancellation.
            if not process.exited(5000) or time.monotonic() - started_at >= 15:
                raise JourneyError("Windows fixture clone child survived prompt interruption/cancellation")
        finally:
            # Cleanup only via the already verified, held native handle. A
            # failed assertion stays failed, not a claimed runtime cleanup.
            if not process.exited(0):
                process.kill()


def run_kill_recovery(binary: Path, root: Path) -> None:
    """Kill the real detached supervisor while its patch lease is active."""
    recovery_root = root / "recovery-fixture"
    recovery_root.mkdir()
    repo, _, _ = make_repo(recovery_root)
    before, after = "base\n", "changed\n"
    (repo / "slow.txt").write_bytes(before.encode("utf-8"))
    git(repo, "add", "slow.txt")
    git(repo, "commit", "--quiet", "-m", "synthetic recovery base")
    commit = git(repo, "rev-parse", "HEAD").strip()
    evidence = inspect(binary, repo)
    patch, patch_hash = make_patch(repo, "slow.txt", after)
    coordinator = root / "coordinator-kill-recovery"
    save_input(coordinator, patch)
    draft_path = root / "kill-recovery-draft.json"
    write_json(
        draft_path,
        draft(evidence, "delivery-v5-kill-recovery", [order("recover", "slow.txt", patch_hash, after.encode(), commit)]),
    )
    graph_path = root / "kill-recovery-graph.json"
    write_json(graph_path, freeze(binary, repo, draft_path))
    # Delay only the first clone, after the lease is durable. A faster host
    # must not finish before interruption. Recovery uses the real Git command.
    tools = root / "tools"
    tools.mkdir()
    marker = root / "interrupted-clone"
    real_git = shutil.which("git")
    if not real_git:
        raise JourneyError("missing Git")
    if os.name == "nt":
        windows_delay_wrapper(root, tools, marker, repo, real_git)
    else:
        wrapper = tools / "git"
        wrapper.write_text(
            "#!/bin/sh\n"
            f'if [ "$5" = clone ] && mkdir {shlex.quote(str(marker))} 2>/dev/null; then\n'
            '  sleep 3\n  exit 1\nfi\n'
            f'exec {shlex.quote(real_git)} "$@"\n', encoding="utf-8",
        )
        wrapper.chmod(0o700)
    old_path = os.environ["PATH"]
    try:
        os.environ["PATH"] = str(tools) + os.pathsep + old_path
        started = start(binary, repo, graph_path, coordinator, "delivery-v5-kill-recovery-request")
    finally:
        os.environ["PATH"] = old_path
    run_id = started.get("run", {}).get("id")
    if not run_id:
        raise JourneyError("kill-recovery start did not return a run ID")

    interrupted: dict[str, Any] | None = None
    deadline = time.monotonic() + TIMEOUT_SECONDS
    while time.monotonic() < deadline:
        observed = status(binary, repo, run_id, coordinator)
        order_reports = observed.get("orders", [])
        if marker_ready(marker) and order_reports and order_reports[0].get("status") in {"leased", "running"}:
            with observe_owned_windows_clone(marker, repo, root):
                kill_fixture_supervisors(binary, run_id, coordinator)
            interrupted = observed
            break
        if observed.get("run", {}).get("status") == "closed":
            raise JourneyError("recovery fixture completed before detached supervisor interruption")
        time.sleep(0.01)
    if interrupted is None:
        raise JourneyError("timed out waiting for an active lease before detached supervisor interruption")
    if interrupted.get("run", {}).get("status") == "closed":
        raise JourneyError("killed supervisor left a closed run without proving recovery")
    interrupted_orders = interrupted.get("orders", [])
    if not interrupted_orders or interrupted_orders[0].get("status") not in {"leased", "running"}:
        raise JourneyError(f"interruption did not leave a recoverable lease: {json.dumps(interrupted, sort_keys=True)}")
    if interrupted_orders[0].get("proof") or interrupted_orders[0].get("receipt"):
        raise JourneyError("interrupted lease already had an accepted receipt")

    recovered = wait_for(binary, repo, run_id, coordinator, lambda report: report.get("run", {}).get("status") == "closed")
    if "reattaching once" not in (coordinator / f"{run_id}.log").read_text(encoding="utf-8"):
        raise JourneyError("watchdog did not observe the killed process")
    if recovered["orders"][0]["generation"] <= interrupted_orders[0]["generation"]:
        raise JourneyError("recovered attempt did not fence the interrupted generation")
    if recovered.get("run", {}).get("status") != "closed":
        raise JourneyError(f"supervisor restart did not close recovery run: {json.dumps(recovered, sort_keys=True)}")
    recovered_orders = recovered.get("orders", [])
    if len(recovered_orders) != 1 or recovered_orders[0].get("status") != "passed" or recovered_orders[0].get("proved") != "integrated":
        raise JourneyError(f"recovered order lacks integrated proof: {json.dumps(recovered, sort_keys=True)}")
    receipt = recovered_orders[0].get("receipt")
    proof = recovered_orders[0].get("proof")
    if not receipt or not proof:
        raise JourneyError("recovered order has no durable receipt/proof identity")

    replayed = supervise(binary, repo, run_id, coordinator)
    if replayed.get("orders") != recovered_orders:
        raise JourneyError("supervisor restart/replay changed the accepted receipt")
    history_path = root / "kill-recovery-history.json"
    cli(
        binary,
        repo,
        "delivery-history",
        "snapshot",
        "--home",
        str(coordinator),
        "--generation",
        "kill-recovery",
        "--out",
        str(history_path),
    )
    history = json.loads(history_path.read_text(encoding="utf-8"))
    settled = [event for event in history.get("events", []) if event.get("kind") == "arcane.order.settled"]
    if len(settled) != 1:
        raise JourneyError(f"recovery accepted duplicate settlement: {settled}")
    if git(repo, "status", "--porcelain") != "" or git(repo, "rev-parse", "HEAD").strip() != commit:
        raise JourneyError("kill/recovery changed the owner checkout")
    wait_windows_fixture_exit(binary, run_id, coordinator)


    # An order is cancelled while the first order still owns the integration
    # lock. Cancelling the whole run must then settle both without admission.
    if os.name == "nt":
        (marker / "owned.json").unlink()
    marker.rmdir()
    state = root / "active-cancel"
    save_input(state, patch)
    other, other_hash = make_patch(repo, "second.txt", "should-never-run\n")
    save_input(state, other)
    work = [order("active", "slow.txt", patch_hash, after.encode(), commit),
            order("waiting", "second.txt", other_hash, b"should-never-run\n", commit)]
    write_json(draft_path, draft(evidence, "active-cancel", work))
    write_json(graph_path, freeze(binary, repo, draft_path))
    try:
        os.environ["PATH"] = str(tools) + os.pathsep + old_path
        active_id = start(binary, repo, graph_path, state, "active-cancel")["run"]["id"]
    finally:
        os.environ["PATH"] = old_path
    wait_for(binary, repo, active_id, state, lambda report: marker_ready(marker)
             and any(o["id"] == "active" and o["status"] in {"leased", "running"} for o in report["orders"]))
    with observe_owned_windows_clone(marker, repo, root):
        cli(binary, repo, "delivery", "cancel", active_id, "--order", "waiting", "--dir", str(state))
        cancel(binary, repo, active_id, state)
    final = status(binary, repo, active_id, state)
    # The deliberately interrupted clone may retain a refusal receipt.
    # Neither order can have a passing milestone or an accepted candidate.
    orders = {o["id"]: o for o in final["orders"]}
    if (set(orders) != {"active", "waiting"}
            or any(o.get("proved") or o.get("candidate") for o in final["orders"])
            or orders["active"]["status"] not in {"blocked", "refused"}
            or orders["waiting"]["status"] != "blocked"
            or orders["waiting"]["attempt"] != 0
            or orders["waiting"].get("receipt")):
        raise JourneyError(f"active cancellation left work outstanding: {final}")
    assert_owner_unchanged(repo, commit)
    wait_windows_fixture_exit(binary, active_id, state)


@contextmanager
def fixture_git_environment():
    """Do not inherit user Git hooks, config or environment into fixture Git."""
    original = {key: value for key, value in os.environ.items() if key.upper().startswith("GIT_")}
    try:
        for key in original:
            os.environ.pop(key, None)
        os.environ.update({
            "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_CONFIG_GLOBAL": os.devnull,
            "GIT_CONFIG_SYSTEM": os.devnull,
            "GIT_TEMPLATE_DIR": os.devnull,
            "GIT_TERMINAL_PROMPT": "0",
            "GIT_CONFIG_COUNT": "1",
            "GIT_CONFIG_KEY_0": "core.autocrlf",
            "GIT_CONFIG_VALUE_0": "false",
        })
        yield
    finally:
        for key in list(os.environ):
            if key.upper().startswith("GIT_"):
                del os.environ[key]
        os.environ.update(original)


def run_journey(binary: Path) -> None:
    with fixture_git_environment(), tempfile.TemporaryDirectory(prefix="legion-delivery-v5-") as temp:
        root = Path(temp)
        repo, commit, tree = make_repo(root)
        evidence = inspect(binary, repo)
        if evidence["commit"] != commit or evidence["tree"] != tree:
            raise JourneyError("synthetic base differs from inspected base")

        first_good = b"first-good\n"
        second_good = b"second-good\n"
        first_patch, first_hash = make_patch(repo, "first.txt", first_good.decode())
        second_patch, second_hash = make_patch(repo, "second.txt", second_good.decode())
        coordinator = root / "coordinator-success"
        save_input(coordinator, first_patch)
        save_input(coordinator, second_patch)

        success_draft = root / "success-draft.json"
        write_json(
            success_draft,
            draft(
                evidence,
                "delivery-v5-success",
                [
                    order("first", "first.txt", first_hash, first_good, commit),
                    order("second", "second.txt", second_hash, second_good, commit),
                ],
            ),
        )
        success_graph = root / "success-graph.json"
        write_json(success_graph, freeze(binary, repo, success_draft))
        initial = start(binary, repo, success_graph, coordinator, "delivery-v5-success-request")
        run_id = initial.get("run", {}).get("id")
        if not run_id:
            raise JourneyError("delivery start did not return a run ID")
        duplicate = start(binary, repo, success_graph, coordinator, "delivery-v5-success-request")
        if duplicate.get("run", {}).get("id") != run_id:
            raise JourneyError("duplicate start created a second run")
        closed = wait_for(binary, repo, run_id, coordinator, lambda report: report.get("run", {}).get("status") == "closed")
        assert_closed_with_two_proofs(closed)
        assert_owner_unchanged(repo, commit)
        run_operator_controls(binary, repo, root, evidence, commit, first_patch, first_hash)
        if os.name not in {"posix", "nt"}:
            raise JourneyError("BLOCKED: fixture process interruption is not supported on this host")
        run_kill_recovery(binary, root)

        # Read the actual local journal from the detached supervisor. Two
        # imports must recover one receipt from the disposable history sink.
        batch, ledger = root / "history.json", root / "ledger.json"
        cli(binary, repo, "delivery-history", "snapshot", "--home", str(coordinator),
            "--generation", "fixture-1", "--out", str(batch))
        history = json.loads(batch.read_text())
        kinds = [event["kind"] for event in history.get("events", [])]
        if kinds.count("arcane.run.started") != 1 or kinds.count("arcane.order.settled") != 2:
            raise JourneyError(f"wrong observation count: {kinds}")
        imports = [cli(binary, repo, "delivery-history", "import", str(batch),
                       "--ledger", str(ledger)) for _ in range(2)]
        if any(not item["local_only"] or not item["parity"]["complete"]
               or item["receipt"]["rows"] != 3 for item in imports):
            raise JourneyError(f"local history parity failed: {imports}")
        if imports[0]["receipt"]["receipt_id"] != imports[1]["receipt"]["receipt_id"]:
            raise JourneyError("duplicate import replaced the local receipt")
        invalid = root / "invalid-history.json"
        history["events"].pop()
        write_json(invalid, history)
        cli(binary, repo, "delivery-history", "parity", str(batch), str(invalid), expected=1)

        wrong_coordinator = root / "coordinator-wrong-digest"
        wrong_name = "0" * 64
        save_input(wrong_coordinator, second_patch, wrong_name)
        wrong_draft = root / "wrong-digest-draft.json"
        wrong_order = order("wrong-digest", "second.txt", wrong_name, second_good, commit)
        write_json(wrong_draft, draft(evidence, "delivery-v5-wrong-digest", [wrong_order]))
        wrong_graph = root / "wrong-digest-graph.json"
        write_json(wrong_graph, freeze(binary, repo, wrong_draft))
        wrong_start = start(binary, repo, wrong_graph, wrong_coordinator, "delivery-v5-wrong-digest-request")
        wrong_id = wrong_start.get("run", {}).get("id")
        if not wrong_id:
            raise JourneyError("wrong-digest start did not return a run ID")
        wrong_report = wait_for(
            binary,
            repo,
            wrong_id,
            wrong_coordinator,
            lambda report: any(item.get("status") == "refused" for item in report.get("orders", [])),
        )
        assert_failed_closed(wrong_report, "wrong-digest")
        cancel(binary, repo, wrong_id, wrong_coordinator)

        failed_coordinator = root / "coordinator-failed-check"
        save_input(failed_coordinator, second_patch)
        failed_draft = root / "failed-check-draft.json"
        failed_order = order("failed-check", "second.txt", second_hash, b"second-expected-but-not-produced\n", commit)
        write_json(failed_draft, draft(evidence, "delivery-v5-failed-check", [failed_order]))
        failed_graph = root / "failed-check-graph.json"
        write_json(failed_graph, freeze(binary, repo, failed_draft))
        failed_start = start(binary, repo, failed_graph, failed_coordinator, "delivery-v5-failed-check-request")
        failed_id = failed_start.get("run", {}).get("id")
        if not failed_id:
            raise JourneyError("failed-check start did not return a run ID")
        failed_report = wait_for(
            binary,
            repo,
            failed_id,
            failed_coordinator,
            lambda report: any(item.get("status") == "refused" for item in report.get("orders", [])),
        )
        assert_failed_closed(failed_report, "failed-check")
        cancel(binary, repo, failed_id, failed_coordinator)
        assert_owner_unchanged(repo, commit)

    print(
        "delivery-v5 offline journey passed: two integrated proofs, idempotent start, "
        "pause/amend/resume, cancel, supervisor replay, local history parity, "
        "detached supervisor kill/automatic restart with one settlement, live cancellation, "
        "wrong digest and failed check refused"
    )


def run_platform_journey(binary: Path) -> None:
    """Exercise native process/lifecycle paths without rerunning the full suite."""
    if os.name not in {"posix", "nt"}:
        raise JourneyError("BLOCKED: fixture process interruption is not supported on this host")
    with fixture_git_environment(), tempfile.TemporaryDirectory(prefix="legion-delivery-v5-platform-") as temp:
        run_kill_recovery(binary, Path(temp))
    print(
        f"delivery-v5 platform-only journey passed on {sys.platform}: "
        "actual Legion detached supervisor interruption, automatic restart with one settlement, "
        "generation fencing, active/queued cancellation and unchanged checkout; "
        "full offline qualification and benchmark not repeated"
    )


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cli", type=Path, help="Gate-produced Legion CLI binary")
    parser.add_argument(
        "--platform-only",
        action="store_true",
        help="Only native detached-supervisor interruption/recovery and active cancellation",
    )
    args = parser.parse_args(argv)
    binary = args.cli.expanduser().resolve()
    if not binary.is_file() or not os.access(binary, os.X_OK):
        parser.error(f"CLI is not an executable file: {binary}")
    try:
        if args.platform_only:
            run_platform_journey(binary)
        else:
            run_journey(binary)
    except JourneyError as exc:
        print(f"delivery-v5 journey failed: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
