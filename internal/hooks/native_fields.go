package hooks

import (
	"bytes"
	"encoding/json"
	"strconv"
)

func decodeNativeFields(env *Envelope, m map[string]json.RawMessage) {
	if s, ok := asString(m["prompt"]); ok {
		env.Prompt = &s
	}
	if s, ok := asString(m["final_message"]); ok {
		env.FinalMessage = &s
	}
	if items, ok := asArray(m["calls"]); ok {
		env.Calls = decodeNativeCalls(items)
	}
	env.Trigger, _ = asString(m["trigger"])
	env.Source, _ = asString(m["source"])
	env.TranscriptPath, _ = asString(m["transcript_path"])
	if obj, ok := asObject(m["extra"]); ok {
		env.Extra = obj
	}
}

func decodeNativeCalls(items []json.RawMessage) []Call {
	calls := make([]Call, 0, len(items))
	for _, item := range items {
		obj, ok := asObject(item)
		if !ok {
			continue
		}
		var c Call
		c.Name, _ = asString(obj["name"])
		c.Kind, _ = asString(obj["kind"])
		c.Output, _ = asString(obj["output"])
		if !isNull(obj["input"]) {
			c.Input = obj["input"]
		}
		if n, err := strconv.Atoi(string(bytes.TrimSpace(obj["exit_code"]))); err == nil {
			c.ExitCode = &n
		}
		switch string(bytes.TrimSpace(obj["is_error"])) {
		case "true":
			t := true
			c.IsError = &t
		case "false":
			f := false
			c.IsError = &f
		}
		calls = append(calls, c)
	}
	return calls
}
