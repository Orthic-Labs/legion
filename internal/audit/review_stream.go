package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ReviewStreamUsage is the cumulative usage receipt emitted by one native turn.
// Nil counters mean native output did not provide a trustworthy counter.
type ReviewStreamUsage struct {
	InputTokens       *uint64
	OutputTokens      *uint64
	CachedInputTokens *uint64
	RetryTokens       *uint64
	ThinkingTokens    *uint64
}

type ReviewSchemaRejection struct{ Keyword, Path string }

// ReviewStreamObservation contains bounded, model-independent stream facts.
type ReviewStreamObservation struct {
	SessionID        string
	ObservedModels   []string
	StructuredOutput any
	Usage            ReviewStreamUsage
	RawUsage         map[string]any
	Failure          string
	SchemaRejection  *ReviewSchemaRejection
}

// DecodeReviewStream decodes newline-delimited native events. It never returns
// model error bodies; terminal failures are reduced to protocol categories.
func DecodeReviewStream(data []byte, schema any) (ReviewStreamObservation, error) {
	var out ReviewStreamObservation
	seenTerminal := false
	var session string
	s := bufio.NewScanner(bytes.NewReader(data))
	s.Buffer(make([]byte, 4096), 4<<20)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" {
			continue
		}
		var raw map[string]any
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		if err := dec.Decode(&raw); err != nil {
			return out, fmt.Errorf("native stream JSON: %w", err)
		}
		if seenTerminal {
			return out, errors.New("native data after terminal result")
		}
		if id, ok := raw["session_id"].(string); ok {
			if id == "" || session != "" && id != session {
				return out, errors.New("native session identity changed")
			}
			session = id
			out.SessionID = id
		}
		if model, ok := raw["model"].(string); ok {
			addModel(&out, model)
		}
		if msg, ok := raw["message"].(map[string]any); ok {
			if model, ok := msg["model"].(string); ok {
				addModel(&out, model)
			}
			if content, ok := msg["content"].([]any); ok {
				for _, item := range content {
					if m, ok := item.(map[string]any); ok && m["type"] == "tool_use" && m["name"] != "StructuredOutput" {
						return out, errors.New("native host exposed unsupported tool")
					}
				}
			}
		}
		if raw["type"] == "result" {
			seenTerminal = true
			if err := reconcileReviewUsage(raw, &out); err != nil {
				return out, err
			}
			if f := reviewTerminalFailure(raw); f != "" {
				out.Failure = f
				continue
			}
			if value, ok := raw["structured_output"]; ok {
				out.StructuredOutput = value
			} else if text, ok := raw["result"].(string); ok {
				_ = json.Unmarshal([]byte(text), &out.StructuredOutput)
			}
			if schema != nil && out.StructuredOutput != nil {
				if rej := reviewSchemaRejection(out.StructuredOutput, schema, "", 0); rej != nil {
					out.SchemaRejection = rej
					return out, errors.New("structured output does not match schema")
				}
			}
		}
	}
	if err := s.Err(); err != nil {
		return out, fmt.Errorf("native stream: %w", err)
	}
	return out, nil
}

func addModel(o *ReviewStreamObservation, model string) {
	for _, x := range o.ObservedModels {
		if x == model {
			return
		}
	}
	if len(o.ObservedModels) < 16 {
		o.ObservedModels = append(o.ObservedModels, model)
	}
}

func reconcileReviewUsage(raw map[string]any, out *ReviewStreamObservation) error {
	v, ok := raw["usage"].(map[string]any)
	if !ok {
		return nil
	}
	out.RawUsage = v
	get := func(k string) *uint64 {
		n, ok := v[k].(json.Number)
		if !ok {
			return nil
		}
		x, err := strconv.ParseUint(n.String(), 10, 64)
		if err != nil {
			return nil
		}
		return &x
	}
	ordinary, read, create := get("input_tokens"), get("cache_read_input_tokens"), get("cache_creation_input_tokens")
	if ordinary != nil && read != nil && create != nil {
		if x, ok := add3(*ordinary, *read, *create); ok {
			out.Usage.InputTokens = &x
		}
	}
	out.Usage.CachedInputTokens = read
	out.Usage.OutputTokens = get("output_tokens")
	think := uint64(0)
	if d, ok := v["output_tokens_details"].(map[string]any); ok {
		if x := getNumber(d["thinking_tokens"]); x != nil {
			think = *x
		}
	}
	out.Usage.ThinkingTokens = &think
	if out.Usage.InputTokens != nil && out.Usage.OutputTokens != nil {
		z := uint64(0)
		out.Usage.RetryTokens = &z
	}
	return nil
}
func getNumber(v any) *uint64 {
	n, ok := v.(json.Number)
	if !ok {
		return nil
	}
	x, e := strconv.ParseUint(n.String(), 10, 64)
	if e != nil {
		return nil
	}
	return &x
}
func add3(a, b, c uint64) (uint64, bool) {
	if ^uint64(0)-a < b {
		return 0, false
	}
	x := a + b
	if ^uint64(0)-x < c {
		return 0, false
	}
	return x + c, true
}

