package workflow

import (
	"context"
	"fmt"
	"reflect"

	"canvasexpertse/internal/workspace"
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
	if s.collapsedCombined(group, indices, in, byMember, byUser, counts) {
		return s.setSubmissionMembersOrdered(ctx, group, indices, in, roster, assignment, byUser, counts, teacherID, rows, byMember)
	}
	var common *sharedSubmissionFields
	planned := make(map[int]submissionChanges, len(indices))
	kept := map[int]bool{}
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
		row := rows[i]
		planInput := input
		if sub.Excused && input.Excused == nil && (input.Grade != "" || seconds != nil || input.Missing) {
			// Canvas skips already-excused members when it spreads a shared grade (B6).
			kept[i] = true
			row.Flags = appendUniqueFlag(row.Flags, "kept_excused")
			row.Flags = appendUniqueFlag(row.Flags, "excused")
			row.Current = map[string]any{"excused": true, "kept_excused": true}
			planInput.Grade, planInput.DaysLate, planInput.SecondsLate, planInput.Missing = "", "", nil, false
			seconds = nil
		}
		locked, err := s.scoringLock(assignment.CourseID, assignment.ID, member.UserID, sub.Attempt)
		if err != nil {
			return holdAll("scoring locks could not be checked: " + err.Error())
		}
		if locked {
			row.Flags = appendUniqueFlag(row.Flags, "locked")
		}
		changes, reason := planSubmissionChanges(&row, planInput, sub, assignment, seconds, teacherID)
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
		for _, member := range group.members {
			i := byMember[member.UserID]
			row := rows[i]
			s.setSubmissionRow(ctx, &row, in.Rows[i], common.Seconds, assignment, member.UserID, byUser[member.UserID], teacherID, in.Preview)
			rows[i] = row
		}
		return rows
	}
	var repMember *workspace.Student
	for _, member := range group.members {
		if !kept[byMember[member.UserID]] {
			m := member
			repMember = &m
			break
		}
	}
	if len(merged.submission) != 0 && repMember == nil {
		return holdAll("every group member is excused, so there is no one to carry the shared grade")
	}
	if len(merged.submission) != 0 {
		if err := s.checkDirectGroupAudience(ctx, assignment.CourseID, assignment.ID, repMember.UserID, group); err != nil {
			return holdAll(err.Error())
		}
	}
	for _, member := range group.members {
		i := byMember[member.UserID]
		row := rows[i]
		if len(merged.submission) == 0 && len(planned[i].comment) == 0 || kept[i] && len(planned[i].comment) == 0 {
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
		rep := *repMember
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
			if kept[index] {
				continue
			}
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

// collapsedCombined reports whether every member is named once with identical
// valid shared values that combine an excuse change with a grade, lateness or
// Missing status. Anything less valid falls through to the ordinary holds.
func (s *Service) collapsedCombined(group *directGroup, indices []int, in SetSubmissionInput, byMember map[int64]int, byUser map[int64]Submission, counts map[int64]int) bool {
	var common *sharedSubmissionFields
	for _, member := range group.members {
		i, ok := byMember[member.UserID]
		if !ok || counts[member.UserID] != 1 || byUser[member.UserID].UserID == 0 {
			return false
		}
		seconds, reason := validateSubmissionRow(in.Rows[i])
		if reason != "" {
			return false
		}
		fields := sharedFields(in.Rows[i], seconds)
		if common == nil {
			common = &fields
		} else if !reflect.DeepEqual(*common, fields) {
			return false
		}
	}
	return common != nil && common.Excused != nil && (common.Grade != "" || common.Seconds != nil || common.Missing)
}

// setSubmissionMembersOrdered runs a combined row in order (B6): the excuse
// changes, then the shared grade or lateness, then the comments. It stops at the
// first step that is held, fails or is uncertain, and never retries.
func (s *Service) setSubmissionMembersOrdered(ctx context.Context, group *directGroup, indices []int, in SetSubmissionInput, roster directRoster, assignment Assignment, byUser map[int64]Submission, counts map[int64]int, teacherID int64, rows map[int]DirectRow, byMember map[int64]int) map[int]DirectRow {
	const notSent = "not sent: the grade, lateness, Missing status and comment for this row"
	excuse := make(map[int]DirectRow, len(indices))
	stopped := false
	for _, member := range group.members {
		i := byMember[member.UserID]
		row := rows[i]
		if stopped {
			row.Status, row.Reason = "held", "not sent: an earlier member's excuse step did not complete"
			rows[i] = row
			continue
		}
		input := SubmissionRow{Student: in.Rows[i].Student, Excused: in.Rows[i].Excused}
		if in.Rows[i].Expected != nil && in.Rows[i].Expected.Attempt != nil {
			input.Expected = &SubmissionExpected{Attempt: in.Rows[i].Expected.Attempt}
		}
		result := DirectRow{Flags: []string{}}
		s.setSubmissionRow(ctx, &result, input, nil, assignment, member.UserID, byUser[member.UserID], teacherID, in.Preview)
		excuse[i] = result
		for _, flag := range result.Flags {
			row.Flags = appendUniqueFlag(row.Flags, flag)
		}
		row.Status, row.Reason, row.Current, row.Observed = result.Status, result.Reason, result.Current, result.Observed
		if result.Status == "held" || result.Status == "uncertain" {
			stopped = true
			row.Reason += "; " + notSent
		}
		rows[i] = row
	}
	if stopped {
		for _, i := range indices {
			row := rows[i]
			if row.Status == "changed" {
				row.Reason = "excuse change was saved; " + notSent
			}
			rows[i] = row
		}
		return rows
	}
	fresh := make(map[int64]Submission, len(byUser))
	for id, sub := range byUser {
		fresh[id] = sub
	}
	for _, member := range group.members {
		sub := fresh[member.UserID]
		if in.Preview {
			if !*in.Rows[byMember[member.UserID]].Excused {
				sub.Excused = false
			}
		} else if again, err := GetSubmission(ctx, s.Client, assignment.CourseID, assignment.ID, member.UserID); err == nil {
			sub = again
		} else {
			for _, i := range indices {
				row := rows[i]
				row.Status, row.Reason = "uncertain", "excuse changes ran but a member could not be read again, so the grade, lateness and comment were not sent: "+err.Error()
				rows[i] = row
			}
			return rows
		}
		fresh[member.UserID] = sub
	}
	rest := in
	rest.Rows = append([]SubmissionRow(nil), in.Rows...)
	for _, i := range indices {
		rest.Rows[i].Excused = nil
	}
	later := s.setSubmissionMembers(ctx, group, indices, rest, roster, assignment, fresh, counts, teacherID)
	for _, i := range indices {
		row, ex := later[i], excuse[i]
		for _, flag := range rows[i].Flags {
			row.Flags = appendUniqueFlag(row.Flags, flag)
		}
		if row.Observed == nil {
			row.Observed = map[string]any{}
		}
		for k, v := range ex.Observed {
			row.Observed[k] = v
		}
		if row.Current == nil || row.Current["kept_excused"] != true {
			row.Current = ex.Current
		}
		switch row.Status {
		case "nothing":
			row.Status = ex.Status
		case "held", "uncertain":
			if !in.Preview && ex.Status == "changed" {
				row.Reason = "excuse change was saved; not sent: the rest of this row. " + row.Reason
			}
		}
		later[i] = row
	}
	return later
}
