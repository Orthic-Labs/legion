package hooks

// InvocationState is the caller-owned snapshot needed to detect a prompt
// transition. It deliberately contains no persistence or runtime handles.
type InvocationState struct {
	Session   string
	Prompt    string
	HasPrompt bool
}

// InvocationTransition is the pure result of evaluating one invocation.
type InvocationTransition struct {
	NewPrompt bool
	Next      InvocationState
}

const invocationPromptLimit = 300

// TransitionInvocation ports core/hooks/pre_invocation.py's _new_prompt
// decision without reading or writing state. Prior is supplied by the caller;
// Next is a value to retain for the following invocation.
func TransitionInvocation(env Envelope, prior InvocationState) InvocationTransition {
	session := env.Session
	if session == "" {
		session = "default"
	}
	if env.Prompt == nil || *env.Prompt == "" {
		return InvocationTransition{Next: prior}
	}

	prompt := invocationPromptPrefix(*env.Prompt)
	next := InvocationState{Session: session, Prompt: prompt, HasPrompt: true}
	if env.InvocationNum != nil {
		return InvocationTransition{
			NewPrompt: *env.InvocationNum == 0,
			Next:      next,
		}
	}
	priorSession := prior.Session
	if priorSession == "" {
		priorSession = "default"
	}
	return InvocationTransition{
		NewPrompt: priorSession != session || !prior.HasPrompt || prior.Prompt != prompt,
		Next:      next,
	}
}

func invocationPromptPrefix(prompt string) string {
	runes := []rune(prompt)
	if len(runes) > invocationPromptLimit {
		runes = runes[:invocationPromptLimit]
	}
	return string(runes)
}
