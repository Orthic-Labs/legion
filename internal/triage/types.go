package triage

import (
	"context"
	"time"
)

const (
	StateReady    = "ready"
	StateLeased   = "leased"
	StateAccepted = "accepted"
	StateBlocked  = "blocked"

	DispImplemented               = "implemented"
	DispCodedQualificationPending = "coded_qualification_pending"
	DispSupersededBy              = "superseded_by"
	DispPRReadyForAuthorizedMerge = "pr_ready_for_authorized_merge"
	DispKeepOpen                  = "keep_open"
	DispBlocked                   = "blocked"
	DispDelivered                 = "delivered"

	EdgeSupersededBy = "superseded_by"
	EdgeDependsOnPR  = "depends_on_pr"

	EffectNone           = "none"
	EffectCloseCompleted = "close_completed"
	EffectCloseDuplicate = "close_duplicate"
	EffectCloseAdmin     = "close_admin"
	EffectMergePR        = "merge_pr"

	VerifyPending                  = "pending"
	VerifyChangedByRun             = "verified_changed_by_run"
	VerifyAlreadySatisfied         = "already_satisfied"
	VerifyClosedAttributionUnknown = "closed_attribution_unknown"
	VerifyKeepOpen                 = "keep_open"
	VerifyBlocked                  = "blocked"
	VerifyUnknown                  = "unknown"

	CommentOutcomeNone      = "none"
	CommentOutcomePosted    = "posted"
	CommentOutcomeFailed    = "failed"
	CommentOutcomeAmbiguous = "ambiguous"
)

type IssueSummary struct {
	Repo               string   `json:"repo"`
	Number             int      `json:"number"`
	Title              string   `json:"title"`
	Body               string   `json:"body,omitempty"`
	IssueContentDigest string   `json:"issueContentDigest,omitempty"`
	State              string   `json:"state,omitempty"`
	Labels             []string `json:"labels,omitempty"`
	LinkedPRs          []int    `json:"linkedPrs,omitempty"`
	URL                string   `json:"url,omitempty"`
	IsPullRequest      bool     `json:"isPullRequest,omitempty"`
}

type Page struct {
	Items       []IssueSummary `json:"items"`
	NextCursor  string         `json:"nextCursor,omitempty"`
	HasNextPage bool           `json:"hasNextPage"`
}

type LiveIssueState struct {
	Repo            string   `json:"repo"`
	Number          int      `json:"number"`
	State           string   `json:"state"` // "OPEN" or "CLOSED"
	Title           string   `json:"title,omitempty"`
	Body            string   `json:"body,omitempty"`
	CommentBodies   []string `json:"commentBodies,omitempty"`
	CloseReceiptIDs []string `json:"closeReceiptIds,omitempty"`
}

type CloseResult struct {
	CloseConfirmed bool   `json:"closeConfirmed"`
	CloseReceiptID string `json:"closeReceiptId,omitempty"`
	CommentOutcome string `json:"commentOutcome"`
}

type LivePRState struct {
	Repo        string `json:"repo"`
	Number      int    `json:"number"`
	State       string `json:"state"` // "OPEN", "MERGED", "CLOSED"
	Merged      bool   `json:"merged"`
	HeadSHA     string `json:"headSha"`
	ChecksGreen bool   `json:"checksGreen"`
}

type Provider interface {
	ListIssuesPage(ctx context.Context, repo, filter, cursor string) (Page, error)
	GetIssueState(ctx context.Context, repo string, number int) (LiveIssueState, error)
	GetPRState(ctx context.Context, repo string, number int) (LivePRState, error)
	CloseIssue(ctx context.Context, repo string, number int, reason, comment string) (CloseResult, error)
	MergePR(ctx context.Context, repo string, number int, expectedHeadSHA string) error
}

type ProposedEdge struct {
	Kind         string `json:"kind"`
	TargetRepo   string `json:"targetRepo"`
	TargetNumber int    `json:"targetNumber"`
	HeadSHA      string `json:"headSha,omitempty"`
	EvidenceURL  string `json:"evidenceUrl,omitempty"`
}

