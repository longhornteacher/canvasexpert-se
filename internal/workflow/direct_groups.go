package workflow

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"canvasexpertse/internal/workspace"
)

type directGroup struct {
	id      int64
	name    string
	members []workspace.Student
}

func (s *Service) directGroups(ctx context.Context, courseID, setID int64, roster directRoster) ([]directGroup, error) {
	if _, err := s.groupCategory(ctx, courseID, setID); err != nil {
		return nil, err
	}
	var groups []canvasGroup
	if err := s.Client.List(ctx, fmt.Sprintf("/api/v1/group_categories/%d/groups?per_page=100", setID), &groups); err != nil {
		return nil, err
	}
	active := make(map[int64]workspace.Student, len(roster))
	for _, student := range roster {
		active[student.UserID] = student
	}
	assigned := map[int64]int64{}
	var result []directGroup
	for _, group := range groups {
		if group.ID <= 0 || group.ContextType != "Course" || group.CourseID != courseID || group.GroupCategoryID != setID || nonCollaborative(group.NonCollaborative) {
			return nil, fmt.Errorf("Canvas returned a group outside the assignment's collaborative set")
		}
		var memberships []canvasMembership
		if err := s.Client.List(ctx, fmt.Sprintf("/api/v1/groups/%d/memberships?per_page=100", group.ID), &memberships); err != nil {
			return nil, err
		}
		g := directGroup{id: group.ID, name: group.Name}
		for _, membership := range memberships {
			if membership.GroupID != 0 && membership.GroupID != group.ID {
				return nil, fmt.Errorf("Canvas returned a membership outside group %d", group.ID)
			}
			if membership.WorkflowState != "accepted" && membership.WorkflowState != "invited" {
				continue
			}
			student, ok := active[membership.UserID]
			if !ok {
				continue
			}
			if prior, ok := assigned[student.UserID]; ok {
				return nil, fmt.Errorf("Canvas returned duplicate active group membership in groups %d and %d", prior, group.ID)
			}
			assigned[student.UserID] = group.ID
			g.members = append(g.members, student)
		}
		sort.Slice(g.members, func(i, j int) bool { return g.members[i].UserID < g.members[j].UserID })
		result = append(result, g)
	}
	return result, nil
}

func resolveDirectGroup(groups []directGroup, target string) (*directGroup, string) {
	target = strings.TrimSpace(target)
	var found *directGroup
	for i := range groups {
		if target != strconv.FormatInt(groups[i].id, 10) && target != groups[i].name {
			continue
		}
		if found != nil {
			return nil, "group name is ambiguous; use its Canvas group ID"
		}
		found = &groups[i]
	}
	if found == nil {
		return nil, "group is not in this assignment's group set"
	}
	return found, ""
}

func (s *Service) checkDirectGroupAudience(ctx context.Context, courseID, assignmentID, representative int64, group *directGroup) error {
	var audience []groupAudienceMember
	path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/users/%d/group_members?per_page=100", courseID, assignmentID, representative)
	if err := s.Client.List(ctx, path, &audience); err != nil {
		return fmt.Errorf("assignment audience could not be read: %w", err)
	}
	expected := map[int64]bool{}
	for _, member := range group.members {
		expected[member.UserID] = true
	}
	seen := map[int64]bool{}
	for _, member := range audience {
		id, err := parseGroupAudienceID(member.ID)
		if err != nil || !expected[id] || seen[id] {
			return fmt.Errorf("Canvas's assignment audience differs from the active group members")
		}
		seen[id] = true
	}
	if len(seen) != len(expected) {
		return fmt.Errorf("Canvas's assignment audience differs from the active group members")
	}
	return nil
}
