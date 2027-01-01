package gatecompletion

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func testCompletionStore(t *testing.T) *Store {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	s, err := NewStore(db)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return s
}

func testRequest() Request {
	return Request{RequestID: "req-1", Origin: Origin{Principal: "adrian", SessionID: "chat-1", Host: "mac", Authenticated: true}, Repository: "bogusyogi/prana", Route: "pulse", Target: "macos", SourceRevision: strings.Repeat("a", 40), SourceTree: strings.Repeat("b", 40), PlanDigest: "sha256:plan", PolicyDigest: "sha256:policy", ArtifactID: "artifact-1", RequiredProof: "gate-pass"}
}

func testReceipt() Receipt {
	return Receipt{ReceiptID: "receipt-1", RequestID: "req-1", BuildID: "github-run-1", AttemptID: "attempt-1", Repository: "bogusyogi/prana", Route: "pulse", Target: "macos", SourceRevision: strings.Repeat("a", 40), SourceTree: strings.Repeat("b", 40), PlanDigest: "sha256:plan", PolicyDigest: "sha256:policy", ArtifactID: "artifact-1", ProofDigest: "sha256:proof", ReceiptRef: "events/receipts/req-1.json", RawReceiptSHA256: strings.Repeat("c", 64), Status: "pass", IssuedAt: time.Unix(100, 0).UTC()}
}

func TestCompletionPersistsReceiptEventAndReplaysPerConsumer(t *testing.T) {
	s := testCompletionStore(t)
	ctx := context.Background()
	if _, err := s.Submit(ctx, testRequest()); err != nil {
		t.Fatal(err)
	}
	r, e, err := s.RecordTerminal(ctx, testReceipt())
	if err != nil {
		t.Fatal(err)
	}
	if r.Digest == "" || e.EventID != "evt-receipt-1" {
		t.Fatalf("receipt/event = %+v %+v", r, e)
	}
	repeated, repeatedEvent, err := s.RecordTerminal(ctx, testReceipt())
	if err != nil || repeated.Digest != r.Digest || repeatedEvent.EventID != e.EventID {
		t.Fatalf("idempotence = %+v %+v %v", repeated, repeatedEvent, err)
	}
	got, err := s.Events(ctx, "pulse:chat-1", 10)
	if err != nil || len(got) != 1 || got[0].EventID != e.EventID {
		t.Fatalf("events = %+v %v", got, err)
	}
	routed, err := s.RouteInteractive(ctx, "pulse:chat-1", e.EventID)
	if err != nil || routed.Payload.Digest != r.Digest {
		t.Fatalf("route = %+v %v", routed, err)
	}
	if err := s.Ack(ctx, "pulse:chat-1", e.EventID); err != nil {
		t.Fatal(err)
	}
	got, err = s.Events(ctx, "pulse:chat-1", 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("acked events = %+v %v", got, err)
	}
	got, err = s.Events(ctx, "arcane:delivery", 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("delivery events = %+v %v", got, err)
	}
}

func TestCompletionRejectsConflictingOrWrongConsumerResults(t *testing.T) {
	s := testCompletionStore(t)
	ctx := context.Background()
	if _, err := s.Submit(ctx, testRequest()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RecordTerminal(ctx, testReceipt()); err != nil {
		t.Fatal(err)
	}
	conflict := testReceipt()
	conflict.ReceiptID = "receipt-2"
	conflict.Status = "fail"
	if _, _, err := s.RecordTerminal(ctx, conflict); err == nil {
		t.Fatal("accepted conflicting receipt")
	}
	if _, err := s.RouteInteractive(ctx, "pulse:other", "evt-receipt-1"); err == nil {
		t.Fatal("routed to unrelated session")
	}
	if err := s.Ack(ctx, "pulse:chat-1", "missing"); err == nil {
		t.Fatal("acknowledged unknown event")
	}
}

func TestCompletionRejectsUnauthenticatedOrigin(t *testing.T) {
	s := testCompletionStore(t)
	r := testRequest()
	r.Origin.Authenticated = false
	if _, err := s.Submit(context.Background(), r); err == nil {
		t.Fatal("accepted unauthenticated origin")
	}
}

func TestWakeExistingRetriesOfflineAndIsIdempotent(t *testing.T) {
	s := testCompletionStore(t)
	ctx := context.Background()
	if _, err := s.Submit(ctx, testRequest()); err != nil {
		t.Fatal(err)
	}
	_, event, err := s.RecordTerminal(ctx, testReceipt())
	if err != nil {
		t.Fatal(err)
	}
	notice, err := s.RouteInteractive(ctx, "pulse:chat-1", event.EventID)
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	wake := func(context.Context, Origin, string, RoutedEvent) error {
		calls++
		if calls == 1 {
			return ErrWakeUnavailable
		}
		return nil
	}
	adapter := WakeExistingFunc(wake)
	if err := s.WakeExisting(ctx, notice.Origin, event.EventID, notice, adapter); !errors.Is(err, ErrWakeUnavailable) {
		t.Fatalf("offline wake error = %v", err)
	}
	if got, err := s.Events(ctx, "pulse:chat-1", 10); err != nil || len(got) != 1 {
		t.Fatalf("offline event retention = %+v, %v", got, err)
	}
	if err := s.WakeExisting(ctx, notice.Origin, event.EventID, notice, adapter); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("wake calls = %d", calls)
	}
	if err := s.WakeExisting(ctx, notice.Origin, event.EventID, notice, adapter); err != nil || calls != 2 {
		t.Fatalf("idempotent wake = %v, calls=%d", err, calls)
	}
	if got, err := s.Events(ctx, "pulse:chat-1", 10); err != nil || len(got) != 0 {
		t.Fatalf("acked wake event = %+v, %v", got, err)
	}
}

