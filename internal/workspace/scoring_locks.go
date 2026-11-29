package workspace

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"

	"canvasexpertse/internal/domain"
)

// Scoring locks are private teacher decisions shared through the active rules authority.
const scoringLocksFile = ".cse/scoring-locks.json"

type ScoringLockKey struct {
	Origin       string `json:"origin"`
	CourseID     int64  `json:"course_id"`
	AssignmentID int64  `json:"assignment_id"`
	UserID       int64  `json:"user_id"`
	Attempt      int    `json:"attempt,omitempty"` // zero protects the assignment grade across attempts
}

type ScoringLock struct {
	ScoringLockKey
	Points  domain.Decimal `json:"points"`
	Maximum domain.Decimal `json:"maximum"`
}

type ScoringLocks struct {
	Schema int           `json:"schema"`
	Rows   []ScoringLock `json:"locks"`
	path   string
}

func scoringLockOrigin(origin string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
}

func (k ScoringLockKey) valid() bool {
	u, err := url.Parse(k.Origin)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" &&
		u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" &&
		k.CourseID > 0 && k.AssignmentID > 0 && k.UserID > 0 && k.Attempt >= 0
}

func (r ScoringLock) valid() bool {
	return r.ScoringLockKey.valid() && r.Points.IsSet() && r.Maximum.IsSet() &&
		r.Points.Sign() >= 0 && r.Maximum.Sign() >= 0
}

func ReadScoringLocks(root string) (ScoringLocks, error) {
	p, err := ResolveRulesPath(root, scoringLocksFile)
	if err != nil {
		return ScoringLocks{}, err
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return ScoringLocks{Schema: 1, Rows: []ScoringLock{}, path: p}, nil
	}
	if err != nil {
		return ScoringLocks{}, fmt.Errorf("could not read private scoring locks: %w", err)
	}
	s := ScoringLocks{path: p}
	if err := json.Unmarshal(b, &s); err != nil || s.Schema != 1 || s.Rows == nil {
		return ScoringLocks{}, fmt.Errorf("could not read private scoring locks: invalid or unsupported data")
	}
	seen := make(map[ScoringLockKey]bool, len(s.Rows))
	for i := range s.Rows {
		r := &s.Rows[i]
		r.Origin = scoringLockOrigin(r.Origin)
		if !r.valid() || seen[r.ScoringLockKey] {
			return ScoringLocks{}, fmt.Errorf("could not read private scoring locks: invalid or duplicate decision")
		}
		seen[r.ScoringLockKey] = true
	}
	return s, nil
}

func (s ScoringLocks) Match(origin string, courseID, assignmentID, userID int64, attempt int) bool {
	origin = scoringLockOrigin(origin)
	for _, r := range s.Rows {
		if r.Origin == origin && r.CourseID == courseID && r.AssignmentID == assignmentID && r.UserID == userID &&
			(r.Attempt == 0 || r.Attempt == attempt) {
			return true
		}
	}
	return false
}

func (s ScoringLocks) HasAssignment(origin string, courseID, assignmentID int64) bool {
	origin = scoringLockOrigin(origin)
	for _, r := range s.Rows {
		if r.Origin == origin && r.CourseID == courseID && r.AssignmentID == assignmentID {
			return true
		}
	}
	return false
}

// SaveScoringLock creates a lock. A different final total requires reopening it first.
func SaveScoringLock(root string, lock ScoringLock) error {
	lock.Origin = scoringLockOrigin(lock.Origin)
	if !lock.valid() {
		return fmt.Errorf("invalid scoring lock identity or points")
	}
	s, err := ReadScoringLocks(root)
	if err != nil {
		return err
	}
	for _, r := range s.Rows {
		if r.ScoringLockKey == lock.ScoringLockKey {
			if r.Points.Cmp(lock.Points) == 0 && r.Maximum.Cmp(lock.Maximum) == 0 {
				return nil
			}
			return fmt.Errorf("this scoring decision is already locked; reopen it before changing its points")
		}
	}
	s.Rows = append(s.Rows, lock)
	return s.save()
}

// ReopenScoringLock removes only the exact decision the teacher selected.
func ReopenScoringLock(root string, key ScoringLockKey) error {
	key.Origin = scoringLockOrigin(key.Origin)
	if !key.valid() {
		return fmt.Errorf("invalid scoring lock identity")
	}
	s, err := ReadScoringLocks(root)
	if err != nil {
		return err
	}
	for i, r := range s.Rows {
		if r.ScoringLockKey == key {
			s.Rows = append(s.Rows[:i], s.Rows[i+1:]...)
			return s.save()
		}
	}
	return nil
}

func (s ScoringLocks) save() error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(s.path, append(b, '\n'), 0600)
}
