package workflow

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/render"
	"canvasexpertse/internal/workspace"
)

type PushReport struct {
	Path, URL, Status, Message string
	AssignmentID               int64
	Requests                   int64
	Elapsed                    time.Duration
	Resources                  *domain.CreatedResources
	UpdateOutcome              domain.ActionOutcome
	TierPages                  []domain.TierPage // differentiated hub pages, when the document has tiers
}

// deliverHub creates or verifies the tier pages, records them in the document's
// created block, and returns the body with {{tier:LABEL}} tokens bound to the
// verified page paths. A non-empty held message means the push must stop.
func (s *Service) deliverHub(ctx context.Context, path string, doc *domain.AssignmentDocument, body string, courseID int64) (string, string, error) {
	var tiers []HubTier
	for _, t := range doc.Tiers {
		if strings.TrimSpace(t.Supports) == "" {
			continue
		}
		page, err := render.MarkdownHTML(t.Supports)
		if err != nil {
			return "", "", err
		}
		tiers = append(tiers, HubTier{Label: t.Label, Tag: t.Tag, Title: t.PageTitle(doc.Title), BodyHTML: page})
	}
	if len(tiers) == 0 {
		return body, "", nil
	}
	fresh := doc.Created == nil
	if fresh {
		doc.Created = &domain.CreatedResources{}
	}
	c := doc.Created
	// Pages are only delivered before the assignment exists; afterwards the
	// recorded pages are the exact ones the assignment body links to.
	if c.AssignmentID == 0 && c.Assignment.Status != "uncertain" && c.Assignment.Status != "pending" {
		pages, err := s.DeliverTierPages(ctx, courseID, tiers, doc.Published, c.TierPages, func(p []TierPage) error {
			c.TierPages = p
			return workspace.WriteDocument(path, doc, body)
		})
		known := false
		for _, p := range pages {
			known = known || p.PageID > 0
		}
		if known {
			c.TierPages = pages
			if e := workspace.WriteDocument(path, doc, body); e != nil && err == nil {
				err = e
			}
		} else if fresh {
			doc.Created = nil
		}
		if err != nil {
			return "", "", fmt.Errorf("tier pages not ready, assignment not created: %w", err)
		}
	}
	bound, err := BindTierLinks(body, c.TierPages, courseID)
	return bound, "", err
}

func (s *Service) Push(ctx context.Context, path string) (PushReport, error) {
	return s.PushWithOptions(ctx, path, QuizPushOptions{})
}

