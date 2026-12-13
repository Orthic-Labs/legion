package hooks

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDispatchPreToolConvertsAskAfterHandlers(t *testing.T) {
	called := false
	response, err := Dispatch(context.Background(), DispatchRequest{
		Host: HostCodex, Hook: "pre_tool",
		Input: []byte(`{"tool_name":"Bash","tool_input":{"command":"echo hi"}}`),
	}, DispatchDependencies{
		ProjectRoot: t.TempDir(),
		Classify:    func(Envelope) (OperationClass, error) { return OpRead, nil },
		PreTool: func(context.Context, string, Envelope) (HookResult, error) {
			called = true
			return HookResult{Decision: "ask", Reason: "confirm"}, nil
		},
	})
	if !called || err == nil {
		t.Fatalf("want handler and conversion diagnostic, called=%v err=%v", called, err)
	}
	if response.Result.Decision != "deny" || !strings.Contains(response.Result.Reason, "approval state unavailable") {
		t.Fatalf("ask conversion lost denial: %+v", response.Result)
	}
	if response.Output == "" {
		t.Fatal("want rendered denial")
	}
}

func TestDispatchPreservesHandlerDenialAndDiagnostic(t *testing.T) {
	response, err := Dispatch(context.Background(), DispatchRequest{Host: HostCodex, Hook: "pre_tool", Input: []byte(`{"tool_name":"Bash"}`)}, DispatchDependencies{
		Classify: func(Envelope) (OperationClass, error) { return OpBuild, nil },
	})
	if err == nil || response.Result.Decision != "deny" || !strings.Contains(response.Result.Reason, "mandatory hook module failed") || response.Output == "" {
		t.Fatalf("diagnostic or denial lost: result=%+v output=%q err=%v", response.Result, response.Output, err)
	}
}

func TestDispatchRejectsInvalidRequestAndPromptNeedsNoClassifier(t *testing.T) {
	if _, err := Dispatch(context.Background(), DispatchRequest{Host: HostClaude}, DispatchDependencies{}); !errors.Is(err, ErrUsage) {
		t.Fatalf("missing hook: %v", err)
	}
	response, err := Dispatch(context.Background(), DispatchRequest{Host: HostClaude, Hook: "prompt", Input: []byte(`{}`)}, DispatchDependencies{Generic: func(context.Context, string, Envelope) (HookResult, bool, error) {
		return HookResult{}, false, nil
	}})
	if err != nil || response.Envelope.Event != "prompt" || response.Output != "" {
		t.Fatalf("prompt dispatch: response=%+v err=%v", response, err)
	}
}

func TestDispatchPreInvocationContinuesThroughGenericHandlers(t *testing.T) {
	var called []string
	response, err := Dispatch(context.Background(), DispatchRequest{Host: HostAgy, Hook: "pre_invocation", Input: []byte(`{"conversationId":"c","workspacePaths":["C:\\w"],"lastUserInput":"go"}`)}, DispatchDependencies{
		Generic: func(_ context.Context, name string, _ Envelope) (HookResult, bool, error) {
			called = append(called, name)
			return HookResult{}, false, nil
		},
	})
	if err != nil || response.Output == "" || len(called) == 0 {
		t.Fatalf("generic continuation lost: response=%+v called=%v err=%v", response, called, err)
	}
}

func TestDispatchUsesResolvedProjectAndDefaultClassification(t *testing.T) {
	root := t.TempDir()
	res, err := Dispatch(context.Background(), DispatchRequest{Host: HostCodex, Hook: "pre_tool", Input: []byte(`{"tool_name":"Bash","tool_input":{"command":"git push"},"proj":"untrusted"}`)}, DispatchDependencies{ProjectRoot: root})
	if err == nil {
		t.Fatal("missing callback failure")
	}
	if res.Envelope.ProjectRoot != root || res.Result.Code != "hook_failure" || res.Result.Decision != "deny" || res.Output == "" {
		t.Fatalf("unexpected fallback %+v", res)
	}
}

func TestSuccessfulPreToolDoesNotNeedFailureClassifier(t *testing.T) {
	called := false
	res, err := Dispatch(context.Background(), DispatchRequest{Host: HostCodex, Hook: "pre_tool", Input: []byte(`{"tool_name":"Bash","tool_input":{"command":"pwd"}}`)}, DispatchDependencies{
		Classify: func(Envelope) (OperationClass, error) {
			called = true
			return "", errors.New("unexpected classification")
		},
		PreTool: func(context.Context, string, Envelope) (HookResult, error) { return HookResult{}, nil },
	})
	if err != nil || called || res.Result.Decision != "allow" {
		t.Fatalf("got %+v, classified=%v, err=%v", res, called, err)
	}
}