func TestEventsAndAckRejectUnscopedConsumers(t *testing.T) {
	s := testCompletionStore(t)
	if _, err := s.Events(context.Background(), "other:consumer", 10); err == nil {
		t.Fatal("accepted unscoped event consumer")
	}
	if err := s.Ack(context.Background(), "other:consumer", "event"); err == nil {
		t.Fatal("accepted unscoped acknowledgement consumer")
	}
}

func TestCompletionOutboxSurvivesStoreReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	s, err := NewStore(db)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.Submit(ctx, testRequest()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RecordTerminal(ctx, testReceipt()); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.SetMaxOpenConns(1)
	defer reopened.Close()
	s2, err := NewStore(reopened)
	if err != nil {
		t.Fatal(err)
	}
	events, err := s2.Events(ctx, "pulse:chat-1", 10)
	if err != nil || len(events) != 1 || events[0].ReceiptID != "receipt-1" {
		t.Fatalf("replayed events = %+v %v", events, err)
	}
}

func TestVerifyRawReceiptRejectsChangedObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipt.json")
	raw := []byte(`{"request_id":"req-1","status":"pass"}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got, err := VerifyRawReceipt(path, hex.EncodeToString(sum[:])); err != nil || string(got) != string(raw) {
		t.Fatalf("verified raw receipt = %q, %v", got, err)
	}
	if err := os.WriteFile(path, []byte(`{"request_id":"req-1","status":"fail"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyRawReceipt(path, hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("accepted changed raw receipt")
	}
}

func TestIngestHostedProducerReceiptBindsNumericRunAndRawEvent(t *testing.T) {
	s := testCompletionStore(t)
	ctx := context.Background()
	req := Request{RequestID: "hosted-request", Origin: Origin{Principal: "adrian", SessionID: "chat-hosted", Host: "mac", Authenticated: true}, Repository: "fixture", Route: "remote", Target: "hosted-ci", SourceRevision: strings.Repeat("a", 40), SourceTree: strings.Repeat("b", 40), PlanDigest: "sha256:plan", PolicyDigest: "sha256:policy", ArtifactID: "artifact", RequiredProof: "gate-pass"}
	if _, err := s.BindRequest(ctx, req); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	eventPath, receiptPath, err := producerPaths(home, req.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(eventPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(receiptPath), 0o700); err != nil {
		t.Fatal(err)
	}
	receipt := map[string]any{"schema": "rustright.ci/1", "request_id": req.RequestID, "run_id": req.RequestID, "repo": req.Repository, "commit": req.SourceRevision, "tree": req.SourceTree, "route": req.Route, "workflow_run_id": int64(42), "workflow_run_attempt": 1, "status": "completed", "conclusion": "success", "preflight_digest": "sha256:preflight"}
	receiptRaw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(receiptPath, receiptRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(receiptRaw)
	rawHash := hex.EncodeToString(sum[:])
	event := map[string]any{"schema": "rustright.gate.completion-event/1", "event_id": digestEvent(req.RequestID, rawHash), "request_id": req.RequestID, "status": "pass", "terminal": true, "receipt_ref": receiptPath, "receipt_sha256": rawHash, "repo": req.Repository, "commit": req.SourceRevision, "tree": req.SourceTree, "route": req.Route, "workflow_run_id": int64(42), "workflow_run_attempt": 1, "attempt_id": "42/1"}
	eventRaw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(eventPath, eventRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	got, ev, err := s.IngestGateFiles(ctx, home, req.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got.EventID != event["event_id"] || got.BuildID != "42" || got.AttemptID != "42/1" || got.Status != "unknown" || ev.Status != "unknown" || ev.EventID != got.EventID {
		t.Fatalf("imported hosted identity = %+v %+v", got, ev)
	}
}

func TestIngestRejectsUntrustedReceiptReferenceAndUnknownState(t *testing.T) {
	s := testCompletionStore(t)
	ctx := context.Background()
	req := Request{RequestID: "reject-request", Origin: Origin{Principal: "adrian", SessionID: "chat-reject", Host: "mac", Authenticated: true}, Repository: "fixture", Route: "remote", Target: "hosted-ci", SourceRevision: strings.Repeat("a", 40), SourceTree: strings.Repeat("b", 40), PlanDigest: "sha256:plan", PolicyDigest: "sha256:policy", ArtifactID: "artifact", RequiredProof: "gate-pass"}
	if _, err := s.BindRequest(ctx, req); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	eventPath, receiptPath, _ := producerPaths(home, req.RequestID)
	_ = os.MkdirAll(filepath.Dir(eventPath), 0o700)
	_ = os.MkdirAll(filepath.Dir(receiptPath), 0o700)
	receiptRaw := []byte(`{"schema":"rustright.ci/1","request_id":"reject-request","repo":"fixture","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","route":"remote","target":"hosted-ci","workflow_run_id":42,"workflow_run_attempt":1,"status":"completed","conclusion":"success","test_digest":"sha256:test"}`)
	_ = os.WriteFile(receiptPath, receiptRaw, 0o600)
	sum := sha256.Sum256(receiptRaw)
	rawHash := hex.EncodeToString(sum[:])
	event := map[string]any{"schema": "rustright.gate.completion-event/1", "event_id": digestEvent(req.RequestID, rawHash), "request_id": req.RequestID, "status": "pass", "terminal": true, "receipt_ref": filepath.Join(home, "other.json"), "receipt_sha256": rawHash, "repo": req.Repository, "commit": req.SourceRevision, "tree": req.SourceTree, "route": req.Route, "target": req.Target, "workflow_run_id": 42, "workflow_run_attempt": 1, "attempt_id": "42/1"}
	eventRaw, _ := json.Marshal(event)
	_ = os.WriteFile(eventPath, eventRaw, 0o600)
	if _, _, err := s.IngestGateFiles(ctx, home, req.RequestID); err == nil {
		t.Fatal("accepted event supplied receipt path")
	}
	event["receipt_ref"] = receiptPath
	event["status"] = "mystery"
	eventRaw, _ = json.Marshal(event)
	_ = os.WriteFile(eventPath, eventRaw, 0o600)
	if _, _, err := s.IngestGateFiles(ctx, home, req.RequestID); err == nil {
		t.Fatal("accepted unknown producer state")
	}
}

func TestIngestLocalBuildReceiptUsesGateRunIdentity(t *testing.T) {
	s := testCompletionStore(t)
	ctx := context.Background()
	// The local importer must resolve the bound commit's real tree. Use a
	// disposable repository instead of assuming an owner's checkout exists.
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_DATE=2026-12-31T00:00:00Z",
			"GIT_COMMITTER_DATE=2026-12-31T00:00:00Z",
			"GIT_AUTHOR_NAME=Gate Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
			"GIT_COMMITTER_NAME=Gate Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, raw)
		}
		return strings.TrimSpace(string(raw))
	}
	git("init", "--quiet", "--object-format=sha1")
	if err := os.WriteFile(filepath.Join(repo, "fixture.txt"), []byte("local gate fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "fixture.txt")
	git("-c", "commit.gpgsign=false", "-c", "core.hooksPath="+t.TempDir(), "commit", "--quiet", "-m", "fixture")
	commit := git("rev-parse", "HEAD")
	tree := git("rev-parse", "HEAD^{tree}")
	target := runtime.GOOS
	if target == "darwin" {
		target = "macos"
	}
	req := Request{RequestID: "local-request", Origin: Origin{Principal: "adrian", SessionID: "chat-local", Host: runtime.GOOS, Authenticated: true}, Repository: repo, Route: "local", Target: target, SourceRevision: commit, SourceTree: tree, PlanDigest: "sha256:plan", PolicyDigest: "sha256:policy", ArtifactID: "artifact", RequiredProof: "gate-pass"}
	if _, err := s.BindRequest(ctx, req); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	eventPath, receiptPath, _ := producerPaths(home, req.RequestID)
	_ = os.MkdirAll(filepath.Dir(eventPath), 0o700)
	_ = os.MkdirAll(filepath.Dir(receiptPath), 0o700)
	receipt := map[string]any{"request_id": req.RequestID, "run_id": req.RequestID, "folder": req.Repository, "commit": req.SourceRevision, "route": req.Route, "state": "pass", "status": "pass", "exit_code": 0, "finished_at": "2026-12-31T00:00:00Z"}
	receiptRaw, _ := json.Marshal(receipt)
	_ = os.WriteFile(receiptPath, receiptRaw, 0o600)
	sum := sha256.Sum256(receiptRaw)
	rawHash := hex.EncodeToString(sum[:])
	event := map[string]any{"schema": "rustright.gate.completion-event/1", "event_id": digestEvent(req.RequestID, rawHash), "request_id": req.RequestID, "status": "pass", "terminal": true, "receipt_ref": receiptPath, "receipt_sha256": rawHash, "repo": req.Repository, "commit": req.SourceRevision, "route": req.Route, "run_id": req.RequestID, "attempt_id": req.RequestID}
	eventRaw, _ := json.Marshal(event)
	_ = os.WriteFile(eventPath, eventRaw, 0o600)
	got, _, err := s.IngestGateFiles(ctx, home, req.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if got.BuildID != req.RequestID || got.AttemptID != req.RequestID || got.Status != "unknown" || !strings.Contains(got.Reason, "notification only") {
		t.Fatalf("local identity = %+v", got)
	}
}
