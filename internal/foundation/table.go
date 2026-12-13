package foundation

import (
	"slices"
	"strings"
)

const (
	validateUsage = "usage: lg-foundation validate-atom-report <report> --mode " +
		"<inventory|stage2|stage3|final|repo-ledger|canon|mechanism-cards|handoff> " +
		"[--expected-rows N] [--max-repeat N] [--manifest <path>] [--require-revisions] " +
		"[--repository <name>] [--canon <canon.md>] [--ledgers <ledger.md> ...] " +
		"[--write-receipt <path>]"
	exportUsage = "usage: lg-foundation export-analytics --canon <canon.md> " +
		"--cards <card.md> [<card.md> ...] --out-dir <dir>"
	usage = validateUsage + "\n" + exportUsage

	cardsFile    = "foundation-mechanism-cards.csv"
	summaryFile  = "foundation-atom-summary.csv"
	coverageFile = "foundation-coverage-matrix.csv"
)

// headers maps each validation mode to its required table header.
var headers = map[string][]string{
	"inventory": {"Platform", "Domain", "Atom", "Definition / boundary", "Source evidence"},
	"stage2": {
		"Scope", "Domain", "Atom", "Repository mechanisms", "Best observed", "Best combined",
		"Rationale / tradeoffs", "Source evidence",
	},
	"stage3": {
		"Scope", "Domain", "Atom", "Current product", "Repository mechanisms", "Best observed",
		"Best combined", "Rationale / tradeoffs", "Source evidence",
	},
	"final": {
		"Scope", "Domain", "Atom", "Best observed", "Recommended implementation", "Why / tradeoffs",
		"Source evidence", "Confidence",
	},
	"repo-ledger": {
		"Repository", "Behavior ID", "Platform", "Domain hint", "Observable behavior", "Boundary clues",
		"Production evidence", "Live consumer", "State / fallback / safeguards",
	},
	"canon": {"Scope", "Domain", "Atom ID", "Atom", "Boundary", "Repository provenance"},
	"mechanism-cards": {
		"Scope", "Domain", "Atom ID", "Repository", "Platform", "Status", "Production evidence",
		"Live consumer", "Mechanism", "State / fallback / safeguards", "Criteria assessment",
	},
	"handoff": {
		"Scope", "Domain", "Atom ID", "Deficit", "Scope / promotion", "Required state / action",
		"Recommended behavior", "Reuse disposition", "Acceptance / qualification", "Source evidence",
	},
}

var finalHistoricalHeader = []string{
	"Scope", "Domain", "Atom ID", "Atom", "Current product", "Best observed", "Recommended implementation",
	"Material gap", "Why / tradeoffs", "Source evidence", "Confidence",
}

var summaryHeader = []string{
	"scope", "domain", "atom_id", "atom", "observed_repositories", "observed_count", "unclear_count",
	"not_found_count", "sole_provider",
}

// tableModes are the modes that run through validateTableMode.
var tableModes = []string{"repo-ledger", "canon", "mechanism-cards", "handoff"}

var forbiddenEvidence = []string{
	".cache/", ".right-release/", ".fingerprint/", "node_modules/", "target/", "deriveddata/",
	"example-app-recording-lifecycle-review/",
}

var boilerplate = []string{
	"combine observed strengths without assuming parity",
	"combine strongest observed mechanism with explicit state",
	"strongest dedicated source match; recovery/persistence depth remains qualified",
	"state/persistence/fallback: unclear unless separately evidenced",
	"keep boundary explicit, observable, and testable",
}

var historicalBoilerplate = []string{
	"combine observed strengths without assuming parity",
	"combine strongest observed mechanism with explicit state",
	"strongest dedicated source match",
	"keep boundary explicit, observable, and testable",
}

var historicalForbiddenPathTokens = []string{
	".cache/", ".right-release/", ".fingerprint/", "node_modules/", "target/", "deriveddata/", "build/", "dist/",
}

var historicalForbiddenSuffixes = []string{".md", ".markdown", ".rst", ".txt"}

var statusValues = []string{"OBSERVED", "UNCLEAR", "NOT FOUND", "N/A"}

var placeholderValues = []string{"not found", "unclear", "n/a", "no proven winner"}

var stageRepeatColumns = []string{
	"Best observed", "Best combined", "Recommended implementation", "Rationale / tradeoffs", "Why / tradeoffs",
}

var historicalRepeatColumns = []string{
	"Observable behavior", "Mechanism", "Criteria assessment", "Best observed", "Recommended implementation",
	"Why / tradeoffs",
}