// Receipt is the worker output contract submitted via `legion triage submit` or `--worker-cmd`.
// Every close- or merge-eligible disposition (implemented, superseded_by, pr_ready_for_authorized_merge)
// MUST set IssueContentDigest to the 64-char hex SHA-256 of the reviewed {"title","body"} matching
// the leased AssignedItem.IssueContentDigest; omitted or mismatching digests are never filled in and are requeued.
type Receipt struct {
	Repo               string         `json:"repo"`
	IssueNumber        int            `json:"issueNumber"`
	AttemptID          int64          `json:"attemptId"`
	IssueContentDigest string         `json:"issueContentDigest,omitempty"`
	Disposition        string         `json:"disposition"`
	EvidenceURL        string         `json:"evidenceUrl,omitempty"`
	ProposedTarget     string         `json:"proposedTarget,omitempty"`
	PRHeadSHA          string         `json:"prHeadSha,omitempty"`
	PRChecksGreen      bool           `json:"prChecksGreen,omitempty"`
	Notes              string         `json:"notes,omitempty"`
	Blocker            string         `json:"blocker,omitempty"`
	Edges              []ProposedEdge `json:"edges,omitempty"`
	CheckedBy          string         `json:"checkedBy,omitempty"`
	Rejection          string         `json:"rejection,omitempty"`
}

type AssignedItem struct {
	Repo               string   `json:"repo"`
	IssueNumber        int      `json:"issueNumber"`
	AttemptID          int64    `json:"attemptId"`
	Title              string   `json:"title"`
	Body               string   `json:"body,omitempty"`
	IssueContentDigest string   `json:"issueContentDigest,omitempty"`
	Labels             []string `json:"labels,omitempty"`
	LinkedPRs          []int    `json:"linkedPrs,omitempty"`
	URL                string   `json:"url,omitempty"`
	Attempt            int      `json:"attempt,omitempty"`
	Feedback           string   `json:"feedback,omitempty"`
	WorkDir            string   `json:"workDir,omitempty"`
}

const WorkerContractV2DigestRequired = "v2-digest-required"

type WorkerBatch struct {
	RunID           string         `json:"runId"`
	WorkerID        string         `json:"workerId"`
	ContractVersion string         `json:"contractVersion,omitempty"`
	IndexPath       string         `json:"indexPath"`
	Items           []AssignedItem `json:"items"`
}

type WorkerRunner func(ctx context.Context, batch WorkerBatch) ([]Receipt, error)

type RunMeta struct {
	RunID         string `json:"runId"`
	Repo          string `json:"repo"`
	Filter        string `json:"filter"`
	SnapshotAt    int64  `json:"snapshotAt"`
	PolicyVersion string `json:"policyVersion"`
	ExpectedTotal int    `json:"expectedTotal"`
}

type ItemRow struct {
	Repo                  string   `json:"repo"`
	IssueNumber           int      `json:"issueNumber"`
	Title                 string   `json:"title"`
	Body                  string   `json:"body,omitempty"`
	IssueContentDigest    string   `json:"issueContentDigest,omitempty"`
	ReviewedContentDigest string   `json:"reviewedContentDigest,omitempty"`
	Labels                []string `json:"labels,omitempty"`
	LinkedPRs             []int    `json:"linkedPrs,omitempty"`
	URL                   string   `json:"url,omitempty"`
	State                 string   `json:"state"`
	AttemptID             int64    `json:"attemptId"`
	Attempts              int      `json:"attempts"`
	MaxAttempts           int      `json:"maxAttempts"`
	LeaseExpiresAt        int64    `json:"leaseExpiresAt"`
	Disposition           string   `json:"disposition,omitempty"`
	EvidenceURL           string   `json:"evidenceUrl,omitempty"`
	ProposedTarget        string   `json:"proposedTarget,omitempty"`
	PRHeadSHA             string   `json:"prHeadSha,omitempty"`
	PRChecksGreen         bool     `json:"prChecksGreen,omitempty"`
	RequiredEffect        string   `json:"requiredEffect"`
	VerifiedResult        string   `json:"verifiedResult"`
	Notes                 string   `json:"notes,omitempty"`
	Blocker               string   `json:"blocker,omitempty"`
	Feedback              string   `json:"feedback,omitempty"`
	Waiting               bool     `json:"waiting,omitempty"`
	UpdatedAt             int64    `json:"updatedAt"`
}

type Telemetry struct {
	StartedAtMs           int64              `json:"startedAtMs"`
	FirstAcceptedAtMs     int64              `json:"firstAcceptedAtMs"`
	TimeToFirstAcceptedMs int64              `json:"timeToFirstAcceptedMs"`
	ElapsedMs             int64              `json:"elapsedMs"`
	DispositionsPerHour   map[string]float64 `json:"dispositionsPerHourByClass"`
	LeaseRetries          int                `json:"leaseRetries"`
	StaleRejected         int                `json:"staleRejected"`
	DriverRestarts        int                `json:"driverRestarts"`
	IdleMs                int64              `json:"idleMs"`
	FalseFinishes         int                `json:"falseFinishes"`
	OwnerInterventions    int                `json:"ownerInterventions"`
	MutationsIssued       int                `json:"mutationsIssued"`
	DuplicateMutations    int                `json:"duplicateMutations"`
}

