package gatecompletion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var producerSchemas = map[string]bool{
	"rustright.ci/1":                    true,
	"rustright.gate.qualified-output/1": true,
	"rustright.build/1":                 true,
	"rustright.test/1":                  true,
}

// Request recovers the host-authenticated binding without trusting producer
// files to identify their recipient.
func (s *Store) Request(ctx context.Context, id string) (Request, error) {
	if err := nonempty("request_id", id); err != nil {
		return Request{}, err
	}
	var r Request
	row := s.DB.QueryRowContext(ctx, `SELECT request_id,principal,session_id,host,authenticated,repository,route,target,source_revision,source_tree,plan_digest,policy_digest,artifact_id,required_proof,created_at FROM gate_completion_requests WHERE request_id=?`, id)
	if err := scanRequest(row, &r); err != nil {
		return Request{}, fmt.Errorf("gate completion: unknown request %s", id)
	}
	if !r.Origin.Authenticated {
		return Request{}, errors.New("gate completion: request origin is not authenticated")
	}
	return r, nil
}

// IngestGateFiles imports one request's producer files. Paths are derived
// from gateHome and requestID; receipt_ref in the event is only checked, never
// used to select a file. The raw receipt is hashed before any typed result is
// admitted.
func (s *Store) IngestGateFiles(ctx context.Context, gateHome, requestID string) (Receipt, CompletionEvent, error) {
	req, err := s.Request(ctx, requestID)
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	eventPath, receiptPath, err := producerPaths(gateHome, requestID)
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	eventRaw, err := readGateFile(eventPath)
	if err != nil {
		return Receipt{}, CompletionEvent{}, fmt.Errorf("gate completion: read event: %w", err)
	}
	receiptRaw, err := readGateFile(receiptPath)
	if err != nil {
		return Receipt{}, CompletionEvent{}, fmt.Errorf("gate completion: read receipt: %w", err)
	}
	var eventDoc, receiptDoc map[string]any
	if err := decodeObject(eventRaw, &eventDoc); err != nil {
		return Receipt{}, CompletionEvent{}, fmt.Errorf("gate completion: invalid event JSON: %w", err)
	}
	if err := decodeObject(receiptRaw, &receiptDoc); err != nil {
		return Receipt{}, CompletionEvent{}, fmt.Errorf("gate completion: invalid receipt JSON: %w", err)
	}
	local := isLocalSnapshot(receiptDoc)
	if err := verifyProducerEvent(eventDoc, receiptDoc, eventPath, receiptPath, eventRaw, receiptRaw, req); err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	if receiptDoc["schema"] == "rustright.gate.qualified-output/1" {
		if decodeQualifiedObject(eventRaw, &eventDoc) != nil || decodeQualifiedObject(receiptRaw, &receiptDoc) != nil {
			return Receipt{}, CompletionEvent{}, errors.New("gate completion: malformed typed local proof")
		}
		if err := s.verifyQualifiedLocalOutput(ctx, gateHome, receiptDoc, receiptPath, req, receiptRaw); err != nil {
			return Receipt{}, CompletionEvent{}, err
		}
	}
	if req.Route == "build" && receiptDoc["schema"] != "rustright.gate.qualified-output/1" {
		local = true
	} // legacy local build remains notification-only
	r, _, err := typedProducerReceipt(eventDoc, receiptDoc, receiptPath, receiptRaw, req, local)
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	return s.RecordTerminal(ctx, r)
}

func producerPaths(home, requestID string) (string, string, error) {
	if err := nonempty("gate_home", home); err != nil {
		return "", "", err
	}
	if err := nonempty("request_id", requestID); err != nil || strings.ContainsAny(requestID, `/\\`) || requestID == "." || requestID == ".." {
		return "", "", errors.New("gate completion: request_id is not a safe path component")
	}
	home, err := filepath.Abs(filepath.Clean(home))
	if err != nil {
		return "", "", err
	}
	return filepath.Join(home, "events", "completion", requestID+".json"), filepath.Join(home, "events", "receipts", requestID+".json"), nil
}

func readGateFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("expected regular non-symlink file")
	}
	return os.ReadFile(path)
}

func decodeObject(raw []byte, out *map[string]any) error {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if err := d.Decode(out); err != nil {
		return err
	}
	if *out == nil {
		return errors.New("object is null")
	}
	return nil
}

func fieldString(m map[string]any, key string) (string, bool, error) {
	v, ok := m[key]
	if !ok || v == nil {
		return "", false, nil
	}
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return "", true, fmt.Errorf("%s is empty", key)
		}
		return x, true, nil
	case json.Number:
		return x.String(), true, nil
	default:
		return "", true, fmt.Errorf("%s has unsupported type", key)
	}
}

func requireField(m map[string]any, key string) (string, error) {
	v, ok, err := fieldString(m, key)
	if err != nil {
		return "", err
	}
	if !ok || v == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return v, nil
}

func equalProducerField(name string, left, right map[string]any) error {
	lv, lok, err := fieldString(left, name)
	if err != nil {
		return err
	}
	rv, rok, err := fieldString(right, name)
	if err != nil {
		return err
	}
	if lok && rok && lv != rv {
		return fmt.Errorf("producer %s differs between event and receipt", name)
	}
	return nil
}

func compareBindingField(name, expected string, docs ...map[string]any) error {
	seen := false
	for _, doc := range docs {
		if value, ok, err := fieldString(doc, name); err != nil {
			return err
		} else if ok {
			seen = true
			if value != expected {
				return fmt.Errorf("producer %s %q does not match bound %q", name, value, expected)
			}
		}
	}
	if !seen {
		return fmt.Errorf("producer %s is required for this binding", name)
	}
	return nil
}

func compareOptionalBindingField(name, expected string, docs ...map[string]any) error {
	for _, doc := range docs {
		if value, ok, err := fieldString(doc, name); err != nil {
			return err
		} else if ok && value != expected {
			return fmt.Errorf("producer %s %q does not match bound %q", name, value, expected)
		}
	}
	return nil
}