func (s *Service) PushWithOptions(ctx context.Context, path string, options QuizPushOptions) (report PushReport, err error) {
	start := time.Now()
	outer := s // requests are counted across whichever key each course used
	requests := outer.Client.Requests()
	report.Path = path
	defer func() { report.Elapsed = time.Since(start); report.Requests = outer.Client.Requests() - requests }()
	var doc domain.AssignmentDocument
	body, err := workspace.ReadDocument(path, &doc)
	if err != nil {
		return report, err
	}
	if err = domain.ValidateAssignment(doc, body); err != nil {
		return report, err
	}
	defer func() {
		report.Resources = doc.Created
		report.UpdateOutcome = doc.UpdateOutcome
		if doc.Created != nil {
			report.AssignmentID = doc.Created.AssignmentID
			report.URL = doc.Created.URL
			if err != nil && doc.Created.AssignmentID > 0 && report.Status == "" {
				report.Status = "partial"
			}
			if len(doc.Created.TierPages) > 0 {
				report.TierPages = doc.Created.TierPages
				report.Message = strings.TrimSpace(report.Message + "\n" + HubSummary(doc.Created.TierPages))
			}
		}
	}()
	course, err := s.Course(doc.Course)
	if err != nil {
		return report, err
	}
	doc.Course = course.Nickname
	if doc.Operation == "attach-rubric" {
		if doc.Instance != s.Client.Origin() || doc.CourseID != course.ID {
			return report, fmt.Errorf("rubric attachment identity differs from configured Canvas/course")
		}
		return s.pushRubricAttachment(ctx, path, &doc, body, report)
	}
	if doc.Operation == "update" {
		if doc.Instance != s.Client.Origin() || doc.CourseID != course.ID {
			return report, fmt.Errorf("update identity differs from configured Canvas/course")
		}
		return s.pushUpdate(ctx, path, &doc, body, report, options)
	}
	if (doc.Instance != "" && doc.Instance != s.Client.Origin()) || (doc.CourseID != 0 && doc.CourseID != course.ID) {
		return report, fmt.Errorf("create identity differs from configured Canvas instance/course")
	}
	if doc.Created != nil && (doc.Created.AssignmentID > 0 || ambiguous(doc.Created.Assignment)) && (doc.Instance == "" || doc.CourseID == 0) {
		return report, fmt.Errorf("incomplete create lacks its original Canvas instance/course; establish its exact identity before resuming")
	}
	doc.Instance = s.Client.Origin()
	doc.CourseID = course.ID
	if doc.Created != nil && doc.Created.Complete {
		report.Status = "completed"
		report.AssignmentID = doc.Created.AssignmentID
		report.URL = doc.Created.URL
		report.Message = "already created; use pull assignment for future edits"
		report.Path, err = s.movePushed(path, doc.Course, doc.Title, doc.Created.AssignmentID)
		return report, err
	}
	player := ""
	readAloudFileID := int64(0)
	if doc.ReadAloudReceipt != "" {
		receipt, e := assignmentReadAloudReceipt(s.Root, doc.ReadAloudReceipt)
		if e != nil {
			return report, e
		}
		if c := doc.Created; c != nil && ((c.ReadAloudFileID > 0 && c.ReadAloudFileID != receipt.File.ID) || (c.ReadAloudFileID == 0 && (c.AssignmentID > 0 || c.Assignment.Status != ""))) {
			report.Status = "held"
			report.Message = fmt.Sprintf("read_aloud_receipt %q differs from the original create attempt; restore the original receipt before resuming", doc.ReadAloudReceipt)
			return report, nil
		}
		if e = s.verifyAssignmentReadAloud(ctx, doc.ReadAloudReceipt, receipt, course.ID); e != nil {
			return report, e
		}
		readAloudFileID = receipt.File.ID
		player = readAloudPlayer("", course.ID, readAloudFileID)
	}
	if doc.AssignmentGroupID != nil && (doc.Created == nil || !definite(doc.Created.Assignment)) {
		if err = s.checkAssignmentGroupTarget(ctx, course.ID, *doc.AssignmentGroupID); err != nil {
			return report, err
		}
	}
	if doc.Audience != nil {
		if e := s.checkAudience(ctx, course, doc.Audience, func() int64 {
			if doc.Created != nil {
				return doc.Created.AssignmentID
			}
			return 0
		}()); e != nil {
			report.Status, report.Message = "held", e.Error()
			return report, nil
		}
	}
	if doc.GroupCategoryID > 0 {
		if _, err = s.groupCategory(ctx, course.ID, doc.GroupCategoryID); err != nil {
			return report, fmt.Errorf("group assignment target: %w", err)
		}
	}
	if readAloudFileID > 0 && (doc.Created == nil || doc.Created.ReadAloudFileID == 0) {
		if doc.Created == nil {
			doc.Created = &domain.CreatedResources{}
		}
		doc.Created.ReadAloudFileID = readAloudFileID
		if err = workspace.WriteDocument(path, &doc, body); err != nil {
			return report, err
		}
	}
	resumingModule := doc.Created != nil && definite(doc.Created.Module) && doc.ModuleID > 0
	bound := body
	if len(doc.Tiers) > 0 {
		var held string
		if bound, held, err = s.deliverHub(ctx, path, &doc, body, course.ID); err != nil || held != "" {
			report.Status, report.Message = "held", held
			if err != nil {
				report.Message = err.Error()
			}
			return report, nil
		}
	}
	if player != "" {
		bound = strings.Replace(bound, domain.ReadAloudMarker, player, 1)
	}
	html, err := render.TeachingHTML(bound, doc.BodyFormat)
	if err != nil {
		return report, err
	}
	if doc.Created == nil {
		doc.Created = &domain.CreatedResources{StartedAt: time.Now().UTC().Format(time.RFC3339Nano), IntendedHTML: html}
	}
	c := doc.Created
	createdNow := false
	if c.IntendedHTML == "" && c.AssignmentID == 0 {
		c.IntendedHTML = html // hub delivery recorded tier pages before the assignment body existed
	}
	if c.IntendedHTML != html {
		return report, fmt.Errorf("incomplete create body changed; recover known creation before editing live content")
	}
	save := func() error { return workspace.WriteDocument(path, &doc, body) }
	if domain.IsRubricReference(doc.Rubric) || c.RubricSelection != nil {
		if e := s.resolveRubricReference(ctx, course.ID, doc.Rubric, &c.RubricSelection, save); e != nil {
			report.Status, report.Message = "held", e.Error()
			return report, nil
		}
	}
	if err = save(); err != nil {
		return report, err
	}
	if c.AssignmentID == 0 {
		if c.Assignment.Status == "uncertain" || c.Assignment.Status == "pending" {
			a, recoveryErr := s.recoverCreate(ctx, course.ID, doc, html)
			if recoveryErr == nil {
				c.AssignmentID = a.ID
				c.URL = a.HTMLURL
				c.Assignment = domain.ActionOutcome{Status: "succeeded", ID: a.ID, Message: "matched the live create after an unclear response"}
			} else if recoveryErr == errNoCreateFound {
				// Nothing matching exists, so the earlier attempt did not happen.
				c.Assignment = domain.ActionOutcome{}
			} else {
				report.Status = "held"
				report.Message = recoveryErr.Error()
				return report, nil
			}
		}
		if c.AssignmentID == 0 {
			c.StartedAt = time.Now().UTC().Format(time.RFC3339Nano)
			c.Assignment = domain.ActionOutcome{Status: "pending", Message: "creation may begin after metadata persistence"}
			if err = save(); err != nil {
				return report, err
			}
			fields := createFields(doc, html)
			var a Assignment
			err = s.Client.Write(ctx, "POST", fmt.Sprintf("/api/v1/courses/%d/assignments", course.ID), map[string]any{"assignment": fields}, &a)
			if err != nil {
				c.Assignment = failedOutcome(err)
				if e := save(); e != nil {
					return report, e
				}
				report.Status = c.Assignment.Status
				report.Message = err.Error()
				return report, nil
			}
			if a.ID <= 0 {
				c.Assignment = domain.ActionOutcome{Status: "uncertain", Message: "create response lacks assignment ID"}
				if err = save(); err != nil {
					return report, err
				}
				report.Status = "uncertain"
				return report, nil
			}
			c.AssignmentID = a.ID
			c.URL = a.HTMLURL
			c.Assignment = domain.ActionOutcome{Status: "succeeded", ID: a.ID}
			if player == "" {
				c.SavedHTML = a.Description
			} else if saved := removeReadAloudVerifier(a.Description, player); strings.Contains(saved, player) {
				c.SavedHTML = saved
			}
			createdNow = true
		}
		if err = save(); err != nil {
			return report, fmt.Errorf("Canvas assignment exists but local metadata could not be saved: %w", err)
		}
	}
	report.AssignmentID = c.AssignmentID
	report.URL = c.URL
	if resumingModule {
		var item struct {
			ID        int64  `json:"id"`
			Type      string `json:"type"`
			ContentID int64  `json:"content_id"`
		}
		e := s.Client.Get(ctx, fmt.Sprintf("/api/v1/courses/%d/modules/%d/items/%d", course.ID, doc.ModuleID, c.ModuleItemID), &item)
		if e != nil || item.ID != c.ModuleItemID || item.Type != "Assignment" || item.ContentID != c.AssignmentID {
			c.Module = domain.ActionOutcome{Status: "preserved", ID: c.ModuleItemID, Message: "module placement was changed or removed in Canvas; left as it is now"}
		}
	}
	// Resume known resources only if their relevant live content still agrees.
	live, err := GetAssignment(ctx, s.Client, course.ID, c.AssignmentID)
	if err != nil {
		return report, err
	}
	if doc.Audience != nil && !definite(c.Publication) {
		if e := s.acceptedAudienceBaseline(doc.Audience, live); e != nil {
			report.Status = "held"
			report.Message = e.Error()
			return report, nil
		}
	}
	if live.ID != c.AssignmentID || live.CourseID != course.ID {
		return report, fmt.Errorf("Canvas returned a different assignment/course identity; construction held")
	}
	if player != "" && !strings.Contains(removeReadAloudVerifier(live.Description, player), player) {
		report.Status = "held"
		report.Message = "Canvas did not confirm the expected read-aloud player; check the assignment's recording in Canvas before resuming"
		return report, nil
	}
	if createdNow && doc.AssignmentGroupID != nil && !sameOptionalInt64(live.AssignmentGroupID, doc.AssignmentGroupID) {
		report.Status = "held"
		report.Message = "Canvas did not confirm the requested assignment_group_id; assignment remains unpublished. Check its assignment group in Canvas before resuming."
		return report, nil
	}
	// Edits the teacher made to the unfinished item (content, publication) are
	// left alone; only the remaining construction steps continue.
	pointsBefore := live.Points
	if doc.Rubric != nil && c.RubricSelection != nil {
		if e := s.pushReferencedRubric(ctx, course.ID, c.AssignmentID, c.RubricSelection, &c.Rubric, &c.RubricID, &c.RubricAssociationID, live, save); e != nil {
			report.Status, report.Message = rubricReferenceStatus(c.RubricSelection, c.Rubric), e.Error()
			return report, nil
		}
		report.Message = c.Rubric.Message
	} else if doc.Rubric != nil && !definite(c.Rubric) {
		if len(live.Rubric) > 0 && !ambiguous(c.Rubric) {
			c.Rubric = domain.ActionOutcome{Status: "preserved", Message: "the assignment already has a rubric in Canvas; left as it is"}
		} else if c.Rubric.Status == "uncertain" || c.Rubric.Status == "pending" {
			snap, e := Snapshot(live, s.Client.Origin())
			if e != nil {
				return report, e
			}
			if snap.Rubric == nil {
				report.Status = "held"
				report.Message = "rubric creation completion remains uncertain and no rubric is attached; attach one and run again"
				return report, nil
			}
			c.RubricID = snap.Rubric.ID
			c.RubricAssociationID = snap.Rubric.AssociationID
			c.Rubric = domain.ActionOutcome{Status: "succeeded", ID: c.RubricID}
		} else {
			c.Rubric = domain.ActionOutcome{Status: "pending"}
			if err = save(); err != nil {
				return report, err
			}
			var response struct {
				Rubric struct {
					ID int64 `json:"id"`
				} `json:"rubric"`
				Association struct {
					ID int64 `json:"id"`
				} `json:"rubric_association"`
			}
			err = s.Client.Write(ctx, "POST", fmt.Sprintf("/api/v1/courses/%d/rubrics", course.ID), rubricCreateFields(*doc.Rubric, c.AssignmentID), &response)
			if err != nil {
				c.Rubric = failedOutcome(err)
			} else if response.Rubric.ID <= 0 || response.Association.ID <= 0 {
				c.Rubric = domain.ActionOutcome{Status: "uncertain", Message: "rubric response lacks exact resource IDs"}
			} else {
				c.RubricID = response.Rubric.ID
				c.RubricAssociationID = response.Association.ID
				c.Rubric = domain.ActionOutcome{Status: "succeeded", ID: c.RubricID}
			}
		}
		if err = save(); err != nil {
			return report, fmt.Errorf("rubric outcome could not be persisted: %w", err)
		}
		if !definite(c.Rubric) {
			report.Status = c.Rubric.Status
			report.Message = c.Rubric.Message
			return report, nil
		}
		// Rubric attachment is the one author action known to potentially alter
		// assignment points; check that scale before making the item public.
		live, err = GetAssignment(ctx, s.Client, course.ID, c.AssignmentID)
		if err != nil {
			return report, err
		}
		if live.Points != pointsBefore {
			report.Status = "held"
			report.Message = "rubric attachment changed the assignment's points; item remains unpublished"
			return report, nil
		}
	} else if doc.Rubric == nil {
		c.Rubric = domain.ActionOutcome{Status: "not-requested"}
	}
	if doc.Rubric != nil && c.RubricSelection == nil && definite(c.Rubric) && c.Rubric.Status != "preserved" {
		snap, e := Snapshot(live, s.Client.Origin())
		if e != nil {
			return report, e
		}
		if snap.Rubric == nil || !sameCreatedRubricDefinition(*snap.Rubric, *doc.Rubric, c.RubricID) || !snap.Rubric.UseForGradingKnown || snap.Rubric.UseForGrading {
			report.Status = "held"
			report.Message = "live attached rubric differs from the requested independent definition; pull the assignment to check its rubric settings before publishing"
			return report, nil
		}
	}
	if doc.ModuleID > 0 && !definite(c.Module) {
		if c.Module.Status == "uncertain" || c.Module.Status == "pending" {
			items, listErr := s.listModuleItems(ctx, course.ID, doc.ModuleID)
			if listErr != nil {
				return report, listErr
			}
			matches := []int64{}
			for _, item := range items {
				if item.Type == "Assignment" && contentString(item.ContentID) == strconv.FormatInt(c.AssignmentID, 10) {
					matches = append(matches, item.ID)
				}
			}
			if len(matches) > 0 {
				c.ModuleItemID = matches[0]
				c.Module = domain.ActionOutcome{Status: "succeeded", ID: matches[0]}
			} else {
				// No placement exists, so the earlier attempt did not happen.
				c.Module = domain.ActionOutcome{}
			}
		}
		if !definite(c.Module) {
			c.Module = domain.ActionOutcome{Status: "pending"}
			if err = save(); err != nil {
				return report, err
			}
			item, outcome := s.createModuleItem(ctx, course.ID, doc.ModuleID, map[string]any{"type": "Assignment", "content_id": c.AssignmentID})
			c.Module = outcome
			if outcome.Status == "succeeded" {
				c.ModuleItemID = item.ID
			}
		}
		if err = save(); err != nil {
			return report, err
		}
		if !definite(c.Module) {
			report.Status = c.Module.Status
			report.Message = c.Module.Message
			return report, nil
		}
	} else if doc.ModuleID == 0 {
		c.Module = domain.ActionOutcome{Status: "not-requested"}
	}
	audienceComplete, audienceErr := s.applyAssignmentAudience(ctx, course, live, doc.Audience, save)
	if audienceErr != nil {
		return report, audienceErr
	}
	if !audienceComplete {
		report.Status = "held"
		report.Message = "Individual audience is incomplete; this item has not been published by this action"
		return report, nil
	}
	complete, overrideErr := s.deliverCreateOverrides(ctx, course.ID, live, &doc, save)
	if overrideErr != nil {
		return report, overrideErr
	}
	if !complete {
		report.Status = "partial"
		report.Message = "requested assignment audience or date overrides are incomplete; assignment remains unpublished"
		return report, nil
	}
	if !definite(c.Publication) {
		if doc.Audience != nil && ambiguous(c.Publication) {
			if live.Published == doc.Published {
				c.Publication = domain.ActionOutcome{Status: "preserved", Message: "requested publication is currently satisfied"}
				if err = save(); err != nil {
					return report, err
				}
			} else {
				report.Status = "held"
				report.Message = "publication may have reached Canvas and was not replayed; current publication differs from the requested state"
				return report, nil
			}
		}
		if doc.Audience != nil {
			if e := s.checkAudience(ctx, course, doc.Audience, c.AssignmentID); e != nil {
				report.Status = "held"
				report.Message = e.Error()
				return report, nil
			}
		}
		if live.Published == doc.Published || live.Published {
			c.Publication = domain.ActionOutcome{Status: "preserved"}
		} else {
			c.Publication = domain.ActionOutcome{Status: "pending"}
			if err = save(); err != nil {
				return report, err
			}
			var published Assignment
			if doc.Audience != nil {
				err = s.Client.WriteAccepted(ctx, "PUT", fmt.Sprintf("/api/v1/courses/%d/assignments/%d", course.ID, c.AssignmentID), map[string]any{"assignment": map[string]any{"published": doc.Published}}, nil)
			} else {
				err = s.Client.Write(ctx, "PUT", fmt.Sprintf("/api/v1/courses/%d/assignments/%d", course.ID, c.AssignmentID), map[string]any{"assignment": map[string]any{"published": doc.Published}}, &published)
			}
			if err != nil {
				c.Publication = failedOutcome(err)
			} else if doc.Audience == nil && (published.ID != c.AssignmentID || published.Published != doc.Published) {
				c.Publication = domain.ActionOutcome{Status: "uncertain", Message: "publication response did not confirm requested state"}
			} else {
				c.Publication = domain.ActionOutcome{Status: "succeeded"}
			}
		}
	}
	if doc.Audience != nil && doc.Audience.State != nil {
		report.Message = strings.Join(doc.Audience.State.Exceptions, "; ")
	}
	c.Complete = definite(c.Assignment) && definite(c.Rubric) && definite(c.Module) && definite(c.Publication) && createOverridesComplete(doc, c)
	if err = save(); err != nil {
		return report, err
	}
	report.Status = "partial"
	if c.Complete {
		report.Status = "completed"
		report.Path, err = s.movePushed(path, doc.Course, doc.Title, c.AssignmentID)
		if err != nil {
			return report, fmt.Errorf("create completed; pushed record move failed: %w", err)
		}
	} else {
		report.Message = c.Publication.Message
	}
	return report, nil
}
func (s *Service) movePushed(path, course, title string, id int64) (string, error) {
	dir, e := workspace.ConstrainPath(s.Root, filepath.Join("courses", course, "pushed"))
	if e != nil {
		return path, e
	}
	absolute, e := filepath.Abs(path)
	if e != nil {
		return path, e
	}
	if strings.EqualFold(filepath.Dir(absolute), dir) {
		return path, nil
	}
	dest, e := workspace.ConstrainPath(s.Root, filepath.Join("courses", course, "pushed", fmt.Sprintf("%d-%s-%s.md", id, Slug(title), time.Now().UTC().Format("20060102T150405.000000000"))))
	if e != nil {
		return path, e
	}
	if e = os.MkdirAll(dir, 0755); e != nil {
		return path, e
	}
	if _, e = os.Stat(dest); !os.IsNotExist(e) {
		return path, fmt.Errorf("pushed record target already exists or cannot be checked")
	}
	if e = os.Rename(absolute, dest); e != nil {
		return path, e
	}
	return dest, nil
}

