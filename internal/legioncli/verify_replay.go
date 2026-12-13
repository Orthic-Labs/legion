package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/audit"
)

var replayVolatileKeys = map[string]bool{
	"journalSealedAt": true, "timestamp": true, "generatedAt": true, "createdAt": true, "startedAt": true,
	"finishedAt": true, "completedAt": true, "updatedAt": true, "observedAt": true, "duration": true,
	"elapsed": true, "wallClock": true, "pid": true, "hostname": true, "host": true, "machineId": true,
	"runId": true, "nonce": true, "epoch": true, "planKey": true, "signature": true, "planSignature": true,
	"sourcePerformance": true, "snapshotManifest": true, "executionRoot": true, "baselineRoot": true,
	"sourceRepository": true, "outDir": true, "runDir": true, "cwd": true, "tempDir": true, "scratchDir": true,
	"receiptId": true, "packetDigest": true, "reasoningEpochDigest": true, "created_at": true, "expiresAt": true,
	"expires_at": true, "expires_at_ms": true, "issuedAt": true, "issued_at": true, "retrievedAt": true,
	"retrieved_at": true, "recordedAt": true, "recorded_at": true, "checkedAt": true, "checked_at": true,
	"collectedAt": true, "collected_at": true, "lastSeenAt": true, "firstSeenAt": true, "resolvedAt": true,
	"stagedAt": true, "generated_at": true, "started_at": true, "completed_at": true, "finished_at": true,
	"updated_at": true, "observed_at": true, "observed_at_ms": true, "started_at_ms": true, "completed_at_ms": true,
	"startedAtMs": true, "completedAtMs": true, "mtime_ms": true, "mtimeMs": true, "durationMs": true,
	"duration_ms": true, "elapsedMs": true, "elapsed_ms": true, "wallTimeMs": true, "wall_time_ms": true,
	"activeTimeMs": true, "active_time_ms": true, "totalMs": true, "total_ms": true, "remainingMs": true,
	"remaining_ms": true, "savings_ms": true,
}

var replayUnorderedKeys = map[string]bool{"findings": true, "coverageGaps": true, "coverage_gaps": true, "gaps": true, "degradation": true, "providers": true, "providerResults": true, "provider_reconciliation": true, "results": true, "checks": true, "artifacts": true, "files": true, "plannedProviders": true}

// replayComparison compares normalized persisted run evidence. It deliberately
// reports unverifiable rather than claiming parity when an artifact is invalid.
func replayComparison(run, other string) map[string]any {
	otherPath := other
	if !filepath.IsAbs(otherPath) {
		var err error
		otherPath, err = filepath.Abs(otherPath)
		if err != nil {
			return map[string]any{"status": "unverifiable", "error": err.Error()}
		}
	}
	if info, err := os.Stat(otherPath); err == nil && info.Mode().IsRegular() {
		otherPath = filepath.Dir(otherPath)
	}
	left, err := replayRunValue(run)
	if err != nil {
		return map[string]any{"status": "unverifiable", "error": err.Error()}
	}
	right, err := replayRunValue(otherPath)
	if err != nil {
		return map[string]any{"status": "unverifiable", "error": err.Error()}
	}
	differences := replayDifferences(left, right)
	a, err := replayDigest(left)
	if err != nil {
		return map[string]any{"status": "unverifiable", "error": err.Error()}
	}
	b, err := replayDigest(right)
	if err != nil {
		return map[string]any{"status": "unverifiable", "error": err.Error()}
	}
	status := "differs"
	if len(differences) == 0 && a == b {
		status = "equivalent"
	}
	return map[string]any{"status": status, "digest": a, "otherDigest": b, "differences": differences}
}

