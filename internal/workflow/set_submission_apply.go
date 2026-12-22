package workflow

import (
	"context"
	"fmt"
)

func submissionWriteBody(changes submissionChanges) map[string]any {
	body := map[string]any{}
	if len(changes.submission) != 0 {
		body["submission"] = changes.submission
	}
	if _, hasGrade := changes.submission["posted_grade"]; hasGrade && changes.preferPoints {
		body["prefer_points_over_scheme"] = true
	}
	if len(changes.comment) != 0 {
		body["comment"] = changes.comment
	}
	return body
}

func submissionObserved(input SubmissionRow, seconds *int64, observed Submission) map[string]any {
	out := map[string]any{}
	if input.Grade != "" {
		out["entered_grade"] = observed.EnteredGrade
		out["entered_score"] = observed.EnteredScore
		out["score"] = observed.Score
		out["points_deducted"] = observed.PointsDeducted
	}
	if seconds != nil || input.Missing {
		out["late_policy_status"] = observed.LatePolicyStatus
		out["seconds_late"] = observed.SecondsLate
	}
	if input.Excused != nil {
		out["excused"] = observed.Excused
	}
	if input.Comment != "" {
		out["comment"] = input.Comment
	}
	return out
}

func (s *Service) SetSubmission(ctx context.Context, in SetSubmissionInput) (DirectReport, error) {
	report := DirectReport{AssignmentID: in.AssignmentID, Preview: in.Preview, Rows: []DirectRow{}, Notes: []string{}}
	if len(in.Rows) == 0 {
		return report, fmt.Errorf("name at least one submission change")
	}
	course, err := s.Course(in.Course)
	if err != nil {
		return report, err
	}
	report.Course = course.Nickname
	assignment, err := GetAssignment(ctx, s.Client, course.ID, in.AssignmentID)
	if err != nil {
		return report, err
	}
	switch {
	case assignment.ID != in.AssignmentID || assignment.CourseID != 0 && assignment.CourseID != course.ID:
		return report, fmt.Errorf("Canvas returned an assignment outside the requested course")
	case assignment.Anonymous || assignment.Moderated:
		return report, fmt.Errorf("%q uses anonymous or moderated grading", assignment.Name)
	case assignment.InClosedGradingPeriod:
		return report, fmt.Errorf("%q is in a closed grading period", assignment.Name)
	case assignment.Checkpoints != nil && len(*assignment.Checkpoints) > 0:
		return report, fmt.Errorf("%q is a checkpointed discussion", assignment.Name)
	case !assignment.NewQuiz && isQuiz(assignment):
		return report, fmt.Errorf("%q is a classic quiz", assignment.Name)
	}
	assignment.CourseID = course.ID
	roster, err := s.directStudents(ctx, course.ID)
	if err != nil {
		return report, err
	}
	submissions, err := Submissions(ctx, s.Client, course.ID, in.AssignmentID, true)
	if err != nil {
		return report, err
	}
	byUser := make(map[int64]Submission, len(submissions))
	for _, sub := range submissions {
		byUser[sub.UserID] = sub
	}
	var teacherID int64
	for _, input := range in.Rows {
		if input.Comment != "" {
			if teacherID, err = s.currentTeacherID(ctx); err != nil {
				return report, err
			}
			break
		}
	}
	for _, input := range in.Rows {
		if input.Missing {
			policy := s.courseMissingPolicy(ctx, course.ID)
			switch {
			case !policy.Known:
				report.Notes = append(report.Notes, "Canvas's late policy could not be read")
			case policy.MissingEnabled:
				report.Notes = append(report.Notes, fmt.Sprintf("Canvas's own missing-submission grade is on in this course (%g%% deducted); these grades replace what Canvas would enter", policy.MissingDeduction))
			}
			break
		}
	}
	counts := map[int64]int{}
	for _, input := range in.Rows {
		if st := roster.resolve(input.Student); st != nil {
			counts[st.UserID]++
		}
	}
	shared := assignment.GroupCategoryID != nil && *assignment.GroupCategoryID > 0 &&
		(assignment.GradeGroupStudentsIndividually == nil || !*assignment.GradeGroupStudentsIndividually)
	var groups []directGroup
	if shared {
		groups, err = s.directGroups(ctx, course.ID, *assignment.GroupCategoryID, roster)
		if err != nil {
			return report, fmt.Errorf("read assignment groups: %w", err)
		}
	}
	groupTargets := make([]*directGroup, len(in.Rows))
	groupReasons := make([]string, len(in.Rows))
	groupCounts, overlapping := map[int64]int{}, map[int64]bool{}
	memberGroups := map[int64]*directGroup{}
	groupIndices := map[int64][]int{}
	for i := range groups {
		for _, member := range groups[i].members {
			memberGroups[member.UserID] = &groups[i]
		}
	}
	for i, input := range in.Rows {
		if !hasSharedFields(input) || input.Student == "" {
			continue
		}
		if student := roster.resolve(input.Student); student != nil {
			if group := memberGroups[student.UserID]; group != nil {
				groupIndices[group.id] = append(groupIndices[group.id], i)
			}
		}
	}
	memberRows := map[int]DirectRow{}
	for i, input := range in.Rows {
		if input.Group == "" {
			continue
		}
		if !shared {
			groupReasons[i] = "this assignment is graded per student; name the students"
			continue
		}
		groupTargets[i], groupReasons[i] = resolveDirectGroup(groups, input.Group)
		if groupTargets[i] != nil {
			groupCounts[groupTargets[i].id]++
			for _, member := range groupTargets[i].members {
				if counts[member.UserID] != 0 {
					overlapping[member.UserID] = true
				}
			}
		}
	}
	for i, input := range in.Rows {
		row := DirectRow{Flags: []string{}}
		seconds, reason := validateSubmissionRow(input)
		student := roster.resolve(input.Student)
		if student != nil {
			row.StudentRef, row.Alias = student.Ref, student.Alias
		}
		// A shared group's rows are written together at its first row; a stop
		// after that must still report what happened to the rest of them.
		_, handled := memberRows[i]
		switch {
		case reason != "":
			row.Status, row.Reason = "held", reason
		case groupReasons[i] != "":
			row.Status, row.Reason = "held", groupReasons[i]
		case groupTargets[i] != nil && groupCounts[groupTargets[i].id] > 1:
			row.Status, row.Reason = "held", "group named twice; give each group one row"
		case groupTargets[i] != nil && directGroupOverlaps(groupTargets[i], overlapping):
			row.Status, row.Reason = "held", "group and member rows overlap"
		case StopRequested() && !handled:
			row.Status = statusNotStarted
			if group := groupTargets[i]; group != nil {
				row.Group = fmt.Sprintf("%d: %s", group.id, group.name)
			}
		case groupTargets[i] != nil:
			s.setSubmissionGroup(ctx, &row, input, seconds, assignment, groupTargets[i], byUser, teacherID, in.Preview)
		case student == nil:
			row.Status, row.Reason = "held", "not an active student in this course; check the student_ref or alias"
		case counts[student.UserID] > 1:
			row.Status, row.Reason = "held", "student named twice; give each student one row"
		case overlapping[student.UserID]:
			row.Status, row.Reason = "held", "group and member rows overlap"
		case shared && hasSharedFields(input):
			group := memberGroups[student.UserID]
			if group == nil {
				row.Status, row.Reason = "held", "student has no group in this assignment's group set"
			} else {
				if _, exists := memberRows[i]; !exists {
					for index, planned := range s.setSubmissionMembers(ctx, group, groupIndices[group.id], in, roster, assignment, byUser, counts, teacherID, false) {
						memberRows[index] = planned
					}
				}
				row = memberRows[i]
			}
		default:
			s.setSubmissionRow(ctx, &row, input, seconds, assignment, student.UserID, byUser[student.UserID], teacherID, in.Preview)
		}

		report.Rows = append(report.Rows, row)
	}
	report.countRows()
	return report, nil
}

