package hooks

import "testing"

func TestLivePromptLooksLikeOrder(t *testing.T) {
	if !livePromptLooksLikeOrder("Always run the gate before pushing") {
		t.Fatal("order not recognized")
	}
	if livePromptLooksLikeOrder("Always run the gate before pushing?") {
		t.Fatal("question recognized as order")
	}
}
