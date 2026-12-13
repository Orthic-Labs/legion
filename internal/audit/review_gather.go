package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ReviewContextRequest is a bounded host-tool request selected by cheap review
// planning. Arguments remain opaque so host tool schemas stay authoritative.
type ReviewContextRequest struct {
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
}

type ReviewGatherSelection struct {
	ContextRequests           []ReviewContextRequest `json:"contextRequests"`
	NoAdditionalContextReason string                 `json:"noAdditionalContextReason,omitempty"`
}

var ErrReviewGatherSelection = errors.New("invalid review evidence-gathering selection")

// ValidateReviewGatherSelection enforces Rust review_runtime/gather.rs input
// limits. Unknown JSON fields are rejected, preserving the frozen wire shape.
func ValidateReviewGatherSelection(raw []byte) (ReviewGatherSelection, error) {
	var in struct {
		ContextRequests []ReviewContextRequest `json:"contextRequests"`
		Reason          *string                `json:"noAdditionalContextReason"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return ReviewGatherSelection{}, fmt.Errorf("%w: %v", ErrReviewGatherSelection, err)
	}
	if len(in.ContextRequests) > 8 || len(in.ContextRequests) == 0 && (in.Reason == nil || strings.TrimSpace(*in.Reason) == "") {
		return ReviewGatherSelection{}, ErrReviewGatherSelection
	}
	if in.Reason != nil && len(*in.Reason) > 512 {
		return ReviewGatherSelection{}, ErrReviewGatherSelection
	}
	for _, request := range in.ContextRequests {
		if request.Tool == "" || len(request.Arguments) == 0 || string(request.Arguments) == "null" {
			return ReviewGatherSelection{}, ErrReviewGatherSelection
		}
	}
	out := ReviewGatherSelection{ContextRequests: in.ContextRequests}
	if in.Reason != nil {
		out.NoAdditionalContextReason = *in.Reason
	}
	return out, nil
}
