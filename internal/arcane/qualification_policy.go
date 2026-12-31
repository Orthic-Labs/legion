package arcane

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// QualificationScope is a legal Delivery proof boundary. A scope does not
// grant authority by itself; the request must carry matching authorization.
type QualificationScope string

const (
	ScopeScratch QualificationScope = "scratch"
	ScopeHosted  QualificationScope = "hosted"
	ScopeNative  QualificationScope = "native"
	ScopeEffect  QualificationScope = "effect"
)

const (
	QualificationAllowed  = "allowed"
	QualificationPending  = "pending"
	QualificationRejected = "rejected"
)

// TargetBinding is the identity shared by a request and its proof. A receipt
// for another source, target, or artifact is never a qualification receipt.
type TargetBinding struct {
	Repository  string `json:"repository"`
	SourceSHA   string `json:"source_sha"`
	TreeSHA     string `json:"tree_sha"`
	Target      string `json:"target"`
	Host        string `json:"host"`
	Artifact    string `json:"artifact,omitempty"`
	GateVersion string `json:"gate_version,omitempty"`
}

type QualificationEvidence struct {
	ReceiptID   string        `json:"receipt_id"`
	Result      string        `json:"result"`
	Binding     TargetBinding `json:"binding"`
	Artifact    string        `json:"artifact,omitempty"`
	ProofDigest string        `json:"proof_digest,omitempty"`
}

// GateSelfQualification describes the hosted-only Gate self-work contract.
// It is data rather than a command: provider receipts remain responsible for
// doing the actual work.
type GateSelfQualification struct {
	LinuxBuild               bool     `json:"linux_build"`
	FixturePlatforms         []string `json:"fixture_platforms"`
	RetainedUnsignedBinaries int      `json:"retained_unsigned_binaries"`
	SignOnlyAttested         bool     `json:"sign_only_attested"`
}

// QualificationRequest is a read-only admission request. It contains no
// command or mutation field and can safely be passed to the CLI policy route.
type QualificationRequest struct {
	ID         string             `json:"id"`
	FromScope  QualificationScope `json:"from_scope,omitempty"`
	Scope      QualificationScope `json:"scope"`
	Repository string             `json:"repository,omitempty"`
	SourceSHA  string             `json:"source_sha,omitempty"`
	TreeSHA    string             `json:"tree_sha,omitempty"`
	Target     string             `json:"target,omitempty"`
	Host       string             `json:"host,omitempty"`
	Binding    TargetBinding      `json:"binding"`
	Mode       string             `json:"mode,omitempty"`

	GateSelfWork  bool `json:"gate_self_work"`
	PrivateApp    bool `json:"private_app"`
	CIRequested   bool `json:"ci_requested"`
	NativeCompile bool `json:"native_compile"`

	HostedAuthorized      bool     `json:"hosted_authorized"`
	NativeAuthorized      bool     `json:"native_authorized"`
	PublicationAuthorized bool     `json:"publication_authorized"`
	EffectAuthorized      bool     `json:"effect_authorized"`
	PublishedGate         bool     `json:"published_gate"`
	Authorization         []string `json:"authorization,omitempty"`

	OwnerFolder        string   `json:"owner_folder,omitempty"`
	NamedOwnerFolder   string   `json:"named_owner_folder,omitempty"`
	RepoRoot           string   `json:"repo_root,omitempty"`
	DirtyPaths         []string `json:"dirty_paths,omitempty"`
	IsNamedOwnerFolder bool     `json:"is_named_owner_folder"`
	IsWorktree         bool     `json:"is_worktree"`
	SourceMatches      bool     `json:"source_matches"`
	TreeMatches        bool     `json:"tree_matches"`

	GateSelf GateSelfQualification   `json:"gate_self,omitempty"`
	Evidence []QualificationEvidence `json:"evidence,omitempty"`
}