// assignmentLevelFields collects the assignment settings an assignment document
// and a New Quiz file both carry. Anything unset is left out, so Canvas keeps
// its own default.
func assignmentLevelFields(due, unlock, lock *string, groupID *int64, postToSIS *bool) map[string]any {
	fields := map[string]any{}
	for key, v := range map[string]*string{"due_at": due, "unlock_at": unlock, "lock_at": lock} {
		if v != nil && *v != "" {
			fields[key] = *v
		}
	}
	if groupID != nil {
		fields["assignment_group_id"] = *groupID
	}
	if postToSIS != nil {
		fields["post_to_sis"] = *postToSIS
	}
	return fields
}

func createFields(d domain.AssignmentDocument, html string) map[string]any {
	fields := assignmentLevelFields(d.DueAt, d.UnlockAt, d.LockAt, d.AssignmentGroupID, d.PostToSIS)
	if d.OmitFromFinalGrade != nil {
		fields["omit_from_final_grade"] = *d.OmitFromFinalGrade
	}
	fields["name"], fields["description"], fields["points_possible"], fields["grading_type"], fields["submission_types"], fields["published"] = d.Title, html, d.Points, "points", d.SubmissionTypes, false
	// Canvas defaults to unlimited submissions; CE-SE's default is one.
	if slices.Contains(d.SubmissionTypes, "online_text_entry") || slices.Contains(d.SubmissionTypes, "online_upload") || slices.Contains(d.SubmissionTypes, "media_recording") {
		fields["allowed_attempts"] = 1
		if d.AllowedAttempts != nil {
			fields["allowed_attempts"] = *d.AllowedAttempts
		}
	}
	if d.GroupCategoryID > 0 {
		fields["group_category_id"] = d.GroupCategoryID
		fields["grade_group_students_individually"] = *d.GradeGroupStudentsIndividually
	}
	return fields
}
func sameCreateCore(a Assignment, d domain.AssignmentDocument, html string) bool {
	if d.Created != nil && d.Created.SavedHTML != "" {
		html = d.Created.SavedHTML // Canvas's confirmed normalization, persisted on create.
	}
	if d.Created != nil && d.Created.ReadAloudFileID > 0 {
		a.Description = removeReadAloudVerifier(a.Description, readAloudPlayer("", d.CourseID, d.Created.ReadAloudFileID))
	}
	p, e := domain.ParseDecimal(a.Points.String())
	groupID := int64(0)
	if a.GroupCategoryID != nil {
		groupID = *a.GroupCategoryID
	}
	modeMatches := true
	if d.GroupCategoryID > 0 {
		modeMatches = sameOptionalBool(a.GradeGroupStudentsIndividually, d.GradeGroupStudentsIndividually)
	}
	if d.AssignmentGroupID != nil && !sameOptionalInt64(a.AssignmentGroupID, d.AssignmentGroupID) {
		return false
	}
	if d.OmitFromFinalGrade != nil && !sameOptionalBool(a.OmitFromFinalGrade, d.OmitFromFinalGrade) {
		return false
	}
	if d.PostToSIS != nil && !sameOptionalBool(a.PostToSIS, d.PostToSIS) {
		return false
	}
	return e == nil && p.Cmp(d.Points) == 0 && a.Name == d.Title && academicHTML(a.Description) == academicHTML(html) && a.GradingType == "points" && !a.Anonymous && !a.Moderated && groupID == d.GroupCategoryID && modeMatches && reflect.DeepEqual(a.SubmissionTypes, d.SubmissionTypes) && sameDate(a.DueAt, d.DueAt) && sameDate(a.UnlockAt, d.UnlockAt) && sameDate(a.LockAt, d.LockAt)
}
func sameDate(a, b *string) bool {
	if a == nil || *a == "" {
		return b == nil || *b == ""
	}
	if b == nil || *b == "" {
		return false
	}
	ta, e1 := time.Parse(time.RFC3339Nano, *a)
	tb, e2 := time.Parse(time.RFC3339Nano, *b)
	return e1 == nil && e2 == nil && ta.Truncate(time.Second).Equal(tb.Truncate(time.Second))
}

