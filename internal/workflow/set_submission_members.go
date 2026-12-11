package workflow

import (
	"context"
	"fmt"
	"reflect"
)

type sharedSubmissionFields struct {
	Grade   string
	Seconds *int64
	Excused *bool
	Missing bool
}

func sharedFields(input SubmissionRow, seconds *int64) sharedSubmissionFields {
	return sharedSubmissionFields{Grade: input.Grade, Seconds: seconds, Excused: input.Excused, Missing: input.Missing}
}

func hasSharedFields(input SubmissionRow) bool {
	return input.Grade != "" || input.DaysLate != "" || input.SecondsLate != nil || input.Excused != nil || input.Missing
}

func (s *Service) setSubmissionMembers(ctx context.Context, group *directGroup, indices []int, in SetSubmissionInput, roster directRoster, assignment Assignment, byUser map[int64]Submission, counts map[int64]int, teacherID int64) map[int]DirectRow {
	rows := make(map[int]DirectRow, len(indices))
	holdAll := func(reason string) map[int]DirectRow {
		for _, i := range indices {
			row := rows[i]
			row.Status, row.Reason = "held", reason
			rows[i] = row
		}
		return rows
	}
	byMember := map[int64]int{}
	for _, i := range indices {
		st := roster.resolve(in.Rows[i].Student)
		if st != nil {
			rows[i] = DirectRow{StudentRef: st.Ref, Alias: st.Alias, Flags: []string{"group_write"}}
			byMember[st.UserID] = i
		}
	}
	if len(indices) != len(group.members) || len(byMember) != len(group.members) {
		return holdAll("shared grade changes require every group member with identical values")
	}
	var common *sharedSubmissionFields
	planned := make(map[int]submissionChanges, len(indices))
	for _, member := range group.members {
		i, ok := byMember[member.UserID]
		if !ok || counts[member.UserID] != 1 {
			return holdAll("shared grade changes require every group member exactly once")
		}
		input := in.Rows[i]
		seconds, reason := validateSubmissionRow(input)
		if reason != "" {
			return holdAll(reason)
		}
		fields := sharedFields(input, seconds)
		if common == nil {
			common = &fields
		} else if !reflect.DeepEqual(*common, fields) {
			return holdAll("shared grade changes require identical values for every group member")
		}
		sub := byUser[member.UserID]
		if sub.UserID == 0 {
			return holdAll("Canvas has no submission for a group member")
		}
		if input.Grade != "" && sub.Excused {
			return holdAll("group grading of excused members is unavailable while Canvas's behavior is resolved")
		}
		row := rows[i]
		locked, err := s.scoringLock(assignment.CourseID, assignment.ID, member.UserID, sub.Attempt)
		if err != nil {
			return holdAll("scoring locks could not be checked: " + err.Error())
		}
		if locked {
			row.Flags = appendUniqueFlag(row.Flags, "locked")
		}
		changes, reason := planSubmissionChanges(&row, input, sub, assignment, seconds, teacherID)
		rows[i] = row
		if reason != "" {
			return holdAll(reason)
		}
		planned[i] = changes
	}
	merged := submissionChanges{submission: map[string]any{}, comment: map[string]any{}}
	for _, i := range indices {
		for key, value := range planned[i].submission {
			if prior, exists := merged.submission[key]; exists && prior != value {
				return holdAll("group members need conflicting submission changes")
			}
			merged.submission[key] = value
		}
		merged.preferPoints = merged.preferPoints || planned[i].preferPoints
	}
	for _, member := range group.members {
		i := byMember[member.UserID]
		if len(planned[i].submission) == 0 && len(planned[i].comment) == 0 {
			continue
		}
		if reason := submissionBaselineMismatch(in.Rows[i].Expected, byUser[member.UserID]); reason != "" {
			return holdAll(reason)
		}
	}
	if common.Excused != nil {
		if common.Grade != "" || common.Seconds != nil || common.Missing {
			return holdAll("combined group excuse changes are not yet available")
		}
		for _, member := range group.members {
			i := byMember[member.UserID]
			row := rows[i]
			s.setSubmissionRow(ctx, &row, in.Rows[i], common.Seconds, assignment, member.UserID, byUser[member.UserID], teacherID, in.Preview)
			rows[i] = row
		}
		return rows
	}
	if len(merged.submission) != 0 {
		if err := s.checkDirectGroupAudience(ctx, assignment.CourseID, assignment.ID, group.members[0].UserID, group); err != nil {
			return holdAll(err.Error())
		}
	}
	for _, member := range group.members {
		i := byMember[member.UserID]
		row := rows[i]
		if len(merged.submission) == 0 && len(planned[i].comment) == 0 {
			row.Status = "nothing"
		} else {
			row.Status = "change"
		}
		rows[i] = row
	}
	if in.Preview {
		return rows
	}
	if len(merged.submission) != 0 {
		rep := group.members[0]
		i := byMember[rep.UserID]
		merged.comment = planned[i].comment
		var observed Submission
		path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", assignment.CourseID, assignment.ID, rep.UserID)
		if err := s.Client.Write(ctx, "PUT", path, submissionWriteBody(merged), &observed); err != nil {
			status, reason := "held", "Canvas did not save the group grade: "+err.Error()
			if failedOutcome(err).Status == "uncertain" {
				status, reason = "uncertain", "the write may have landed; check the gradebook before repeating it"
			}
			for _, index := range indices {
				row := rows[index]
				row.Status, row.Reason = status, reason
				rows[index] = row
			}
			return rows
		}
		planned[i] = submissionChanges{}
		for _, member := range group.members {
			index := byMember[member.UserID]
			row := rows[index]
			row.Status = "changed"
			fresh, err := GetSubmission(ctx, s.Client, assignment.CourseID, assignment.ID, member.UserID)
			if err != nil {
				row.Observed = map[string]any{"readback_note": "Canvas accepted the group grade but this member could not be read: " + err.Error()}
			} else {
				observedInput := in.Rows[index]
				if member.UserID != rep.UserID {
					observedInput.Comment = ""
				}
				row.Observed = submissionObserved(observedInput, common.Seconds, fresh)
			}
			rows[index] = row
		}
	}
	for _, member := range group.members {
		i := byMember[member.UserID]
		if len(planned[i].comment) == 0 {
			continue
		}
		var observed Submission
		path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", assignment.CourseID, assignment.ID, member.UserID)
		err := s.Client.Write(ctx, "PUT", path, submissionWriteBody(submissionChanges{comment: planned[i].comment}), &observed)
		row := rows[i]
		if err != nil {
			row.Status, row.Reason = "held", "Canvas did not save the private comment: "+err.Error()
			if failedOutcome(err).Status == "uncertain" {
				row.Status, row.Reason = "uncertain", "the private comment may have landed; check before repeating it"
			}
		} else {
			row.Status = "changed"
			if row.Observed == nil {
				row.Observed = map[string]any{}
			}
			row.Observed["comment"] = in.Rows[i].Comment
		}
		rows[i] = row
	}
	return rows
}