func reviewTerminalFailure(raw map[string]any) string {
	bad, _ := raw["is_error"].(bool)
	reason, _ := raw["stop_reason"].(string)
	if !bad && reason != "max_tokens" {
		return ""
	}
	sub, _ := raw["subtype"].(string)
	switch sub {
	case "error_during_execution", "error_max_turns", "error_max_budget_usd", "error_max_structured_output_retries":
	default:
		sub = "unknown"
	}
	if reason != "end_turn" && reason != "max_tokens" && reason != "stop_sequence" && reason != "tool_use" && reason != "pause_turn" && reason != "refusal" && reason != "model_context_window_exceeded" {
		reason = "unknown"
	}
	turns := "unknown"
	if n, ok := raw["num_turns"].(json.Number); ok {
		if x, e := strconv.ParseUint(n.String(), 10, 32); e == nil {
			turns = strconv.FormatUint(x, 10)
		}
	}
	return "native result failed/refused; subtype=" + sub + "; num_turns=" + turns + "; stop_reason=" + reason + "; raw usage retained"
}

func ValidateReviewSchema(value, schema any) error { return validateReviewSchema(value, schema, 0) }
func validateReviewSchema(value, schema any, depth int) error {
	if depth > 64 {
		return errors.New("structured schema nesting exceeds bound")
	}
	s, ok := schema.(map[string]any)
	if !ok {
		return errors.New("host schema must be object")
	}
	allowed := map[string]bool{"type": true, "properties": true, "required": true, "additionalProperties": true, "oneOf": true, "enum": true, "items": true}
	for k := range s {
		if !allowed[k] {
			return fmt.Errorf("unsupported host schema constraint:%s", k)
		}
	}
	if kind, ok := s["type"].(string); ok && !reviewType(value, kind) {
		return fmt.Errorf("structured output expected %s", kind)
	}
	if a, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range a {
			if sameJSON(value, x) {
				found = true
			}
		}
		if !found {
			return errors.New("structured output enum mismatch")
		}
	}
	if fields, ok := value.(map[string]any); ok {
		if req, ok := s["required"].([]any); ok {
			for _, x := range req {
				k, _ := x.(string)
				if _, yes := fields[k]; !yes {
					return errors.New("structured output required field missing")
				}
			}
		}
		props, _ := s["properties"].(map[string]any)
		for k, v := range fields {
			c, yes := props[k]
			if !yes && s["additionalProperties"] == false {
				return fmt.Errorf("unexpected structured field:%s", k)
			}
			if yes {
				if err := validateReviewSchema(v, c, depth+1); err != nil {
					return err
				}
			}
		}
	}
	if items, ok := value.([]any); ok {
		if c, yes := s["items"]; yes {
			for _, v := range items {
				if err := validateReviewSchema(v, c, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func reviewType(v any, k string) bool {
	switch k {
	case "object":
		_, x := v.(map[string]any)
		return x
	case "array":
		_, x := v.([]any)
		return x
	case "string":
		_, x := v.(string)
		return x
	case "boolean":
		_, x := v.(bool)
		return x
	case "null":
		return v == nil
	case "integer":
		n, ok := v.(json.Number)
		return ok && !strings.ContainsAny(n.String(), ".eE")
	case "number":
		_, ok := v.(json.Number)
		return ok
	}
	return false
}
func reviewSchemaRejection(v, s any, path string, depth int) *ReviewSchemaRejection {
	if depth > 64 || ValidateReviewSchema(v, s) == nil {
		return nil
	}
	m, ok := s.(map[string]any)
	if !ok {
		return nil
	}
	if k, ok := m["type"].(string); ok && !reviewType(v, k) {
		return &ReviewSchemaRejection{"type", path}
	}
	for _, k := range []string{"enum", "oneOf", "required", "additionalProperties"} {
		if _, ok := m[k]; ok {
			return &ReviewSchemaRejection{k, path}
		}
	}
	return nil
}
