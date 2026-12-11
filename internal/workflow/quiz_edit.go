package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workspace"
)

type quizContent struct {
	ID         json.Number `json:"id"`
	Points     json.Number `json:"points_possible"`
	Fields     map[string]any
	accessCode string // for this comparison only, never part of a snapshot
}

func (q *quizContent) UnmarshalJSON(data []byte) error {
	var identity struct {
		ID     json.Number `json:"id"`
		Points json.Number `json:"points_possible"`
	}
	if err := json.Unmarshal(data, &identity); err != nil {
		return err
	}
	q.ID, q.Points = identity.ID, identity.Points
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	q.Fields = quizContentFields(fields, "title", "instructions", "quiz_settings")
	if settings, ok := q.Fields["quiz_settings"].(map[string]any); ok {
		q.accessCode, _ = settings["student_access_code"].(string)
		delete(settings, "student_access_code")
		settings["access_code_set"] = q.accessCode != ""
	}
	return nil
}

type quizContentItem struct {
	ID            json.Number `json:"id"`
	Points        json.Number `json:"points_possible"`
	Position      int         `json:"position"`
	EntryType     string      `json:"entry_type"`
	EntryEditable *bool       `json:"entry_editable"`
	Status        string      `json:"status"`
	Entry         struct {
		ID     json.Number `json:"id"`
		Slug   string      `json:"interaction_type_slug"`
		Fields map[string]any
	} `json:"-"`
}

func (it *quizContentItem) UnmarshalJSON(data []byte) error {
	type plain quizContentItem
	var raw struct {
		*plain
		Entry json.RawMessage `json:"entry"`
	}
	raw.plain = (*plain)(it)
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw.Entry) == 0 {
		raw.Entry = json.RawMessage("null")
	}
	var entry struct {
		ID   json.Number `json:"id"`
		Slug string      `json:"interaction_type_slug"`
	}
	if err := json.Unmarshal(raw.Entry, &entry); err != nil {
		return err
	}
	it.Entry.ID, it.Entry.Slug = entry.ID, entry.Slug
	var fields map[string]any
	if err := json.Unmarshal(raw.Entry, &fields); err != nil {
		return err
	}
	it.Entry.Fields = quizContentFields(fields, "title", "item_body", "feedback", "answer_feedback", "body", "instructions")
	if it.Points != "" {
		it.Entry.Fields["points_possible"] = it.Points.String()
	}
	return nil
}

func quizContentFields(fields map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, key := range keys {
		if v, ok := fields[key]; ok {
			out[key] = v
		}
	}
	return out
}

func (it quizContentItem) editReason() string {
	if it.EntryType != "Item" {
		return "Edit this stimulus or bank content in Canvas."
	}
	if it.EntryEditable != nil && !*it.EntryEditable || it.Status == "immutable" {
		return "Canvas marks this item read-only; edit it in Canvas."
	}
	if it.Entry.ID == "" || it.Entry.Slug == "" {
		return "Canvas did not supply complete question identity."
	}
	return ""
}

func quizContentBase(courseID, assignmentID int64) string {
	return fmt.Sprintf("/api/quiz/v1/courses/%d/quizzes/%d", courseID, assignmentID)
}

func (s *Service) checkQuizContentAssignment(ctx context.Context, courseID, assignmentID int64) error {
	a, err := GetAssignment(ctx, s.Client, courseID, assignmentID)
	if err != nil {
		return err
	}
	if a.ID != assignmentID || a.CourseID != courseID || !a.NewQuiz {
		return fmt.Errorf("assignment identity does not confirm this course's exact New Quiz")
	}
	return nil
}

