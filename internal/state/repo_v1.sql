
CREATE TABLE schema_version (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL,
  applied_at INTEGER NOT NULL
);

CREATE TABLE tasks (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
  active INTEGER NOT NULL DEFAULT 0 CHECK (active IN (0,1)),
  implicit INTEGER NOT NULL DEFAULT 0 CHECK (implicit IN (0,1)),
  criteria_json TEXT NOT NULL DEFAULT '[]',
  criteria_digest TEXT NOT NULL,
  scope_json TEXT NOT NULL DEFAULT '[]',
  depth INTEGER NOT NULL DEFAULT 0 CHECK (depth BETWEEN 0 AND 3),
  created_at INTEGER NOT NULL,
  closed_at INTEGER,
  closed_state TEXT
);
CREATE UNIQUE INDEX tasks_one_active ON tasks(active) WHERE active = 1;

CREATE TABLE evidence (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id TEXT NOT NULL REFERENCES tasks(id),
  revision TEXT NOT NULL,
  tree TEXT NOT NULL,
  criteria_digest TEXT NOT NULL,
  policy_digest TEXT NOT NULL,
  env_digest TEXT NOT NULL,
  highest_rung INTEGER NOT NULL DEFAULT -1 CHECK (highest_rung BETWEEN -1 AND 3),
  status TEXT NOT NULL,
  issuer TEXT NOT NULL CHECK (issuer IN ('legion','gate','broker','ci','self')),
  issuer_verified INTEGER NOT NULL CHECK (issuer_verified IN (0,1)),
  artifact_hash TEXT,
  ts INTEGER NOT NULL,
  freshness_s INTEGER NOT NULL,
  invalidated_at INTEGER
);
CREATE INDEX evidence_task ON evidence(task_id, id);
CREATE INDEX evidence_tree ON evidence(tree);

CREATE TABLE rungs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  evidence_id INTEGER NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
  rung INTEGER NOT NULL CHECK (rung BETWEEN 0 AND 3),
  result TEXT NOT NULL CHECK (result IN ('pass','fail','blocked','not-run','pending')),
  reason TEXT,
  source TEXT NOT NULL CHECK (source IN ('command','verdict','receipt','ci','seam')),
  issuer TEXT NOT NULL CHECK (issuer IN ('legion','gate','broker','ci','self')),
  issuer_verified INTEGER NOT NULL CHECK (issuer_verified IN (0,1)),
  receipt_path TEXT,
  job_id TEXT,
  started_at INTEGER,
  ended_at INTEGER,
  UNIQUE (evidence_id, rung)
);

CREATE TABLE lifecycle_allowed (
  from_state TEXT,
  to_state TEXT NOT NULL
);
INSERT INTO lifecycle_allowed (from_state, to_state) VALUES
  (NULL,'active'),
  ('active','implemented'), ('active','verifying'), ('implemented','verifying'),
  ('verifying','verified'), ('verifying','awaiting-run'), ('verifying','failed'), ('verifying','blocked'), ('verifying','active'),
  ('awaiting-run','verified'), ('awaiting-run','failed'), ('awaiting-run','active'),
  ('implemented','active'),
  ('verified','active'), ('pending-acceptance','active'), ('failed','active'),
  ('active','blocked'), ('implemented','blocked'), ('awaiting-run','blocked'), ('failed','blocked'),
  ('active','halted'), ('implemented','halted'), ('verifying','halted'), ('awaiting-run','halted'), ('failed','halted'),
  ('halted','active'), ('blocked','active'),
  ('verified','pending-acceptance'), ('verified','complete'), ('pending-acceptance','complete');

CREATE TABLE lifecycle (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id TEXT NOT NULL REFERENCES tasks(id),
  from_state TEXT,
  to_state TEXT NOT NULL CHECK (to_state IN ('active','implemented','verifying','awaiting-run','verified','pending-acceptance','complete','failed','blocked','halted')),
  reason TEXT NOT NULL DEFAULT '',
  blocker TEXT,
  evidence_id INTEGER REFERENCES evidence(id),
  writer TEXT NOT NULL,
  ts INTEGER NOT NULL
);
CREATE INDEX lifecycle_task ON lifecycle(task_id, id);
CREATE VIEW lifecycle_now AS
  SELECT l.* FROM lifecycle l
  JOIN (SELECT task_id, MAX(id) AS mid FROM lifecycle GROUP BY task_id) m ON l.id = m.mid;
