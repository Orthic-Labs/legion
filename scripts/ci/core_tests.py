import json
import sys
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


def main(argv):
    root = Path(argv[0]).resolve() if argv else ROOT
    platform = sys.platform
    path, expected = expected_for(platform, root)
    suite = unittest.defaultTestLoader.discover(str(root / "tests" / "core"), top_level_dir=str(root / "tests" / "core"))
    result = unittest.TextTestRunner(resultclass=Recorder, verbosity=1).run(suite)
    if not expected:
        return 0 if result.wasSuccessful() else 1
    unexpected, now_passing = verdict(result.failed_names, expected)
    for name in unexpected:
        print(f"core-tests: FAIL not on the expected-failure list: {name}", file=sys.stderr)
    for name in now_passing:
        print(f"core-tests: FAIL listed as an expected failure but passed; remove it from {path.relative_to(root)}: {name}", file=sys.stderr)
    held = len(set(result.failed_names) & set(expected))
    print(f"core-tests: {platform}: {held} expected failure(s) of {len(expected)} listed in {path.relative_to(root)}; {len(unexpected)} unexpected; {len(now_passing)} now passing")
    return 1 if unexpected or now_passing else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
