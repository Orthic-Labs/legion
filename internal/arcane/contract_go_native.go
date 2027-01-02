package arcane

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"time"
)

// Pure Gate R3 parser mirror, qualification-gate/src/go_execution_evidence.go.
// Exact staged producer file SHA below; only names/type declaration adapted.
// Scratch correlation only, not qualified producer readback. A future native
// adapter must share one authoritative parser and pin its actual deployed identity.
const provisionalGateParserSHA = "fe1a1d6ee6a70d401e654f7e048ab87ec2872bbeccd39fc83ebab8ecc1ae7c1f"

func explicitGoJSONTest(cmd string) bool {
	for _, c := range cmd {
		if c < ' ' || c > '~' {
			return false
		}
	}
	fields := strings.Split(cmd, " ")
	if len(fields) < 5 || fields[0] != "go" || fields[1] != "test" {
		return false
	}
	jsonFlag, fresh, timeout, packages := false, false, false, 0
	for _, arg := range fields[2:] {
		switch {
		case arg == "-json" && !jsonFlag && packages == 0:
			jsonFlag = true
		case arg == "-count=1" && !fresh && packages == 0:
			fresh = true
		case strings.HasPrefix(arg, "-timeout=") && !timeout && packages == 0:
			d, err := time.ParseDuration(strings.TrimPrefix(arg, "-timeout="))
			if err != nil || d <= 0 {
				return false
			}
			timeout = true
		case arg != "" && !strings.HasPrefix(arg, "-"):
			for _, c := range arg {
				if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./-", c) {
					return false
				}
			}
			packages++
		default:
			return false
		}
	}
	return jsonFlag && fresh && packages > 0
}

// The Go driver wraps test output inside Output events. Never interpret that
// nested text as machine evidence. Reject gaps, repeated executions, malformed
// events and incomplete streams instead of inferring a pass.
type goNativeEvent struct {
	Action, Package, Test, Output, OutputType string
}

