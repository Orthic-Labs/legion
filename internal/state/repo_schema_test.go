package state

import "testing"

func TestRepoSchemaDDLIsEmbedded(t *testing.T) {
	if len(repoV1DDL) == 0 || len(repoSQLStatements(repoV1DDL)) < 20 {
		t.Fatal("repository schema was not embedded or split")
	}
}

func TestRepoSQLStatementsKeepTriggerBodiesIntact(t *testing.T) {
	for _, stmt := range repoSQLStatements(repoV1DDL) {
		if len(stmt) >= 14 && stmt[:14] == "CREATE TRIGGER" && stmt[len(stmt)-4:] != "END;" {
			t.Fatalf("trigger split early: %q", stmt)
		}
	}
}
