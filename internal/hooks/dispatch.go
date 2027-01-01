package hooks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// OperationClassifier supplies the caller's policy classification. Dispatch
// does not inspect commands or invent a fallback classification.
type OperationClassifier func(Envelope) (OperationClass, error)

// DispatchRequest is one host hook invocation. Input is the raw host payload.
type DispatchRequest struct {
	Host  string
	Hook  string
	Input []byte
}

// DispatchDependencies contains all effect and policy seams for one request.
// DB is caller-owned and scoped; Dispatch never opens or closes it.
type DispatchDependencies struct {
	live        bool
	Telemetry   *telemetry.Run // The record of this run; nil records nothing.
	DB          *sql.DB
	Repo        *state.Store     // Repository store; nil when unavailable.
	User        *state.Store     // User store (orders, failures); caller-owned.
	Failures    *FailureRecorder // Separate user database, never the repository store.
	ProjectRoot string
	Home        string // The user's home; its .legion folder holds user-level logs.
	Updated     string // Context for the first prompt a session sends after an update.
	Notice      string // One visible message added to this dispatch's result.
	Now         int64
	Config      map[string]any
	Disabled    string
	Classify    OperationClassifier
	Policy      ClassificationPolicy
	PreTool     PreToolHandler
	Stop        StopHandler
	Arbiter     StopArbiter
	Generic     GenericHandler
	SessionPin  SessionPinner
}

// DispatchResponse retains normalized input, merged decision, and host output.
// Result remains available when a downstream stage reports an error.
type DispatchResponse struct {
	Envelope Envelope
	Result   HookResult
	Output   string
	Pin      *SessionPin
}

// Dispatch composes decode, one planned runner, ask conversion, and render.
// Handler diagnostics are returned with their merged result; denials are never
// replaced by an empty result when a later stage fails.
func Dispatch(ctx context.Context, req DispatchRequest, deps DispatchDependencies) (DispatchResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if req.Hook == "" {
		return DispatchResponse{}, fmt.Errorf("%w: missing hook", ErrUsage)
	}
	env, err := DecodeEnvelope(req.Host, req.Hook, req.Input)
	if err != nil {
		return DispatchResponse{}, err
	}
	env.ProjectRoot = deps.ProjectRoot
	if env.Cwd == "" {
		env.Cwd = env.ProjectRoot
	} else if env.ProjectRoot == "" && !filepath.IsAbs(filepath.FromSlash(env.Cwd)) {
		// No usable project, and the host's directory is not a path on this
		// machine (a foreign platform's, or relative). Handlers that fall back
		// to the working directory must not resolve it against our own.
		env.Cwd = ""
	}
	if deps.Config == nil {
		deps.Config = map[string]any{}
	}
	// Keep one caller-owned deadline across handlers, approval conversion, and
	// host rendering. Individual runners may use a shorter internal budget.
	runCtx := ctx
	plan := PlanEnvelope(env, deps.Disabled)
	if plan.TimeoutSeconds > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, dispatchBudget(plan.TimeoutSeconds))
		defer cancel()
	}

	var result HookResult
	var runErr error
	var stopWindow stopRecordWindow
	var classified OperationClass
	var classErr error
	classify := func() (OperationClass, error) {
		if classified != "" || classErr != nil {
			return classified, classErr
		}
		classCtx := runCtx
		// runCtx may be expired by the handler budget or the caller's deadline.
		// Take a bounded part of the emit margin for fallback classification: it
		// tells an ordinary edit from a protected one. A cancellation is honored.
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) && !errors.Is(ctx.Err(), context.Canceled) {
			var cancel context.CancelFunc
			classCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 100*time.Millisecond)
			defer cancel()
		}
		classified, classErr = awaitHandler(classCtx, func() (OperationClass, error) {
			if deps.Classify != nil {
				return deps.Classify(env)
			}
			return ClassifyOperation(env, env.ProjectRoot, deps.Policy)
		})
		if classErr == nil && classified == "" {
			classErr = errors.New("hooks: operation evidence is missing: classification")
		}
		return classified, classErr
	}
	switch env.Event {
	case "pre_tool":
		result, runErr = runPreTool(runCtx, env, deps.Disabled, classify, deps.PreTool)
		converted, convertErr := ConvertAsk(runCtx, deps.DB, env, deps.ProjectRoot, deps.Now, deps.Config, result)
		result = converted
		runErr = errors.Join(runErr, convertErr)
	case "stop":
		classified = OpClaim
		result, runErr, stopWindow = runStop(runCtx, env, deps.Disabled, deps.Stop, deps.Arbiter)
	default:
		handler := deps.Generic
		if req.Hook == "pre_invocation" {
			invocation := NewPreInvocationHandler(deps.DB, deps.ProjectRoot)
			handler = func(handlerCtx context.Context, name string, event Envelope) (HookResult, bool, error) {
				if name == "pre_invocation" {
					return invocation(handlerCtx, name, event)
				}
				if deps.Generic == nil {
					return HookResult{}, false, errors.New("missing handler callback")
				}
				return deps.Generic(handlerCtx, name, event)
			}
		}
		result, runErr = RunGeneric(runCtx, env, deps.Disabled, handler)
	}

	if deps.Updated != "" {
		result.Context = strings.TrimPrefix(result.Context+"\n"+deps.Updated, "\n")
	}
	if deps.Notice != "" {
		if result.UserMessage != "" {
			result.UserMessage += "\n"
		}
		result.UserMessage += deps.Notice
	}

	// Rendering is pure and must still run after a handler deadline.
	renderEvent := env.Event
	if env.Tool != nil && env.Tool.Failure {
		// C04 15D-1: the host names its failure event in the reply.
		renderEvent = "post_tool_failure"
	}
	output, renderErr := Render(env.Host, renderEvent, result)
	response := DispatchResponse{Envelope: env, Result: result, Output: output}
	diagnostic := errors.Join(runErr, renderErr)
	if diagnostic != nil && deps.Failures != nil {
		// A stop check deliberately leaves a reserve for arbitration, warning
		// and recording. Use its remaining bounded time for the receipt rather
		// than throwing it away under a fixed 100ms persistence deadline.
		recordCtx, cancel := failureRecordContext(env.Event, ctx, stopWindow, time.Now())
		defer cancel()
		recorder := *deps.Failures
		_, recordErr := awaitHandler(recordCtx, func() (struct{}, error) {
			return struct{}{}, recorder.Record(recordCtx, env, classified, result, diagnostic)
		})
		return response, errors.Join(diagnostic, recordErr)
	}
	return response, diagnostic
}

