package arcane

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// FileLandingStore uses one atomically replaced JSON record per intent. It is
// suitable for a local coordinator and leaves a straightforward migration path
// to the coordinator's SQLite tables. A receipt is written only after its
// intent is durable.
type FileLandingStore struct {
	root string
	mu   sync.Mutex
}

func NewFileLandingStore(root string) (*FileLandingStore, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("landing store path is empty")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("create landing store: %w", err)
	}
	return &FileLandingStore{root: root}, nil
}

func (s *FileLandingStore) intentPath(id string) string {
	return filepath.Join(s.root, id+".intent.json")
}
func (s *FileLandingStore) receiptPath(id string) string {
	return filepath.Join(s.root, id+".receipt.json")
}

func safeIntentID(id string) bool {
	if id == "" || len(id) > 160 || filepath.Base(id) != id || id == "." || id == ".." {
		return false
	}
	for _, r := range id {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '/' || r == '\\' || r == ':' {
			return false
		}
	}
	return true
}

func atomicJSON(path string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".landing-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err = tmp.Chmod(0o600); err == nil {
		_, err = tmp.Write(append(b, '\n'))
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmpName, path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	if err = dir.Sync(); err != nil {
		_ = dir.Close()
		return err
	}
	if err = dir.Close(); err != nil {
		return err
	}
	return nil
}

func readJSON(path string, dst any) error {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ErrMissing
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("invalid landing record: %w", err)
	}
	return nil
}

func sameIntent(a, b LandingIntent) bool {
	return a.Schema == b.Schema && a.IntentID == b.IntentID && a.OrderID == b.OrderID &&
		a.OrderRevision == b.OrderRevision && a.AttemptID == b.AttemptID &&
		a.CoordinatorEpoch == b.CoordinatorEpoch && a.Repository == b.Repository &&
		a.Target == b.Target && a.ExpectedTip == b.ExpectedTip && a.CandidateSHA == b.CandidateSHA &&
		a.PriorProofDigest == b.PriorProofDigest && a.RequiredMilestone == b.RequiredMilestone &&
		a.Authority == b.Authority && a.Operation == b.Operation
}

func receiptMatchesIntent(r LandingReceipt, in LandingIntent) bool {
	return r.Schema == LandingSchema && r.IntentID == in.IntentID && r.OrderID == in.OrderID &&
		r.OrderRevision == in.OrderRevision && r.AttemptID == in.AttemptID &&
		r.CoordinatorEpoch == in.CoordinatorEpoch && r.Repository == in.Repository &&
		r.Target == in.Target && r.ExpectedTip == in.ExpectedTip && r.CandidateSHA == in.CandidateSHA &&
		r.PriorProofDigest == in.PriorProofDigest && r.RequiredMilestone == in.RequiredMilestone &&
		r.Authority == in.Authority
}

func (s *FileLandingStore) PutIntent(ctx context.Context, in LandingIntent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !safeIntentID(in.IntentID) {
		return fmt.Errorf("invalid landing intent ID")
	}
	if err := validateIntent(in); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, err := acquireLandingLock(ctx, filepath.Join(s.root, "landing"))
	if err != nil {
		return err
	}
	defer lock.close()
	if existing, err := s.GetIntent(context.Background(), in.IntentID); err == nil {
		if sameIntent(existing, in) {
			return nil
		}
		return ErrLandingConflict
	} else if err != ErrMissing {
		return err
	}
	return atomicJSON(s.intentPath(in.IntentID), in)
}

func (s *FileLandingStore) GetIntent(ctx context.Context, id string) (LandingIntent, error) {
	if err := ctx.Err(); err != nil {
		return LandingIntent{}, err
	}
	if !safeIntentID(id) {
		return LandingIntent{}, ErrMissing
	}
	var in LandingIntent
	err := readJSON(s.intentPath(id), &in)
	return in, err
}

func (s *FileLandingStore) ListPending(ctx context.Context) ([]LandingIntent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, err := acquireLandingLock(ctx, filepath.Join(s.root, "landing"))
	if err != nil {
		return nil, err
	}
	defer lock.close()
	paths, err := filepath.Glob(filepath.Join(s.root, "*.intent.json"))
	if err != nil {
		return nil, err
	}
	var out []LandingIntent
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var in LandingIntent
		if err := readJSON(p, &in); err != nil {
			return nil, err
		}
		r, err := s.GetReceipt(ctx, in.IntentID)
		if err == ErrMissing || (err == nil && r.Status == LandingUnknown) {
			out = append(out, in)
		} else if err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *FileLandingStore) MarkStarted(ctx context.Context, id string, at time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, err := acquireLandingLock(ctx, filepath.Join(s.root, "landing"))
	if err != nil {
		return err
	}
	defer lock.close()
	in, err := s.GetIntent(context.Background(), id)
	if err != nil {
		return err
	}
	if in.EffectStartedAt != nil {
		return ErrLandingConflict
	}
	if _, err := s.GetReceipt(ctx, id); err == nil {
		return ErrLandingConflict
	} else if err != ErrMissing {
		return err
	}
	in.EffectStartedAt = &at
	return atomicJSON(s.intentPath(id), in)
}

func (s *FileLandingStore) PutReceipt(ctx context.Context, receipt LandingReceipt) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !safeIntentID(receipt.IntentID) {
		return fmt.Errorf("invalid landing intent ID")
	}
	if receipt.Schema != LandingSchema || receipt.Status == "" {
		return fmt.Errorf("invalid landing receipt")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, err := acquireLandingLock(ctx, filepath.Join(s.root, "landing"))
	if err != nil {
		return err
	}
	defer lock.close()
	in, err := s.GetIntent(context.Background(), receipt.IntentID)
	if err != nil {
		return fmt.Errorf("receipt before intent: %w", err)
	}
	if !receiptMatchesIntent(receipt, in) {
		return fmt.Errorf("receipt does not match intent: %w", ErrLandingConflict)
	}
	if existing, err := s.GetReceipt(context.Background(), receipt.IntentID); err == nil {
		if existing == receipt {
			return nil
		}
		if existing.Status == LandingUnknown {
			// A repeated ambiguous readback retains the first durable unknown
			// observation. It must not stop recovery of other pending intents.
			if receipt.Status == LandingUnknown {
				return nil
			}
			if receipt.Status == LandingApplied && receipt.AncestryVerified && receipt.AppliedTip != "" {
				return atomicJSON(s.receiptPath(receipt.IntentID), receipt)
			}
			// Both conclusions merely hold further effects. Neither asserts
			// that an ambiguous original effect was applied or did not happen.
			if !receipt.AncestryVerified && receipt.AppliedTip == "" && (receipt.Status == LandingSuperseded ||
				(receipt.Status == LandingHeld && receipt.ObservedTip != "" && receipt.ObservedTip != in.ExpectedTip)) {
				return atomicJSON(s.receiptPath(receipt.IntentID), receipt)
			}
		}
		return ErrLandingConflict
	} else if err != ErrMissing {
		return err
	}
	return atomicJSON(s.receiptPath(receipt.IntentID), receipt)
}

func (s *FileLandingStore) GetReceipt(ctx context.Context, id string) (LandingReceipt, error) {
	if err := ctx.Err(); err != nil {
		return LandingReceipt{}, err
	}
	if !safeIntentID(id) {
		return LandingReceipt{}, ErrMissing
	}
	var r LandingReceipt
	err := readJSON(s.receiptPath(id), &r)
	return r, err
}