CREATE TRIGGER lifecycle_pair BEFORE INSERT ON lifecycle
WHEN NOT EXISTS (SELECT 1 FROM lifecycle_allowed a WHERE a.from_state IS NEW.from_state AND a.to_state = NEW.to_state)
BEGIN SELECT RAISE(ABORT, 'lifecycle transition refused'); END;
CREATE TRIGGER lifecycle_from BEFORE INSERT ON lifecycle
WHEN NEW.from_state IS NOT (SELECT to_state FROM lifecycle_now WHERE task_id = NEW.task_id)
BEGIN SELECT RAISE(ABORT, 'lifecycle from-state is not the current state'); END;
CREATE TRIGGER lifecycle_blocker BEFORE INSERT ON lifecycle
WHEN NEW.to_state = 'blocked' AND (NEW.blocker IS NULL OR NEW.blocker = '')
BEGIN SELECT RAISE(ABORT, 'blocked needs a named blocker'); END;

CREATE TABLE failures (
  task_key TEXT NOT NULL,
  sig TEXT NOT NULL,
  n INTEGER NOT NULL DEFAULT 1,
  sessions_json TEXT NOT NULL DEFAULT '[]',
  attempts_json TEXT NOT NULL DEFAULT '[]',
  sample TEXT NOT NULL DEFAULT '',
  first_ts INTEGER NOT NULL,
  last_ts INTEGER NOT NULL,
  PRIMARY KEY (task_key, sig)
);

CREATE TABLE approvals (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  key TEXT NOT NULL,
  action_digest TEXT NOT NULL,
  what TEXT NOT NULL,
  why TEXT NOT NULL DEFAULT '',
  harness TEXT NOT NULL,
  session TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('pending','approved','used','expired')),
  requested_at INTEGER NOT NULL,
  approved_at INTEGER,
  expires_at INTEGER,
  used_at INTEGER,
  CHECK (status <> 'used' OR used_at IS NOT NULL),
  CHECK (status NOT IN ('approved','used') OR expires_at IS NOT NULL)
);
CREATE UNIQUE INDEX approvals_open ON approvals(key) WHERE status IN ('pending','approved');

CREATE TABLE findings (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id TEXT REFERENCES tasks(id),
  source TEXT NOT NULL CHECK (source IN ('oracle','sage','council')),
  tree TEXT NOT NULL,
  path TEXT NOT NULL,
  line INTEGER NOT NULL CHECK (line >= 1),
  anchor_hash TEXT NOT NULL,
  severity TEXT NOT NULL CHECK (severity IN ('blocker','major','minor','note')),
  message TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','withdrawn','fixed')),
  withdrawn_cite TEXT,
  created_at INTEGER NOT NULL,
  CHECK (status <> 'withdrawn' OR withdrawn_cite IS NOT NULL)
);
CREATE INDEX findings_task ON findings(task_id, status);

CREATE TABLE events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  kind TEXT NOT NULL,
  session TEXT,
  harness TEXT,
  task_id TEXT,
  data_json TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX events_kind ON events(kind, ts);

CREATE TABLE runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  repo_key TEXT NOT NULL,
  kind TEXT NOT NULL,
  job_id TEXT,
  dedupe_key TEXT NOT NULL,
  commit_sha TEXT,
  tree TEXT,
  status TEXT NOT NULL CHECK (status IN ('submitted','succeeded','failed','refused','cancelled','unknown')),
  exit_code INTEGER,
  signal TEXT,
  refusal_code TEXT,
  receipt_path TEXT,
  nonce TEXT,
  request_digest TEXT,
  source TEXT NOT NULL CHECK (source IN ('submission','result-line','receipt','broker-store')),
  session TEXT,
  submitted_at INTEGER NOT NULL,
  result_at INTEGER,
  outcome TEXT CHECK (outcome IS NULL OR outcome IN ('pass','code-failure','infrastructure','refused','cancelled')),
  reason TEXT
);
CREATE INDEX runs_scope ON runs(repo_key, kind, id);
CREATE INDEX runs_tree ON runs(tree);
CREATE INDEX runs_dedupe ON runs(dedupe_key);
CREATE UNIQUE INDEX runs_job ON runs(job_id) WHERE job_id IS NOT NULL;

