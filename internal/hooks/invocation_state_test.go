package hooks

import "testing"

func TestTransitionInvocationFirstPrompt(t *testing.T) {
	prompt := "hello"
	got := TransitionInvocation(Envelope{Session: "s1", Prompt: &prompt}, InvocationState{})
	if !got.NewPrompt || got.Next.Prompt != prompt || !got.Next.HasPrompt {
		t.Fatalf("transition = %#v", got)
	}
}

func TestTransitionInvocationSessionChangeIsNew(t *testing.T) {
	prompt := "hello"
	prior := InvocationState{Session: "s1", Prompt: prompt, HasPrompt: true}
	got := TransitionInvocation(Envelope{Session: "s2", Prompt: &prompt}, prior)
	if !got.NewPrompt || got.Next.Session != "s2" {
		t.Fatalf("transition = %#v", got)
	}
}

func TestTransitionInvocationSamePromptIsNotNew(t *testing.T) {
	prompt := "hello"
	prior := InvocationState{Session: "default", Prompt: prompt, HasPrompt: true}
	got := TransitionInvocation(Envelope{Prompt: &prompt}, prior)
	if got.NewPrompt || got.Next != prior {
		t.Fatalf("transition = %#v, prior = %#v", got, prior)
	}
}

func TestTransitionInvocationUsesFirst300UnicodeCharacters(t *testing.T) {
	prompt := "🙂" + string(make([]rune, 299))
	// Keep first 300 runes equal while changing only the ignored suffix.
	runes := []rune(prompt)
	for i := range runes {
		runes[i] = 'x'
	}
	runes[0] = '🙂'
	first := string(runes) + "-one"
	second := string(runes) + "-two"
	prior := TransitionInvocation(Envelope{Prompt: &first}, InvocationState{}).Next
	got := TransitionInvocation(Envelope{Prompt: &second}, prior)
	if got.NewPrompt || len([]rune(got.Next.Prompt)) != invocationPromptLimit {
		t.Fatalf("transition = %#v", got)
	}
}

func TestTransitionInvocationEmptyPromptPreservesPrior(t *testing.T) {
	prior := InvocationState{Prompt: "old", HasPrompt: true}
	empty := ""
	got := TransitionInvocation(Envelope{Prompt: &empty}, prior)
	if got.NewPrompt || got.Next != prior {
		t.Fatalf("transition = %#v, prior = %#v", got, prior)
	}
}

func TestTransitionInvocationDoesNotMutatePrior(t *testing.T) {
	prompt := "new"
	prior := InvocationState{Prompt: "old", HasPrompt: true}
	_ = TransitionInvocation(Envelope{Prompt: &prompt}, prior)
	if prior.Prompt != "old" || !prior.HasPrompt {
		t.Fatalf("prior mutated: %#v", prior)
	}
}

func TestInvocationNormalizesLegacySession(t *testing.T) {
	prompt := "repeat"
	got := TransitionInvocation(Envelope{Prompt: &prompt}, InvocationState{Prompt: prompt, HasPrompt: true})
	if got.NewPrompt || got.Next.Session != "default" {
		t.Fatalf("legacy session: %#v", got)
	}
}
