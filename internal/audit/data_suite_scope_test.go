package audit

import (
	"slices"
	"strings"
	"testing"
)

// Port of candidate_integrity.rs at 2a6fd61d.
func TestRedisBindingLifetime(t *testing.T) {
	check := func(src string, want ...int) {
		t.Helper()
		var rows []any
		dataSuiteRedis(src, "test.ts", &rows)
		var lines []int
		for _, r := range rows {
			lines = append(lines, r.(map[string]any)["line"].(int))
		}
		if !slices.Equal(lines, want) {
			t.Errorf("lines %v, want %v in %s", lines, want, src)
		}
	}

	check("import type { RedisClientType as SessionClient } from 'redis';\nfunction save(redis: SessionClient, id: string, value: string) {\n  redis.set(`session:${id}`, value);\n  function local(redis: Map<string, string>) { redis.set('session:local', value); }\n}\nfunction ordinary(redis: Map<string, string>, value: string) { redis.set('session:map', value); }\nfunction safe(redis: SessionClient, value: string) { redis.set('session:safe', value, { EX: 60 }); }\n", 3)
	check("import type { RedisClientType } from 'redis';\nfunction save(redis: RedisClientType, items: Array<Map<string, string>>) {\n  redis.set('session:before', 'real');\n  { const redis = new Map<string, string>(); redis.set('session:const', 'local'); }\n  { let redis = new Map<string, string>(); redis.set('session:let', 'local'); }\n  items.forEach(redis => redis.set('session:arrow', 'local'));\n  items.forEach((redis) => { redis.set('session:arrow-block', 'local'); });\n  items.forEach((redis: Map<string, string>) => redis.set('session:typed-arrow', 'local'));\n  function local() { redis.set('session:hoisted', 'local'); var redis = new Map<string, string>(); }\n  redis.set('session:after', 'real');\n  { var redis = new Map<string, string>(); redis.set('session:var', 'local'); }\n  redis.set('session:reassigned', 'local');\n}\n", 3, 10)
	check("import type { RedisClientType } from 'unrelated'; function save(redis: RedisClientType) { redis.set('session:x', value); }")
	check("// import type { RedisClientType } from 'redis';\nfunction save(redis: RedisClientType) { redis.set('session:x', value); }")
	check("import type { RedisClientType } from 'redis'; function save(redis: RedisClientTypeFake) { redis.set('session:x', value); }")
	check("import type { RedisClientType as DB } from 'redis'; function save(db?: DB) { if (db) db.set('session:x',value); }", 1)
	check("import type { RedisClientType as DB } from 'redis'; function save(db: DB | Map<string,string>) { db.set('session:x',value); }")
	check("import Redis from 'ioredis'; function save(db: Redis) { db.set('session:x',value); }", 1)
	loop := "import type { RedisClientType } from 'redis';\nfunction save(redis: RedisClientType, maps: Array<Map<string, string>>) {\n  redis.set('session:before', 'real');\n  for ({header}) {\n    redis.set('session:loop', 'local');\n  }\n  redis.set('session:after', 'real');\n}\n"
	check(strings.ReplaceAll(loop, "{header}", "const redis of maps"), 3, 7)
	check(strings.ReplaceAll(loop, "{header}", "let redis of maps"), 3, 7)
	check(strings.ReplaceAll(loop, "{header}", "const redis in maps"), 3, 7)
	check(strings.ReplaceAll(loop, "{header}", "let redis in maps"), 3, 7)
	check(strings.ReplaceAll(loop, "{header}", "let redis = new Map<string, string>(); redis.set('session:condition', 'local'); redis.set('session:update', 'local')"), 3, 7)
	check(strings.ReplaceAll(loop, "{header}", "var redis of maps"), 3)
	for _, typ := range []string{"Promise<void>", "Promise<{ value: string }>", "{ value: string }", "() => { value: string }"} {
		check("import type { RedisClientType } from 'redis'; function save(redis: RedisClientType): "+typ+" { redis.set('session:x',value); }", 1)
	}
	check("import type { RedisClientType } from 'redis'; function save(redis: RedisClientType){ /* redis.set('x',v) */ let s = \"redis.set('x',v)\"; }")
}
func TestRedisTTLProof(t *testing.T) {
	for _, opt := range []string{"{EX:1-1}", "{EX:60,EX:0}", "{...opts,PX:60}", "{EX:ttl}", "{EX:1_}", "{EX:0}"} {
		if redisPositiveTTL(opt) {
			t.Error(opt)
		}
	}
	for _, opt := range []string{"{PX:45_000}", "'EX',60", "ex=1", "{NX:true, EX:30}"} {
		if !redisPositiveTTL(opt) {
			t.Error(opt)
		}
	}
	var rows []any
	dataSuiteRedis("import Redis from 'redis'; const db = new Redis(); db.set('profile', v);", "test.js", &rows)
	if len(rows) != 1 || rows[0].(map[string]any)["applicability"].(map[string]any)["retentionPolicy"] != "unknown-durable-intent" {
		t.Fatal(rows)
	}
}