func normalizeStatus(doc map[string]any) (string, error) {
	status, _, err := fieldString(doc, "status")
	if err != nil {
		return "", err
	}
	conclusion, _, err := fieldString(doc, "conclusion")
	if err != nil {
		return "", err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "completed" || status == "complete" || status == "terminal" {
		status = strings.ToLower(strings.TrimSpace(conclusion))
	}
	switch status {
	case "pass", "passed", "success", "succeeded":
		return "pass", nil
	case "fail", "failed", "failure":
		return "fail", nil
	case "cancel", "cancelled", "canceled":
		return "cancelled", nil
	case "interrupt", "interrupted":
		return "interrupted", nil
	case "changed":
		return "changed", nil
	case "refused":
		return "refused", nil
	case "unknown":
		return "unknown", nil
	default:
		return "", fmt.Errorf("unknown terminal producer status %q", status)
	}
}

func numericField(m map[string]any, key string) (string, bool, error) {
	v, ok := m[key]
	if !ok || v == nil {
		return "", false, nil
	}
	n, ok := v.(json.Number)
	if !ok {
		return "", true, fmt.Errorf("%s must be a JSON numeric ID", key)
	}
	s := n.String()
	if _, err := strconv.ParseUint(s, 10, 64); err != nil {
		return "", true, fmt.Errorf("%s must be an unsigned numeric ID", key)
	}
	return s, true, nil
}

func isLocalSnapshot(doc map[string]any) bool {
	_, hasRun := doc["run_id"]
	_, hasCommit := doc["commit"]
	_, hasExit := doc["exit_code"]
	_, hasState := doc["state"]
	return hasRun && hasCommit && hasExit && hasState
}

func verifyLocalSnapshot(doc map[string]any, req Request) error {
	runID, err := requireField(doc, "run_id")
	if err != nil {
		return err
	}
	if runID != req.RequestID {
		return errors.New("gate completion: local run_id does not match bound request")
	}
	state, err := requireField(doc, "state")
	if err != nil {
		return err
	}
	status, err := requireField(doc, "status")
	if err != nil || status != state {
		if err != nil {
			return err
		}
		return errors.New("gate completion: local state and status differ")
	}
	if state == "running" {
		return errors.New("gate completion: local receipt is not terminal")
	}
	if _, err := requireField(doc, "finished_at"); err != nil {
		return err
	}
	exitID, ok, err := numericField(doc, "exit_code")
	if err != nil || !ok {
		if err != nil {
			return err
		}
		return errors.New("gate completion: local receipt lacks numeric exit_code")
	}
	code, _ := strconv.ParseUint(exitID, 10, 32)
	switch state {
	case "pass":
		if code != 0 {
			return errors.New("gate completion: local pass has nonzero exit_code")
		}
	case "fail":
		if code != 1 {
			return errors.New("gate completion: local fail has incoherent exit_code")
		}
	case "changed":
		if code != 5 {
			return errors.New("gate completion: local changed has incoherent exit_code")
		}
	case "cancelled":
		if code != 2 {
			return errors.New("gate completion: local cancelled has incoherent exit_code")
		}
	case "refused":
		if code < 2 || code == 5 {
			return errors.New("gate completion: local refused has incoherent exit_code")
		}
	default:
		return fmt.Errorf("gate completion: unsupported local terminal state %q", state)
	}
	if !hostMatchesOS(req.Origin.Host) {
		return fmt.Errorf("gate completion: local host %q is not this OS (%s)", req.Origin.Host, runtime.GOOS)
	}
	folder, folderOK, err := fieldString(doc, "folder")
	if err != nil {
		return err
	}
	repoField, repoOK, err := fieldString(doc, "repo")
	if err != nil {
		return err
	}
	if folderOK && repoOK && folder != repoField {
		return errors.New("gate completion: local folder and repo differ")
	}
	path, ok := folder, folderOK
	if !ok {
		path, ok = repoField, repoOK
	}
	if !ok {
		return errors.New("gate completion: local receipt lacks folder or repo")
	}
	path, err = filepath.Abs(filepath.Clean(path))
	if err != nil {
		return err
	}
	bound, err := filepath.Abs(filepath.Clean(req.Repository))
	if err != nil || path != bound {
		return errors.New("gate completion: local receipt folder does not match bound repository")
	}
	if info, err := os.Lstat(path); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("gate completion: local bound repository is unavailable")
	}
	commit, err := requireField(doc, "commit")
	if err != nil || commit != req.SourceRevision {
		if err != nil {
			return err
		}
		return errors.New("gate completion: local commit does not match binding")
	}
	out, err := exec.Command("git", "-C", path, "rev-parse", commit+"^{tree}").Output()
	if err != nil || strings.TrimSpace(string(out)) != req.SourceTree {
		return errors.New("gate completion: local commit tree does not match binding")
	}
	return nil
}

func hostMatchesOS(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	switch runtime.GOOS {
	case "darwin":
		return host == "darwin" || host == "mac" || host == "macos"
	case "windows":
		return host == "windows" || host == "win"
	case "linux":
		return host == "linux"
	default:
		return false
	}
}

