package research

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const issuer = "legion.research.patch-guard"
const assurance = "ambient-cli"
const (
	maxDiffBytes    = 65536
	maxReceiptBytes = 65536
	maxHunks        = 8
	maxHunkBytes    = 4096
)

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func runIssuePatch(o Options) (map[string]any, *Error) {
	if o.RunID == "" || len(o.RunID) > 256 || strings.IndexFunc(o.RunID, unicode.IsSpace) >= 0 {
		return nil, usage("--run-id must contain 1 to 256 non-whitespace bytes")
	}
	d, e := read(o.Draft)
	if e != nil {
		return nil, usage(e.Error())
	}
	if !isUTF8(d) {
		return nil, usage("draft must be UTF-8 text")
	}
	key, e := read(o.KeyFile)
	if e != nil {
		return nil, usage(e.Error())
	}
	if len(key) < 32 {
		return nil, usage("patch key must contain at least 32 raw bytes")
	}
	dp, err := filepath.EvalSymlinks(o.Draft)
	if err != nil {
		return nil, usage("cannot resolve draft path: " + err.Error())
	}
	kp, err := filepath.EvalSymlinks(o.KeyFile)
	if err != nil {
		return nil, usage("cannot resolve --key-file: " + err.Error())
	}
	if sameLedgerPath(dp, kp) {
		return nil, usage("--draft and --key-file must be distinct files")
	}
	r := map[string]any{"receipt_version": 3, "issued_by": issuer, "assurance": assurance, "issued_at": time.Now().UTC().Format(time.RFC3339), "run_id": o.RunID, "stage": "patch", "allowed_tools": []string{"Read", "Edit"}, "sourced_draft_path": dp, "sourced_draft_sha256": digest(d), "max_hunks": 8, "max_hunk_bytes": 4096}
	r["signature"] = sign(r, key)
	outPath, err := outputPath(o.Out)
	if err != nil {
		return nil, usage(err.Error())
	}
	if outPath == dp || outPath == kp {
		return nil, usage("--out must be distinct from --draft and --key-file")
	}
	if _, err := os.Lstat(outPath); err == nil {
		return nil, usage("--out already exists")
	} else if !os.IsNotExist(err) {
		return nil, usage("cannot inspect --out: " + err.Error())
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	b = append(b, '\n')
	f, err := os.OpenFile(outPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, &Error{3, err.Error()}
	}
	_, err = f.Write(b)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, &Error{3, err.Error()}
	}
	return envelope("issue-patch", "ok", map[string]any{"receipt": outPath, "receipt_sha256": digest(b), "draft_path": dp, "draft_sha256": digest(d), "run_id": o.RunID, "assurance": assurance}), nil
}
func isUTF8(b []byte) bool { return strings.ToValidUTF8(string(b), "") == string(b) }
func sign(v map[string]any, key []byte) string {
	c := map[string]any{}
	for k, x := range v {
		c[k] = x
	}
	delete(c, "signature")
	b, _ := json.Marshal(c)
	m := hmac.New(sha256.New, key)
	m.Write(b)
	return "hmac-sha256:" + hex.EncodeToString(m.Sum(nil))
}
func outputPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("--out is required")
	}
	p := path
	if !filepath.IsAbs(p) {
		var err error
		p, err = filepath.Abs(p)
		if err != nil {
			return "", err
		}
	}
	parent := filepath.Dir(p)
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", fmt.Errorf("cannot resolve output directory: %w", err)
	}
	return filepath.Join(parent, filepath.Base(p)), nil
}
func receiptValid(r map[string]any, runID, draft string, source, key []byte) error {
	if len(r) != 12 {
		return fmt.Errorf("patch receipt has missing or unknown fields")
	}
	expected := []string{"allowed_tools", "assurance", "issued_at", "issued_by", "max_hunk_bytes", "max_hunks", "receipt_version", "run_id", "signature", "sourced_draft_path", "sourced_draft_sha256", "stage"}
	for _, k := range expected {
		if _, ok := r[k]; !ok {
			return fmt.Errorf("patch receipt has missing or unknown fields")
		}
	}
	if r["receipt_version"] != float64(3) || r["issued_by"] != issuer || r["assurance"] != assurance || r["stage"] != "patch" {
		return fmt.Errorf("receipt must be a native Research patch receipt v3")
	}
	if r["run_id"] != runID {
		return fmt.Errorf("patch receipt run_id does not match --run-id")
	}
	if r["allowed_tools"] == nil {
		return fmt.Errorf("patch receipt tools must be exactly [Read, Edit]")
	}
	tools, _ := json.Marshal(r["allowed_tools"])
	if string(tools) != "[\"Read\",\"Edit\"]" {
		return fmt.Errorf("patch receipt tools must be exactly [Read, Edit]")
	}
	if r["sourced_draft_path"] != draft {
		return fmt.Errorf("patch receipt path does not match canonical --draft path")
	}
	if r["sourced_draft_sha256"] != digest(source) {
		return fmt.Errorf("patch receipt draft hash does not match source bytes")
	}
	if _, ok := r["issued_at"].(string); !ok {
		return fmt.Errorf("patch receipt issued_at must be a nonempty string")
	}
	sig, ok := r["signature"].(string)
	if !ok || !strings.HasPrefix(sig, "hmac-sha256:") {
		return fmt.Errorf("patch receipt signature is malformed")
	}
	supplied, err := hex.DecodeString(strings.TrimPrefix(sig, "hmac-sha256:"))
	if err != nil || len(supplied) != 32 {
		return fmt.Errorf("patch receipt signature is malformed")
	}
	expectedSig := strings.TrimPrefix(sign(r, key), "hmac-sha256:")
	expectedBytes, _ := hex.DecodeString(expectedSig)
	if !hmac.Equal(supplied, expectedBytes) {
		return fmt.Errorf("patch receipt signature mismatch")
	}
	for _, k := range []string{"max_hunks", "max_hunk_bytes"} {
		v, ok := r[k].(float64)
		if !ok || v < 1 || v > map[string]float64{"max_hunks": 8, "max_hunk_bytes": 4096}[k] || v != float64(int(v)) {
			return fmt.Errorf("patch receipt %s is out of bounds", k)
		}
	}
	return nil
}
func runApplyPatch(o Options) (map[string]any, *Error) {
	d, e := read(o.Draft)
	if e != nil {
		return nil, usage(e.Error())
	}
	key, e := read(o.KeyFile)
	if e != nil {
		return nil, usage(e.Error())
	}
	rb, e := read(o.Receipt)
	if e != nil {
		return nil, usage(e.Error())
	}
	var r map[string]any
	if len(rb) > maxReceiptBytes || json.Unmarshal(rb, &r) != nil {
		return nil, usage("invalid patch receipt JSON")
	}
	dp, err := filepath.EvalSymlinks(o.Draft)
	if err != nil {
		return nil, usage("cannot resolve draft path: " + err.Error())
	}
	if len(key) < 32 {
		return nil, usage("patch key must contain at least 32 raw bytes")
	}
	if err = receiptValid(r, o.RunID, dp, d, key); err != nil {
		return nil, usage(err.Error())
	}
	diff, e := read(o.Diff)
	if e != nil {
		return nil, usage(e.Error())
	}
	hunkLimit, _ := r["max_hunks"].(float64)
	byteLimit, _ := r["max_hunk_bytes"].(float64)
	out, n, err := applyUnifiedBounded(string(d), string(diff), int(hunkLimit), int(byteLimit))
	if err != nil {
		return nil, usage(err.Error())
	}
	if out == string(d) {
		return nil, usage("patch must change draft content")
	}
	for _, p := range []string{o.KeyFile, o.Receipt, o.Diff} {
		cp, er := filepath.EvalSymlinks(p)
		if er != nil {
			return nil, usage("cannot resolve patch input: " + er.Error())
		}
		if sameLedgerPath(cp, dp) {
			return nil, usage("--draft, --key-file, --receipt, and --diff must be distinct files")
		}
	}
	if err := atomicReplace(dp, d, []byte(out)); err != nil {
		return nil, &Error{3, err.Error()}
	}
	return envelope("apply-patch", "ok", map[string]any{"draft_path": dp, "before_sha256": digest(d), "after_sha256": digest([]byte(out)), "diff_sha256": digest(diff), "applied_hunks": n, "assurance": assurance}), nil
}
func atomicReplace(path string, before, after []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".research-patch-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(info.Mode().Perm()); err == nil {
		_, err = f.Write(after)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(current) != string(before) {
		return fmt.Errorf("draft changed during patch validation")
	}
	return os.Rename(tmp, path)
}

