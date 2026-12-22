package hooks

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestHandlerFailuresPreserveJoinedOrder(t *testing.T) {
	err := errors.Join(
		HandlerError{Name: "first", Err: errors.New("one")},
		errors.Join(
			HandlerError{Name: "second", Err: errors.New("two")},
			HandlerError{Name: "third", Err: errors.New("three")},
		),
	)
	want := []HandlerFailure{{"first", "errorString: one"}, {"second", "errorString: two"}, {"third", "errorString: three"}}
	if got := HandlerFailures(err); !reflect.DeepEqual(got, want) {
		t.Fatalf("HandlerFailures() = %#v, want %#v", got, want)
	}
}

func TestHandlerFailuresPlainErrorBecomesDispatcher(t *testing.T) {
	want := []HandlerFailure{{Module: "dispatcher", Error: "errorString: boom"}}
	if got := HandlerFailures(errors.New("boom")); !reflect.DeepEqual(got, want) {
		t.Fatalf("HandlerFailures() = %#v, want %#v", got, want)
	}
}

func TestDispatchFailureLoggingPreservesDenial(t *testing.T) {
	lines := make(chan string, 1)
	recorder := &FailureRecorder{Log: func(line string) error { lines <- line; return nil }}
	response, err := Dispatch(context.Background(), DispatchRequest{Host: HostClaude, Hook: "pre_tool", Input: []byte(`{"tool_name":"Edit","tool_input":{"file_path":".legion/config.json","old_string":"a","new_string":"b"}}`)}, DispatchDependencies{Failures: recorder})
	if err == nil || response.Result.Decision != "deny" || response.Output == "" {
		t.Fatalf("lost denial: %#v %v", response, err)
	}
	select {
	case line := <-lines:
		if !strings.Contains(line, "result=deny") || len([]rune(line)) > 300 {
			t.Fatalf("unexpected fallback %q", line)
		}
	default:
		t.Fatal("missing fallback log")
	}
}

func TestMandatoryFailureOutcomeIsIndependentOfOperationFallback(t *testing.T) {
	for _, op := range []OperationClass{OpRead, OpEdit, OpProtectedEdit} {
		if got := failureOutcome("pre_tool", "edit_guard", op); got != "denied" {
			t.Fatalf("mandatory %s outcome %q", op, got)
		}
		if got := failureOutcome("pre_tool", "bash_gate", op); got != "allowed" {
			t.Fatalf("a failed shell check refuses nothing: %s outcome %q", op, got)
		}
		if got := failureOutcome("pre_tool", "optional", op); got != "allowed" {
			t.Fatalf("optional %s outcome %q", op, got)
		}
	}
}
