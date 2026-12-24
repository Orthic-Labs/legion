package lifecycle

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Ported from core/lib/signer.py.

const (
	// LifetimeMax is the longest signature lifetime, in seconds.
	LifetimeMax = 120
	// FutureSkew is how far in the future an issue time may lie.
	FutureSkew = 60
	// RoundTripTimeout bounds one signer round trip.
	RoundTripTimeout = 125 * time.Second
	// UnsignedNotice is printed where an unsigned host is relevant.
	UnsignedNotice = "legion: rule changes unsigned (no signer is enrolled on this host; rule changes run only from the owner's terminal)"
)

var strictTrue = setOf(
	"budget.dedupe", "checks.enabled", "checks.weakening", "checks.freeze", "checks.gates", "checks.cleanup",
	"checks.suppressions", "checks.drift", "checks.complexity", "stop_verify.enabled", "stop_verify.require_full",
	"stop_verify.require_commands", "gate.enabled", "gate.require_verified_delivery", "gate.secret_scan_on_commit",
)
var strictLists = setOf("gate.protected_branches", "gate.rules", "edits.protect", "depth.critical_paths", "run_halt.submit")
var strictUp = setOf("budget.dedupe_ttl_h")
var strictDown = setOf("loops.repeat_n", "loops.hard_stop_after", "loops.task_nudge_n", "loops.task_halt_n", "ladder.freshness_s", "approvals.ttl_s")
var strictEnum = map[string][]string{
	"push.policy":          {"by_depth", "r3"},
	"interrupt.policy":     {"minimal", "none"},
	"ladder.mode":          {"local", "managed"},
	"push.qualification":   {"ci", "local"},
	"run_halt.enforced_by": {"check-app", "legion"},
	"gate.raw_build_owner": {"build-control-policy", "auto", "legion"},
}
var receiptKeys = setOf("receipt.pins", "receipt.verify_cmd")

func setOf(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, i := range items {
		m[i] = true
	}
	return m
}

// NewRequestID is a random 32-hex request id (uuid4 hex).
func NewRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(now >> (uint(i%8) * 8))
		}
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:])
}

// DigestOf is signer.digest_of: nil stays nil, else the SHA-256 of the
// canonical JSON of the value.
func DigestOf(value any) *string {
	if value == nil {
		return nil
	}
	d := state.SHA256Hex(state.Canon(value))
	return &d
}