// PullQuiz never replaces an existing draft, including an unsent edit.
func (s *Service) PullQuiz(ctx context.Context, nickname string, assignmentID int64) (string, error) {
	if assignmentID <= 0 {
		return "", fmt.Errorf("assignment ID must be positive")
	}
	course, err := s.Course(nickname)
	if err != nil {
		return "", err
	}
	if err = s.checkQuizContentAssignment(ctx, course.ID, assignmentID); err != nil {
		return "", err
	}
	base := quizContentBase(course.ID, assignmentID)
	var quiz quizContent
	if err = s.Client.Get(ctx, base, &quiz); err != nil {
		return "", err
	}
	if quiz.ID.String() != fmt.Sprint(assignmentID) {
		return "", fmt.Errorf("Canvas returned a different quiz")
	}
	var items []quizContentItem
	if err = s.Client.List(ctx, base+"/items?per_page=100", &items); err != nil {
		return "", err
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Position < items[j].Position })
	d := domain.NewQuizEditDocument{Schema: 1, Kind: "new-quiz-edit", Course: course.Nickname, Instance: s.Client.Origin(), CourseID: course.ID, AssignmentID: assignmentID, Changes: map[string]any{}, Items: []domain.NewQuizEditItem{}}
	d.Observed = domain.NewQuizEditSnapshot{Instance: d.Instance, CourseID: d.CourseID, AssignmentID: assignmentID, Fields: quiz.Fields}
	for _, it := range items {
		reason := it.editReason()
		d.Items = append(d.Items, domain.NewQuizEditItem{ItemID: it.ID.String(), EntryID: it.Entry.ID.String(), Position: it.Position, EntryType: it.EntryType, InteractionTypeSlug: it.Entry.Slug, Editable: reason == "", Reason: reason, Changes: map[string]any{}, Observed: domain.NewQuizItemEditSnapshot{ItemID: it.ID.String(), EntryID: it.Entry.ID.String(), EntryType: it.EntryType, InteractionTypeSlug: it.Entry.Slug, Fields: it.Entry.Fields}})
	}
	path, err := workspace.ConstrainPath(s.Root, filepath.Join("courses", course.Nickname, "drafts", fmt.Sprintf("quiz-%d-%s.md", assignmentID, time.Now().UTC().Format("20060102T150405.000000000"))))
	if err != nil {
		return "", err
	}
	return path, workspace.WriteDocument(path, &d, "")
}

type QuizEditAction struct {
	ItemID   string
	Position int
	Outcome  domain.ActionOutcome
}

type QuizEditReport struct {
	Path, Status, Message  string
	Instance               string
	CourseID, AssignmentID int64
	Actions                []QuizEditAction
}

// quizTextPatch compares only requested fields. Null and absent baselines stay
// distinct. Feedback is overlaid on the current object to preserve siblings.
func quizTextPatch(observed, live, changes map[string]any) (map[string]any, string) {
	patch := map[string]any{}
	for key, want := range changes {
		if key == "feedback" || key == "answer_feedback" {
			requested := want.(map[string]any)
			old, _ := observed[key].(map[string]any)
			now, ok := live[key].(map[string]any)
			if live[key] != nil && !ok {
				return nil, "Current feedback cannot be preserved; pull the quiz again."
			}
			if key == "answer_feedback" {
				for id := range requested {
					if _, known := now[id]; !known {
						return nil, fmt.Sprintf("answer_feedback: choice %s has no feedback in Canvas; edit only pulled choice IDs.", id)
					}
				}
			}
			sub, held := quizTextPatch(old, now, requested)
			if held != "" {
				return nil, key + ": " + held
			}
			if len(sub) > 0 {
				merged := map[string]any{}
				for k, v := range now {
					merged[k] = v
				}
				for k, v := range sub {
					merged[k] = v
				}
				patch[key] = merged
			}
			continue
		}
		now, present := live[key]
		if present && reflect.DeepEqual(now, want) {
			continue
		}
		old, wasPresent := observed[key]
		if present != wasPresent || !reflect.DeepEqual(now, old) {
			return nil, fmt.Sprintf("%s changed in Canvas; pull again and reapply this edit. The unsent draft is preserved.", key)
		}
		patch[key] = want
	}
	return patch, ""
}

func matchesItemPoints(raw any, want domain.Decimal) bool {
	value, err := domain.ParseDecimal(fmt.Sprint(raw))
	return err == nil && value.Cmp(want) == 0
}

// Item points live alongside entry on Canvas. Keep their numeric freshness
// check separate from the exact string comparisons used for question content.
func quizEditPatch(observed, live, changes map[string]any) (map[string]any, string) {
	raw, changesPoints := changes["points_possible"]
	if !changesPoints {
		return quizTextPatch(observed, live, changes)
	}
	text := map[string]any{}
	for k, v := range changes {
		if k != "points_possible" {
			text[k] = v
		}
	}
	patch, held := quizTextPatch(observed, live, text)
	if held != "" {
		return nil, held
	}
	points, err := domain.ParseDecimal(fmt.Sprint(raw))
	if err != nil || points.Sign() < 0 {
		return nil, "Invalid item points."
	}
	if matchesItemPoints(live["points_possible"], points) {
		return patch, ""
	}
	old, err := domain.ParseDecimal(fmt.Sprint(observed["points_possible"]))
	if err != nil || !matchesItemPoints(live["points_possible"], old) {
		return nil, "Item points changed or were unavailable. Pull again and reapply this edit."
	}
	patch["points_possible"] = points
	return patch, ""
}

