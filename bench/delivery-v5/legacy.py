"""Check the actual 1.0.39 CLI and inspect its Commit alias without invoking that skill."""

import argparse
import os
from pathlib import Path
import subprocess
import tempfile


def check(binary: Path, alias: Path) -> None:
    text = alias.read_text(encoding="utf-8")
    if 'Alias of `legion:commit`' not in text or 'disable-model-invocation: true' not in text:
        raise ValueError("expected the legacy Commit alias")
    with tempfile.TemporaryDirectory(prefix="legion-old-client-") as tmp:
        root = Path(tmp)
        repo = root / "repo"
        repo.mkdir()
        env = {"HOME": tmp, "USERPROFILE": tmp, "PATH": os.defpath,
               "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}

        def run(*args: str) -> subprocess.CompletedProcess[str]:
            return subprocess.run(args, cwd=repo, env=env, text=True, capture_output=True, timeout=10)

        version = run(str(binary), "--version")
        if version.returncode or version.stdout.strip() != "legion 1.0.39":
            raise ValueError("expected the 1.0.39 CLI")
        run("git", "init", "-q").check_returncode()
        (repo / "untouched").write_text("uncommitted fixture\n", encoding="utf-8")
        run("git", "add", "untouched").check_returncode()

        def snapshot() -> dict[str, bytes]:
            return {str(p.relative_to(root)): p.read_bytes() for p in root.rglob("*") if p.is_file()}

        before = snapshot()
        for verb in ("start", "status", "amend"):
            result = run(str(binary), "delivery", verb, "unqualified")
            if result.returncode == 0 or 'unknown command "delivery"' not in result.stderr:
                raise RuntimeError(f"legacy client did not explicitly refuse {verb}")
            if snapshot() != before:
                raise RuntimeError(f"legacy {verb} changed the repository or local state")
    print("Legacy 1.0.39 CLI refused start, status and amend. Staged files, Git and local state unchanged.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("alias", type=Path)
    options = parser.parse_args()
    check(options.binary.resolve(), options.alias.resolve())
