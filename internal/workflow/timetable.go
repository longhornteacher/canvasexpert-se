package workflow

import (
	"context"
	"errors"
	"fmt"

	"canvasexpertse/internal/canvas"
)

// CanvasLatePolicy is the course late policy Canvas applies. Known is false when
// it could not be read; a course with no policy reads as Known with no deduction.
type CanvasLatePolicy struct {
	Known            bool
	DeductionEnabled bool    `json:"late_submission_deduction_enabled"`
	Deduction        float64 `json:"late_submission_deduction"`
	Interval         string  `json:"late_submission_interval"`
	MinimumEnabled   bool    `json:"late_submission_minimum_percent_enabled"`
	Minimum          float64 `json:"late_submission_minimum_percent"`
	// MissingDeduction is the percent Canvas deducts when grading missing work.
	MissingEnabled   bool    `json:"missing_submission_deduction_enabled"`
	MissingDeduction float64 `json:"missing_submission_deduction"`
}

func (s *Service) courseLatePolicy(ctx context.Context, courseID int64) CanvasLatePolicy {
	var out struct {
		LatePolicy *CanvasLatePolicy `json:"late_policy"`
	}
	err := s.Client.Get(ctx, fmt.Sprintf("/api/v1/courses/%d/late_policy", courseID), &out)
	var ce *canvas.Error
	if errors.As(err, &ce) && ce.Kind == "not_found" {
		return CanvasLatePolicy{Known: true}
	}
	if err != nil || out.LatePolicy == nil {
		return CanvasLatePolicy{}
	}
	p := *out.LatePolicy
	p.Known = true
	return p
}