func verifyProducerEvent(eventDoc, receiptDoc map[string]any, eventPath, receiptPath string, eventRaw, receiptRaw []byte, req Request) error {
	if schema, err := requireField(eventDoc, "schema"); err != nil || schema != "rustright.gate.completion-event/1" {
		if err != nil {
			return fmt.Errorf("gate completion: event schema: %w", err)
		}
		return fmt.Errorf("gate completion: unsupported event schema %q", schema)
	}
	receiptSchema, schemaOK, err := fieldString(receiptDoc, "schema")
	local := !schemaOK && isLocalSnapshot(receiptDoc)
	if err != nil || !local && !producerSchemas[receiptSchema] {
		if err != nil {
			return fmt.Errorf("gate completion: receipt schema: %w", err)
		}
		if local {
			return errors.New("gate completion: malformed local receipt")
		}
		return fmt.Errorf("gate completion: unsupported receipt schema %q", receiptSchema)
	}
	if id, err := requireField(eventDoc, "request_id"); err != nil || id != req.RequestID {
		if err != nil {
			return fmt.Errorf("gate completion: event request_id: %w", err)
		}
		return errors.New("gate completion: event request_id does not match binding")
	}
	if id, ok, err := fieldString(receiptDoc, "request_id"); err != nil || (ok && id != req.RequestID) {
		if err != nil {
			return err
		}
		return errors.New("gate completion: receipt request_id does not match binding")
	}
	terminal, ok := eventDoc["terminal"].(bool)
	if !ok || !terminal {
		return errors.New("gate completion: event is not terminal")
	}
	if local {
		if err := verifyLocalSnapshot(receiptDoc, req); err != nil {
			return err
		}
	} else if err := compareBindingField("repo", req.Repository, eventDoc, receiptDoc); err != nil {
		return err
	}
	if err := compareBindingField("commit", req.SourceRevision, eventDoc, receiptDoc); err != nil {
		return err
	}
	if !local {
		if err := compareBindingField("tree", req.SourceTree, eventDoc, receiptDoc); err != nil {
			return err
		}
	}
	if !local {
		if err := compareOptionalBindingField("target", req.Target, eventDoc, receiptDoc); err != nil {
			return err
		}
	}
	if err := compareBindingField("route", req.Route, eventDoc, receiptDoc); err != nil {
		return err
	}
	for _, key := range []string{"repo", "repo_key", "commit", "tree", "source", "target", "route", "run_id", "attempt_id", "workflow", "workflow_run_id", "workflow_run_attempt", "origin"} {
		if err := equalProducerField(key, eventDoc, receiptDoc); err != nil {
			return err
		}
	}
	if err := equalProducerField("receipt_id", eventDoc, receiptDoc); err != nil {
		return err
	}
	status, err := normalizeStatus(receiptDoc)
	if err != nil {
		return err
	}
	eventStatus, err := normalizeStatus(eventDoc)
	if err != nil || eventStatus != status {
		if err != nil {
			return fmt.Errorf("gate completion: event status: %w", err)
		}
		return errors.New("gate completion: event and receipt status differ")
	}
	actualHash := sha256.Sum256(receiptRaw)
	rawHash := hex.EncodeToString(actualHash[:])
	if expected, err := requireField(eventDoc, "receipt_sha256"); err != nil || strings.TrimPrefix(strings.ToLower(expected), "sha256:") != rawHash {
		if err != nil {
			return fmt.Errorf("gate completion: receipt_sha256: %w", err)
		}
		return errors.New("gate completion: event receipt_sha256 does not match raw receipt")
	}
	if expectedEvent, err := requireField(eventDoc, "event_id"); err != nil || expectedEvent != digestEvent(req.RequestID, rawHash) {
		if err != nil {
			return fmt.Errorf("gate completion: event_id: %w", err)
		}
		return errors.New("gate completion: event_id does not match request and raw receipt")
	}
	if ref, ok, err := fieldString(eventDoc, "receipt_ref"); err != nil {
		return err
	} else if ok {
		refAbs, _ := filepath.Abs(ref)
		expectedAbs, _ := filepath.Abs(receiptPath)
		if filepath.Clean(refAbs) != filepath.Clean(expectedAbs) {
			return errors.New("gate completion: event receipt_ref is not the request-specific receipt")
		}
	}
	_ = eventPath
	_ = eventRaw
	return nil
}

func digestEvent(requestID, rawHash string) string {
	sum := sha256.Sum256([]byte(requestID + "\x00" + rawHash))
	return hex.EncodeToString(sum[:])
}

