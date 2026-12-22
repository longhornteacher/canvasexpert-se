package workflow

import (
	"encoding/json"
	"fmt"
	"html"
	"path/filepath"
	"regexp"
	"strings"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/render"
	"canvasexpertse/internal/workspace"
)

// tierToken is a {{tier:LABEL}} link destination the Engine binds at push; the
// preview shows a stand-in so the link does not look broken.
var tierToken = regexp.MustCompile(`\{\{tier:[^}]*\}\}`)

const tierPreviewLink = "/courses/0/pages/created-when-posted"

func previewTierLinks(s string) string { return tierToken.ReplaceAllString(s, tierPreviewLink) }

func fact(l, v string) ReviewFact { return ReviewFact{Label: l, Value: v} }

func optional(p *string) string {
	if p == nil || *p == "" {
		return "not set"
	}
	return *p
}

// buildAssignmentReview previews a create document: the directions exactly as
// render.MarkdownHTML will write them, and each hub tier page.
func buildAssignmentReview(root, path string) (ReviewModel, error) {
	var doc domain.AssignmentDocument
	body, e := workspace.ReadDocument(path, &doc)
	if e != nil {
		return ReviewModel{}, e
	}
	if doc.Operation != "create" {
		return ReviewModel{}, fmt.Errorf("review of %q assignment documents is not available yet; only operation: create; edits are previewed through the credentialed review command", doc.Operation)
	}
	if doc.Created != nil && doc.Created.Complete {
		return ReviewModel{}, fmt.Errorf("this assignment was already created; nothing to review")
	}
	var recording ReviewFact
	if doc.ReadAloudReceipt != "" {
		receipt, err := assignmentReadAloudReceipt(root, doc.ReadAloudReceipt)
		if err != nil {
			return ReviewModel{}, err
		}
		file := filepath.Base(filepath.FromSlash(strings.ReplaceAll(receipt.SourcePath, "\\", "/")))
		recording = fact("Read-aloud recording", fmt.Sprintf("%s (Canvas file %d) · %s", file, receipt.File.ID, doc.ReadAloudReceipt))
		preview := "<p>" + readAloudLabel + "</p>\n<p>[MP3 player for " + html.EscapeString(file) + "]</p>"
		body = strings.Replace(body, domain.ReadAloudMarker, preview, 1)
	}
	directions, e := render.TeachingHTML(previewTierLinks(body), doc.BodyFormat)
	if e != nil {
		return ReviewModel{}, e
	}
	m := ReviewModel{Kind: "New assignment", Title: doc.Title, AllOrNothing: true,
		Notice: "Directions are shown as the Engine will write them to Canvas. Canvas's own editor styling and student view are not simulated."}
	printed := ""
	if doc.BodyFormat == "html" {
		// Source is escaped inside the existing sandboxed frame: agent-authored
		// HTML cannot introduce active content or external requests into review.
		printed = directions
		directions = "<pre>" + html.EscapeString(directions) + "</pre>"
		m.Notice = "The directions below are escaped HTML source, not a visual preview. Canvas may normalize this HTML; verify saved content and student rendering in Canvas after creation."
	}
	card := ReviewCard{Ref: "assignment", Alias: doc.Title, Operation: "create-assignment", Total: doc.Points.String() + " points",
		Facts: []ReviewFact{
			fact("Course", doc.Course), fact("Submission", strings.Join(doc.SubmissionTypes, ", ")),
			fact("Due", optional(doc.DueAt)), fact("Available from", optional(doc.UnlockAt)), fact("Until", optional(doc.LockAt)),
			fact("Published", fmt.Sprint(doc.Published)),
		},
		Frames: []ReviewFrame{{Label: "Directions (HTML field)", HTML: directions, PrintHTML: printed}}}
	if doc.ReadAloudReceipt != "" {
		card.Facts = append(card.Facts, recording)
	}
	addAudienceReview(&card, doc.Audience)
	if doc.AssignmentGroupID != nil {
		card.Facts = append(card.Facts, fact("Assignment group", optionalAssignmentGroup(doc.AssignmentGroupID)))
	}
	if doc.OmitFromFinalGrade != nil {
		card.Facts = append(card.Facts, fact("Omit from final grade", fmt.Sprint(*doc.OmitFromFinalGrade)))
	}
	if doc.PostToSIS != nil {
		card.Facts = append(card.Facts, fact("Sync to SIS", fmt.Sprint(*doc.PostToSIS)))
	}
	if doc.GroupCategoryID > 0 {
		mode := "unknown"
		if doc.GradeGroupStudentsIndividually != nil {
			mode = fmt.Sprint(*doc.GradeGroupStudentsIndividually)
		}
		card.Facts = append(card.Facts, fact("Collaborative group set", fmt.Sprint(doc.GroupCategoryID)), fact("Grade group members individually", mode))
	}
	if doc.ModuleID > 0 {
		card.Facts = append(card.Facts, fact("Module", fmt.Sprint(doc.ModuleID)))
	}
	if doc.Created != nil && doc.Created.URL != "" {
		card.Facts = append(card.Facts, fact("Canvas preview", doc.Created.URL))
	}
	if doc.Rubric != nil {
		var parts []string
		for _, c := range doc.Rubric.Criteria {
			parts = append(parts, fmt.Sprintf("%s (%s)", c.Description, c.Points.String()))
		}
		card.Facts = append(card.Facts, fact("Rubric", doc.Rubric.Title+": "+strings.Join(parts, "; ")))
		card.Facts = append(card.Facts, fact("Rubric grading", "Independent rubric assessments; grades are computed and posted separately (use_for_grading: false)."))
	}
	m.Cards = append(m.Cards, card)
	for _, t := range doc.Tiers {
		if strings.TrimSpace(t.Supports) == "" {
			continue
		}
		page, e := render.MarkdownHTML(t.Supports)
		if e != nil {
			return ReviewModel{}, e
		}
		m.Cards = append(m.Cards, ReviewCard{Ref: "tier-" + t.Label, Alias: t.PageTitle(doc.Title), Operation: "hub-tier-page",
			Facts:  []ReviewFact{fact("Visible only to Canvas tag", t.Tag), fact("Page", "created unpublished and restricted; published only if the assignment is")},
			Frames: []ReviewFrame{{Label: "Page body (HTML field)", HTML: page}}})
	}
	return m, nil
}

