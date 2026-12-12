package audit

// Pure interpretation of the JSON-lines protocol emitted by Python compile.
// This package never executes Python and never treats incomplete evidence as a pass.

import (
	"bytes"
	"encoding/json"
	"errors"
)

type PythonCompileFinding struct {
	Rule, Severity, Path, Message string
	Line                          int
}

type PythonCompileReport struct {
	Findings []PythonCompileFinding
}

var (
	ErrPythonCompileScope      = errors.New("python compile scope rejected")
	ErrPythonCompileMalformed  = errors.New("python compile output malformed")
	ErrPythonCompileCompletion = errors.New("python compile completion rejected")
	ErrPythonCompileDiagnostic = errors.New("python compile diagnostic rejected")
)

// ParsePythonCompile parses compile's JSON-lines output against exact expected
// paths. Completion is mandatory, scope must be complete, and each path may
// have at most one diagnostic.
func ParsePythonCompile(raw []byte, expected []string) (PythonCompileReport, error) {
	if len(expected) == 0 {
		return PythonCompileReport{}, ErrPythonCompileScope
	}
	want := make(map[string]struct{}, len(expected))
	for _, path := range expected {
		if !pythonStagePathOK(path) {
			return PythonCompileReport{}, ErrPythonCompileScope
		}
		if _, ok := want[path]; ok {
			return PythonCompileReport{}, ErrPythonCompileScope
		}
		want[path] = struct{}{}
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return PythonCompileReport{}, ErrPythonCompileMalformed
	}
	seen := make(map[string]struct{}, len(want))
	var out PythonCompileReport
	done := false
	for _, line := range splitJSONLines(raw) {
		if done {
			return PythonCompileReport{}, ErrPythonCompileMalformed
		}
		var fields map[string]json.RawMessage
		if pwScanDocument(line) != nil || json.Unmarshal(line, &fields) != nil || fields == nil {
			return PythonCompileReport{}, ErrPythonCompileMalformed
		}

		if _, hasDone := fields["done"]; hasDone {
			if len(fields) != 2 {
				return PythonCompileReport{}, ErrPythonCompileCompletion
			}
			var count uint64
			if err := json.Unmarshal(fields["done"], &count); err != nil || count != uint64(len(want)) {
				return PythonCompileReport{}, ErrPythonCompileCompletion
			}
			var files []string
			if err := json.Unmarshal(fields["files"], &files); err != nil || len(files) != len(want) {
				return PythonCompileReport{}, ErrPythonCompileCompletion
			}
			got := make(map[string]struct{}, len(files))
			for _, path := range files {
				if _, ok := want[path]; !ok {
					return PythonCompileReport{}, ErrPythonCompileCompletion
				}
				if _, ok := got[path]; ok {
					return PythonCompileReport{}, ErrPythonCompileCompletion
				}
				got[path] = struct{}{}
			}
			if len(got) != len(want) {
				return PythonCompileReport{}, ErrPythonCompileCompletion
			}
			done = true
			continue
		}
		if len(fields) != 3 {
			return PythonCompileReport{}, ErrPythonCompileDiagnostic
		}
		var path, message string
		var lineNo uint64
		if json.Unmarshal(fields["path"], &path) != nil || path == "" {
			return PythonCompileReport{}, ErrPythonCompileDiagnostic
		}
		if _, ok := want[path]; !ok {
			return PythonCompileReport{}, ErrPythonCompileDiagnostic
		}
		if _, ok := seen[path]; ok {
			return PythonCompileReport{}, ErrPythonCompileDiagnostic
		}
		if json.Unmarshal(fields["line"], &lineNo) != nil || lineNo == 0 || lineNo > uint64(^uint(0)>>1) {
			return PythonCompileReport{}, ErrPythonCompileDiagnostic
		}
		if json.Unmarshal(fields["message"], &message) != nil || message == "" {
			return PythonCompileReport{}, ErrPythonCompileDiagnostic
		}
		seen[path] = struct{}{}
		out.Findings = append(out.Findings, PythonCompileFinding{Rule: "py-compile:syntax-error", Severity: "error", Path: path, Line: int(lineNo), Message: pythonDiagnosticMessage(message)})
	}
	if !done {
		return PythonCompileReport{}, ErrPythonCompileCompletion
	}
	return out, nil
}

func splitJSONLines(raw []byte) [][]byte {
	lines := bytes.Split(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}
