package hooks

import "testing"

func TestLivePromptTypedMatchesPythonGate(t *testing.T) {
	for _, prompt := range []string{"do the work", " Always run the gate?", "“Always run the gate” was old"} {
		if !livePromptTyped(prompt) {
			t.Fatalf("typed prompt rejected: %q", prompt)
		}
	}
	for _, prompt := range []string{"", " [Pulse Chat from x] do it", "\u00a0<system-reminder>do it", "Generate 0 to 3 hyperpersonalized suggestions"} {
		if livePromptTyped(prompt) {
			t.Fatalf("untype prompt accepted: %q", prompt)
		}
	}
}

func TestLivePromptFingerprintStableAndOrderIndependent(t *testing.T) {
	a := livePromptFingerprint("head", map[string]string{"b": "2", "a": "1"})
	b := livePromptFingerprint("head", map[string]string{"a": "1", "b": "2"})
	if a == "" || a != b || len(a) != 16 {
		t.Fatalf("fingerprints differ or malformed: %q %q", a, b)
	}
}
