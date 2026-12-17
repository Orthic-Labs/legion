//go:build !darwin

package apple

import (
	"context"
	"strings"
	"testing"
)

func TestExecutionRejectsUnsupportedHost(t *testing.T) {
	_, err := Invoke(context.Background(), "simulator.list", map[string]any{"execute": true, "policyContext": map[string]any{}})
	if err == nil || !strings.Contains(err.Error(), "unsupported host") {
		t.Fatalf("err=%v", err)
	}
}