// semanticSignatures lists, per atom, the token groups a recommendation must
// each touch at least once.
var semanticSignatures = map[string][][]string{
	"pill motion & relocation": {
		{"drag", "snap", "relocat", "move", "position", "anchor"},
		{"screen", "display", "coordinate", "geometry", "position", "anchor"},
	},
	"spoken send parser": {
		{"parse", "parser", "phrase", "utterance", "intent", "command"},
		{"send", "submit"},
	},
	"post-insert submit": {
		{"enter", "return", "submit"},
		{"insert", "delivery"},
		{"confirm", "verif", "evidence", "success"},
	},
	"target snapshot & revalidation": {
		{"target", "focus"},
		{"revalid", "identity", "same target", "snapshot"},
	},
	"clipboard transaction": {
		{"clipboard"},
		{"snapshot", "preserve", "save"},
		{"restore"},
	},
	"background model download": {
		{"download", "transfer"},
		{"model", "artifact"},
		{"background", "resume", "resumable", "checkpoint"},
		{"validat", "checksum", "signature", "atomic"},
	},
	"watchconnectivity bridge": {
		{"wcsession", "watchconnectivity", "watch session"},
		{"message", "applicationcontext", "userinfo", "file transfer", "payload"},
		{"reachab", "ack", "retry", "queue", "dedup"},
	},
	"watchconnectivity relay": {
		{"wcsession", "watchconnectivity", "watch session"},
		{"message", "applicationcontext", "userinfo", "file transfer", "payload"},
		{"ack", "retry", "queue", "dedup", "idempot"},
	},
	"forward queue retry": {
		{"queue"},
		{"retry", "backoff"},
		{"idempot", "dedup", "stable id", "operation id"},
	},
	"device registration": {
		{"device", "identity"},
		{"register", "pair", "token", "credential"},
	},
	"ime microphone key": {
		{"ime", "keyboard", "input method"},
		{"microphone", "mic"},
		{"start", "stop", "toggle", "capture"},
	},
	"action_recognize_speech": {
		{"action_recognize_speech", "recognition intent", "recognizer intent"},
		{"result", "caller", "activity result"},
	},
	"vad/silence endpointing": {
		{"vad", "voice activity", "speech"},
		{"silence", "endpoint"},
	},
	"verified update install": {
		{"signature", "signed", "checksum", "hash", "verif"},
		{"artifact", "package", "bundle", "release", "update"},
		{"install", "replace", "activate", "relaunch"},
		{"rollback", "last-good", "prior working", "resume"},
	},
}

// row is one data row of a table with its 1-based line number.
type row struct {
	line  int
	cells []string
}

// splitLines is split_lines: lines split on LF, a CR dropped from every line
// but the last, and one trailing empty line removed.
func splitLines(text string) []string {
	parts := strings.Split(text, "\n")
	last := len(parts) - 1
	lines := make([]string, len(parts))
	for i, part := range parts {
		if i < last {
			part = strings.TrimSuffix(part, "\r")
		}
		lines[i] = part
	}
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// splitCells is split_cells.
func splitCells(raw string) []string {
	parts := strings.Split(strings.Trim(pyStrip(raw), "|"), "|")
	for i, p := range parts {
		parts[i] = pyStrip(p)
	}
	return parts
}

func isDelimiterCell(cell string) bool {
	if cell == "" {
		return false
	}
	for _, r := range cell {
		if r != '-' && r != ':' {
			return false
		}
	}
	return true
}

// parseTable is parse_table: the data rows under the first matching header.
func parseTable(text string, header []string) ([]row, error) {
	var rows []row
	inTable := false
	for i, raw := range splitLines(text) {
		number := i + 1
		if !strings.HasPrefix(raw, "|") {
			continue
		}
		cells := splitCells(raw)
		if slices.Equal(cells, header) {
			inTable = true
			continue
		}
		if inTable {
			delimiter := true
			for _, cell := range cells {
				if !isDelimiterCell(cell) {
					delimiter = false
					break
				}
			}
			if delimiter {
				continue
			}
			if len(cells) != len(header) {
				return nil, newReportError("line %d: expected %d cells, got %d", number, len(header), len(cells))
			}
			rows = append(rows, row{line: number, cells: cells})
		}
	}
	if !inTable {
		return nil, newReportError("missing table header: %s", strings.Join(header, " | "))
	}
	return rows, nil
}

func hasTableHeader(text string, header []string) bool {
	for _, raw := range splitLines(text) {
		if strings.HasPrefix(raw, "|") && slices.Equal(splitCells(raw), header) {
			return true
		}
	}
	return false
}

// effectiveHeader is effective_header; nil means an unknown mode.
func effectiveHeader(reportText, mode string) []string {
	if mode == "final" && hasTableHeader(reportText, finalHistoricalHeader) {
		return finalHistoricalHeader
	}
	return headers[mode]
}

func readTableFile(path string, header []string) ([]row, error) {
	text, err := readText(path)
	if err != nil {
		return nil, err
	}
	return parseTable(text, header)
}

// headerIndex maps column names to their positions.
func headerIndex(header []string) map[string]int {
	index := make(map[string]int, len(header))
	for i, name := range header {
		index[name] = i
	}
	return index
}

func indexOfHeader(header []string, name string) int {
	return slices.Index(header, name)
}

func containsString(list []string, value string) bool {
	return slices.Contains(list, value)
}

// extractBackticked is extract_backticked.
func extractBackticked(text string) []string {
	var out []string
	start := -1
	for i := 0; i < len(text); i++ {
		if text[i] != '`' {
			continue
		}
		if start < 0 {
			start = i + 1
		} else {
			out = append(out, text[start:i])
			start = -1
		}
	}
	return out
}

type citation struct {
	repo, cited string
}

// extractEvidenceCitations is extract_evidence_citations.
func extractEvidenceCitations(cell string) []citation {
	var out []citation
	for _, segment := range strings.Split(cell, ";") {
		segment = pyLstrip(segment)
		colon := strings.Index(segment, ":")
		if colon < 0 {
			continue
		}
		repoPart := segment[:colon]
		rest := pyLstrip(segment[colon+1:])
		if strings.HasPrefix(rest, "`") {
			if end := strings.Index(rest[1:], "`"); end >= 0 {
				out = append(out, citation{repo: pyStrip(repoPart), cited: rest[1 : 1+end]})
			}
		}
	}
	return out
}

func provenanceEntries(cell string) []string { return strings.Split(cell, "<br>") }

func splitEntry(entry string) (string, string) {
	repo, behavior, _ := strings.Cut(entry, ":")
	return pyStrip(repo), pyStrip(behavior)
}
