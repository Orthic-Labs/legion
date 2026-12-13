package state

import (
	"os"
	"strings"
	"testing"
)

func TestSchemasMatchPythonSourceFixtures(t *testing.T) {
	for name, ddl := range map[string]string{"USER_DDL": userSchemaV1, "REPO_DDL": repoV1DDL} {
		t.Run(name, func(t *testing.T) { checkSchemaSource(t, name, ddl) })
	}
}

func checkSchemaSource(t *testing.T, name, ddl string) {
	source, err := os.ReadFile("../../core/lib/store.py")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(source), "\r\n", "\n")
	marker := name + " = \"\"\""
	start := strings.Index(text, marker)
	if start < 0 {
		t.Fatal("schema assignment not found")
	}
	start += len(marker)
	relEnd := strings.Index(text[start:], "\"\"\"")
	if relEnd < 0 {
		t.Fatal("schema closing delimiter not found")
	}
	want := text[start : start+relEnd]
	if strings.ReplaceAll(ddl, "\r\n", "\n") != want {
		t.Fatalf("embedded schema differs from core/lib/store.py")
	}
}
