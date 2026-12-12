package hooks

import (
	"bytes"
	"encoding/json"
	"strconv"
)

func nativeTool(raw json.RawMessage) *Tool {
	obj, ok := asObject(raw)
	if !ok {
		return nil
	}
	tool := &Tool{Input: map[string]json.RawMessage{}}
	tool.Name, _ = asString(obj["name"])
	tool.Kind, _ = asString(obj["kind"])
	if in, ok := asObject(obj["input"]); ok {
		tool.Input = in
	}
	if s, ok := asString(obj["command"]); ok {
		tool.Command = &s
	}
	if s, ok := asString(obj["output"]); ok {
		tool.Output = &s
	}
	if !isNull(obj["output_obj"]) {
		tool.OutputObj = obj["output_obj"]
	}
	if n, err := strconv.Atoi(string(bytes.TrimSpace(obj["exit_code"]))); err == nil {
		tool.ExitCode = &n
	}
	return tool
}