func typedProducerReceipt(eventDoc, receiptDoc map[string]any, receiptPath string, receiptRaw []byte, req Request, local bool) (Receipt, CompletionEvent, error) {
	status, err := normalizeStatus(receiptDoc)
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	eventID, err := requireField(eventDoc, "event_id")
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	attemptID, buildID, err := producerAttempt(receiptDoc, eventDoc)
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	receiptID, ok, err := fieldString(receiptDoc, "receipt_id")
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	if !ok {
		receiptID, ok, err = fieldString(eventDoc, "receipt_id")
		if err != nil {
			return Receipt{}, CompletionEvent{}, err
		}
	}
	if !ok {
		receiptID = eventID
	}
	proof, _, err := firstField(receiptDoc, "proof_digest", "test_digest")
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	hash := sha256.Sum256(receiptRaw)
	rawHash := hex.EncodeToString(hash[:])
	r := Receipt{EventID: eventID, ReceiptID: receiptID, RequestID: req.RequestID, BuildID: buildID, AttemptID: attemptID, Repository: req.Repository, Route: req.Route, Target: req.Target, SourceRevision: req.SourceRevision, SourceTree: req.SourceTree, PlanDigest: req.PlanDigest, PolicyDigest: req.PolicyDigest, ArtifactID: req.ArtifactID, ProofDigest: proof, ReceiptRef: receiptPath, RawReceiptSHA256: rawHash, Status: status, IssuedAt: time.Now().UTC()}
	artifact, artifactOK, err := firstField(receiptDoc, "artifact_id")
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	_, targetOK, err := firstField(eventDoc, "target")
	if err != nil {
		return Receipt{}, CompletionEvent{}, err
	}
	if !targetOK {
		_, targetOK, err = firstField(receiptDoc, "target")
		if err != nil {
			return Receipt{}, CompletionEvent{}, err
		}
	}
	if status == "pass" && (strings.TrimSpace(proof) == "" || !artifactOK || artifact != req.ArtifactID || !targetOK) {
		r.Status = "unknown"
		r.Reason = "typed proof, artifact identity or target is absent/mismatched; imported as notification only"
	}
	if local {
		r.Status = "unknown"
		r.Reason = "local Gate snapshot is notification only; no qualification admitted"
	}
	e := CompletionEvent{EventID: eventID, RequestID: req.RequestID, ReceiptID: receiptID, Status: r.Status, Repository: req.Repository, Route: req.Route, SourceRevision: req.SourceRevision, SourceTree: req.SourceTree, Target: req.Target, BuildID: buildID, AttemptID: attemptID, ReceiptRef: receiptPath, ReceiptSHA256: rawHash, CreatedAt: r.IssuedAt}
	return r, e, nil
}

func firstField(m map[string]any, keys ...string) (string, bool, error) {
	for _, key := range keys {
		v, ok, err := fieldString(m, key)
		if err != nil {
			return "", false, err
		}
		if ok {
			return v, true, nil
		}
	}
	return "", false, nil
}

func producerAttempt(receiptDoc, eventDoc map[string]any) (string, string, error) {
	run, rok, err := numericField(receiptDoc, "workflow_run_id")
	if err != nil {
		return "", "", err
	}
	if !rok {
		run, rok, err = numericField(eventDoc, "workflow_run_id")
		if err != nil {
			return "", "", err
		}
	}
	if rok {
		attempt, aok, err := numericField(receiptDoc, "workflow_run_attempt")
		if err != nil {
			return "", "", err
		}
		if !aok {
			attempt, aok, err = numericField(eventDoc, "workflow_run_attempt")
			if err != nil {
				return "", "", err
			}
		}
		if !aok {
			return "", "", errors.New("gate completion: hosted run lacks workflow_run_attempt")
		}
		return run + "/" + attempt, run, nil
	}
	attempt, aok, err := firstField(eventDoc, "attempt_id", "run_id")
	if err != nil {
		return "", "", err
	}
	if !aok {
		attempt, aok, err = firstField(receiptDoc, "attempt_id", "run_id")
		if err != nil {
			return "", "", err
		}
	}
	if !aok {
		return "", "", errors.New("gate completion: local receipt lacks attempt_id")
	}
	build, _, err := firstField(receiptDoc, "build_id", "run_id")
	if err != nil {
		return "", "", err
	}
	if build == "" {
		build, _, err = firstField(eventDoc, "build_id", "run_id")
	}
	return attempt, build, err
}

// BindRequest is a named host operation kept separate from producer ingest.
// It makes the recipient, source and policy explicit before files are read.
func (s *Store) BindRequest(ctx context.Context, r Request) (Request, error) {
	return s.Submit(ctx, r)
}
