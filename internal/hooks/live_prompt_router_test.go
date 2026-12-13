package hooks

import (
	"context"
	"strings"
	"testing"
)

func TestLivePromptRouterEmitsRouteLine(t *testing.T) {
	p := "fix the code in src/app.go"
	got, err := livePromptRouter(context.Background(), Envelope{Prompt: &p})
	if err != nil || !strings.Contains(got.Context, "role=alchemist") || !strings.Contains(got.Context, "domain=engineering") {
		t.Fatalf("got %+v err=%v", got, err)
	}
}
