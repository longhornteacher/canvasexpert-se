package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

func canvasRubricComments(enabled bool) string {
	if enabled {
		return "1"
	}
	return "0"
}

func (s *Service) pushRubricComments(ctx context.Context, path string, d *domain.AssignmentDocument, body string, report PushReport) (PushReport, error) {
	a, err := GetAssignment(ctx, s.Client, d.CourseID, d.AssignmentID)
	if err != nil {
		return report, err
	}
	report.URL = a.HTMLURL
	live, err := Snapshot(a, s.Client.Origin())
	if err != nil {
		return report, err
	}
	if live.AssignmentID != d.AssignmentID || live.CourseID != d.CourseID || live.Published || live.NewQuiz ||
		(!sameRubric(live.Rubric, d.Observed.Rubric) && !sameRubric(live.Rubric, d.Rubric)) {
		report.Status, report.Message = "held", "live assignment or rubric changed; pull it again before editing"
		return report, nil
	}
	record := func(status, message string) (PushReport, error) {
		d.UpdateOutcome = domain.ActionOutcome{Status: status, Message: message}
		report.Status, report.Message = status, message
		return report, workspace.WriteDocument(path, d, body)
	}
	if sameRubric(live.Rubric, d.Rubric) {
		return record("succeeded", "live rubric already has the requested comment setting")
	}

	endpoint := fmt.Sprintf("%s/%d", courseRubricsPath(d.CourseID), live.Rubric.ID)
	var definition struct {
		ID           int64                        `json:"id"`
		ContextID    int64                        `json:"context_id"`
		ContextType  string                       `json:"context_type"`
		Title        string                       `json:"title"`
		ReadOnly     *bool                        `json:"read_only"`
		FreeForm     *bool                        `json:"free_form_criterion_comments"`
		Data         []map[string]json.RawMessage `json:"data"`
		HideTotal    *bool                        `json:"hide_score_total"`
		Associations []RubricAssociation          `json:"associations"`
	}
	if err = s.Client.Get(ctx, endpoint+"?include[]=assignment_associations", &definition); err != nil {
		return report, err
	}
	if definition.ID != live.Rubric.ID || definition.ContextType != "Course" || definition.ContextID != d.CourseID ||
		definition.ReadOnly == nil || *definition.ReadOnly ||
		len(definition.Associations) != 1 || definition.Associations[0].ID != live.Rubric.AssociationID ||
		definition.Associations[0].AssociationType != "Assignment" || definition.Associations[0].AssociationID != d.AssignmentID ||
		live.Rubric.AssociationID <= 0 {
		report.Status, report.Message = "held", "comment setting edits require a course-owned rubric used only by this assignment"
		return report, nil
	}
	if definition.Title != live.Rubric.Title || definition.FreeForm == nil || *definition.FreeForm != live.Rubric.FreeFormCriterionComments ||
		len(definition.Data) != len(live.Rubric.Criteria) {
		report.Status, report.Message = "held", "Canvas rubric details differ from the attached rubric; pull it again before editing"
		return report, nil
	}

	// Canvas rebuilds criteria on this endpoint. Send the live definition with
	// its existing IDs and indexed rating objects, leaving the association out.
	criteria := make(map[string]any, len(definition.Data))
	definitionAssignment := a
	definitionAssignment.Rubric = make([]Criterion, len(definition.Data))
	for i, criterion := range definition.Data {
		raw, err := json.Marshal(criterion)
		if err != nil {
			return report, err
		}
		if err = json.Unmarshal(raw, &definitionAssignment.Rubric[i]); err != nil {
			return report, err
		}
		var ratings []json.RawMessage
		if err = json.Unmarshal(criterion["ratings"], &ratings); err != nil || len(ratings) == 0 {
			return report, fmt.Errorf("Canvas did not return ratings for rubric criterion %s", definitionAssignment.Rubric[i].ID)
		}
		indexed := make(map[string]json.RawMessage, len(ratings))
		for j, rating := range ratings {
			indexed[strconv.Itoa(j)] = rating
		}
		criterion["ratings"], err = json.Marshal(indexed)
		if err != nil {
			return report, err
		}
		criteria[strconv.Itoa(i)] = criterion
	}
	definitionSnapshot, err := Snapshot(definitionAssignment, s.Client.Origin())
	if err != nil || !sameRubric(definitionSnapshot.Rubric, live.Rubric) {
		report.Status, report.Message = "held", "Canvas criteria differ from the attached rubric; pull it again before editing"
		return report, nil
	}
	payload := map[string]any{
		"rubric": map[string]any{
			"title": definition.Title, "criteria": criteria,
			"free_form_criterion_comments": canvasRubricComments(d.Rubric.FreeFormCriterionComments),
			"hide_score_total":             definition.HideTotal,
			"hide_points":                  a.RubricSettings.HidePoints,
		},
		"skip_updating_points_possible": "true",
	}
	d.UpdateOutcome = domain.ActionOutcome{Status: "pending"}
	if err = workspace.WriteDocument(path, d, body); err != nil {
		return report, err
	}
	var result struct {
		Rubric struct {
			ID int64 `json:"id"`
		} `json:"rubric"`
	}
	if err = s.Client.Write(ctx, "PUT", endpoint, payload, &result); err != nil {
		out := failedOutcome(err)
		return record(out.Status, out.Message)
	}
	if result.Rubric.ID != live.Rubric.ID {
		return record("uncertain", "Canvas did not confirm the original rubric ID")
	}
	updated, err := GetAssignment(ctx, s.Client, d.CourseID, d.AssignmentID)
	if err != nil {
		return record("uncertain", fmt.Sprintf("could not verify the attached rubric: %v", err))
	}
	confirmed, err := Snapshot(updated, s.Client.Origin())
	if err != nil || confirmed.AssignmentID != live.AssignmentID || confirmed.CourseID != live.CourseID ||
		confirmed.Points.Cmp(live.Points) != 0 || !sameRubric(confirmed.Rubric, d.Rubric) {
		return record("uncertain", "Canvas did not confirm the requested setting on the unchanged attached rubric")
	}
	return record("succeeded", "Canvas confirmed the updated rubric comment setting")
}
