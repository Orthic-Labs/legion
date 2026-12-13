package hooks

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"
)

func TestRunHostRejectsMissingDriver(t *testing.T) {
	var stderr bytes.Buffer
	if code := RunHost(context.Background(), []string{HostCodex, "pre_tool"}, strings.NewReader(`{}`), nil, &stderr, DispatchDependencies{}, nil, "", "", ""); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "missing SQLite driver") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunHostArgumentOrder(t *testing.T) {
	var stderr bytes.Buffer
	if code := RunHost(context.Background(), []string{HostCodex}, strings.NewReader("{"), nil, &stderr, DispatchDependencies{}, nil, "", "", ""); code != 0 {
		t.Fatalf("usage exit code = %d", code)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunHostRejectsInvalidRequestsBeforeStoreAccess(t *testing.T) {
	for _, tc := range []struct{ host, input, reason string }{{"unknown", "{}", "unknown host"}, {HostCodex, "[1]", "invalid request"}, {HostCodex, "{", "invalid request"}, {HostCodex, "", "missing SQLite driver"}} {
		var out, diag bytes.Buffer
		if code := RunHost(context.Background(), []string{tc.host, "pre_tool"}, strings.NewReader(tc.input), &out, &diag, DispatchDependencies{}, nil, "", "", ""); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), tc.reason) {
			t.Fatalf("code=%d diag=%s", code, diag.String())
		}
	}
}

func TestHostPreservesDenialOnDiagnostic(t *testing.T) {
	var out, diag bytes.Buffer
	failure := errors.New("private payload")
	resp := DispatchResponse{Envelope: Envelope{KnownHost: true}, Output: "denied"}
	if code := emitHostResponse(&out, &diag, resp, failure); code != 0 || out.String() != "denied" || strings.Contains(diag.String(), "private payload") {
		t.Fatal("lost denial or disclosed diagnostic")
	}
	if emitHostResponse(&out, &diag, DispatchResponse{}, failure) == 0 || emitHostResponse(nil, &diag, resp, nil) == 0 {
		t.Fatal("lost decision reported as success")
	}
}

func TestRunHostRendersCancellationDenial(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, diag bytes.Buffer
	if code := RunHost(ctx, []string{HostCodex, "pre_tool"}, strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"pwd"}}`), &out, &diag, DispatchDependencies{}, &sqlite.Driver{}, t.TempDir(), t.TempDir(), ""); code != 0 {
		t.Fatalf("code=%d diag=%s", code, diag.String())
	}
	if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), "hook canceled") {
		t.Fatalf("output=%q", out.String())
	}
}

func TestRunHostCancellationUnblocksReader(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	var out, diag bytes.Buffer
	started := time.Now()
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	code := RunHost(ctx, []string{HostCodex, "pre_tool"}, reader, &out, &diag, DispatchDependencies{}, &sqlite.Driver{}, t.TempDir(), t.TempDir(), "")
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("blocked reader was not canceled: %s", elapsed)
	}
	if code != 0 || !strings.Contains(out.String(), "hook timed out") {
		t.Fatalf("code=%d output=%q diag=%q", code, out.String(), diag.String())
	}
}