type QualificationDecision struct {
	Allowed     bool               `json:"allowed"`
	Status      string             `json:"status"`
	Scope       QualificationScope `json:"scope"`
	FromScope   QualificationScope `json:"from_scope,omitempty"`
	Binding     TargetBinding      `json:"binding"`
	Reason      string             `json:"reason,omitempty"`
	Constraints []string           `json:"constraints,omitempty"`
}

func hasAuthorization(r QualificationRequest, names ...string) bool {
	for _, name := range names {
		for _, got := range r.Authorization {
			if strings.EqualFold(strings.TrimSpace(got), name) {
				return true
			}
		}
	}
	return false
}

func bindingFor(r QualificationRequest) (TargetBinding, error) {
	b := r.Binding
	copyField := func(name string, nested *string, direct string) error {
		if strings.TrimSpace(*nested) != "" && strings.TrimSpace(direct) != "" && strings.TrimSpace(*nested) != strings.TrimSpace(direct) {
			return fmt.Errorf("target binding %s disagrees with request", name)
		}
		if strings.TrimSpace(*nested) == "" {
			*nested = strings.TrimSpace(direct)
		}
		return nil
	}
	if err := copyField("repository", &b.Repository, r.Repository); err != nil {
		return TargetBinding{}, err
	}
	if err := copyField("source_sha", &b.SourceSHA, r.SourceSHA); err != nil {
		return TargetBinding{}, err
	}
	if err := copyField("tree_sha", &b.TreeSHA, r.TreeSHA); err != nil {
		return TargetBinding{}, err
	}
	if err := copyField("target", &b.Target, r.Target); err != nil {
		return TargetBinding{}, err
	}
	if err := copyField("host", &b.Host, r.Host); err != nil {
		return TargetBinding{}, err
	}
	for field, value := range map[string]string{"repository": b.Repository, "source_sha": b.SourceSHA, "tree_sha": b.TreeSHA, "target": b.Target} {
		if strings.TrimSpace(value) == "" {
			return TargetBinding{}, fmt.Errorf("target binding %s is required", field)
		}
	}
	return b, nil
}

func (b TargetBinding) equal(other TargetBinding) bool {
	return strings.TrimSpace(b.Repository) == strings.TrimSpace(other.Repository) &&
		strings.TrimSpace(b.SourceSHA) == strings.TrimSpace(other.SourceSHA) &&
		strings.TrimSpace(b.TreeSHA) == strings.TrimSpace(other.TreeSHA) &&
		strings.TrimSpace(b.Target) == strings.TrimSpace(other.Target) &&
		strings.TrimSpace(b.Host) == strings.TrimSpace(other.Host) &&
		strings.TrimSpace(b.Artifact) == strings.TrimSpace(other.Artifact) &&
		strings.TrimSpace(b.GateVersion) == strings.TrimSpace(other.GateVersion)
}

func normalizedPlatform(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "mac", "macos", "darwin":
		return "macos"
	case "win", "windows":
		return "windows"
	case "linux":
		return "linux"
	default:
		return strings.ToLower(strings.TrimSpace(s))
	}
}

func (r QualificationRequest) gateSelfProofComplete() bool {
	g := r.GateSelf
	if !g.LinuxBuild {
		return false
	}
	seen := map[string]bool{}
	for _, p := range g.FixturePlatforms {
		seen[normalizedPlatform(p)] = true
	}
	return seen["linux"] && seen["macos"] && seen["windows"] && g.RetainedUnsignedBinaries >= 5 && g.SignOnlyAttested
}

func (r QualificationRequest) namedFolder() string {
	if strings.TrimSpace(r.NamedOwnerFolder) != "" {
		return strings.TrimSpace(r.NamedOwnerFolder)
	}
	return strings.TrimSpace(r.OwnerFolder)
}