// buildQuizReview previews a QuizForge quiz: each item's content as the Engine
// writes it, with the answer key kept apart and marked teacher-only.
func buildQuizReview(root, path string) (ReviewModel, error) {
	q, e := ReadQuizForge(path)
	if e != nil {
		return ReviewModel{}, e
	}
	set, e := q.settings()
	if e != nil {
		return ReviewModel{}, e
	}
	var recording *ReviewFact
	if set.ReadAloudReceipt != "" {
		f, e := reviewQuizReadAloud(root, &q, set.ReadAloudReceipt)
		if e != nil {
			return ReviewModel{}, e
		}
		recording = &f
	}
	engine := "New Quiz"
	effective := set.quizSettings()
	attempts := "1 (single attempt)"
	if multi, ok := effective["multiple_attempts"].(map[string]any); ok {
		attempts = "unlimited"
		if multi["attempt_limit"] == true {
			attempts = fmt.Sprint(multi["max_attempts"])
		}
		attempts += "; score to keep: " + fmt.Sprint(multi["score_to_keep"])
	}
	limit := "none"
	if effective["has_time_limit"] == true {
		limit = fmt.Sprintf("%d minutes", effective["session_time_limit_in_seconds"].(int)/60)
	}
	results := effective["result_view_settings"].(map[string]any)
	m := ReviewModel{Kind: engine, Title: q.Title, AllOrNothing: true,
		Notice: "Item content is shown as the Engine will write it, as text and HTML. This is not a simulation of the Canvas student experience; check that in Canvas Preview or an unpublished quiz."}
	if len(q.Warnings) > 0 {
		m.Notice += " Warnings: " + strings.Join(q.Warnings, "; ")
	}
	head := ReviewCard{Ref: "quiz", Alias: q.Title, Operation: "create-quiz",
		Facts: []ReviewFact{fact("Engine", engine), fact("Published", fmt.Sprint(set.Published)),
			fact("Due", orNotSet(set.DueAt)), fact("Available from", orNotSet(set.UnlockAt)), fact("Until", orNotSet(set.LockAt)),
			fact("Attempts", attempts), fact("Time limit", limit), fact("Results shown to students", fmt.Sprint(results["display_items"])), fact("Settings", "Effective request to Canvas; not a readback of stored settings")}}
	if strings.TrimSpace(q.Instructions) != "" {
		head.Frames = []ReviewFrame{{Label: "Instructions (HTML field)", HTML: previewTierLinks(q.Instructions)}}
	}
	for _, t := range q.Tiers {
		head.Facts = append(head.Facts, fact("Hub tier "+t.Label, "page for Canvas tag "+t.Tag))
	}
	if recording != nil {
		head.Facts = append(head.Facts, *recording)
	}
	if set.Audience != nil {
		head.Facts = append(head.Facts, fact("Audience", "Selected book clubs, individual attempts"))
		addAudienceReview(&head, set.Audience)
	}
	m.Cards = append(m.Cards, head)
	var total float64
	for i, it := range q.preparedItems() {
		p := normalizeStudentText(map[string]any{"prompt": it.Prompt}).(map[string]any)["prompt"].(string)
		pts := 0.0
		if it.Points != nil {
			pts = *it.Points
		}
		total += pts
		card := ReviewCard{Ref: fmt.Sprintf("item-%d", i+1), Alias: fmt.Sprintf("%d. %s", i+1, it.title(it.Type)), Operation: "quiz-item", Total: fmt.Sprintf("%g pts", pts),
			Facts:  []ReviewFact{fact("Type", it.Type)},
			Frames: []ReviewFrame{{Label: "Question (HTML field)", HTML: p + studentSide(it)}}}
		card.Key = answerKey(it)
		if feedback := rationaleReview(it); feedback != "" {
			card.Frames = append(card.Frames, ReviewFrame{Label: "Student feedback rationales (sent with this question)", HTML: feedback})
		}
		m.Cards = append(m.Cards, card)
	}
	m.Cards[0].Total = fmt.Sprintf("%g points, %d questions", total, len(m.Cards)-1)
	return m, nil
}