// Read the final totals once, after all item PATCHes, so intermediate totals
// from a multi-item edit aren't reported as a difference in grade scales.
func (s *Service) quizPointSummary(ctx context.Context, base string, courseID, assignmentID int64) string {
	var quiz quizContent
	qErr := s.Client.Get(ctx, base, &quiz)
	a, aErr := GetAssignment(ctx, s.Client, courseID, assignmentID)
	qp, qParse := domain.ParseDecimal(quiz.Points.String())
	ap, aParse := domain.ParseDecimal(a.Points.String())
	message := "Could not confirm both point totals. Check the quiz and assignment in Canvas."
	if qErr == nil && aErr == nil && qParse == nil && aParse == nil && quiz.ID.String() == fmt.Sprint(assignmentID) && a.ID == assignmentID && a.CourseID == courseID {
		message = fmt.Sprintf("Quiz total %s, assignment points %s.", qp, ap)
		if qp.Cmp(ap) != 0 {
			message += " The quiz total differs from the assignment's points."
		}
	}
	var subs []Submission
	if err := s.Client.List(ctx, fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions?per_page=100", courseID, assignmentID), &subs); err != nil {
		return message + " Could not check for earlier attempts. Check SpeedGrader."
	}
	for _, sub := range subs {
		if sub.SubmittedAt != nil || sub.State == "graded" || sub.State == "pending_review" {
			return message + " Be aware that students who already took the quiz keep their old scores until Canvas regrades; check SpeedGrader."
		}
	}
	return message
}

func (s *Service) PushQuizEdit(ctx context.Context, path string) (r QuizEditReport, err error) {
	r.Path, r.Status = path, "failed"
	var d domain.NewQuizEditDocument
	body, err := workspace.ReadDocument(path, &d)
	if err != nil {
		return r, err
	}
	course, err := s.Course(d.Course)
	if err != nil {
		return r, err
	}
	if d.Instance != s.Client.Origin() || d.CourseID != course.ID {
		return r, fmt.Errorf("New Quiz edit identity differs from configured Canvas/course")
	}
	r.Instance, r.CourseID, r.AssignmentID = d.Instance, d.CourseID, d.AssignmentID
	if err = s.checkQuizContentAssignment(ctx, course.ID, d.AssignmentID); err != nil {
		return r, err
	}
	r.Status = "completed"
	base := quizContentBase(course.ID, d.AssignmentID)
	pointsWritten := false
	apply := func(endpoint, wrapper string, observed, live, changes map[string]any) domain.ActionOutcome {
		patch, held := quizEditPatch(observed, live, changes)
		if held != "" {
			return domain.ActionOutcome{Status: "held", Message: held}
		}
		if len(patch) == 0 {
			return domain.ActionOutcome{Status: "preserved", Message: "Requested values are already present; no PATCH."}
		}
		payload := map[string]any{wrapper: patch}
		points, changingPoints := patch["points_possible"].(domain.Decimal)
		if wrapper == "item" {
			item := map[string]any{}
			if changingPoints {
				item["points_possible"] = points
				delete(patch, "points_possible")
			}
			if len(patch) != 0 {
				item["entry"] = patch
			}
			payload["item"] = item
		}
		if e := s.Client.WriteAccepted(ctx, "PATCH", endpoint, payload, nil); e != nil {
			return failedOutcome(e)
		}
		if changingPoints {
			pointsWritten = true
			var after quizContentItem
			if err := s.Client.Get(ctx, endpoint, &after); err != nil || endpoint != base+"/items/"+after.ID.String() || !matchesItemPoints(after.Points, points) {
				return domain.ActionOutcome{Status: "uncertain", Message: "Canvas accepted the edit but did not confirm the requested item points. Check the quiz before repeating it."}
			}
			return domain.ActionOutcome{Status: "succeeded", Message: "Canvas confirmed item points of " + points.String() + "."}
		}
		return domain.ActionOutcome{Status: "succeeded", Message: "Canvas accepted the content edit."}
	}
	record := func(id string, position int, outcome domain.ActionOutcome) {
		r.Actions = append(r.Actions, QuizEditAction{ItemID: id, Position: position, Outcome: outcome})
		if outcome.Status != "succeeded" && outcome.Status != "preserved" {
			r.Status = "partial"
		}
	}
	if len(d.Changes) > 0 {
		var live quizContent
		if e := s.Client.Get(ctx, base, &live); e != nil {
			d.Outcome = domain.ActionOutcome{Status: "failed", Message: "Could not read current quiz; retry the draft."}
		} else if live.ID.String() != fmt.Sprint(d.AssignmentID) {
			d.Outcome = domain.ActionOutcome{Status: "held", Message: "Canvas returned a different quiz."}
		} else if settings, ok := d.Changes["settings"].(map[string]any); ok {
			d.Outcome = s.applyQuizSettings(ctx, base, d, live, settings)
		} else {
			d.Outcome = apply(base, "quiz", d.Observed.Fields, live.Fields, d.Changes)
		}
		record("", 0, d.Outcome)
	}
	for i := range d.Items {
		it := &d.Items[i]
		if len(it.Changes) == 0 {
			continue
		}
		var live quizContentItem
		endpoint := base + "/items/" + it.ItemID
		_, points := it.Changes["points_possible"]
		pointsOnly := points && len(it.Changes) == 1
		if !it.Editable && !pointsOnly {
			it.Outcome = domain.ActionOutcome{Status: "held", Message: "Pulled item is read-only; edit this item in Canvas."}
		} else if e := s.Client.Get(ctx, endpoint, &live); e != nil {
			it.Outcome = domain.ActionOutcome{Status: "failed", Message: "Could not read current item; retry the draft."}
		} else if live.ID.String() != it.ItemID || live.Entry.ID.String() != it.EntryID || live.EntryType != it.EntryType || live.Entry.Slug != it.InteractionTypeSlug || !pointsOnly && live.editReason() != "" {
			it.Outcome = domain.ActionOutcome{Status: "held", Message: "Item identity, type or editability changed; pull again. The unsent draft is preserved."}
		} else {
			it.Outcome = apply(endpoint, "item", it.Observed.Fields, live.Entry.Fields, it.Changes)
		}
		record(it.ItemID, it.Position, it.Outcome)
	}
	if pointsWritten {
		r.Message = s.quizPointSummary(ctx, base, d.CourseID, d.AssignmentID)
	}
	if len(r.Actions) == 0 {
		r.Message = "No content changes requested."
		return r, nil
	}
	if e := workspace.WriteDocument(path, &d, body); e != nil {
		r.Message = "Canvas outcomes above stand, but could not be saved locally; preserve this draft and rerun to compare current values."
		return r, fmt.Errorf("%s: %w", strings.TrimSpace(r.Message), e)
	}
	return r, nil
}

