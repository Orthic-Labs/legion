package hooks

import (
	"context"
	"testing"
)

func TestJoinInvocationContextPreservesOrder(t *testing.T) {
	if got := joinInvocationContext([]string{"one", "two"}); got != "one\ntwo" {
		t.Fatalf("got %q", got)
	}
}

func TestJoinInvocationContextEmpty(t *testing.T) {
	if got := joinInvocationContext(nil); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestInvocationSchemaVersionMatchesStoreMigration(t *testing.T) {
	if invocationSchemaVersion != 1 {
		t.Fatalf("schema version = %d, store.py migration latest = 1", invocationSchemaVersion)
	}
}

func TestNilInvocationStoreReportsNonemptyPromptFresh(t *testing.T) {
	prompt := "hello"
	var db *InvocationDB
	_, fresh, err := db.Handle(context.Background(), "pre_invocation", Envelope{Prompt: &prompt})
	if err != nil || !fresh {
		t.Fatalf("fresh=%v err=%v", fresh, err)
	}
}

func TestNilInvocationStoreReportsEmptyPromptNotFresh(t *testing.T) {
	empty := ""
	var db *InvocationDB
	_, fresh, err := db.Handle(context.Background(), "pre_invocation", Envelope{Prompt: &empty})
	if err != nil || fresh {
		t.Fatalf("fresh=%v err=%v", fresh, err)
	}
}
