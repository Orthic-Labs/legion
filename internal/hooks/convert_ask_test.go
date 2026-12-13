package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestConvertAskDeniesCanceledContextBeforeStore(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := ConvertAsk(ctx, nil, Envelope{Host: HostCodex}, t.TempDir(), 1, nil, HookResult{Decision: "ask", Reason: "confirm"})
	if !errors.Is(err, context.Canceled) || got.Decision != "deny" {
		t.Fatalf("got %#v, err %v", got, err)
	}
}

func TestConvertAskPreservesAskForSupportedHost(t *testing.T) {
	got, err := ConvertAsk(context.Background(), nil, Envelope{Host: HostClaude}, t.TempDir(), 1, nil, HookResult{Decision: "ask", Reason: "confirm"})
	if err != nil || got.Decision != "ask" || got.Reason != "confirm" {
		t.Fatalf("got %#v, err %v", got, err)
	}
}

func TestConvertAskFailsClosedWithoutApprovalStore(t *testing.T) {
	command := " echo hi "
	got, err := ConvertAsk(context.Background(), nil, Envelope{Host: HostCodex, Tool: &Tool{Kind: "shell", Command: &command}}, t.TempDir(), 1, nil, HookResult{Decision: "ask", Reason: "confirm", Context: "ctx"})
	if err == nil || got.Decision != "deny" || got.Context != "ctx" {
		t.Fatalf("got %#v, err %v", got, err)
	}
}

func TestConvertAskPolicyNoneDeniesSupportedHostWithoutStore(t *testing.T) {
	got, err := ConvertAsk(context.Background(), nil, Envelope{Host: HostMuse}, t.TempDir(), 1, map[string]any{"interrupt": map[string]any{"policy": "none"}}, HookResult{Decision: "ask"})
	if err == nil || got.Decision != "deny" {
		t.Fatalf("got %#v, err %v", got, err)
	}
}

func TestNormalizedEditPathsStableAndProjectRelative(t *testing.T) {
	root := t.TempDir()
	path, _ := json.Marshal("b.go")
	got, err := NormalizedEditPaths(Envelope{Tool: &Tool{Kind: "edit", Input: map[string]json.RawMessage{"path": path}}}, root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"b.go"}) {
		t.Fatalf("got %#v", got)
	}
}

func TestConvertAskIgnoresNonAsk(t *testing.T) {
	want := HookResult{Decision: "deny", Reason: "blocked"}
	got, err := ConvertAsk(context.Background(), nil, Envelope{Host: HostCodex}, "", 0, nil, want)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, err %v", got, err)
	}
}