// applyQuizSettings sends the quiz's text changes and settings changes in one
// PATCH, then reads the quiz back to confirm the settings, since a settings
// change decides how students take the quiz.
func (s *Service) applyQuizSettings(ctx context.Context, base string, d domain.NewQuizEditDocument, live quizContent, settings map[string]any) domain.ActionOutcome {
	text := map[string]any{}
	for k, v := range d.Changes {
		if k != "settings" {
			text[k] = v
		}
	}
	patch, held := quizTextPatch(d.Observed.Fields, live.Fields, text)
	if held != "" {
		return domain.ActionOutcome{Status: "held", Message: held}
	}
	sp, held := quizSettingsPatch(d.Observed.Fields["quiz_settings"], live.Fields["quiz_settings"], settings)
	if held != "" {
		return domain.ActionOutcome{Status: "held", Message: held}
	}
	code, requested := settings["access_code"].(string)
	sendCode := requested && (live.accessCode != code || maskedAccessCode(live.accessCode))
	if sendCode {
		old, _ := d.Observed.Fields["quiz_settings"].(map[string]any)
		if old["access_code_set"] != (live.accessCode != "") {
			return domain.ActionOutcome{Status: "held", Message: "Access code presence changed in Canvas since the pull. Pull again and reapply this edit."}
		}
		sp["student_access_code"] = code
	}
	if len(sp) > 0 {
		patch["quiz_settings"] = sp
	}
	if len(patch) == 0 {
		return domain.ActionOutcome{Status: "preserved", Message: "Requested values and settings are already present; no PATCH."}
	}
	if e := s.Client.WriteAccepted(ctx, "PATCH", base, map[string]any{"quiz": patch}, nil); e != nil {
		out := failedOutcome(e)
		if sendCode {
			out.Message = "Canvas did not confirm the quiz edit with access code (set). Check the quiz settings before repeating it."
		}
		return out
	}
	var after quizContent
	if e := s.Client.Get(ctx, base, &after); e != nil || after.ID != live.ID {
		return domain.ActionOutcome{Status: "uncertain", Message: "Canvas accepted the edit but the settings could not be read back; check them in Canvas before repeating it."}
	}
	if missing := quizSettingsLanded(after.Fields["quiz_settings"], settings); len(missing) > 0 {
		return domain.ActionOutcome{Status: "uncertain", Message: "Canvas accepted the edit but does not show " + strings.Join(missing, ", ") + "; check the quiz settings in Canvas."}
	}
	if sendCode {
		if after.accessCode == "" && code != "" || maskedAccessCode(after.accessCode) {
			return domain.ActionOutcome{Status: "succeeded", Message: "access code sent; Canvas does not show it back"}
		}
		if after.accessCode != code {
			return domain.ActionOutcome{Status: "uncertain", Message: "Canvas did not confirm the access code (set). Check the quiz settings."}
		}
		return domain.ActionOutcome{Status: "succeeded", Message: "Canvas confirmed the quiz settings, including the access code (set)."}
	}
	return domain.ActionOutcome{Status: "succeeded", Message: "Canvas confirmed the quiz settings."}
}
