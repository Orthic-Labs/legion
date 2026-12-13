
CREATE TABLE schema_version (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  version INTEGER NOT NULL,
  applied_at INTEGER NOT NULL
);

CREATE TABLE orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  t INTEGER NOT NULL,
  session TEXT NOT NULL,
  text TEXT NOT NULL CHECK (length(text) <= 2000),
  drop_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE orders_seen (
  session TEXT PRIMARY KEY,
  last_id INTEGER NOT NULL,
  ts INTEGER NOT NULL
);

CREATE TABLE prompts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  t INTEGER NOT NULL,
  session TEXT NOT NULL,
  cwd TEXT NOT NULL DEFAULT '',
  prompt TEXT NOT NULL
);
CREATE INDEX prompts_session ON prompts(session, id);

CREATE TABLE hook_errors (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  harness TEXT NOT NULL,
  event TEXT NOT NULL,
  module TEXT NOT NULL,
  repo TEXT,
  op_class TEXT NOT NULL,
  error TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('denied','allowed','unverified','lost'))
);
CREATE INDEX hook_errors_ts ON hook_errors(ts);

CREATE TABLE blueprint_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  session TEXT NOT NULL,
  harness TEXT NOT NULL,
  event TEXT NOT NULL CHECK (event IN ('session_start','subagent_start')),
  outcome TEXT NOT NULL CHECK (outcome IN ('injected','unavailable','disabled')),
  reason TEXT,
  block_id TEXT,
  repo_key TEXT,
  revision TEXT,
  stale_paths INTEGER,
  chars INTEGER
);
CREATE INDEX blueprint_session ON blueprint_events(session, ts);