var hunkRE = regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@[^\n]*\n`)

func applyUnified(src, diff string) (string, int, error) {
	return applyUnifiedBounded(src, diff, maxHunks, maxHunkBytes)
}

// applyUnifiedBounded applies the diff within the receipt's signed hunk and byte limits.
func applyUnifiedBounded(src, diff string, hunkLimit, byteLimit int) (string, int, error) {
	if len(diff) > maxDiffBytes {
		return "", 0, fmt.Errorf("diff exceeds 65536 bytes")
	}
	if err := validateDiffHeaders(diff); err != nil {
		return "", 0, err
	}
	lines := strings.SplitAfter(src, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	m := hunkRE.FindAllStringSubmatchIndex(diff, -1)
	if len(m) == 0 || len(m) > hunkLimit {
		return "", 0, fmt.Errorf("patch contains invalid or too many hunks")
	}
	var output strings.Builder
	cursor, produced := 0, 0
	for i := range m {
		headerEnd := m[i][1]
		bodyEnd := len(diff)
		if i+1 < len(m) {
			bodyEnd = m[i+1][0]
		}
		body := diff[headerEnd:bodyEnd]
		if len(body) > byteLimit {
			return "", 0, fmt.Errorf("hunk too large")
		}
		var old, new []string
		for _, ln := range strings.SplitAfter(body, "\n") {
			if ln == "" {
				continue
			}
			switch ln[0] {
			case ' ':
				old = append(old, ln[1:])
				new = append(new, ln[1:])
			case '-':
				old = append(old, ln[1:])
			case '+':
				new = append(new, ln[1:])
			default:
				return "", 0, fmt.Errorf("invalid hunk line")
			}
		}
		oldCount, newCount := 1, 1
		if m[i][4] >= 0 {
			oldCount = atoi(diff[m[i][4]:m[i][5]])
		}
		if m[i][8] >= 0 {
			newCount = atoi(diff[m[i][8]:m[i][9]])
		}
		if len(old) != oldCount || len(new) != newCount {
			return "", 0, fmt.Errorf("hunk line counts do not match")
		}
		// Nonempty ranges start at a one-based line. An empty range
		// denotes the boundary after the named line, including line zero.
		start := atoi(diff[m[i][2]:m[i][3]])
		newStart := atoi(diff[m[i][6]:m[i][7]])
		if oldCount != 0 {
			start--
		}
		if newCount != 0 {
			newStart--
		}
		if start < cursor || start > len(lines) || len(old) > len(lines)-start {
			return "", 0, fmt.Errorf("context not found")
		}
		if newStart != produced+(start-cursor) {
			return "", 0, fmt.Errorf("inconsistent target hunk offset")
		}
		for j := range old {
			if lines[start+j] != old[j] {
				return "", 0, fmt.Errorf("context not found")
			}
		}
		for _, line := range lines[cursor:start] {
			output.WriteString(line)
		}
		for _, line := range new {
			output.WriteString(line)
		}
		produced = newStart + len(new)
		cursor = start + len(old)
	}
	for _, line := range lines[cursor:] {
		output.WriteString(line)
	}
	return output.String(), len(m), nil
}
func validateDiffHeaders(diff string) error {
	lines := strings.Split(diff, "\n")
	var oldPath, newPath, gitPath string
	for _, line := range lines {
		if strings.HasPrefix(line, "@@ ") {
			break
		}
		if strings.HasPrefix(line, "diff --git ") {
			if gitPath != "" || oldPath != "" || newPath != "" {
				return fmt.Errorf("multi-file diffs are not allowed")
			}
			p := strings.Fields(strings.TrimPrefix(line, "diff --git "))
			if len(p) != 2 || !strings.HasPrefix(p[0], "a/") || !strings.HasPrefix(p[1], "b/") || strings.TrimPrefix(p[0], "a/") != strings.TrimPrefix(p[1], "b/") {
				return fmt.Errorf("diff changes more than one file path")
			}
			gitPath = strings.TrimPrefix(p[0], "a/")
			if gitPath == "" {
				return fmt.Errorf("missing git file path")
			}
		}
		if strings.HasPrefix(line, "--- ") {
			if oldPath != "" || newPath != "" {
				return fmt.Errorf("unexpected source header")
			}
			oldPath = strings.TrimSpace(strings.TrimPrefix(line, "--- "))
			oldPath = strings.Split(oldPath, "\t")[0]
			if oldPath == "" {
				return fmt.Errorf("missing source path")
			}
		}
		if strings.HasPrefix(line, "+++ ") {
			if oldPath == "" || newPath != "" {
				return fmt.Errorf("unexpected target header")
			}
			newPath = strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
			newPath = strings.Split(newPath, "\t")[0]
			if newPath == "" {
				return fmt.Errorf("missing target path")
			}
		}
	}
	if oldPath == "" || newPath == "" {
		return fmt.Errorf("unified diff must name exactly one source and target file")
	}
	oldPath = strings.TrimPrefix(oldPath, "a/")
	newPath = strings.TrimPrefix(newPath, "b/")
	if oldPath != newPath || (gitPath != "" && gitPath != oldPath) || oldPath == "/dev/null" || strings.HasPrefix(oldPath, "/") || strings.Contains(oldPath, "\\") {
		return fmt.Errorf("diff changes more than one file path")
	}
	for _, part := range strings.Split(oldPath, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("patch file path is not normalized")
		}
	}
	return nil
}
func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}
