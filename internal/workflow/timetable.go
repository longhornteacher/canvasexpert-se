package workflow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

var timetableBlock = regexp.MustCompile(`(?s)<details[^>]*data-cse="grading-timetable"[^>]*>.*?</details>`)

const correctionRowLabel = "Last day for corrections"

var correctionRow = regexp.MustCompile(`(?is)<li>\s*<strong>\s*` + correctionRowLabel + `:?\s*</strong>.*?</li>`)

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

// LoadLateWorkPolicy reads late_work from the active context/grading.md. A
// missing file or block returns nil: no late-work rule is configured.
func LoadLateWorkPolicy(root string) (*domain.LateWorkPolicy, error) {
	var config domain.GradingConfig
	if _, err := workspace.ReadTeacherDocument(root, "context/grading.md", &config); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("context/grading.md: %w", err)
	}
	return config.LateWork, nil
}

// LoadRetakePolicy reads retakes from the active context/grading.md. A
// missing file or block returns nil: no retake policy is set.
func LoadRetakePolicy(root string) (*domain.RetakePolicy, error) {
	var config domain.GradingConfig
	if _, err := workspace.ReadTeacherDocument(root, "context/grading.md", &config); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("context/grading.md: %w", err)
	}
	return config.Retakes, nil
}

// CourseLateWorkPolicy is the late_work that applies to one course: the block
// in context/grading.md with the course's own lines from context/courses.md
// taking their place. courseID 0 matches by nickname.
func CourseLateWorkPolicy(root string, courseID int64, nickname string) (*domain.LateWorkPolicy, error) {
	policy, err := LoadLateWorkPolicy(root)
	if err != nil {
		return nil, err
	}
	var config domain.CourseConfig
	if _, e := workspace.ReadTeacherDocument(root, "context/courses.md", &config); e != nil {
		return policy, nil
	}
	for _, c := range config.Courses {
		if (courseID != 0 && c.ID == courseID) || (courseID == 0 && nickname != "" && strings.EqualFold(c.Nickname, nickname)) {
			return policy.Merged(c.LateWork), nil
		}
	}
	return policy, nil
}

// lateWorkFor is the same policy for a course the Service already has loaded.
func (s *Service) lateWorkFor(course domain.Course) (*domain.LateWorkPolicy, error) {
	policy, err := LoadLateWorkPolicy(s.Root)
	if err != nil {
		return nil, err
	}
	return policy.Merged(course.LateWork), nil
}

func parseOptionalTime(v *string) (*time.Time, error) {
	if v == nil || *v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *v)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
