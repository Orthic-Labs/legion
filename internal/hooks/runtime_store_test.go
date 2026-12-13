package hooks

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

func TestOpenRuntimeStoreRejectsInvalidPathsBeforeCreation(t *testing.T) {
	if _, err := OpenRuntimeStore(context.Background(), nil, "", "", ""); err == nil {
		t.Fatal("expected invalid path")
	}
}

func TestRuntimeStoreCloseNilSafe(t *testing.T) {
	var store *RuntimeStore
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeStoreDependenciesRejectNilReceiver(t *testing.T) {
	var store *RuntimeStore
	if _, err := store.Dependencies(DispatchDependencies{}, "/abs/project"); err == nil || !strings.Contains(err.Error(), "runtime stores are unavailable") {
		t.Fatalf("expected unavailable store error, got %v", err)
	}
}

func TestRuntimeStoreDependenciesDegradeUserStoreIndependently(t *testing.T) {
	store := &RuntimeStore{
		Repo:    &state.Store{},
		home:    `C:\Users\runner`,
		project: `C:/work/repo`,
	}
	deps, err := store.Dependencies(DispatchDependencies{DB: new(sql.DB)}, `C:\caller\wrong`)
	if err != nil {
		t.Fatal(err)
	}
	if deps.DB != nil {
		t.Fatal("repository database unexpectedly available")
	}
	if deps.Failures == nil || deps.Failures.DB != nil || deps.Failures.Log == nil {
		t.Fatal("user failure recorder did not degrade to fallback log")
	}
	if deps.ProjectRoot != `C:/work/repo` {
		t.Fatalf("project root = %q", deps.ProjectRoot)
	}
}

func TestRuntimeRejectsMalformedRequestsBeforeOpeningStores(t *testing.T) {
	for _, req := range []DispatchRequest{
		{Host: HostCodex, Hook: "pre_tool", Input: []byte("{")},
		{Host: HostCodex, Hook: "pre_tool", Input: []byte("[]")},
		{Host: "unknown", Hook: "pre_tool", Input: []byte("{}")},
	} {
		_, err := DispatchWithRuntime(nil, req, DispatchDependencies{}, nil, "", "", "")
		if !errors.Is(err, ErrUsage) {
			t.Fatalf("invalid request reached state opening: %v", err)
		}
	}
}