func nativeGoEvent(raw []byte) (goNativeEvent, bool) {
	var e goNativeEvent
	d := json.NewDecoder(bytes.NewReader(raw))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return e, false
	}
	seen := map[string]bool{}
	for d.More() {
		tok, err := d.Token()
		if err != nil {
			return e, false
		}
		k, ok := tok.(string)
		if !ok || seen[k] {
			return e, false
		}
		seen[k] = true
		var dest *string
		switch k {
		case "Action":
			dest = &e.Action
		case "Package":
			dest = &e.Package
		case "Test":
			dest = &e.Test
		case "Output":
			dest = &e.Output
		case "OutputType":
			dest = &e.OutputType
		case "Time":
			var value string
			if d.Decode(&value) != nil {
				return e, false
			}
			if _, err = time.Parse(time.RFC3339Nano, value); err != nil {
				return e, false
			}
			continue
		case "Elapsed":
			var value *float64
			if d.Decode(&value) != nil || value == nil || *value < 0 {
				return e, false
			}
			continue
		default:
			return e, false
		}
		var value *string
		if d.Decode(&value) != nil || value == nil {
			return e, false
		}
		*dest = *value
	}
	if t, err = d.Token(); err != nil || t != json.Delim('}') {
		return e, false
	}
	if _, err = d.Token(); err != io.EOF {
		return e, false
	}
	if e.Package == "" || e.Action == "" || strings.ContainsAny(e.Package, "\r\n\t\x00 ") || strings.ContainsAny(e.Test, "\r\n\x00") {
		return e, false
	}
	if seen["OutputType"] && (e.Action != "output" || (e.OutputType != "" && e.OutputType != "frame" && e.OutputType != "error" && e.OutputType != "error-continue")) {
		return e, false
	}
	if (e.Action == "output") != seen["Output"] {
		return e, false
	}
	return e, true
}
func contractGoExecutionCases(raw []byte, cmd string, exitCode int) ([]GoTestExecutionCase, bool) {
	if !explicitGoJSONTest(cmd) || len(raw) == 0 || raw[len(raw)-1] != '\n' || (exitCode != 0 && exitCode != 1) {
		return nil, false
	}
	scan := bufio.NewScanner(bytes.NewReader(raw))
	scan.Buffer(make([]byte, 64<<10), 2<<20)
	if !scan.Scan() || scan.Text() != "$ "+cmd {
		return nil, false
	}
	cases := map[string]GoTestExecutionCase{}
	state := map[string]string{}
	packages := map[string]string{}
	for scan.Scan() {
		e, ok := nativeGoEvent(scan.Bytes())
		if !ok {
			return nil, false
		}
		pstate := packages[e.Package]
		key := e.Package + "\x00" + e.Test
		if e.Test == "" {
			switch e.Action {
			case "start":
				if pstate != "" {
					return nil, false
				}
				packages[e.Package] = "running"
			case "output":
				if pstate != "running" || strings.Contains(e.Output, "(cached)") {
					return nil, false
				}
			case "pass", "fail", "skip":
				if pstate != "running" {
					return nil, false
				}
				failed, count := false, 0
				for _, c := range cases {
					if c.Package != e.Package {
						continue
					}
					count++
					if c.Status == "" {
						return nil, false
					}
					failed = failed || c.Status == "fail"
				}
				if e.Action == "skip" && count != 0 || e.Action == "pass" && failed || e.Action == "fail" && !failed {
					return nil, false
				}
				packages[e.Package] = e.Action
			default:
				return nil, false
			}
			continue
		}
		if pstate != "running" {
			return nil, false
		}
		// A slash-delimited child is supported only when its full ancestor
		// chain is still live. Ambiguous names/paused ancestors conservatively
		// omit all per-case proof rather than infer a relationship.
		for parent := e.Test; strings.Contains(parent, "/"); {
			parent = parent[:strings.LastIndex(parent, "/")]
			if parent == "" || state[e.Package+"\x00"+parent] != "running" {
				return nil, false
			}
		}
		c, exists := cases[key]
		switch e.Action {
		case "run":
			if exists {
				return nil, false
			}
			cases[key] = GoTestExecutionCase{e.Package, e.Test, "", true}
			state[key] = "running"
		case "pause":
			if !exists || state[key] != "running" {
				return nil, false
			}
			state[key] = "paused"
		case "cont":
			if !exists || state[key] != "paused" {
				return nil, false
			}
			state[key] = "running"
		case "output":
			if !exists || state[key] != "running" || strings.Contains(e.Output, "(cached)") {
				return nil, false
			}
		case "pass", "fail", "skip":
			if !exists || state[key] != "running" {
				return nil, false
			}
			// A terminal parent cannot precede any recorded descendant.
			for child, childState := range state {
				if strings.HasPrefix(child, key+"/") && childState != "ended" {
					return nil, false
				}
			}
			c.Status = e.Action
			cases[key] = c
			state[key] = "ended"
		default:
			return nil, false
		}
	}
	if scan.Err() != nil || len(cases) == 0 {
		return nil, false
	}
	failed := false
	for _, p := range packages {
		if p == "running" {
			return nil, false
		}
		failed = failed || p == "fail"
	}
	if failed != (exitCode == 1) {
		return nil, false
	}
	result := make([]GoTestExecutionCase, 0, len(cases))
	for _, c := range cases {
		if c.Status == "" {
			return nil, false
		}
		if c.Status == "fail" {
			for _, p := range cases {
				if c.Package == p.Package && strings.HasPrefix(c.Test, p.Test+"/") && p.Status == "pass" {
					return nil, false
				}
			}
		}
		result = append(result, c)
	}
	slices.SortFunc(result, func(a, b GoTestExecutionCase) int {
		return strings.Compare(a.Package+"\x00"+a.Test, b.Package+"\x00"+b.Test)
	})
	return result, true
}
