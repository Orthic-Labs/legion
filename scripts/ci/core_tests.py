import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


class Recorder(unittest.TextTestResult):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.failed_names = []

    def addFailure(self, test, err):
        super().addFailure(test, err)
        self.failed_names.append(str(test))

    def addError(self, test, err):
        super().addError(test, err)
        self.failed_names.append(str(test))

    def addSubTest(self, test, subtest, err):
        super().addSubTest(test, subtest, err)
        if err is not None:
            self.failed_names.append(str(subtest))


def expected_for(platform, root):
    path = root / "ci" / "expected-failures" / f"{platform}.json"
    if not path.is_file():
        return path, []
    doc = json.loads(path.read_text(encoding="utf-8"))
    names = [t["name"] for t in doc["tests"]]
    missing_issue = [t["name"] for t in doc["tests"] if not t.get("issue")]
    if missing_issue:
        raise SystemExit(f"core-tests: {path.name}: entries without an issue: {missing_issue}")
    return path, names


def verdict(failed, expected):
    failed_set, expected_set = set(failed), set(expected)
    unexpected = sorted(failed_set - expected_set)
    now_passing = sorted(expected_set - failed_set)
    return unexpected, now_passing


def cases(suite):
    for item in suite:
        if isinstance(item, unittest.TestSuite):
            yield from cases(item)
        else:
            yield item


def run_shard(root, index, count, out):
    suite = unittest.defaultTestLoader.discover(str(root / "tests" / "core"), top_level_dir=str(root / "tests" / "core"))
    mine = unittest.TestSuite(case for number, case in enumerate(cases(suite)) if number % count == index)
    result = unittest.TextTestRunner(resultclass=Recorder, verbosity=1).run(mine)
    Path(out).write_text(json.dumps({"failed": result.failed_names, "ran": result.testsRun}), encoding="utf-8")
    return 0


def run_all(root):
    count = max(1, min(8, os.cpu_count() or 1))
    with tempfile.TemporaryDirectory() as folder:
        shards = []
        for index in range(count):
            out = Path(folder) / f"shard-{index}.json"
            proc = subprocess.Popen([sys.executable, "-I", str(Path(__file__).resolve()), str(root), "--shard", f"{index}/{count}", "--out", str(out)],
                                    stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
            shards.append((proc, out))
        failed, ran, broken = [], 0, False
        for proc, out in shards:
            text, _ = proc.communicate()
            sys.stdout.write(text)
            if not out.is_file():
                broken = True
                continue
            doc = json.loads(out.read_text(encoding="utf-8"))
            failed.extend(doc["failed"])
            ran += doc["ran"]
    print(f"core-tests: {ran} test(s) in {count} process(es), {len(failed)} failed")
    return failed, broken


def main(argv):
    if len(argv) == 5 and argv[1] == "--shard" and argv[3] == "--out":
        index, count = (int(part) for part in argv[2].split("/"))
        return run_shard(Path(argv[0]).resolve(), index, count, argv[4])
    root = Path(argv[0]).resolve() if argv else ROOT
    platform = sys.platform
    path, expected = expected_for(platform, root)
    failed, broken = run_all(root)
    if broken:
        print("core-tests: a test process ended without a result", file=sys.stderr)
        return 1
    if not expected:
        return 0 if not failed else 1
    unexpected, now_passing = verdict(failed, expected)
    for name in unexpected:
        print(f"core-tests: FAIL not on the expected-failure list: {name}", file=sys.stderr)
    for name in now_passing:
        print(f"core-tests: FAIL listed as an expected failure but passed; remove it from {path.relative_to(root)}: {name}", file=sys.stderr)
    held = len(set(failed) & set(expected))
    print(f"core-tests: {platform}: {held} expected failure(s) of {len(expected)} listed in {path.relative_to(root)}; {len(unexpected)} unexpected; {len(now_passing)} now passing")
    return 1 if unexpected or now_passing else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
