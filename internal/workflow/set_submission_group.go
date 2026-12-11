package workflow

import (
	"context"
	"fmt"
)

func (s *Service) setSubmissionGroup(ctx context.Context, row *DirectRow, input SubmissionRow, seconds *int64, assignment Assignment, group *directGroup, byUser map[int64]Submission, teacherID int64, preview bool) {
	row.Group = fmt.Sprintf("%d: %s", group.id, group.name)
	row.Flags = appendUniqueFlag(row.Flags, "group_write")
	if input.Excused == nil {
		s.setGroupShared(ctx, row, input, seconds, assignment, group, byUser, teacherID, preview, false)
		return
	}
	// Check the entire row against the original submissions before changing any member.
	if !preview {
		check := DirectRow{}
		s.setSubmissionGroup(ctx, &check, input, seconds, assignment, group, byUser, teacherID, true)
		if check.Status != "change" {
			*row = check
			return
		}
	} else {
		for _, member := range group.members {
			var check DirectRow
			s.setSubmissionRow(ctx, &check, input, seconds, assignment, member.UserID, byUser[member.UserID], teacherID, true)
			if check.Status == "held" {
				row.Status, row.Reason = "held", check.Reason
				return
			}
		}
	}
	excuseInput := SubmissionRow{Group: input.Group, Excused: input.Excused, Expected: attemptOnly(input.Expected)}
	s.setGroupExcuses(ctx, row, excuseInput, assignment, group, byUser, teacherID, preview)
	rest := input
	rest.Excused = nil
	rest.Expected = attemptOnly(input.Expected)
	if rest.Comment == "" && rest.Grade == "" && seconds == nil && !rest.Missing {
		return
	}
	if row.Status == "held" || row.Status == "uncertain" {
		row.Reason += "; not sent: the grade, lateness, Missing status and comment for this row"
		return
	}
	excuseStatus, excuseMembers, excuseRequested := row.Status, row.Members, row.Requested
	fresh := make(map[int64]Submission, len(byUser))
	for id, sub := range byUser {
		fresh[id] = sub
	}
	for _, member := range group.members {
		sub, ok := fresh[member.UserID]
		if !ok || sub.UserID == 0 {
			continue
		}
		if preview {
			if !*input.Excused {
				sub.Excused = false
			}
		} else if again, err := GetSubmission(ctx, s.Client, assignment.CourseID, assignment.ID, member.UserID); err == nil {
			sub = again
		} else {
			row.Status, row.Reason = "uncertain", "excuse changes ran but a member could not be read again, so the grade, lateness and comment were not sent: "+err.Error()
			return
		}
		fresh[member.UserID] = sub
	}
	row.Members, row.Requested, row.Status, row.Reason = nil, nil, "", ""
	s.setGroupShared(ctx, row, rest, seconds, assignment, group, fresh, teacherID, preview, true)
	merged := excuseMembers
	for _, member := range row.Members {
		for i := range merged {
			if merged[i].StudentRef != member.StudentRef {
				continue
			}
			if merged[i].Observed == nil {
				merged[i].Observed = map[string]any{}
			}
			for k, v := range member.Observed {
				merged[i].Observed[k] = v
			}
			if member.Reason != "" {
				merged[i].Reason = member.Reason
			}
			if member.Current != nil && member.Current["kept_excused"] == true {
				merged[i].Current = member.Current
			}
		}
	}
	row.Members = merged
	if row.Requested == nil {
		row.Requested = map[string]any{}
	}
	for k, v := range excuseRequested {
		row.Requested[k] = v
	}
	switch row.Status {
	case "nothing":
		row.Status = excuseStatus
	case "held", "uncertain":
		if !preview && excuseStatus == "changed" {
			row.Reason = "excuse changes were saved. " + row.Reason
		}
	}
}

