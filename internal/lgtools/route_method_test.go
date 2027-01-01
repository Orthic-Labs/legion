package lgtools

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/route"
)

// A host requesting JSON must receive the same advisory method as the live
// prompt hook and --line. Ordinary routing retains the established keys.
func TestRunRouteEmitsMethodOnlyWhenApplicable(t *testing.T) {
	rules, err := route.DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	deps := RouteDeps{
		Classify: func(_, prompt string) (route.Route, error) {
			return route.Classify(prompt, route.Config{}, rules, route.Facts{Failure: true})
		},
		Record: func(_ string, hint map[string]any) bool {
			data = hint
			return true
		},
	}
	var out, errOut bytes.Buffer
	prompt := "No, you will test and close the 238."
	if code := RunRouteWith([]string{prompt}, strings.NewReader(""), &out, &errOut, deps); code != 0 {
		t.Fatalf("route: exit %d, stderr %s", code, errOut.String())
	}
	var obj map[string]any
	if err := json.Unmarshal(out.Bytes(), &obj); err != nil {
		t.Fatalf("route JSON: %v", err)
	}
	if obj["skill"] != "legion:qa" || obj["role"] != nil || data["skill"] != obj["skill"] {
		t.Fatalf("JSON method mismatch: output %v, record %v", obj, data)
	}
	out.Reset()
	errOut.Reset()
	if code := RunRouteWith([]string{"--line", "--no-record", prompt}, strings.NewReader(""), &out, &errOut, deps); code != 0 ||
		!strings.Contains(out.String(), "failure; skill=legion:qa") {
		t.Fatalf("line route mismatch: %d %q %q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := RunRoute([]string{"--no-record", "fix the code in src/app.go"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("ordinary route: %d %q", code, errOut.String())
	}
	obj = nil
	if err := json.Unmarshal(out.Bytes(), &obj); err != nil {
		t.Fatal(err)
	}
	if _, exists := obj["skill"]; exists || len(obj) != 7 || obj["role"] != "alchemist" {
		t.Fatalf("ordinary route keys changed: %v", obj)
	}
}