CREATE TABLE run_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  type TEXT NOT NULL CHECK (type IN ('intent','after_failure','plan_failure')),
  repo_key TEXT NOT NULL,
  kind TEXT NOT NULL,
  task_id TEXT,
  run_id INTEGER REFERENCES runs(id),
  commit_sha TEXT,
  purpose TEXT CHECK (purpose IN ('compile','package','install','app-behaviour','cache')),
  predictions_json TEXT,
  issue TEXT,
  root_cause TEXT,
  class TEXT CHECK (class IN ('static','no-static-check')),
  static_check_id TEXT,
  no_static_class TEXT CHECK (no_static_class IN ('JOB_GAP','STOP','CACHE_MISS')),
  receipts_json TEXT,
  fix_commit TEXT,
  bp_signature_before TEXT,
  bp_signature_after TEXT,
  status TEXT NOT NULL CHECK (status IN ('open','accepted','rejected','consumed')),
  reject_reason TEXT,
  session TEXT,
  created_at INTEGER NOT NULL,
  resolved_at INTEGER,
  CHECK (type <> 'intent' OR (purpose IS NOT NULL AND commit_sha IS NOT NULL)),
  CHECK (type <> 'after_failure' OR (run_id IS NOT NULL AND issue IS NOT NULL AND root_cause IS NOT NULL AND class IS NOT NULL AND commit_sha IS NOT NULL)),
  CHECK (type <> 'after_failure' OR class <> 'static' OR static_check_id IS NOT NULL),
  CHECK (type <> 'after_failure' OR class <> 'no-static-check' OR (no_static_class IS NOT NULL AND receipts_json IS NOT NULL AND fix_commit IS NOT NULL)),
  CHECK (type <> 'plan_failure' OR (run_id IS NOT NULL AND static_check_id IS NOT NULL))
);
CREATE INDEX run_records_scope ON run_records(repo_key, kind, type, status);

CREATE TABLE signatures (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  request_id TEXT NOT NULL UNIQUE,
  action TEXT NOT NULL,
  action_digest TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('signer','terminal')),
  status TEXT NOT NULL CHECK (status IN ('requested','granted','refused','expired','consumed')),
  device TEXT,
  key_id TEXT,
  nonce TEXT UNIQUE,
  signature TEXT,
  issued_at INTEGER,
  expires_at INTEGER,
  consumed_at INTEGER,
  args_json TEXT NOT NULL DEFAULT '{}',
  created_at INTEGER NOT NULL,
  CHECK (mode <> 'signer' OR status NOT IN ('granted','consumed') OR (device IS NOT NULL AND key_id IS NOT NULL AND nonce IS NOT NULL AND signature IS NOT NULL AND issued_at IS NOT NULL AND expires_at IS NOT NULL AND expires_at - issued_at <= 120))
);

CREATE TABLE guards (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  set_by TEXT NOT NULL,
  ts INTEGER NOT NULL
);

CREATE TABLE turns (
  session TEXT NOT NULL,
  turn INTEGER NOT NULL,
  fp TEXT NOT NULL,
  head TEXT,
  files_json TEXT NOT NULL DEFAULT '{}',
  prompt TEXT NOT NULL DEFAULT '',
  reopened INTEGER NOT NULL DEFAULT 0 CHECK (reopened IN (0,1)),
  nudges INTEGER NOT NULL DEFAULT 0,
  last_nudge_seq INTEGER NOT NULL DEFAULT -99,
  turn_calls INTEGER NOT NULL DEFAULT 0,
  halted INTEGER NOT NULL DEFAULT 0 CHECK (halted IN (0,1)),
  task_nudged_json TEXT NOT NULL DEFAULT '[]',
  ts INTEGER NOT NULL,
  PRIMARY KEY (session, turn)
);

CREATE TABLE loop_calls (
  session TEXT NOT NULL,
  seq INTEGER NOT NULL,
  tool TEXT NOT NULL,
  input_hash TEXT NOT NULL,
  result_hash TEXT NOT NULL,
  err_sig TEXT,
  descr TEXT NOT NULL DEFAULT '',
  ts INTEGER NOT NULL,
  PRIMARY KEY (session, seq)
);
