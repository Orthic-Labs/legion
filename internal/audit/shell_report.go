package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sources mirrored here:
//   engine/crates/legion-audit/src/native_providers/security/scanner_tools.rs shellcheck args 159, accepted exits 201
//   engine/crates/legion-audit/src/native_providers/security/scanners.rs normalize 287-435

var ErrShellReport = errors.New("shell report invalid")

// ShellReportLimitations lists what a ParseShellReport result does not prove.
var ShellReportLimitations = []string{
	"an empty report or a path without records is not proof ShellCheck ran or the file is clean",
	"absolute paths are unresolved, the repository root is not known here",
	"records are not digested, severity and rule domain are not classified",
}

const (
	ShellReasonUnsafePath = "unsafe-path"
	ShellReasonUnselected = "unselected-path"
	ShellReasonNoFile     = "missing-file"
	ShellReasonNoLine     = "missing-line"
	ShellReasonNoCode     = "missing-code"
	ShellReasonNoMessage  = "missing-message"
)

// ShellRecord is one raw ShellCheck record. Unresolved records keep their raw
// bytes and the first reason, so no scanner record is dropped.
type ShellRecord struct {
	Ordinal  int
	Path     string
	Line     uint64
	Rule     string
	Level    string
	Message  string
	Resolved bool
	Reason   string
	Raw      json.RawMessage
}

type ShellReport struct {
	Records []ShellRecord
}

// Unresolved returns the records that could not be anchored to a selected path.
func (r ShellReport) Unresolved() []ShellRecord {
	var out []ShellRecord
	for _, rec := range r.Records {
		if !rec.Resolved {
			out = append(out, rec)
		}
	}
	return out
}

// ParseShellReport decodes the bare JSON array of `shellcheck -f json` and
// reconciles each record to the selected repository-relative paths. Anything
// other than a single top-level array is an error. A record that is not an
// object, lacks file, line, code or message, names an unsafe path or names a
// path outside selected is kept as unresolved.
func ParseShellReport(stdout []byte, selected []string) (ShellReport, error) {
	if !utf8.Valid(stdout) || rejectUnpairedEscapes(stdout) != nil {
		return ShellReport{}, fmt.Errorf("%w: invalid Unicode", ErrShellReport)
	}
	dec := json.NewDecoder(bytes.NewReader(stdout))
	tok, err := dec.Token()
	if err != nil {
		return ShellReport{}, fmt.Errorf("%w: %v", ErrShellReport, err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return ShellReport{}, fmt.Errorf("%w: top level is not an array", ErrShellReport)
	}
	var items []json.RawMessage
	for dec.More() {
		var item json.RawMessage
		if err := dec.Decode(&item); err != nil {
			return ShellReport{}, fmt.Errorf("%w: %v", ErrShellReport, err)
		}
		items = append(items, item)
	}
	if _, err := dec.Token(); err != nil {
		return ShellReport{}, fmt.Errorf("%w: %v", ErrShellReport, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return ShellReport{}, fmt.Errorf("%w: trailing data", ErrShellReport)
	}
	want := make(map[string]bool, len(selected))
	for _, p := range selected {
		want[p] = true
	}
	report := ShellReport{Records: make([]ShellRecord, len(items))}
	for i, item := range items {
		report.Records[i] = shellRecord(i, item, want)
	}
	return report, nil
}

func shellRecord(ordinal int, raw json.RawMessage, want map[string]bool) ShellRecord {
	rec := ShellRecord{Ordinal: ordinal, Raw: raw}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil || obj == nil {
		obj = map[string]any{}
	}
	file, hasFile := obj["file"].(string)
	line, hasLine := shellUint(obj["line"])
	code, hasCode := shellUint(obj["code"])
	msg, hasMsg := obj["message"].(string)
	rec.Level, _ = obj["level"].(string)
	rec.Line, rec.Message = line, msg
	if hasCode {
		rec.Rule = "SC" + strconv.FormatUint(code, 10)
	} else {
		rec.Rule = "shellcheck.unknown"
	}
	switch {
	case !hasFile || file == "":
		rec.Reason = ShellReasonNoFile
	case !hasLine || line == 0:
		rec.Reason = ShellReasonNoLine
	case !hasCode:
		rec.Reason = ShellReasonNoCode
	case !hasMsg || msg == "":
		rec.Reason = ShellReasonNoMessage
	}
	if hasFile {
		path := strings.ReplaceAll(file, `\`, "/")
		for strings.HasPrefix(path, "./") {
			path = path[2:]
		}
		switch {
		case strings.Contains(path, ":") || shellCheckPath(path) != nil:
			rec.Reason = firstReason(ShellReasonUnsafePath, rec.Reason)
		case !want[path]:
			rec.Reason = firstReason(ShellReasonUnselected, rec.Reason)
		default:
			rec.Path = path
		}
	}
	rec.Resolved = rec.Reason == ""
	return rec
}

func firstReason(path, existing string) string {
	if existing != "" {
		return existing
	}
	return path
}

func shellUint(v any) (uint64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	u, err := strconv.ParseUint(string(n), 10, 64)
	return u, err == nil
}