func orNotSet(s string) string {
	if s == "" {
		return "not set"
	}
	return s
}

func rationaleReview(it qfItem) string {
	if it.rationale == nil {
		return ""
	}
	var feedback strings.Builder
	if it.Type == "MC" || it.Type == "MA" {
		for i, choice := range it.Choices {
			id := choice.ID
			if id == "" {
				id = string(rune('A' + i))
			}
			for _, r := range it.rationale.Choices {
				if r.ID == id && r.Rationale != "" {
					feedback.WriteString("<p><strong>Choice " + html.EscapeString(id) + "</strong></p>" + para(r.Rationale))
				}
			}
		}
		if it.rationale.Rationale != "" {
			feedback.WriteString("<p><strong>General feedback</strong></p>" + para(it.rationale.Rationale))
		}
	} else if it.rationale.Rationale != "" {
		feedback.WriteString(para(it.rationale.Rationale))
	}
	return normalizeStudentText(feedback.String()).(string)
}

func listHTML(tag string, items []string) string {
	var b strings.Builder
	b.WriteString("<" + tag + ">")
	for _, s := range items {
		b.WriteString("<li>" + s + "</li>")
	}
	return b.String() + "</" + tag + ">"
}

// studentSide is the part of an item students see besides the prompt, from the same fields the payload uses.
func studentSide(it qfItem) string {
	switch it.Type {
	case "MC", "MA":
		var c []string
		for _, ch := range it.Choices {
			c = append(c, ch.Text)
		}
		return listHTML("ul", c)
	case "TF":
		return "<p>True / False</p>"
	case "MATCHING":
		var l, r []string
		for _, p := range it.Pairs {
			l, r = append(l, p.Left), append(r, p.Right)
		}
		for _, d := range it.Distractors {
			r = append(r, d)
		}
		return "<p>Match each:</p>" + listHTML("ul", l) + "<p>with:</p>" + listHTML("ul", r)
	case "ORDERING":
		var items []string
		_ = json.Unmarshal(it.Items, &items)
		return "<p>Put in order:</p>" + listHTML("ul", items)
	case "CATEGORIZATION":
		var items []struct{ Label, Category string }
		_ = json.Unmarshal(it.Items, &items)
		var l []string
		for _, x := range items {
			l = append(l, x.Label)
		}
		return "<p>Sort into: " + html.EscapeString(strings.Join(it.Categories, ", ")) + "</p>" + listHTML("ul", l)
	case "HOTSPOT":
		return "<p><i>Image: " + html.EscapeString(filepath.Base(it.Image)) + " (students click the correct region).</i></p>"
	case "ESSAY":
		return "<p><i>Written response.</i></p>"
	case "FILEUPLOAD":
		limits := ""
		if types := it.uploadTypes(); len(types) > 0 {
			limits += " Accepted types: " + html.EscapeString(strings.Join(types, ", ")) + "."
		}
		if it.MaxFiles != nil {
			limits += fmt.Sprintf(" Most files: %d.", *it.MaxFiles)
		}
		return "<p><i>File upload." + limits + "</i></p>"
	}
	return ""
}