func directGroupOverlaps(group *directGroup, overlapping map[int64]bool) bool {
	for _, member := range group.members {
		if overlapping[member.UserID] {
			return true
		}
	}
	return false
}

func (s *Service) setSubmissionRow(ctx context.Context, row *DirectRow, input SubmissionRow, seconds *int64, assignment Assignment, userID int64, sub Submission, teacherID int64, preview bool) {
	hold := func(reason string) { row.Status, row.Reason = "held", reason }
	if sub.UserID == 0 {
		hold("Canvas has no submission for this student")
		return
	}
	locked, err := s.scoringLock(assignment.CourseID, assignment.ID, userID, sub.Attempt)
	if err != nil {
		hold("scoring locks could not be checked: " + err.Error())
		return
	}
	if locked {
		row.Flags = appendUniqueFlag(row.Flags, "locked")
	}
	changes, reason := planSubmissionChanges(row, input, sub, assignment, seconds, teacherID)
	if reason != "" {
		hold(reason)
		return
	}
	if len(changes.submission) == 0 && len(changes.comment) == 0 {
		row.Status = "nothing"
		return
	}
	if reason = submissionBaselineMismatch(input.Expected, sub); reason != "" {
		hold(reason)
		return
	}
	unexcuse := input.Excused != nil && !*input.Excused && sub.Excused
	if unexcuse && sub.ID <= 0 {
		hold("Canvas did not identify the submission for excuse removal")
		return
	}
	if preview {
		row.Status = "change"
		return
	}
	if unexcuse {
		// Developer decision 2026-12-11: run in order. The excuse removal goes first;
		// any grade, lateness, Missing status or comment follows only if it was saved.
		rest := input
		rest.Excused = nil
		hasRest := input.Grade != "" || seconds != nil || input.Missing || input.Comment != ""
		s.removeExcuse(ctx, row, sub)
		if !hasRest || row.Status != "changed" {
			if hasRest && row.Status != "changed" {
				row.Reason += "; not sent: the grade, lateness, Missing status and comment for this row"
			}
			return
		}
		fresh, err := GetSubmission(ctx, s.Client, assignment.CourseID, assignment.ID, userID)
		if err != nil {
			row.Status, row.Reason = "uncertain", "the excuse was removed but the submission could not be read again, so the rest of this row was not sent: "+err.Error()
			return
		}
		scratch := DirectRow{Flags: []string{}}
		more, why := planSubmissionChanges(&scratch, rest, fresh, assignment, seconds, teacherID)
		if why != "" {
			row.Status, row.Reason = "held", "the excuse was removed; not sent: "+why
			return
		}
		if len(more.submission) == 0 && len(more.comment) == 0 {
			return
		}
		comment := more.takeFollowingComment()
		var observed Submission
		path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", assignment.CourseID, assignment.ID, userID)
		if err = s.Client.Write(ctx, "PUT", path, submissionWriteBody(more), &observed); err != nil {
			row.Status, row.Reason = "held", "the excuse was removed; Canvas did not save the rest of this row: "+err.Error()
			if failedOutcome(err).Status == "uncertain" {
				row.Status, row.Reason = "uncertain", "the excuse was removed; the rest of this row may have landed; check the gradebook before repeating it"
			}
			return
		}
		if !s.sendFollowingComment(ctx, row, path, comment) {
			rest.Comment = ""
		}
		observedRest := submissionObserved(rest, seconds, observed)
		observedRest["excused"] = false
		row.Observed = observedRest
		return
	}
	var comment map[string]any
	if input.Excused != nil {
		comment = changes.takeFollowingComment()
	}
	body := submissionWriteBody(changes)
	var observed Submission
	path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", assignment.CourseID, assignment.ID, userID)
	if err = s.Client.Write(ctx, "PUT", path, body, &observed); err != nil {
		row.Status, row.Reason = "held", "Canvas did not save the submission: "+err.Error()
		if failedOutcome(err).Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the write may have landed; check the gradebook before repeating it"
		}
		return
	}
	if input.Excused != nil && (!observed.ExcusedKnown || observed.Excused != *input.Excused) {
		row.Status, row.Reason = "uncertain", "Canvas did not confirm the requested excuse status; check before repeating it"
		return
	}
	row.Status = "changed"
	if !s.sendFollowingComment(ctx, row, path, comment) {
		input.Comment = ""
	}
	row.Observed = submissionObserved(input, seconds, observed)
}

