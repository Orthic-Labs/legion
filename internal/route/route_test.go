package route

import "testing"

// Sage settles contested or cross-cutting shapes. The words design, plan and
// architect alone do not need it, and a visual change to a screen is design
// work, whatever the screen is called.
func TestRouteSeparatesSageFromRoutineDesign(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ prompt, domain, role string }{
		{"polish the onboarding screen spacing", "design", "alchemist"},
		{"fix the dashboard API timeout", "engineering", "alchemist"},
		{"change settings persistence", "engineering", "alchemist"},
		{"design a coordinated migration for three independently updated apps", "engineering", "sage"},

		{"make the sidebar layout tighter", "design", "alchemist"},
		{"design the retry helper for the client", "engineering", ""},
		{"should the retry helper live in the client or the server?", "engineering", "sage"},
		{"design a session format shared across all repos", "engineering", "sage"},
		{"the settings screen crashes on save", "engineering", "legion"},
		{"schedule the onboarding meeting", "operations", ""},
	}
	for _, c := range cases {
		got, err := Classify(c.prompt, Config{}, rules, Facts{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Conditions.Domain != c.domain || got.Role != c.role {
			t.Errorf("%q: domain=%s role=%q why=%q, want domain=%s role=%q", c.prompt, got.Conditions.Domain, got.Role, got.Why, c.domain, c.role)
		}
		if problems := CheckRoute(got); len(problems) != 0 {
			t.Errorf("%q: %v", c.prompt, problems)
		}
	}
}