func (s *Service) setGroupShared(ctx context.Context, row *DirectRow, input SubmissionRow, seconds *int64, assignment Assignment, group *directGroup, byUser map[int64]Submission, teacherID int64, preview, afterExcuse bool) {
	hold := func(reason string) { row.Status, row.Reason = "held", reason }
	if len(group.members) == 0 {
		hold("group has no active students")
		return
	}
	sharedGrade := input.Grade != "" || seconds != nil || input.Missing
	var representative, anyMember int64
	for _, member := range group.members {
		if sub, ok := byUser[member.UserID]; ok && sub.UserID != 0 {
			if anyMember == 0 {
				anyMember = member.UserID
			}
			if !sharedGrade || !sub.Excused {
				representative = member.UserID
				break
			}
		}
	}
	if representative == 0 {
		representative = anyMember // every member is excused: only a comment can be sent
	}
	if representative == 0 {
		hold("Canvas has no submission for this group")
		return
	}
	if err := s.checkDirectGroupAudience(ctx, assignment.CourseID, assignment.ID, representative, group); err != nil {
		hold(err.Error())
		return
	}
	merged := submissionChanges{submission: map[string]any{}, comment: map[string]any{}}
	commentsPresent, commentsAbsent := 0, 0
	missingMember := false
	var pending []Submission
	for _, member := range group.members {
		sub, ok := byUser[member.UserID]
		if !ok || sub.UserID == 0 {
			row.Members = append(row.Members, DirectMember{StudentRef: member.Ref, Alias: member.Alias, Current: map[string]any{"submission": "none"}})
			if input.Expected != nil || input.Comment != "" {
				hold("a group member has no submission to check against the requested baseline or comment")
				return
			}
			missingMember = true
			continue
		}
		keptExcused := false
		if sharedGrade && sub.Excused {
			// Canvas skips already-excused members when it spreads a shared grade (B6).
			row.Flags = appendUniqueFlag(row.Flags, "kept_excused")
			row.Flags = appendUniqueFlag(row.Flags, "excused")
			row.Members = append(row.Members, DirectMember{StudentRef: member.Ref, Alias: member.Alias, Reason: "kept_excused: stays excused; no grade or lateness written", Current: map[string]any{"excused": true, "kept_excused": true}})
			if input.Comment == "" {
				continue
			}
			row.Members = row.Members[:len(row.Members)-1]
			keptExcused = true
		}
		planInput := input
		if keptExcused {
			planInput.Grade, planInput.DaysLate, planInput.SecondsLate, planInput.Missing = "", "", nil, false
		}
		memberRow := DirectRow{Flags: []string{}}
		locked, err := s.scoringLock(assignment.CourseID, assignment.ID, member.UserID, sub.Attempt)
		if err != nil {
			hold("scoring locks could not be checked: " + err.Error())
			return
		}
		if locked {
			memberRow.Flags = append(memberRow.Flags, "locked")
		}
		var memberSeconds *int64
		if !keptExcused {
			memberSeconds = seconds
		}
		changes, reason := planSubmissionChanges(&memberRow, planInput, sub, assignment, memberSeconds, teacherID)
		if reason != "" {
			hold(reason)
			return
		}
		if keptExcused {
			memberRow.Current = map[string]any{"excused": true, "kept_excused": true}
		}
		row.Members = append(row.Members, DirectMember{StudentRef: member.Ref, Alias: member.Alias, Current: memberRow.Current})
		for _, flag := range memberRow.Flags {
			row.Flags = appendUniqueFlag(row.Flags, flag)
		}
		for key, value := range changes.submission {
			if prior, exists := merged.submission[key]; exists && prior != value {
				hold("group members need conflicting submission changes")
				return
			}
			merged.submission[key] = value
		}
		merged.preferPoints = merged.preferPoints || changes.preferPoints
		if input.Comment != "" {
			if len(changes.comment) == 0 {
				commentsPresent++
			} else {
				commentsAbsent++
				merged.comment = changes.comment
			}
		}
		if len(changes.submission) != 0 || len(changes.comment) != 0 {
			pending = append(pending, sub)
		}
		if row.Requested == nil {
			row.Requested = memberRow.Requested
		}
	}
	if commentsPresent > 0 && commentsAbsent > 0 {
		hold("the group comment is already present for only some members; check before repeating it")
		return
	}
	if len(merged.submission) == 0 && len(merged.comment) == 0 {
		if missingMember {
			hold("a group member has no submission, so the current group grade could not be confirmed")
			return
		}
		row.Status = "nothing"
		return
	}
	for _, sub := range pending {
		if reason := submissionBaselineMismatch(input.Expected, sub); reason != "" {
			hold(reason)
			return
		}
	}
	if preview {
		row.Status = "change"
		return
	}
	if len(merged.comment) != 0 {
		merged.comment["group_comment"] = true
	}
	var comment map[string]any
	if afterExcuse {
		comment = merged.takeFollowingComment()
	}
	body := submissionWriteBody(merged)
	path := fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions/%d", assignment.CourseID, assignment.ID, representative)
	var observed Submission
	if err := s.Client.Write(ctx, "PUT", path, body, &observed); err != nil {
		row.Status, row.Reason = "held", "Canvas did not save the group submission: "+err.Error()
		if failedOutcome(err).Status == "uncertain" {
			row.Status, row.Reason = "uncertain", "the write may have landed; check the gradebook before repeating it"
		}
		return
	}
	row.Status = "changed"
	if !s.sendFollowingComment(ctx, row, path, comment) {
		input.Comment = ""
	}
	for i, member := range group.members {
		fresh, err := GetSubmission(ctx, s.Client, assignment.CourseID, assignment.ID, member.UserID)
		if err != nil {
			row.Members[i].Observed = map[string]any{"readback_note": "Canvas accepted the write but this member could not be read: " + err.Error()}
			continue
		}
		row.Members[i].Observed = submissionObserved(input, seconds, fresh)
	}
}

func (s *Service) setGroupExcuses(ctx context.Context, row *DirectRow, input SubmissionRow, assignment Assignment, group *directGroup, byUser map[int64]Submission, teacherID int64, preview bool) {
	if len(group.members) == 0 {
		row.Status, row.Reason = "held", "group has no active students"
		return
	}
	anyChange, anyHeld, anyUncertain := false, false, false
	for _, member := range group.members {
		individual := input
		individual.Group, individual.Student = "", member.Ref
		result := DirectRow{Flags: []string{}}
		s.setSubmissionRow(ctx, &result, individual, nil, assignment, member.UserID, byUser[member.UserID], teacherID, preview)
		row.Members = append(row.Members, DirectMember{StudentRef: member.Ref, Alias: member.Alias, Status: result.Status, Reason: result.Reason, Current: result.Current, Observed: result.Observed})
		for _, flag := range result.Flags {
			row.Flags = appendUniqueFlag(row.Flags, flag)
		}
		switch result.Status {
		case "changed", "change":
			anyChange = true
		case "held":
			anyHeld = true
		case "uncertain":
			anyUncertain = true
		}
	}
	row.Requested = map[string]any{"excused": *input.Excused}
	switch {
	case anyUncertain:
		row.Status, row.Reason = "uncertain", "check the member outcomes before repeating"
	case anyHeld:
		row.Status, row.Reason = "held", "some members could not be updated; see member outcomes"
	case anyChange && preview:
		row.Status = "change"
	case anyChange:
		row.Status = "changed"
	default:
		row.Status = "nothing"
	}
}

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
