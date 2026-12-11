package workflow

import (
	"context"
	"strconv"
	"strings"

	"canvasexpertse/internal/workspace"
)

type directRoster []workspace.Student

func (s *Service) directStudents(ctx context.Context, courseID int64) (directRoster, error) {
	roster, _, err := s.directStudentsWithSections(ctx, courseID)
	return roster, err
}

// directStudentsWithSections also returns each active student's section IDs,
// which decide which section overrides cover them.
func (s *Service) directStudentsWithSections(ctx context.Context, courseID int64) (directRoster, map[int64]map[int64]bool, error) {
	students, err := workspace.OpenStudents(s.Root)
	if err != nil {
		return nil, nil, err
	}
	enrollments, err := StudentEnrollments(ctx, s.Client, courseID)
	if err != nil {
		return nil, nil, err
	}
	var roster directRoster
	sections := map[int64]map[int64]bool{}
	seen := map[int64]bool{}
	for _, en := range enrollments {
		id := en.UserID
		if id == 0 {
			id = en.User.ID
		}
		if id <= 0 || en.State != "active" {
			continue
		}
		if en.CourseSectionID != 0 {
			if sections[id] == nil {
				sections[id] = map[int64]bool{}
			}
			sections[id][en.CourseSectionID] = true
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		st, err := students.Upsert(s.Client.Origin(), id, en.User.Name, en.User.ShortName, en.User.SISID, en.User.Login)
		if err != nil {
			return nil, nil, err
		}
		roster = append(roster, st)
	}
	if err := students.Save(); err != nil {
		return nil, nil, err
	}
	return roster, sections, nil
}

func (r directRoster) resolve(target string) *workspace.Student {
	target = strings.TrimSpace(target)
	for i := range r {
		if strings.EqualFold(target, r[i].Ref) || strings.EqualFold(target, r[i].Alias) || target == strconv.FormatInt(r[i].UserID, 10) {
			return &r[i]
		}
	}
	return nil
}
