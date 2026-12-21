package audit

import "testing"

func TestDataSuiteInstancesPreserveDuplicateObservations(t *testing.T) {
	base := dataSuiteID("data.redis-keys", "cache.js", 4)
	rows := []any{map[string]any{"id": base}, map[string]any{"id": base}}
	dataSuiteAssignInstances(rows)
	first, second := rows[0].(map[string]any), rows[1].(map[string]any)
	if first["id"] != base || second["id"] == base || first["sourceInstance"] != 0 || second["sourceInstance"] != 1 {
		t.Fatalf("duplicate observations were not separated: %#v", rows)
	}
}

func TestDataSuiteSuppressesDefaultedNotNull(t *testing.T) {
	var rows []any
	dataSuiteNotNull("ALTER TABLE users ADD COLUMN active BOOLEAN NOT NULL DEFAULT true;", "migration.sql", &rows)
	if len(rows) != 0 {
		t.Fatalf("visible DEFAULT should suppress NOT NULL candidate: %#v", rows)
	}
	dataSuiteNotNull("ALTER TABLE users ADD COLUMN active BOOLEAN NOT NULL;", "migration.sql", &rows)
	if len(rows) != 1 {
		t.Fatalf("missing DEFAULT should produce candidate: %#v", rows)
	}
}

func TestDataSuiteSuppressesBoundRedisExpiration(t *testing.T) {
	var rows []any
	dataSuiteRedis("import Redis from 'redis';\nconst redis = new Redis();\nredis.set('session:1', value, {EX: 60});", "cache.js", &rows)
	if len(rows) != 0 {
		t.Fatalf("positive Redis TTL should suppress candidate: %#v", rows)
	}
	dataSuiteRedis("import Redis from 'redis';\nconst redis = new Redis();\nredis.set('session:1', value);", "cache.js", &rows)
	if len(rows) != 1 {
		t.Fatalf("missing Redis TTL should produce candidate: %#v", rows)
	}
}

func TestRedisChecksTypedClientsAtEachWrite(t *testing.T) {
	code := `import type { RedisClientType } from "redis";
 function save(store: RedisClientType) {
   store.set("session:a", payload);
   store.set("session:b", payload, { PX: 45_000 });
   store.set("session:c", payload);
 }
 function local(store: Map<string,string>) {
   store.set("session:a", payload);
 }
 `
	var rows []any
	dataSuiteRedis(code, "store.ts", &rows)
	if len(rows) != 2 || rows[0].(map[string]any)["line"] != 3 || rows[1].(map[string]any)["line"] != 5 {
		t.Fatalf("incorrect write locations: %v", rows)
	}
}
