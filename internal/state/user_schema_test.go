package state

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The v1 schemas are what every installed store was created with, first by the
// retired Python store (core/lib/store.py) and now by this package. They never
// change: a new table or column is a new schema version.
func TestSchemaV1IsUnchanged(t *testing.T) {
	for name, c := range map[string]struct {
		ddl, sha string
		size     int
	}{
		"USER_DDL": {userSchemaV1, "abe5395f8bb186a4fe93ec6984bbf57815eab1fb221dc4bd02ea36593cb5b2b3", 1504},
		"REPO_DDL": {repoV1DDL, "849812f1a7972224adbd99dc6ba4e198f20d8ed030f3c5b49e90e1a8ae079639", 10276},
	} {
		text := strings.ReplaceAll(c.ddl, "\r\n", "\n")
		sum := sha256.Sum256([]byte(text))
		if got := hex.EncodeToString(sum[:]); got != c.sha || len(text) != c.size {
			t.Errorf("%s changed: sha256 %s, %d bytes; v1 is %s, %d bytes", name, got, len(text), c.sha, c.size)
		}
	}
}