func replayRunValue(dir string) (any, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	roots := []string{abs}
	if real, e := filepath.EvalSymlinks(abs); e == nil {
		roots = append(roots, real)
	}
	for _, root := range roots {
		if strings.HasPrefix(root, `\\?\`) {
			roots = append(roots, strings.TrimPrefix(root, `\\?\`))
		}
	}
	sort.SliceStable(roots, func(i, j int) bool { return len(roots[i]) > len(roots[j]) })
	for i, root := range roots {
		roots[i] = strings.TrimSuffix(root, string(filepath.Separator))
	}
	files := []string{"plan.json", "facts.json", "execution.json", "report.json"}
	doc := make(map[string]any, len(files))
	for _, name := range files {
		path := filepath.Join(abs, name)
		info, e := os.Lstat(path)
		if os.IsNotExist(e) {
			doc[name] = nil
			continue
		}
		if e != nil {
			return nil, fmt.Errorf("cannot stat %s: %w", name, e)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", name)
		}
		raw, e := verifyRead(path)
		if e != nil {
			return nil, fmt.Errorf("cannot read %s: %w", name, e)
		}
		if audit.ValidateEvidenceJSON(raw) != nil {
			return nil, fmt.Errorf("%s is invalid", name)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var value any
		if e = dec.Decode(&value); e != nil {
			return nil, fmt.Errorf("%s is invalid: %w", name, e)
		}
		var extra any
		if e = dec.Decode(&extra); e != io.EOF {
			return nil, fmt.Errorf("%s is invalid: trailing data", name)
		}
		doc[name] = value
	}
	if doc["report.json"] == nil && doc["facts.json"] == nil && doc["execution.json"] == nil && doc["plan.json"] == nil {
		return nil, fmt.Errorf("no replay artifacts")
	}
	return replayRewriteRunRoot(doc, roots), nil
}

func replayRewriteRunRoot(v any, roots []string) any {
	switch x := v.(type) {
	case string:
		for _, root := range roots {
			if len(root) > 1 {
				x = strings.ReplaceAll(x, root, "<run>")
			}
		}
		return x
	case []any:
		for i := range x {
			x[i] = replayRewriteRunRoot(x[i], roots)
		}
		return x
	case map[string]any:
		for k, child := range x {
			x[k] = replayRewriteRunRoot(child, roots)
		}
		return x
	default:
		return v
	}
}

func replayNormalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, child := range x {
			if !replayVolatileKeys[k] {
				out[k] = replayNormalize(child)
			}
		}
		for k, child := range out {
			if replayUnorderedKeys[k] {
				if a, ok := child.([]any); ok {
					sort.SliceStable(a, func(i, j int) bool { return replayCanonical(a[i]) < replayCanonical(a[j]) })
					out[k] = a
				}
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = replayNormalize(x[i])
		}
		return out
	case string:
		return replayStripTempPaths(x)
	default:
		return v
	}
}

var replayMacTemp = regexp.MustCompile(`/var/folders/[^/]+/[^/]+/T/`)

func replayStripTempPaths(s string) string {
	s = strings.ReplaceAll(s, "/private/tmp/", "/tmp/")
	for _, marker := range replayMacTemp.FindAllString(s, -1) {
		s = replayRewriteGeneratedAfter(s, marker)
	}
	markers := []string{"/tmp/", `\AppData\Local\Temp\`, "/AppData/Local/Temp/"}
	if temp := os.TempDir(); temp != "" {
		markers = append(markers, strings.TrimRight(filepath.ToSlash(temp), "/")+"/")
	}
	for _, marker := range markers {
		s = replayRewriteGeneratedAfter(s, marker)
	}
	var rebuilt strings.Builder
	for len(s) > 0 {
		end := strings.IndexAny(s, "/\\")
		if end < 0 {
			end = len(s)
		}
		segment := s[:end]
		if strings.HasPrefix(segment, "legion-audit-") {
			segment = replayCollapseDigits(segment)
		}
		rebuilt.WriteString(segment)
		if end == len(s) {
			break
		}
		rebuilt.WriteByte(s[end])
		s = s[end+1:]
	}
	return replayStripReportSuffix(rebuilt.String())
}

func replayRewriteGeneratedAfter(s, marker string) string {
	for from := 0; ; {
		i := strings.Index(s[from:], marker)
		if i < 0 {
			break
		}
		i += from
		after := i + len(marker)
		end := after
		for end < len(s) {
			r, n := utf8.DecodeRuneInString(s[end:])
			if unicode.IsSpace(r) || strings.ContainsRune("/\\\"'\x60),;", r) {
				break
			}
			end += n
		}
		seg := s[after:end]
		if replayLooksGenerated(seg) {
			s = s[:i] + "<tmp>" + s[end:]
			from = i + 5
		} else {
			from = after
		}
	}
	return s
}
func replayLooksGenerated(s string) bool {
	if utf8.RuneCountInString(s) >= 6 {
		for _, r := range s {
			if r >= '0' && r <= '9' {
				return true
			}
		}
	}
	if len(s) < 8 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}
func replayCollapseDigits(s string) string {
	var b strings.Builder
	digit := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			if !digit {
				b.WriteByte('N')
			}
			digit = true
		} else {
			b.WriteRune(r)
			digit = false
		}
	}
	return b.String()
}
func replayStripReportSuffix(s string) string {
	var out strings.Builder
	for i := 0; i < len(s); {
		start := i
		for i < len(s) && !strings.ContainsRune(`/\\ \"'`, rune(s[i])) {
			i++
		}
		segment := s[start:i]
		if idx := strings.LastIndex(segment, "-"); idx > 0 && strings.HasPrefix(segment[:idx], "report-") && len(segment)-idx-1 >= 16 && replayHex(segment[idx+1:]) {
			segment = segment[:idx] + "-<rand>"
		}
		out.WriteString(segment)
		if i < len(s) {
			out.WriteByte(s[i])
			i++
		}
	}
	return out.String()
}

