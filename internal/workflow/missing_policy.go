package workflow

import (
	"context"
	"errors"
	"fmt"

	"canvasexpertse/internal/canvas"
)

// CanvasMissingPolicy records the course's automatic missing-work grade.
// Known is false on a failed read; a missing policy is known and disabled.
type CanvasMissingPolicy struct {
	Known            bool
	MissingEnabled   bool    `json:"missing_submission_deduction_enabled"`
	MissingDeduction float64 `json:"missing_submission_deduction"`
}

func (s *Service) courseMissingPolicy(ctx context.Context, courseID int64) CanvasMissingPolicy {
	var out struct {
		LatePolicy *CanvasMissingPolicy `json:"late_policy"`
	}
	err := s.Client.Get(ctx, fmt.Sprintf("/api/v1/courses/%d/late_policy", courseID), &out)
	var ce *canvas.Error
	if errors.As(err, &ce) && ce.Kind == "not_found" {
		return CanvasMissingPolicy{Known: true}
	}
	if err != nil || out.LatePolicy == nil {
		return CanvasMissingPolicy{}
	}
	p := *out.LatePolicy
	p.Known = true
	return p
}