type QualityReview struct {
	Repo         string `json:"repo"`
	IssueNumber  int    `json:"issueNumber"`
	Reviewer     string `json:"reviewer"`
	Category     string `json:"category"`
	Agreed       bool   `json:"agreed"`
	WrongClosure bool   `json:"wrongClosure,omitempty"`
	Notes        string `json:"notes,omitempty"`
	ReviewedAtMs int64  `json:"reviewedAtMs,omitempty"`
}

type CoverageSummary struct {
	ExpectedTotal int     `json:"expectedTotal"`
	Accounted     int     `json:"accounted"`
	Decided       int     `json:"decided"`
	Blocked       int     `json:"blocked"`
	Unaccounted   int     `json:"unaccounted"`
	DecidedRate   float64 `json:"decidedRate"`
	BlockedRate   float64 `json:"blockedRate"`
}

type QualitySummary struct {
	Sampled                int     `json:"sampled"`
	Agreed                 int     `json:"agreed"`
	Disagreed              int     `json:"disagreed"`
	AgreementRate          float64 `json:"agreementRate"`
	WrongClosureCandidates int     `json:"wrongClosureCandidates"`
}

type EffectsSummary struct {
	MutationsIssued          int `json:"mutationsIssued"`
	CommentsPosted           int `json:"commentsPosted"`
	DuplicateMutations       int `json:"duplicateMutations"`
	VerifiedChangedByRun     int `json:"verifiedChangedByRun"`
	AlreadySatisfied         int `json:"alreadySatisfied"`
	ClosedAttributionUnknown int `json:"closedAttributionUnknown"`
	Unknown                  int `json:"unknown"`
}

type ReconcileReport struct {
	Meta              RunMeta         `json:"meta"`
	Coverage          CoverageSummary `json:"coverage"`
	Quality           QualitySummary  `json:"quality"`
	Effects           EffectsSummary  `json:"effects"`
	DispositionCounts map[string]int  `json:"dispositionCounts"`
	DispositionTotal  int             `json:"dispositionTotal"`
	MutationCounts    map[string]int  `json:"mutationCounts"`
	MutationTotal     int             `json:"mutationTotal"`
	ReadyCount        int             `json:"readyCount"`
	LeasedCount       int             `json:"leasedCount"`
	AcceptedCount     int             `json:"acceptedCount"`
	BlockedCount      int             `json:"blockedCount"`
	Complete          bool            `json:"complete"`
	Telemetry         Telemetry       `json:"telemetry"`
}

type ApprovedTarget struct {
	Repo               string `json:"repo"`
	IssueNumber        int    `json:"issueNumber"`
	Disposition        string `json:"disposition"`
	RequiredEffect     string `json:"requiredEffect"`
	ProposedTarget     string `json:"proposedTarget,omitempty"`
	EvidenceURL        string `json:"evidenceUrl,omitempty"`
	IssueContentDigest string `json:"issueContentDigest"`
}

type RequeuedTarget struct {
	Repo                  string `json:"repo"`
	IssueNumber           int    `json:"issueNumber"`
	PreviousDisposition   string `json:"previousDisposition"`
	ReviewedContentDigest string `json:"reviewedContentDigest,omitempty"`
	CurrentContentDigest  string `json:"currentContentDigest"`
	Reason                string `json:"reason"`
}

type ApprovedPlan struct {
	RunID        string           `json:"runId"`
	Repo         string           `json:"repo"`
	PostComments bool             `json:"postComments,omitempty"`
	PlanDigest   string           `json:"planDigest"`
	Targets      []ApprovedTarget `json:"targets"`
}

type ApplyOptions struct {
	AuthorizeCloseImplemented bool
	AuthorizeCloseDuplicates  bool
	AuthorizeAdminCloseCoded  bool
	AuthorizePostComments     bool
	AuthorizeMergePRs         bool
	MaxMutations              int
	ApprovedPlan              *ApprovedPlan
	CoordinatorID             string
	CoordinatorTTL            time.Duration
	AfterIntentBeforeEffect   func(repo string, issueNumber int) error
	AfterEffectBeforeReceipt  func(repo string, issueNumber int) error
	BeforeOutcomeCommit       func(repo string, issueNumber int) error
	NowMs                     func() int64
}
