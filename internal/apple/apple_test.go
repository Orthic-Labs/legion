package apple

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

func TestCatalogIsInspectableWithoutAppleTools(t *testing.T) {
	v, err := Invoke(context.Background(), "catalog", map[string]any{})
	if err != nil || v["backend"] != "legion-apple" {
		t.Fatalf("catalog: %#v %v", v, err)
	}
}

func TestInputMustBeObject(t *testing.T) {
	var out strings.Builder
	if err := Run(context.Background(), "catalog", []byte("[]"), &out); err == nil {
		t.Fatal("array input accepted")
	}
}

func TestExecutionRejectsUnsupportedHost(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("host supports Apple execution")
	}
	_, err := Invoke(context.Background(), "simulator.list", map[string]any{"execute": true, "policyContext": map[string]any{}})
	if err == nil || !strings.Contains(err.Error(), "unsupported host") {
		t.Fatalf("err=%v", err)
	}
}

func TestPlanNeverExecutes(t *testing.T) {
	v, err := Invoke(context.Background(), "app-store", map[string]any{"action": "apps"})
	if err != nil || v["execute"] != false {
		t.Fatalf("plan: %#v %v", v, err)
	}
	if _, err := json.Marshal(v); err != nil {
		t.Fatal(err)
	}
}

func TestUnknownOperationIsRejected(t *testing.T) {
	if _, err := Invoke(context.Background(), "not-an-operation", map[string]any{}); err == nil {
		t.Fatal("unknown operation accepted")
	}
}

func TestExecutionRequiresPolicyContext(t *testing.T) {
	if _, err := Invoke(context.Background(), "simulator.list", map[string]any{"execute": true}); err == nil || !strings.Contains(err.Error(), "policyContext") {
		t.Fatalf("err=%v", err)
	}
}

func TestRejectNullAndUnverifiedGrant(t *testing.T) {
	var out strings.Builder
	if err := Run(context.Background(), "catalog", []byte("null"), &out); err == nil {
		t.Fatal("accepted null")
	}
	if _, err := Invoke(context.Background(), "simulator.list", map[string]any{"execute": true, "policyContext": map[string]any{"operation": "execute"}}); err == nil {
		t.Fatal("accepted caller authorization")
	}
}
