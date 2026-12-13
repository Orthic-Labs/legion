package lifecycle

import (
	"fmt"

	"github.com/Orthic-Labs/legion/internal/state"
)

// RepoKey is the 16-hex repository key of proj, like lifecycle.repo_key.
func RepoKey(proj string) string {
	return state.RepoScopeKey(proj, state.GitCommonDir(proj))
}

// ActionDigest is lifecycle.action_digest: before and after are digests of
// the thing being changed (for example a criteria digest) and are hashed
// again, nil staying null.
func ActionDigest(action, proj string, args map[string]any, before, after *string) string {
	if args == nil {
		args = map[string]any{}
	}
	hashed := func(p *string) any {
		if p == nil {
			return nil
		}
		return state.SHA256Hex(*p)
	}
	obj := map[string]any{
		"v": 1, "action": action, "repo_key": RepoKey(proj), "args": args,
		"before": hashed(before), "after": hashed(after),
	}
	return state.SHA256Hex(state.Canon(obj))
}

// OwnerAuthorize decides whether an owner-only action may proceed. With a
// signer enrolled the action needs a fresh signature; otherwise it runs only
// from the owner's terminal. Every attempt leaves a signatures row. It
// returns ok and how: "signed" or "terminal" on success, the refusal reason
// otherwise.
func (s *Store) OwnerAuthorize(proj string, cfg map[string]any, terminal bool, action string, args map[string]any, before, after *string) (bool, string) {
	if _, known := OwnerActions[action]; !known {
		return false, "unknown owner action " + action
	}
	if args == nil {
		args = map[string]any{}
	}
	digest := ActionDigest(action, proj, args, before, after)
	mode := SignerMode(cfg)
	request := NewRequestID()
	base := map[string]any{
		"request_id": request, "action": action, "action_digest": digest, "args_json": state.Canon(args),
		"created_at": Now(),
	}
	with := func(extra map[string]any) map[string]any {
		out := make(map[string]any, len(base)+len(extra))
		for k, v := range base {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	if mode == "signed" {
		if _, err := s.Insert("signatures", with(map[string]any{"mode": "signer", "status": "requested"})); err != nil {
			return false, "the signature was not accepted: " + err.Error()
		}
		res := VerifySignature(digest, cfg, action, request, "legion:"+RepoKey(proj))
		if !res.OK {
			_, _ = s.Update("signatures", map[string]any{"status": "refused"}, "request_id = ?", request)
			reason := ""
			if res.Reason != "" {
				reason = ": " + res.Reason
			}
			return false, "the owner signer declined" + reason
		}
		if _, err := s.Update("signatures", map[string]any{
			"status": "consumed", "device": res.Device, "key_id": res.Key, "nonce": res.Nonce,
			"signature": res.Signature, "issued_at": res.Issued, "expires_at": res.Expires, "consumed_at": Now(),
		}, "request_id = ?", request); err != nil {
			_, _ = s.Update("signatures", map[string]any{"status": "refused"}, "request_id = ?", request)
			return false, "the signature was not accepted: " + err.Error()
		}
		return true, "signed"
	}
	if !terminal {
		_, _ = s.Insert("signatures", with(map[string]any{"mode": "terminal", "status": "refused"}))
		return false, fmt.Sprintf("not an owner context: %s runs only from the owner's terminal (rule changes unsigned)", OwnerActions[action])
	}
	if _, err := s.Insert("signatures", with(map[string]any{"mode": "terminal", "status": "consumed", "consumed_at": Now()})); err != nil {
		return false, "the signature was not accepted: " + err.Error()
	}
	return true, "terminal"
}