var rubricTitleNumberSuffix = regexp.MustCompile(`^ \([1-9][0-9]*\)$`)

func sameCreatedRubricDefinition(actual, requested domain.Rubric, savedID int64) bool {
	if savedID <= 0 || actual.ID != savedID {
		return false
	}
	if suffix, ok := strings.CutPrefix(actual.Title, requested.Title); ok && rubricTitleNumberSuffix.MatchString(suffix) {
		actual.Title = requested.Title
	}
	return sameRubricDefinition(actual, requested)
}

func sameRubricDefinition(a, b domain.Rubric) bool {
	a.ID = 0
	b.ID = 0
	a.AssociationID = 0
	b.AssociationID = 0
	a.UseForGrading = false
	b.UseForGrading = false
	a.UseForGradingKnown = false
	b.UseForGradingKnown = false
	if a.Title != b.Title || a.FreeFormCriterionComments != b.FreeFormCriterionComments || len(a.Criteria) != len(b.Criteria) {
		return false
	}
	for i, c := range a.Criteria {
		d := b.Criteria[i]
		d.Ratings = authoredRatings(d)
		if c.Description != d.Description || c.LongDescription != d.LongDescription || c.UseRange != d.UseRange || c.Points.Cmp(d.Points) != 0 || len(c.Ratings) != len(d.Ratings) {
			return false
		}
		used := map[int]bool{}
		for _, rating := range c.Ratings {
			found := false
			for j, other := range d.Ratings {
				if !used[j] && rating.Points.Cmp(other.Points) == 0 && rating.Description == other.Description && rating.LongDescription == other.LongDescription {
					used[j] = true
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// Canvas derives a criterion's maximum from its ratings, ignoring an explicit
// criterion maximum when ratings are absent or lower. Numeric anchors preserve
// the teacher's declared scale without inventing performance descriptions.
// Only intended new definitions use this normalization; live ratings stay exact.
func authoredRatings(c domain.Criterion) []domain.Rating {
	for _, rating := range c.Ratings {
		if rating.Points.Cmp(c.Points) == 0 {
			return c.Ratings
		}
	}
	ratings := append([]domain.Rating(nil), c.Ratings...)
	ratings = append(ratings, domain.Rating{Points: c.Points, Description: c.Points.String() + " points"})
	if len(c.Ratings) == 0 && c.Points.Sign() > 0 {
		ratings = append(ratings, domain.Rating{Points: domain.MustDecimal("0"), Description: "0 points"})
	}
	return ratings
}

func rubricCreateFields(r domain.Rubric, assignmentID int64) map[string]any {
	criteria := map[string]any{}
	for i, c := range r.Criteria {
		ratings := map[string]any{}
		for j, v := range authoredRatings(c) {
			ratings[strconv.Itoa(j)] = map[string]any{"points": v.Points, "description": v.Description, "long_description": v.LongDescription}
		}
		criteria[strconv.Itoa(i)] = map[string]any{"points": c.Points, "description": c.Description, "long_description": c.LongDescription, "ratings": ratings, "criterion_use_range": c.UseRange}
	}
	return map[string]any{"rubric": map[string]any{"title": r.Title, "free_form_criterion_comments": canvasRubricComments(r.FreeFormCriterionComments), "criteria": criteria}, "skip_updating_points_possible": "true", "rubric_association": map[string]any{"association_id": assignmentID, "association_type": "Assignment", "use_for_grading": false, "purpose": "grading"}}
}

var errNoCreateFound = fmt.Errorf("no matching recent assignment exists")

func (s *Service) recoverCreate(ctx context.Context, courseID int64, d domain.AssignmentDocument, html string) (Assignment, error) {
	started, e := time.Parse(time.RFC3339Nano, d.Created.StartedAt)
	if e != nil {
		return Assignment{}, fmt.Errorf("uncertain create lacks a reliable start time; select the exact live assignment")
	}
	// Empty lookups never authorize another create. A later invocation can retry
	// this bounded read after Canvas has made the object visible.
	all, e := Assignments(ctx, s.Client, courseID)
	if e != nil {
		return Assignment{}, e
	}
	matches := []Assignment{}
	for _, a := range all {
		created, e := time.Parse(time.RFC3339Nano, a.CreatedAt)
		if e != nil || created.Before(started.Add(-time.Hour)) || created.After(started.Add(time.Hour)) {
			continue
		}
		if d.GroupCategoryID > 0 {
			// Index responses may omit assignment grading mode; recover against the
			// exact assignment representation before deciding whether it matches.
			a, e = GetAssignment(ctx, s.Client, courseID, a.ID)
			if e != nil {
				return Assignment{}, e
			}
		}
		if sameCreateCore(a, d, html) && !a.Published {
			matches = append(matches, a)
		}
	}
	if len(matches) == 0 {
		return Assignment{}, errNoCreateFound
	}
	// Several identical recent matches: adopt the most recently created one.
	newest := matches[0]
	for _, m := range matches[1:] {
		if m.CreatedAt > newest.CreatedAt {
			newest = m
		}
	}
	return newest, nil
}

func (s *Service) pushUpdate(ctx context.Context, path string, d *domain.AssignmentDocument, body string, report PushReport, options QuizPushOptions) (PushReport, error) {
	report.AssignmentID = d.AssignmentID
	if definite(d.UpdateOutcome) {
		report.Status = "completed"
		report.Message = "update already completed; pull assignment before another edit"
		return report, nil
	}
	patch, err := PlanEdit(*d, body)
	if err != nil {
		return report, err
	}
	if editsRubricDefinition(*d) {
		return s.pushRubricEdit(ctx, path, d, body, report)
	}
	if _, changed := patch["assignment_group_id"]; changed {
		if err = s.checkAssignmentGroupTarget(ctx, d.CourseID, *d.AssignmentGroupID); err != nil {
			return report, err
		}
	}
	if d.GroupCategoryID > 0 {
		if _, err = s.groupCategory(ctx, d.CourseID, d.GroupCategoryID); err != nil {
			return report, fmt.Errorf("group assignment target: %w", err)
		}
	}
	a, err := GetAssignment(ctx, s.Client, d.CourseID, d.AssignmentID)
	if err != nil {
		return report, err
	}
	report.URL = a.HTMLURL
	live, err := Snapshot(a, s.Client.Origin())
	if err != nil {
		return report, err
	}
	if d.Observed.NewQuiz && !live.NewQuiz {
		report.Status, report.Message = "held", "The live item is no longer identified as a New Quiz; the unsent edit was preserved. Pull it again before editing."
		return report, nil
	}
	base := *d.Observed
	base.UpdatedAt = ""
	compare := live
	compare.UpdatedAt = ""
	if !sameEditFields(base, compare, patch) {
		// Recovery compares the requested fields; unrelated teacher edits survive.
		intended := base
		intended.Title = d.Title
		intended.Points = d.Points
		intended.DescriptionHTML = body
		intended.SubmissionTypes = d.SubmissionTypes
		if _, ok := patch["assignment_group_id"]; ok {
			intended.AssignmentGroupID = d.AssignmentGroupID
		}
		intended.DueAt = d.DueAt
		intended.UnlockAt = d.UnlockAt
		intended.LockAt = d.LockAt
		intended.Published = d.Published
		intended.PostToSIS = d.PostToSIS
		intended.OmitFromFinalGrade = d.OmitFromFinalGrade
		if _, ok := patch["group_category_id"]; ok {
			intended.GroupCategoryID = d.GroupCategoryID
		}
		if _, ok := patch["grade_group_students_individually"]; ok {
			intended.GradeGroupStudentsIndividually = d.GradeGroupStudentsIndividually
		}
		if (d.UpdateOutcome.Status == "pending" || d.UpdateOutcome.Status == "uncertain") && sameEditFields(intended, compare, patch) {
			d.UpdateOutcome = domain.ActionOutcome{Status: "succeeded", Message: "intended live state recovered"}
			if err = workspace.WriteDocument(path, d, body); err != nil {
				return report, err
			}
			report.Status = "completed"
			return report, nil
		}
		fresh, e := s.PullItem(ctx, d.Course, fmt.Sprint(d.AssignmentID))
		if e != nil {
			return report, e
		}
		report.Status = "held"
		report.Message = "live assignment changed; unsent edit preserved; fresh version: " + fresh
		return report, nil
	}
	structuralChange := false
	if _, ok := patch["group_category_id"]; ok {
		structuralChange = true
	}
	if _, ok := patch["grade_group_students_individually"]; ok {
		structuralChange = true
	}
	structuralHeld := false
	if structuralChange {
		// Do not change collaboration or assessment audience after students have
		// submitted. Canvas also returns unsubmitted placeholder rows; inspect
		// genuine submission evidence across all pages, not the row count.
		var submissions []Submission
		if err = s.Client.List(ctx, fmt.Sprintf("/api/v1/courses/%d/assignments/%d/submissions?per_page=100", d.CourseID, d.AssignmentID), &submissions); err != nil {
			return report, fmt.Errorf("could not verify whether submissions exist before changing group structure: %w", err)
		}
		for _, submission := range submissions {
			if submission.Attempt <= 0 || submission.SubmittedAt == nil || *submission.SubmittedAt == "" {
				continue
			}
			delete(patch, "group_category_id")
			delete(patch, "grade_group_students_individually")
			structuralHeld = true
			report.Message = "group set or grading mode change held because submissions exist; change it in Canvas/SpeedGrader. Other requested assignment edits can still be applied."
			break
		}
	}
	if len(patch) == 0 {
		if structuralHeld {
			report.Status = "held"
			return report, nil
		}
		d.UpdateOutcome = domain.ActionOutcome{Status: "preserved"}
		report.Status = "completed"
		return report, workspace.WriteDocument(path, d, body)
	}
	var accommodationNote string
	if live.NewQuiz && !live.Published && patch["published"] == true {
		if options.SkipAccommodations {
			accommodationNote = "Saved quiz accommodations skipped by explicit request for this call."
		} else {
			result, e := s.SetQuizAccommodations(ctx, d.Course, d.AssignmentID, QuizAccommodationRequest{FromSaved: true}, false)
			if e != nil || result.Status != "completed" {
				report.Status = "held"
				report.Message = "Publication held. " + result.Note
				if e != nil {
					report.Message = "Publication held. Saved quiz accommodations could not be prepared: " + e.Error()
				}
				return report, nil
			}
			accommodationNote = result.Note
		}
	}
	d.UpdateOutcome = domain.ActionOutcome{Status: "pending"}
	if err = workspace.WriteDocument(path, d, body); err != nil {
		return report, err
	}
	// A date edit that does not mention the restriction can make Canvas open a
	// restricted assignment to the whole course (observed 2026-12-17), so every
	// edit of a restricted assignment restates it.
	restricted := a.OnlyVisibleToOverrides != nil && *a.OnlyVisibleToOverrides
	fields := maps.Clone(patch)
	if restricted {
		fields["only_visible_to_overrides"] = true
	}
	var response Assignment
	err = s.Client.Write(ctx, "PUT", fmt.Sprintf("/api/v1/courses/%d/assignments/%d", d.CourseID, d.AssignmentID), map[string]any{"assignment": fields}, &response)
	if err != nil {
		d.UpdateOutcome = failedOutcome(err)
	} else if response.ID != d.AssignmentID {
		d.UpdateOutcome = domain.ActionOutcome{Status: "uncertain", Message: "update response lacks intended assignment ID"}
	} else {
		confirmed := editPatchMatches(response, *d, body, patch)
		if !confirmed && changesDates(patch) {
			// The update response carries a student override's dates in place of
			// the base dates it just saved (Canvas Live, 2026-12-21).
			if saved, e := GetAssignment(ctx, s.Client, d.CourseID, d.AssignmentID); e == nil {
				confirmed = editPatchMatches(saved, *d, body, patch)
			}
		}
		if !confirmed {
			d.UpdateOutcome = domain.ActionOutcome{Status: "uncertain", Message: "update response did not confirm targeted changed fields"}
		} else {
			d.UpdateOutcome = domain.ActionOutcome{Status: "succeeded"}
		}
	}
	if e := workspace.WriteDocument(path, d, body); e != nil {
		return report, fmt.Errorf("Canvas update outcome could not be saved: %w", e)
	}
	report.Status = d.UpdateOutcome.Status
	report.Message = strings.TrimSpace(accommodationNote + " " + d.UpdateOutcome.Message)
	if structuralHeld && d.UpdateOutcome.Status == "succeeded" {
		report.Status = "partial"
		report.Message = "other assignment edits completed; group set or grading mode change held because submissions exist. Change it in Canvas/SpeedGrader, then pull again before editing further."
	}
	if restricted && err == nil && response.ID == d.AssignmentID && response.OnlyVisibleToOverrides != nil && !*response.OnlyVisibleToOverrides {
		s.restoreRestriction(ctx, d, &report)
	}
	return report, nil
}

// restoreRestriction puts back an audience restriction Canvas dropped while
// accepting an edit, and says plainly when it could not.
func (s *Service) restoreRestriction(ctx context.Context, d *domain.AssignmentDocument, report *PushReport) {
	var response Assignment
	err := s.Client.Write(ctx, "PUT", fmt.Sprintf("/api/v1/courses/%d/assignments/%d", d.CourseID, d.AssignmentID), map[string]any{"assignment": map[string]any{"only_visible_to_overrides": true}}, &response)
	if err == nil && response.ID == d.AssignmentID && response.OnlyVisibleToOverrides != nil && *response.OnlyVisibleToOverrides {
		report.Message = appendMessage(report.Message, "Canvas opened this assignment to the whole course during the edit; its restriction was restored")
		return
	}
	report.Status = "partial"
	report.Message = appendMessage(report.Message, "Canvas opened this assignment to the whole course during the edit and the restriction could not be confirmed as restored; check Assign To in Canvas now")
	if err != nil {
		report.Message += " (" + err.Error() + ")"
	}
}
func changesDates(patch map[string]any) bool {
	for _, field := range []string{"due_at", "unlock_at", "lock_at"} {
		if _, ok := patch[field]; ok {
			return true
		}
	}
	return false
}
func editPatchMatches(a Assignment, d domain.AssignmentDocument, html string, patch map[string]any) bool {
	for field := range patch {
		switch field {
		case "name":
			if a.Name != d.Title {
				return false
			}
		case "description":
			if academicHTML(a.Description) != academicHTML(html) {
				return false
			}
		case "points_possible":
			p, e := domain.ParseDecimal(a.Points.String())
			if e != nil || p.Cmp(d.Points) != 0 {
				return false
			}
		case "submission_types":
			if !reflect.DeepEqual(a.SubmissionTypes, d.SubmissionTypes) {
				return false
			}
		case "assignment_group_id":
			if !sameOptionalInt64(a.AssignmentGroupID, d.AssignmentGroupID) {
				return false
			}
		case "omit_from_final_grade":
			if !sameOptionalBool(a.OmitFromFinalGrade, d.OmitFromFinalGrade) {
				return false
			}
		case "post_to_sis":
			if !sameOptionalBool(a.PostToSIS, d.PostToSIS) {
				return false
			}
		case "due_at":
			if !sameDate(a.DueAt, d.DueAt) {
				return false
			}
		case "unlock_at":
			if !sameDate(a.UnlockAt, d.UnlockAt) {
				return false
			}
		case "lock_at":
			if !sameDate(a.LockAt, d.LockAt) {
				return false
			}
		case "published":
			if a.Published != d.Published {
				return false
			}
		case "group_category_id":
			id := int64(0)
			if a.GroupCategoryID != nil {
				id = *a.GroupCategoryID
			}
			if id != d.GroupCategoryID {
				return false
			}
		case "grade_group_students_individually":
			if !sameOptionalBool(a.GradeGroupStudentsIndividually, d.GradeGroupStudentsIndividually) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