// answerKey is teacher-only plain text; it is never part of the student-side frame.
func answerKey(it qfItem) string {
	switch it.Type {
	case "MC", "MA":
		var c []string
		for i, ch := range it.Choices {
			if ch.Correct {
				c = append(c, fmt.Sprintf("%c. %s", 'A'+i, ch.Text))
			}
		}
		return strings.Join(c, "\n")
	case "MATCHING":
		var c []string
		for _, p := range it.Pairs {
			c = append(c, p.Left+" -> "+p.Right)
		}
		return strings.Join(c, "\n")
	case "ESSAY", "FILEUPLOAD":
		return ""
	case "HOTSPOT":
		if it.Region != nil {
			return fmt.Sprintf("%s region, %d points", it.Region.Type, len(it.Region.Coordinates))
		}
	}
	parts := []string{}
	for _, raw := range []json.RawMessage{it.Answer, it.Accept, it.Items} {
		if len(raw) > 0 {
			parts = append(parts, string(raw))
		}
	}
	if it.Evaluation.Mode != "" {
		parts = append(parts, fmt.Sprintf("%s %s %s %s", it.Evaluation.Mode, it.Evaluation.Value, it.Evaluation.Min, it.Evaluation.Max))
	}
	return strings.Join(parts, "\n")
}

func addAudienceReview(card *ReviewCard, a *domain.Audience) {
	if a == nil {
		return
	}
	card.Facts = append(card.Facts, fact("Work", "Each student submits and is graded individually"), fact("Audience policy", "Dated snapshot; later club membership changes require explicit preparation"))
	if a.State == nil {
		card.Hold = "Prepare the selected clubs before review"
		return
	}
	st := a.State
	card.Facts = append(card.Facts, fact("Selected clubs", strings.Join(st.Labels, "; ")), fact("Students", fmt.Sprintf("%d: %s", len(st.StudentRefs), strings.Join(st.StudentRefs, ", "))), fact("Observed", st.ObservedAt), fact("Preserved exceptions", strings.Join(st.Exceptions, "; ")), fact("Excluded", strings.Join(st.Exclusions, "; ")))
	if st.Refresh != nil {
		plan := st.Refresh
		card.Facts = append(card.Facts, fact("Add", strings.Join(plan.Add, ", ")), fact("Remove", strings.Join(plan.Remove, ", ")), fact("Retain", strings.Join(plan.Retain, ", ")), fact("Applied managed students", strings.Join(st.AppliedRefs, ", ")))
		for _, hold := range plan.Protected {
			label := "Protected access"
			if hold.Authorized {
				label = "Teacher-authorized removal"
			}
			card.Facts = append(card.Facts, fact(label, hold.StudentRef+": "+hold.Reason))
		}
		for _, hold := range plan.Unknown {
			card.Facts = append(card.Facts, fact("Unknown; preserve access", hold.StudentRef+": "+hold.Reason))
		}
		for _, change := range plan.Changes {
			if change.Outcome.Message != "" {
				card.Facts = append(card.Facts, fact(fmt.Sprintf("Override %d %s", change.OverrideID, change.Operation), change.Outcome.Message))
			}
		}
	}
	if !st.Complete {
		card.Hold = strings.Join(st.Reasons, "; ")
	}
	if len(st.StudentRefs) == 0 && st.Refresh == nil {
		card.Hold = "The selected clubs have no eligible members; keep this draft and prepare after members are added"
	}
}
func buildAssignmentDatesReview(path string) (ReviewModel, error) {
	var d domain.AssignmentDatesDocument
	_, err := workspace.ReadDocument(path, &d)
	if err != nil {
		return ReviewModel{}, err
	}
	if err = domain.ValidateAssignmentDates(d); err != nil {
		return ReviewModel{}, err
	}
	card := ReviewCard{Ref: "assignment-audience", Alias: fmt.Sprintf("Assignment %d", d.AssignmentID), Operation: "update-assignment-audience", Facts: []ReviewFact{fact("Course", d.Course), fact("Publication", "Preserves the existing publication setting")}}
	visibility := "Preserve existing visibility"
	if d.Audience != nil {
		visibility = "Only override recipients, including preserved exceptions"
	} else if d.OnlyVisibleToOverrides != nil {
		if *d.OnlyVisibleToOverrides {
			visibility = "Only override recipients"
		} else {
			visibility = "Everyone"
		}
	}
	card.Facts = append(card.Facts, fact("Requested visibility", visibility))
	addAudienceReview(&card, d.Audience)
	for _, row := range d.Rows {
		if row.Operation == "update" && !row.DueAt.Set && !row.UnlockAt.Set && !row.LockAt.Set {
			continue
		}
		card.Facts = append(card.Facts, fact(row.Key, fmt.Sprintf("%s override %d; group %d; section %d; students %s; due %s; available %s; until %s", row.Operation, row.OverrideID, row.GroupID, row.CourseSectionID, strings.Join(row.StudentRefs, ", "), reviewOverrideDate(row.DueAt), reviewOverrideDate(row.UnlockAt), reviewOverrideDate(row.LockAt))))
	}
	return ReviewModel{Kind: "Assignment audience and dates", Title: card.Alias, AllOrNothing: true, Action: "Apply in Canvas", Cards: []ReviewCard{card}}, nil
}
func reviewOverrideDate(d domain.OptionalDate) string {
	if !d.Set {
		return "preserve"
	}
	if d.Null {
		return "clear"
	}
	return d.Value
}

