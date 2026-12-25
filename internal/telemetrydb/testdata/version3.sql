create table runs (
	id integer primary key, origin_id text not null, run_id text not null, start_event_id text, end_event_id text,
	at text not null, duration_ms real, source text not null, name text not null, repo text not null,
	session text not null, agent text not null, harness text not null, model text not null,
	tool text not null, tool_call_id text not null, outcome text not null, decision text not null,
	code text not null, exit_code integer, version text not null, gate_run_id text not null,
	pid integer not null, process_start integer not null, day text not null,
	unique (run_id, origin_id));
create index runs_day on runs (day, at, name, version, repo, outcome, decision, duration_ms);
create index runs_session on runs (session, at);
create index runs_unended on runs (at) where end_event_id is null;
create index runs_unstarted on runs (at) where start_event_id is null;
create table steps (
	run integer not null, seq integer not null, name text not null,
	duration_ms real not null, outcome text not null, decision text not null, code text not null, says text not null,
	day text not null, at text not null, version text not null, repo text not null);
create index steps_run on steps (run);
create index steps_day on steps (day, at, name, version, repo, outcome, decision, duration_ms);
create table events (event_id text primary key, digest blob not null, day integer not null) without rowid;
create table daily (
	day text not null, what text not null, name text not null, version text not null, repo text not null,
	outcome text not null, decision text not null, bucket integer not null, count integer not null, longest real not null,
	primary key (day, what, name, version, repo, outcome, decision, bucket)) without rowid;
create table faults (
	signature text not null, repo text not null, module text not null, example text not null,
	first_at text not null, last_at text not null, count integer not null, recovered_at text not null,
	primary key (signature, repo)) without rowid;
create table passes (module text not null, repo text not null, last_at text not null, primary key (module, repo)) without rowid;
create view problems as select signature, max(module) as module, max(example) as example, min(first_at) as first_at,
	max(last_at) as last_at, sum(count) as count, group_concat(nullif(repo, ''), char(10)) as repos,
	case when min(recovered_at) = '' then 'open' else 'recovered' end as state,
	case when min(recovered_at) = '' then '' else max(recovered_at) end as recovered_at from faults group by signature;
create table quarantine (event_id text not null, digest text not null, why text not null, primary key (event_id, digest)) without rowid;
create table torn (path text not null, generation integer not null, offset integer not null, why text not null, primary key (path, generation, offset)) without rowid;
create table cursor (path text primary key, generation integer not null, at integer not null, size integer not null, head text not null, before text not null) without rowid;
create table synced (one integer primary key check (one = 1), at text not null, detail text not null default ''); -- the first day of single runs
create table actions (
	event_id text not null, run integer not null, seq integer not null, at text not null,
	kind text not null, code text not null, reason text not null, parent text not null, data_json text not null,
	repo text not null, session text not null, harness text not null);
create index actions_kind on actions (kind, at, repo, harness, code, reason);
create index actions_run on actions (run);
create table outputs (
	run integer not null, seq integer not null, at text not null, program text not null,
	exit_code integer, bytes integer not null, sha256 text not null, source_ref text not null, excerpt text not null, no_excerpt text not null,
	repo text not null, session text not null);
create index outputs_at on outputs (at, repo);
create table model_calls (
	event_id text not null, run integer not null, at text not null, model text not null, duration_ms real not null,
	cost real, cache_hit integer not null, outcome text not null, repo text not null, session text not null);
create index model_calls_at on model_calls (at, repo);
create table coverage (harness text not null, event text not null, observed integer not null, why text not null, primary key (harness, event)) without rowid;