func validateNativeFolder(r QualificationRequest) (string, error) {
	folderName := r.namedFolder()
	if folderName == "" {
		return "", errors.New("native qualification requires a named owner folder")
	}
	folder, err := filepath.Abs(folderName)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(r.RepoRoot) == "" {
		return "", errors.New("native qualification requires repository root")
	}
	root, err := filepath.Abs(r.RepoRoot)
	if err != nil {
		return "", err
	}
	if filepath.Clean(folder) != filepath.Clean(root) || !r.IsNamedOwnerFolder || r.IsWorktree {
		return "", errors.New("native qualification requires the named owner checkout, not a worktree")
	}
	if len(r.DirtyPaths) != 0 {
		return "", errors.New("native qualification blocked by dirty owner checkout")
	}
	if !r.SourceMatches || !r.TreeMatches {
		return "", errors.New("native source or tree identity does not match")
	}
	return filepath.Clean(folder), nil
}

// ValidateQualificationTransition permits only the V5 scope progression. A
// rejected transition has no side effect and cannot promote a scratch result.
func ValidateQualificationTransition(r QualificationRequest) QualificationDecision {
	b, err := bindingFor(r)
	d := QualificationDecision{Scope: r.Scope, FromScope: r.FromScope, Binding: b}
	if err != nil {
		d.Status, d.Reason = QualificationRejected, err.Error()
		return d
	}
	if r.FromScope == "" {
		d.FromScope, r.FromScope = ScopeScratch, ScopeScratch
	}
	if r.Scope == r.FromScope {
		d.Status, d.Reason = QualificationRejected, "qualification scope cannot be promoted to itself"
		return d
	}
	if r.Scope == ScopeScratch {
		d.Status, d.Reason = QualificationRejected, "scope cannot transition back to scratch"
		return d
	}
	if r.FromScope == ScopeScratch && r.Scope == ScopeHosted {
		if r.HostedAuthorized || hasAuthorization(r, "hosted", "hosted-qualification") {
			d.Allowed, d.Status = true, QualificationAllowed
			return d
		}
		d.Status, d.Reason = QualificationPending, "hosted qualification authorization is required"
		return d
	}
	if r.FromScope == ScopeHosted && r.Scope == ScopeNative {
		if !r.PublishedGate || strings.TrimSpace(b.GateVersion) == "" {
			d.Status, d.Reason = QualificationPending, "published Gate version is required before native qualification"
			return d
		}
		if !r.NativeAuthorized && !hasAuthorization(r, "native", "native-qualification") {
			d.Status, d.Reason = QualificationPending, "native qualification authorization is required"
			return d
		}
		if _, err := validateNativeFolder(r); err != nil {
			d.Status, d.Reason = QualificationPending, err.Error()
			return d
		}
		d.Allowed, d.Status = true, QualificationAllowed
		return d
	}
	if (r.FromScope == ScopeHosted || r.FromScope == ScopeNative) && r.Scope == ScopeEffect {
		if !r.EffectAuthorized && !r.PublicationAuthorized && !hasAuthorization(r, "effect", "publication", "landing") {
			d.Status, d.Reason = QualificationPending, "effect authorization is required"
			return d
		}
		d.Allowed, d.Status = true, QualificationAllowed
		return d
	}
	d.Status, d.Reason = QualificationRejected, fmt.Sprintf("illegal qualification transition %s -> %s", r.FromScope, r.Scope)
	return d
}

