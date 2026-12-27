import assert from 'node:assert/strict';
import test from 'node:test';
import { basename } from 'node:path';
import { score } from './report.mjs';
const item = { id: 'A', platform: 'desktop', trigger: 'busy', expected: 'active', broken: 'bad', fixed: 'fix' };
const run = (revision, result = 'pass') => ({ revision, result, evidence: basename(import.meta.filename) });
const direct = { id: 'A', state: 'direct', check: 'toggle', failure: 'lost', red: { ...run('bad', 'fail'), reason: 'lost' }, green: run('fix'), current: run('head') };
const check = (cases, results) => score(cases, results, 'head', 90, import.meta.dirname);
test('counts each ID once and rounds up', () => {
  assert.equal(check([item], [direct]).met, true);
  assert.equal(check([], []).met, null);
  assert.equal(check(Array.from({length:40}, (_,i) => ({ ...item, id: 'R'+i })), []).gap, 36);
  assert.throws(() => check([item, item], []));
  assert.throws(() => check([item], [direct, direct]));
  for (const state of ['rollback','blocked','partial','open']) assert.equal(check([item], [{ id:'A', state }]).gap, 1);
});
test('rejects stale, missing, interrupted and wrong-failure evidence', () => {
  for (const delta of [{ current:run('old') }, { failure:'network' }, { green:null }, { current:run('head','interrupted') }, { current:{...run('head'),evidence:'missing-log'} }])
    assert.throws(() => check([item], [{ ...direct, ...delta }]));
});