const failureRecordFallback = 100 * time.Millisecond

// failureRecordBudget uses no more than the actual allocated stop reserve
// or the time left before the stop deadline. Keep the original bounded
// fallback when the reserve is missing, spent, or the caller is cancelled.
func failureRecordBudget(event string, caller context.Context, window stopRecordWindow, now time.Time) time.Duration {
	if event != "stop" || errors.Is(caller.Err(), context.Canceled) {
		return failureRecordFallback
	}
	return max(failureRecordFallback, min(window.reserve, window.deadline.Sub(now)))
}

func failureRecordContext(event string, caller context.Context, window stopRecordWindow, now time.Time) (context.Context, context.CancelFunc) {
	budget := failureRecordBudget(event, caller, window, now)
	if budget <= failureRecordFallback {
		return context.WithTimeout(context.WithoutCancel(caller), failureRecordFallback)
	}
	// Use the absolute bound calculated from the same instant, not a new
	// relative timeout that could run past the allocated stop deadline.
	recordCtx, cancel := context.WithDeadline(context.WithoutCancel(caller), now.Add(budget))
	// A late explicit caller cancellation must not wait for the extended
	// reserve. Deadline expiry retains the existing bounded recording policy.
	stop := context.AfterFunc(caller, func() {
		if errors.Is(caller.Err(), context.Canceled) {
			cancel()
		}
	})
	return recordCtx, func() {
		stop()
		cancel()
	}
}

// classifyFailure refuses an edit whose class could not be worked out. Any other
// call goes on: a failed hook does not refuse a shell command (C04 22D-1).
func classifyFailure(env Envelope, reason string) HookResult {
	kind := ""
	if env.Tool != nil {
		kind = env.Tool.Kind
	}
	if HookKey(env.Event, kind) != "pre_tool_edit" {
		return FillDecision(HookResult{})
	}
	return HookResult{
		Decision: "deny",
		Reason:   "[legion] operation classification unavailable; sensitive operations are refused until evidence is available: " + reason,
		Code:     "operation_classification",
	}
}