// QualifyScope applies scope-specific policy without executing a build,
// changing a checkout, or contacting a hosted provider.
func QualifyScope(r QualificationRequest) QualificationDecision {
	b, err := bindingFor(r)
	d := QualificationDecision{Scope: r.Scope, FromScope: r.FromScope, Binding: b}
	if err != nil {
		d.Status, d.Reason = QualificationRejected, err.Error()
		return d
	}
	if r.Scope == "" {
		d.Status, d.Reason = QualificationRejected, "qualification scope is required"
		return d
	}
	if r.PrivateApp && (r.Scope == ScopeHosted || r.CIRequested) {
		d.Status, d.Reason = QualificationRejected, "private apps are not eligible for CI"
		return d
	}
	if r.GateSelfWork && r.Scope != ScopeHosted {
		d.Status, d.Reason = QualificationRejected, "Gate self-work is hosted-only under OD-55"
		return d
	}
	if r.NativeCompile && r.Scope != ScopeNative {
		d.Status, d.Reason = QualificationRejected, "native compilation is not permitted in this scope"
		return d
	}
	if r.Scope == ScopeScratch {
		if r.CIRequested || r.PublishedGate || r.EffectAuthorized || r.PublicationAuthorized {
			d.Status, d.Reason = QualificationRejected, "scratch scope cannot perform CI, publication, or effects"
			return d
		}
		d.Allowed, d.Status = true, QualificationAllowed
		d.Constraints = []string{"no CI, PR, main, publish, install, release, or issue closure", "no native compile in a worktree"}
		return d
	}
	if r.Scope == ScopeHosted {
		if strings.TrimSpace(b.Host) == "" {
			d.Status, d.Reason = QualificationPending, "hosted qualification requires a bound hosted host"
			return d
		}
		if r.HostedAuthorized || hasAuthorization(r, "hosted", "hosted-qualification") {
			if r.GateSelfWork && !r.gateSelfProofComplete() {
				d.Status, d.Reason = QualificationPending, "Gate hosted proof requires Linux build, three-platform fixtures, five retained unsigned binaries, and attested-only signing"
				return d
			}
			if r.NativeCompile {
				d.Status, d.Reason = QualificationRejected, "native compilation cannot be substituted for hosted qualification"
				return d
			}
			d.Allowed, d.Status = true, QualificationAllowed
			return d
		}
		d.Status, d.Reason = QualificationPending, "hosted qualification authorization is required"
		return d
	}
	if r.Scope == ScopeNative {
		if strings.TrimSpace(b.Host) == "" {
			d.Status, d.Reason = QualificationPending, "native qualification requires a bound host"
			return d
		}
		if r.GateSelfWork {
			d.Status, d.Reason = QualificationRejected, "Gate self-work cannot qualify on a native owner machine"
			return d
		}
		if !r.PublishedGate || strings.TrimSpace(b.GateVersion) == "" {
			d.Status, d.Reason = QualificationPending, "native qualification requires an exact published Gate version"
			return d
		}
		if !r.NativeAuthorized && !hasAuthorization(r, "native", "native-qualification") {
			d.Status, d.Reason = QualificationPending, "native qualification authorization is required"
			return d
		}
		if _, err := validateNativeFolder(r); err != nil {
			d.Status, d.Reason = QualificationPending, err.Error()
			return d
		}
		d.Allowed, d.Status = true, QualificationAllowed
		return d
	}
	if r.Scope == ScopeEffect {
		if !r.EffectAuthorized && !r.PublicationAuthorized && !hasAuthorization(r, "effect", "publication", "landing") {
			d.Status, d.Reason = QualificationPending, "effect authorization is required"
			return d
		}
		d.Allowed, d.Status = true, QualificationAllowed
		return d
	}
	d.Status, d.Reason = QualificationRejected, "unknown qualification scope"
	return d
}

// VerifyQualificationEvidence binds a terminal receipt to the request. It
// does not accept telemetry or a worker claim as proof.
func VerifyQualificationEvidence(r QualificationRequest, e QualificationEvidence) error {
	b, err := bindingFor(r)
	if err != nil {
		return err
	}
	if strings.TrimSpace(e.ReceiptID) == "" {
		return errors.New("qualification receipt ID is required")
	}
	if !strings.EqualFold(strings.TrimSpace(e.Result), "pass") {
		return fmt.Errorf("qualification result is %q, not pass", e.Result)
	}
	if !b.equal(e.Binding) {
		return errors.New("qualification receipt target binding mismatch")
	}
	return nil
}

// RequiredPlatforms returns the canonical hosted Gate fixture set.
func RequiredPlatforms() []string { return []string{"linux", "macos", "windows"} }

// SortedUnique returns deterministic non-empty values for coverage digests.
func SortedUnique(values []string) []string {
	seen := map[string]struct{}{}
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			seen[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(seen))
	for value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