// buildPageReview shows a course Page's content, audience and availability
// dates. Group Pages and Hub tier Pages keep their existing review paths.
func buildPageReview(path string) (ReviewModel, error) {
	var d domain.PageDocument
	body, err := workspace.ReadDocument(path, &d)
	if err != nil {
		return ReviewModel{}, err
	}
	if err = d.ValidateBody(body); err != nil {
		return ReviewModel{}, err
	}
	html, err := render.TeachingHTML(body, d.BodyFormat)
	if err != nil {
		return ReviewModel{}, err
	}
	scope := "Course Page"
	if d.GroupID > 0 {
		scope = fmt.Sprintf("Group Page for group %d", d.GroupID)
	}
	card := ReviewCard{Ref: "page", Alias: d.Title, Operation: d.Operation, Facts: []ReviewFact{fact("Course", d.Course), fact("Scope", scope), fact("Published", fmt.Sprint(d.Published))}}
	if d.ModuleID > 0 {
		card.Facts = append(card.Facts, fact("Module", fmt.Sprintf("%d at position %d", d.ModuleID, d.ModulePosition)))
	}
	if d.Audience != nil {
		card.Facts = append(card.Facts, fact("Audience", "Selected book clubs, individual access"))
		addAudienceReview(&card, d.Audience)
	}
	if d.ObservedDates != nil {
		card.Facts = append(card.Facts, fact("Availability", fmt.Sprintf("unlock %s; lock %s", reviewObservedDate(d.ObservedDates.UnlockAt), reviewObservedDate(d.ObservedDates.LockAt))))
		if d.UnlockAt != nil || d.LockAt != nil {
			card.Facts = append(card.Facts, fact("Requested availability", pageDatesSummary(&d)))
		}
		for _, row := range d.ObservedDates.Overrides {
			card.Facts = append(card.Facts, fact(fmt.Sprintf("Preserved override %d", row.ID), fmt.Sprintf("group %d; section %d; students %s; unlock %s; lock %s", row.GroupID, row.CourseSectionID, strings.Join(row.StudentRefs, ", "), reviewObservedDate(row.UnlockAt), reviewObservedDate(row.LockAt))))
		}
	}
	card.Frames = []ReviewFrame{{Label: "Page body", HTML: html}}
	return ReviewModel{Kind: "Course Page", Title: d.Title, AllOrNothing: true, Action: "Continue to Canvas", Cards: []ReviewCard{card}}, nil
}

func reviewObservedDate(d *string) string {
	if d == nil || *d == "" {
		return "none"
	}
	return *d
}

func optionalAssignmentGroup(id *int64) string {
	if id == nil {
		return "Canvas default / not observed"
	}
	return fmt.Sprint(*id)
}
