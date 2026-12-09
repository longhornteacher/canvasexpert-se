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

// pushRubricEdit changes the definition of the rubric already attached to a
// pulled assignment or New Quiz in place: criteria and their ratings added,
// removed or reworded, maxima, title and the comment setting. It edits only a
// course-owned rubric used by this one assignment with no rubric assessments
// yet, since a shared or assessed rubric would change other work's meaning;
// those hold with the alternative. Existing criteria keep their Canvas IDs and
// every field the Engine does not model (such as an outcome link).
func (s *Service) pushRubricEdit(ctx context.Context, path string, d *domain.AssignmentDocument, body string, report PushReport) (PushReport, error) {
	a, err := GetAssignment(ctx, s.Client, d.CourseID, d.AssignmentID)
	if err != nil {
		return report, err
	}
	report.URL = a.HTMLURL
	live, err := Snapshot(a, s.Client.Origin())
	if err != nil {
		return report, err
	}
	record := func(status, message string) (PushReport, error) {
		d.UpdateOutcome = domain.ActionOutcome{Status: status, Message: message}
		report.Status, report.Message = status, message
		return report, workspace.WriteDocument(path, d, body)
	}
	observed := d.Observed.Rubric
	applied := live.Rubric != nil && live.Rubric.ID == observed.ID && live.Rubric.AssociationID == observed.AssociationID && sameRubricDefinition(*live.Rubric, *d.Rubric)
	if live.AssignmentID != d.AssignmentID || live.CourseID != d.CourseID || live.Points.Cmp(d.Observed.Points) != 0 ||
		(!sameRubric(live.Rubric, observed) && !applied) {
		report.Status, report.Message = "held", "live assignment or rubric changed since the pull; pull it again before editing the rubric"
		return report, nil
	}
	if applied {
		return record("succeeded", "the attached rubric already has the requested definition")
	}
	// The live rubric still matches the pull exactly, so an earlier attempt
	// changed nothing; the whole-definition PUT is safe to send again.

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
		report.Status, report.Message = "held", "this rubric is shared with other work or not owned by this course, so editing it would change those too; attach a new rubric to a copy, or edit it in Canvas"
		return report, nil
	}
	var assessed struct {
		Assessments *[]json.RawMessage `json:"assessments"`
	}
	if err = s.Client.Get(ctx, endpoint+"?include[]=assessments&style=comments_only", &assessed); err != nil {
		return report, err
	}
	if assessed.Assessments == nil {
		report.Status, report.Message = "held", "Canvas did not say whether this rubric has been used to score students; check it in Canvas before editing"
		return report, nil
	}
	if len(*assessed.Assessments) > 0 {
		report.Status, report.Message = "held", fmt.Sprintf("this rubric already holds %d rubric assessment(s); editing it would change what those scores mean, so change it in Canvas if the teacher accepts that", len(*assessed.Assessments))
		return report, nil
	}
	if definition.Title != live.Rubric.Title || definition.FreeForm == nil || *definition.FreeForm != live.Rubric.FreeFormCriterionComments ||
		len(definition.Data) != len(live.Rubric.Criteria) {
		report.Status, report.Message = "held", "Canvas rubric details differ from the attached rubric; pull it again before editing"
		return report, nil
	}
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
	}
	definitionSnapshot, err := Snapshot(definitionAssignment, s.Client.Origin())
	if err != nil || !sameRubric(definitionSnapshot.Rubric, live.Rubric) {
		report.Status, report.Message = "held", "Canvas criteria differ from the attached rubric; pull it again before editing"
		return report, nil
	}
	criteria, err := rubricEditCriteria(*d.Rubric, definition.Data)
	if err != nil {
		return report, err
	}
	// Canvas rebuilds criteria on this endpoint, so every criterion is sent;
	// the association is left out so it stays as it is.
	payload := map[string]any{
		"rubric": map[string]any{
			"title": d.Rubric.Title, "criteria": criteria,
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
		return record("uncertain", "Canvas did not confirm the original rubric ID; check which rubric the assignment now shows")
	}
	updated, err := GetAssignment(ctx, s.Client, d.CourseID, d.AssignmentID)
	if err != nil {
		return record("uncertain", fmt.Sprintf("could not verify the attached rubric: %v", err))
	}
	confirmed, err := Snapshot(updated, s.Client.Origin())
	if err != nil || confirmed.AssignmentID != live.AssignmentID || confirmed.CourseID != live.CourseID ||
		confirmed.Points.Cmp(live.Points) != 0 || confirmed.Rubric == nil || confirmed.Rubric.ID != live.Rubric.ID ||
		confirmed.Rubric.AssociationID != live.Rubric.AssociationID || !sameRubricDefinition(*confirmed.Rubric, *d.Rubric) {
		return record("uncertain", "Canvas did not confirm the requested definition on the same attached rubric")
	}
	return record("succeeded", "Canvas confirmed the edited rubric on the same attachment")
}

// rubricEditCriteria builds the indexed criteria Canvas's rubric update
// expects. A criterion or rating whose ID Canvas already has starts from its
// live object, so fields the Engine does not model survive; new ones carry no
// ID and Canvas assigns one.
func rubricEditCriteria(desired domain.Rubric, live []map[string]json.RawMessage) (map[string]any, error) {
	type rawRating = map[string]json.RawMessage
	liveCriteria := map[string]map[string]json.RawMessage{}
	liveRatings := map[string]map[string]rawRating{}
	for _, c := range live {
		var id string
		if json.Unmarshal(c["id"], &id) != nil || id == "" {
			continue
		}
		liveCriteria[id] = c
		var ratings []rawRating
		if json.Unmarshal(c["ratings"], &ratings) != nil {
			continue
		}
		liveRatings[id] = map[string]rawRating{}
		for _, r := range ratings {
			var rid string
			if json.Unmarshal(r["id"], &rid) == nil && rid != "" {
				liveRatings[id][rid] = r
			}
		}
	}
	criteria := make(map[string]any, len(desired.Criteria))
	for i, c := range desired.Criteria {
		row := map[string]any{}
		existing, known := liveCriteria[c.ID]
		for k, v := range existing {
			if k != "ratings" {
				row[k] = v
			}
		}
		if !known {
			delete(row, "id")
		}
		row["description"], row["long_description"], row["points"], row["criterion_use_range"] = c.Description, c.LongDescription, c.Points, c.UseRange
		ratings := map[string]any{}
		for j, r := range authoredRatings(c) {
			out := map[string]any{}
			if known {
				if old, ok := liveRatings[c.ID][r.ID]; ok && r.ID != "" {
					for k, v := range old {
						out[k] = v
					}
				}
			}
			out["description"], out["long_description"], out["points"] = r.Description, r.LongDescription, r.Points
			ratings[strconv.Itoa(j)] = out
		}
		row["ratings"] = ratings
		criteria[strconv.Itoa(i)] = row
	}
	return criteria, nil
}