func digestValue(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

// SignerActionDigest is signer.action_digest.
func SignerActionDigest(action, repoKey string, args map[string]any, before, after any) string {
	if args == nil {
		args = map[string]any{}
	}
	body := map[string]any{
		"v": 1, "action": action, "repo_key": repoKey, "args": args,
		"before": digestValue(DigestOf(before)), "after": digestValue(DigestOf(after)),
	}
	return state.SHA256Hex(state.Canon(body))
}

func isNumber(v any) bool {
	_, ok := state.AsFloat(v)
	return ok
}

func listAdds(before, after any) bool {
	b, ok1 := before.([]any)
	a, ok2 := after.([]any)
	if !ok1 || !ok2 {
		return false
	}
	return containsAll(a, b)
}

func listRemoves(before, after any) bool {
	b, ok1 := before.([]any)
	a, ok2 := after.([]any)
	if !ok1 || !ok2 {
		return false
	}
	return containsAll(b, a)
}

// containsAll reports whether every item of sub is in whole.
func containsAll(whole, sub []any) bool {
	for _, item := range sub {
		found := false
		for _, w := range whole {
			if state.ValuesEqual(item, w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func indexOf(list []string, v any) int {
	s, ok := v.(string)
	if !ok {
		return -1
	}
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// ClassifyChange says which owner action a config change needs, or "" when
// the change only tightens a rule (or the key is not protected).
func ClassifyChange(key string, protected bool, before, after any) string {
	if !protected || state.ValuesEqual(before, after) {
		return ""
	}
	if receiptKeys[key] {
		return "receipt.change"
	}
	if key == "signer.command" {
		return "signer.unsign"
	}
	if strictTrue[key] {
		if b, ok := after.(bool); ok && b {
			if prev, isBool := before.(bool); !(isBool && prev) {
				return ""
			}
		}
		return "config.loosen"
	}
	if strictLists[key] {
		if listAdds(before, after) {
			return ""
		}
		return "config.loosen"
	}
	if key == "verify.ignore" {
		if listRemoves(before, after) {
			return ""
		}
		return "config.loosen"
	}
	if strictUp[key] {
		bf, okb := state.AsFloat(before)
		af, oka := state.AsFloat(after)
		if okb && oka && af > bf {
			return ""
		}
		return "config.loosen"
	}
	if strictDown[key] {
		bf, okb := state.AsFloat(before)
		af, oka := state.AsFloat(after)
		if okb && oka && af < bf {
			return ""
		}
		return "config.loosen"
	}
	if order, ok := strictEnum[key]; ok {
		bi, ai := indexOf(order, before), indexOf(order, after)
		if bi >= 0 && ai >= 0 && ai > bi {
			return ""
		}
		return "config.loosen"
	}
	return "config.loosen"
}

// SignResult is the outcome of a signer round trip.
type SignResult struct {
	OK        bool
	Device    string
	Key       string
	Nonce     string
	Signature string
	Issued    int64
	Expires   int64
	Reason    string
}

func failSign(reason string) SignResult { return SignResult{Reason: reason} }

// RunSignerCommand sends payload to the signer command and validates its
// answer, like signer.run_command.
func RunSignerCommand(command []string, payload state.OMap, timeout time.Duration) SignResult {
	if len(command) == 0 {
		return failSign("no-signer-command")
	}
	if timeout <= 0 {
		timeout = RoundTripTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := state.Command(ctx, "", command[0], command[1:]...)
	cmd.Stdin = strings.NewReader(state.PyJSON(payload, state.DefaultStyle) + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	// A signer that is not there has failed, not timed out: on a busy machine
	// the PATH search alone can outlast the timeout.
	if err != nil && (errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)) {
		return failSign("signer-failed: OSError")
	}
	if ctx.Err() == context.DeadlineExceeded {
		return failSign("signer-timeout")
	}
	exitCode := 0
	if err != nil {
		type exitCoder interface{ ExitCode() int }
		if ee, ok := err.(exitCoder); ok {
			exitCode = ee.ExitCode()
		} else {
			return failSign("signer-failed: OSError")
		}
	}
	text := strings.Split(strings.TrimSpace(strings.ToValidUTF8(stdout.String(), "�")), "\n")
	var obj map[string]any
	for i := len(text) - 1; i >= 0; i-- {
		line := strings.TrimSpace(text[i])
		if !strings.HasPrefix(line, "{") {
			continue
		}
		if v, jerr := state.DecodeJSON(line); jerr == nil {
			obj, _ = v.(map[string]any)
		}
		break
	}
	if obj == nil {
		return failSign("signer-bad-output")
	}
	if okv, _ := obj["ok"].(bool); exitCode != 0 || !okv {
		reason := "signer-refused"
		if r, ok := obj["reason"].(string); ok {
			reason = r
			if utf8.RuneCountInString(reason) > 200 {
				reason = string([]rune(reason)[:200])
			}
		}
		return failSign(reason)
	}
	out := SignResult{OK: true}
	for _, f := range []struct {
		name string
		dst  *string
	}{{"device", &out.Device}, {"key", &out.Key}, {"nonce", &out.Nonce}, {"signature", &out.Signature}} {
		s, ok := obj[f.name].(string)
		if !ok || s == "" {
			return failSign("signer-incomplete-" + f.name)
		}
		*f.dst = s
	}
	for _, f := range []struct {
		name string
		dst  *int64
	}{{"issued", &out.Issued}, {"expires", &out.Expires}} {
		raw, present := obj[f.name]
		if _, isBool := raw.(bool); isBool || !present {
			return failSign("signer-incomplete-" + f.name)
		}
		n, ok := state.AsInt(raw)
		if !ok {
			return failSign("signer-incomplete-" + f.name)
		}
		*f.dst = n
	}
	now := time.Now().Unix()
	if out.Expires-out.Issued > LifetimeMax || out.Expires <= out.Issued {
		return failSign("signature-lifetime")
	}
	if out.Issued > now+FutureSkew {
		return failSign("signature-from-the-future")
	}
	if out.Expires < now {
		return failSign("signature-expired")
	}
	return out
}

// VerifySignature asks the configured signer to sign digest (signer.verify).
func VerifySignature(digest string, cfg map[string]any, action, request, client string) SignResult {
	if mode, _ := state.CfgGet(cfg, "signer.mode", nil).(string); mode != "signed" {
		return failSign("unsigned")
	}
	if request == "" {
		request = NewRequestID()
	}
	payload := state.OMap{
		{Key: "v", Value: 1}, {Key: "kind", Value: "legion"}, {Key: "request", Value: request},
		{Key: "action", Value: action}, {Key: "action_digest", Value: digest}, {Key: "client", Value: client},
		{Key: "expires_in", Value: LifetimeMax},
	}
	command, _ := state.AsStrings(state.CfgGet(cfg, "signer.command", nil))
	return RunSignerCommand(command, payload, RoundTripTimeout)
}

// SignerMode is lg.signer_mode: "signed" or, for anything else, "unsigned".
func SignerMode(cfg map[string]any) string {
	if v, _ := state.CfgGet(cfg, "signer.mode", "unsigned").(string); v == "signed" {
		return "signed"
	}
	return "unsigned"
}

// RecordSignature writes a signatures row for writer lg-guard and returns its
// status (signer.record_signature).
func RecordSignature(ctx context.Context, st *state.Store, request, action, digest string, args map[string]any, result SignResult, mode string) (string, error) {
	now := time.Now().Unix()
	status := "refused"
	if result.OK {
		status = "granted"
	}
	if mode == "terminal" {
		status = "consumed"
	}
	var consumed, issued, expires any
	if status == "consumed" {
		consumed = now
	}
	if result.OK && result.Issued != 0 {
		issued, expires = result.Issued, result.Expires
	}
	opt := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	if args == nil {
		args = map[string]any{}
	}
	_, err := st.Exec(ctx, "lg-guard",
		"INSERT INTO signatures (request_id, action, action_digest, mode, status, device, key_id, nonce, signature, issued_at, expires_at, consumed_at, args_json, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		request, action, digest, mode, status, opt(result.Device), opt(result.Key), opt(result.Nonce),
		opt(result.Signature), issued, expires, consumed, state.Canon(args), now)
	return status, err
}

// ConsumeSignature marks a granted signature as used.
func ConsumeSignature(ctx context.Context, st *state.Store, request string) error {
	_, err := st.Exec(ctx, "lg-guard",
		"UPDATE signatures SET status = 'consumed', consumed_at = ? WHERE request_id = ? AND status = 'granted'",
		time.Now().Unix(), request)
	return err
}

// ConfigDigest is the SHA-256 of a file's bytes, or "" when unreadable.
func ConfigDigest(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return state.SHA256Hex(string(raw))
}
