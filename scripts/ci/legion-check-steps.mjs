import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
const script = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8")).scripts["legion:check"];
const marker = " -p legion-dev -- ";
const steps = script.split(" && ");
const devSteps = steps.filter((s) => s.includes(marker)).map((s) => s.slice(s.indexOf(marker) + marker.length).trim().split(/\s+/));
const others = steps.filter((s) => !s.includes(marker));
if (devSteps.length === 0) {
  console.error("legion-check-steps: refused: package.json legion:check names no legion-dev step");
  process.exit(2);
}
for (const args of devSteps) {
  console.log(`legion-check-steps: legion-dev ${args.join(" ")}`);
  const run = spawnSync("cargo", ["run", "--locked", "--release", "--bin", "legion-dev", "--", ...args], {
    cwd: path.join(root, "engine"),
    stdio: "inherit",
  });
  if (run.status !== 0) {
    console.error(`legion-check-steps: failed: legion-dev ${args.join(" ")} (exit ${run.status ?? run.signal})`);
    process.exit(1);
  }
}
for (const other of others) {
  console.log(`legion-check-steps: not run here, CI runs it through pnpm run legion:check: ${other.trim()}`);
}
console.log(`legion-check-steps: ${devSteps.length} legion-dev steps passed`);
// mutation B
