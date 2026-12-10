import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");

const candidates = process.platform === "win32"
  ? [["py", ["-3"]], ["python", []], ["python3", []]]
  : [["python3", []], ["python", []]];

function findPython() {
  for (const [cmd, pre] of candidates) {
    const probe = spawnSync(cmd, [...pre, "-c", "import sys; print(sys.version_info[0])"], { encoding: "utf8" });
    if (probe.status === 0 && probe.stdout.trim() === "3") return [cmd, pre];
  }
  return null;
}

const checks = [
  ["contracts", ["-I", "contracts/tools/contract_tests.py"]],
  ["budgets", ["-I", "contracts/tools/check_budgets.py"]],
  ["generated", ["-I", "adapters/generate.py", "--check"]],
  ["python-lint", ["-I", "scripts/lint/python_lint.py", "install"], ["-I", "scripts/lint/python_lint.py", "check"]],
  ["frozen-paths", ["-I", "scripts/frozen/frozen_paths.py", "check"]],
  ["core-tests", ["-I", "-m", "unittest", "discover", "-s", "tests/core"]],
];

const python = findPython();
if (!python) {
  console.error("python-checks: refused: no Python 3 found (tried " + candidates.map(([c, p]) => [c, ...p].join(" ")).join(", ") + ")");
  process.exit(2);
}
const [cmd, pre] = python;
const only = process.argv.slice(2);
const logDir = process.env.RUNNER_TEMP ? path.join(process.env.RUNNER_TEMP, "legion-provider-qualification", "python-checks") : null;
if (logDir) fs.mkdirSync(logDir, { recursive: true });

function runStep(id, args) {
  const env = { ...process.env, PYTHONDONTWRITEBYTECODE: "1" };
  if (!logDir) return spawnSync(cmd, [...pre, ...args], { cwd: root, stdio: "inherit", env });
  const run = spawnSync(cmd, [...pre, ...args], { cwd: root, env, encoding: "utf8", maxBuffer: 256 * 1024 * 1024 });
  process.stdout.write(run.stdout ?? "");
  process.stderr.write(run.stderr ?? "");
  fs.appendFileSync(path.join(logDir, `${id}.log`), `$ ${[cmd, ...pre, ...args].join(" ")}\n${run.stdout ?? ""}${run.stderr ?? ""}exit ${run.status ?? run.signal}\n`);
  return run;
}
for (const [id, ...steps] of checks) {
  if (only.length && !only.includes(id)) continue;
  const started = Date.now();
  for (const args of steps) {
    const run = runStep(id, args);
    if (run.status !== 0) {
      console.error(`python-checks: FAIL ${id} (exit ${run.status ?? run.signal}): ${[cmd, ...pre, ...args].join(" ")}`);
      process.exit(1);
    }
  }
  console.log(`python-checks: pass ${id} (${((Date.now() - started) / 1000).toFixed(1)}s)`);
}
console.log(`python-checks: all ${only.length || checks.length} passed`);