// removeExcuse runs Canvas's submission-specific grade-status mutation. It also
// clears the submission's late and custom status.
func (s *Service) removeExcuse(ctx context.Context, row *DirectRow, sub Submission) {
	var response struct {
		Data struct {
			Update struct {
				Submission *struct {
					ID      string `json:"_id"`
					Excused bool   `json:"excused"`
				} `json:"submission"`
				Errors []struct {
					Message string `json:"message"`
				} `json:"errors"`
			} `json:"updateSubmissionGradeStatus"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	body := map[string]any{
		"query":     "mutation($id: ID!) { updateSubmissionGradeStatus(input: {submissionId: $id, latePolicyStatus: null, customGradeStatusId: null}) { submission { _id excused } errors { message } } }",
		"variables": map[string]any{"id": fmt.Sprint(sub.ID)},
	}
	if err := s.Client.Write(ctx, "POST", "/api/graphql", body, &response); err != nil {
		row.Status, row.Reason = "held", "Canvas did not remove the excuse: "+err.Error()
		if failedOutcome(err).Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the write may have landed; check before repeating it"
		}
		return
	}
	result := response.Data.Update
	if len(response.Errors) != 0 || len(result.Errors) != 0 || result.Submission == nil || result.Submission.ID != fmt.Sprint(sub.ID) || result.Submission.Excused {
		row.Status, row.Reason = "uncertain", "Canvas did not confirm excuse removal; check before repeating it"
		return
	}
	row.Status = "changed"
	row.Observed = map[string]any{"excused": false}
}

// The original baseline was checked before the excuse step. It may now be stale
// because of our own write, but a new attempt still invalidates the target.
func attemptOnly(expected *SubmissionExpected) *SubmissionExpected {
	if expected == nil || expected.Attempt == nil {
		return nil
	}
	return &SubmissionExpected{Attempt: expected.Attempt}
}
func (c *submissionChanges) takeFollowingComment() map[string]any {
	if len(c.submission) == 0 {
		return nil
	}
	comment := c.comment
	c.comment = nil
	return comment
}
func (s *Service) sendFollowingComment(ctx context.Context, row *DirectRow, path string, comment map[string]any) bool {
	if len(comment) == 0 {
		return true
	}
	var observed Submission
	if err := s.Client.Write(ctx, "PUT", path, map[string]any{"comment": comment}, &observed); err != nil {
		row.Status, row.Reason = "held", "submission change was saved but the comment was refused: "+err.Error()
		if failedOutcome(err).Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "submission change was saved but the comment may have landed; check before repeating it"
		}
		return false
	}
	return true
}

// currentTeacherID identifies the token's user, so comment deduplication only
// counts the teacher's own comments.
func (s *Service) currentTeacherID(ctx context.Context) (int64, error) {
	var self struct {
		ID int64 `json:"id"`
	}
	if err := s.Client.Get(ctx, "/api/v1/users/self", &self); err != nil {
		return 0, fmt.Errorf("identify the current teacher for comment deduplication: %w", err)
	}
	if self.ID <= 0 {
		return 0, fmt.Errorf("Canvas did not identify the current teacher for comment deduplication")
	}
	return self.ID, nil
}
