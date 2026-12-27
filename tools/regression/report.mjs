import { readFileSync, realpathSync, statSync } from 'node:fs';
import { dirname, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

function requireValue(ok, why) {
  if (!ok) throw new Error(why);
}
const string = v => typeof v === 'string' && !!v.trim();
function index(rows) {
  requireValue(Array.isArray(rows), 'expected array');
  const map = new Map();
  for (const row of rows) {
    requireValue(string(row?.id) && /^[a-z0-9_-]+$/i.test(row.id) && !map.has(row.id), 'missing or duplicate ID');
    map.set(row.id, row);
  }
  return map;
}

export function score(register, observations, head, percent, folder) {
  const cases = index(register), results = index(observations);
  requireValue(string(head) && Number.isInteger(percent) && percent > 0 && percent <= 100, 'invalid revision or target');
  for (const id of results.keys()) requireValue(cases.has(id), 'unregistered result ' + id);
  const counts = { direct: [], rollback: [], partial: [], blocked: [], open: [] };
  for (const [id, item] of cases) {
    requireValue([item.platform, item.trigger, item.expected, item.broken, item.fixed].every(string) &&
      item.broken !== item.fixed, 'invalid case ' + id);
    const row = results.get(id) ?? { state: 'open' };
    requireValue(Object.hasOwn(counts, row.state), 'invalid state ' + id);
    if (row.state === 'direct') {
      requireValue(string(row.check) && string(row.failure) && row.red?.reason === row.failure, 'wrong failure ' + id);
      for (const [run, revision, result] of [[row.red, item.broken, 'fail'], [row.green, item.fixed, 'pass'], [row.current, head, 'pass']]) {
        requireValue(run?.revision === revision && run.result === result && string(run.evidence), 'missing or stale run ' + id);
        const file = realpathSync(resolve(folder, run.evidence));
        requireValue(file.startsWith(realpathSync(folder) + sep) && statSync(file).isFile() && statSync(file).size > 0, 'invalid evidence ' + id);
      }
    }
    counts[row.state].push(id);
  }
  const required = Math.ceil(cases.size * percent / 100);
  return { total: cases.size, required, gap: Math.max(0, required - counts.direct.length),
    met: cases.size ? counts.direct.length >= required : null, counts };
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [register, observations, head, percent] = process.argv.slice(2);
  const load = file => JSON.parse(readFileSync(file, 'utf8'));
  const report = score(load(register), load(observations), head, Number(percent), dirname(resolve(observations)));
  console.log('# Regression coverage\n\n' + (report.total ? report.counts.direct.length + '/' + report.total +
    ' direct. Required ' + report.required + '. Gap ' + report.gap + '.' : 'Unmeasured.'));
  for (const [state, ids] of Object.entries(report.counts)) console.log('\n- ' + state + ' (' + ids.length + ') ' + ids.join(', '));
  if (!report.met) process.exitCode = 1;
}