func replayHex(s string) bool {
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func replayDifferences(a, b any) []string {
	out := []string{}
	replayDiff(replayNormalize(a), replayNormalize(b), "", &out)
	return out
}
func replayDiff(a, b any, path string, out *[]string) {
	la, oka := a.(map[string]any)
	lb, okb := b.(map[string]any)
	if oka && okb {
		keys := map[string]bool{}
		for k := range la {
			keys[k] = true
		}
		for k := range lb {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			l, lok := la[k]
			r, rok := lb[k]
			child := path + "/" + strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
			if lok && rok {
				replayDiff(l, r, child, out)
			} else {
				*out = append(*out, child)
			}
		}
		return
	}
	aa, oka := a.([]any)
	bb, okb := b.([]any)
	if oka && okb {
		if len(aa) != len(bb) {
			*out = append(*out, path+"#length")
		}
		for i := 0; i < len(aa) && i < len(bb); i++ {
			replayDiff(aa[i], bb[i], fmt.Sprintf("%s/%d", path, i), out)
		}
		return
	}
	if replayCanonical(a) != replayCanonical(b) {
		if path == "" {
			path = "/"
		}
		*out = append(*out, path)
	}
}

func replayDigest(v any) (string, error) {
	raw, err := replayCanonicalBytes(replayNormalize(v))
	if err != nil {
		return "", err
	}
	digest, err := audit.CanonicalEvidenceDigest(raw)
	if err != nil {
		return "", err
	}
	return "replay-" + digest, nil
}
func replayCanonical(v any) string { b, _ := replayCanonicalBytes(v); return string(b) }
func replayCanonicalBytes(v any) ([]byte, error) {
	var out bytes.Buffer
	var write func(any) error
	write = func(v any) error {
		switch x := v.(type) {
		case nil:
			out.WriteString("null")
		case bool:
			if x {
				out.WriteString("true")
			} else {
				out.WriteString("false")
			}
		case json.Number:
			out.WriteString(x.String())
		case string:
			out.Write(replayQuote(x))
		case []any:
			out.WriteByte('[')
			for i, y := range x {
				if i > 0 {
					out.WriteByte(',')
				}
				if err := write(y); err != nil {
					return err
				}
			}
			out.WriteByte(']')
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			out.WriteByte('{')
			for i, k := range keys {
				if i > 0 {
					out.WriteByte(',')
				}
				out.Write(replayQuote(k))
				out.WriteByte(':')
				if err := write(x[k]); err != nil {
					return err
				}
			}
			out.WriteByte('}')
		default:
			return fmt.Errorf("unsupported JSON value %T", v)
		}
		return nil
	}
	if err := write(v); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func replayQuote(s string) []byte {
	b := []byte{'"'}
	for _, r := range s {
		switch r {
		case '"':
			b = append(b, '\\', '"')
		case '\\':
			b = append(b, '\\', '\\')
		case '\b':
			b = append(b, '\\', 'b')
		case '\f':
			b = append(b, '\\', 'f')
		case '\n':
			b = append(b, '\\', 'n')
		case '\r':
			b = append(b, '\\', 'r')
		case '\t':
			b = append(b, '\\', 't')
		default:
			if r < 0x20 {
				b = append(b, fmt.Sprintf("\\u%04x", r)...)
			} else if utf16.IsSurrogate(r) {
				b = append(b, '\\', 'u', 'f', 'f', 'f', 'd')
			} else {
				b = append(b, string(r)...)
			}
		}
	}
	return append(b, '"')
}
