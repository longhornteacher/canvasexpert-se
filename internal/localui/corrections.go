package localui

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workflow"
	"canvasexpertse/internal/workspace"
)

// The Corrections page records paper corrections. Dailies get the half-back
// score and a dated comment through the existing set_submission path; Majors
// only save a pending entry in the teacher's context for the agent to settle.
// Wording and the half-back rule come from context/grading.md, never from here.

const correctionsPath = "/corrections"

var correctionsToday = time.Now

type correctionAssignment struct {
	ID    int64
	Name  string
	Due   string
	Major bool
}

type correctionBoxRow struct {
	workflow.CorrectionRow
	Tickable, Ticked bool
	Note, Score      string
	// Comment is the student note with {to} left for the score in the box.
	Comment string
}

type correctionTrayRow struct {
	workflow.TrayRow
}

type correctionPending struct {
	AssignmentID                 int64
	Assignment, Ref, Alias, Date string
}

type correctionsData struct {
	Appearance                appearanceData
	Secret, Message, Notice   string
	Tabs                      []courseTab
	CourseID                  int64
	CourseName                string
	Assignments               []correctionAssignment
	AssignmentID              int64
	AssignmentName, Kind      string
	IsMajor                   bool
	OtherKind, OtherKindLabel string
	Rows                      []correctionBoxRow
	Tray                      []correctionTrayRow
	TrayMessage, BoxMessage   string
	Pending                   []correctionPending
	PendingMessage            string
	PointsPossible            string
	CapPercent                int
}

func init() {
	register(page{
		Path: correctionsPath, Methods: []string{http.MethodGet, http.MethodPost},
		Template: "corrections", Scripts: []string{"appearance.js", "corrections.js"},
		Nav: []navSlot{{Primary: "Cool tools", Label: "Corrections", Order: 43}}, Unlocked: true, Handle: (*Hub).correctionsPage,
	})
}

const correctionsSetupMessage = "Your grading notes don't have the paper-corrections setup yet. Ask your agent to update your grading context (context/grading.md), then reload this page."

// friendlyCorrectionsError turns Engine errors into plain words.
func friendlyCorrectionsError(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if strings.Contains(s, "grading.md") && strings.Contains(s, "corrections") {
		return correctionsSetupMessage
	}
	return "Something went wrong talking to Canvas: " + s
}

func (h *Hub) corrFlash(w http.ResponseWriter, r *http.Request, to, notice, problem string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.redirect(w, r, to, notice, problem)
}

func correctionsURL(course, assignment int64, kind string, tick string) string {
	u := fmt.Sprintf("%s?course=%d", correctionsPath, course)
	if assignment > 0 {
		u += fmt.Sprintf("&assignment=%d", assignment)
	}
	if kind != "" {
		u += "&kind=" + kind
	}
	if tick != "" {
		u += "&tick=" + tick
	}
	return u
}

func (h *Hub) correctionService(config domain.CourseConfig) (*workflow.Service, *canvas.Client, error) {
	client, err := h.canvasClient()
	if err != nil {
		return nil, nil, err
	}
	configured, err := canvas.New(config.Instance, "validate-origin-only")
	if err != nil || configured.Origin() != client.Origin() {
		return nil, nil, fmt.Errorf("%s", workspace.OriginMismatchMessage(config.Instance, client.Origin()))
	}
	return &workflow.Service{Root: h.root, Client: client, Config: config}, client, nil
}

// isMajorGroup is the default classification: a Canvas assignment group whose
// name contains "major" or "test".
func isMajorGroup(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "major") || strings.Contains(n, "test")
}

func groupNames(ctx context.Context, client *canvas.Client, courseID int64) map[int64]string {
	out := map[int64]string{}
	if groups, err := workflow.AssignmentGroups(ctx, client, courseID); err == nil {
		for _, g := range groups {
			out[g.ID] = g.Name
		}
	}
	return out
}

func assignmentIsMajor(a workflow.Assignment, groups map[int64]string) bool {
	return a.AssignmentGroupID != nil && isMajorGroup(groups[*a.AssignmentGroupID])
}

func kindFrom(raw string, major bool) (string, bool) {
	switch raw {
	case "major":
		return "major", true
	case "daily":
		return "daily", false
	}
	if major {
		return "major", true
	}
	return "daily", false
}

func correctionDateLabel() string { return correctionsToday().Format("Jan 2") }

func (h *Hub) correctionsPage(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if h.needWorkspace(w) {
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()
	if r.Method == http.MethodPost {
		h.correctionsPost(w, r)
		return
	}
	config, _, err := h.readConfig()
	if err != nil {
		h.mu.Lock()
		h.home(w, 400, "Could not read context/courses.md.", "")
		h.mu.Unlock()
		return
	}
	raw := r.URL.Query().Get("course")
	course, selected := selectedCourse(config, raw)
	if !selected && raw != "" {
		http.Error(w, "Active course not found", http.StatusNotFound)
		return
	}
	h.mu.Lock()
	message, notice := h.takeFlash()
	h.mu.Unlock()
	data := correctionsData{Appearance: appearanceFor(h.root, h.secret), Secret: h.secret, Message: message, Notice: notice}
	for _, active := range config.Courses {
		if active.Current {
			data.Tabs = append(data.Tabs, courseTab{ID: active.ID, Name: active.Nickname, Selected: selected && active.ID == course.ID})
		}
	}
	if !selected {
		h.render(w, 200, tmpl("corrections"), data)
		return
	}
	data.CourseID, data.CourseName = course.ID, course.Nickname
	data.Pending, data.PendingMessage = readPendingCorrections(h.root, course.ID)
	svc, client, err := h.correctionService(config)
	if err != nil {
		data.BoxMessage = "Could not reach Canvas: " + err.Error()
		h.render(w, 200, tmpl("corrections"), data)
		return
	}
	ctx, cancel := h.reqCtx()
	defer cancel()
	assignments, err := workflow.Assignments(ctx, client, course.ID)
	if err != nil {
		data.BoxMessage = "Could not load this course's assignments from Canvas: " + err.Error()
	}
	groups := groupNames(ctx, client, course.ID)
	byID := map[int64]workflow.Assignment{}
	sort.SliceStable(assignments, func(i, j int) bool { return assignmentSortKey(assignments[i]) > assignmentSortKey(assignments[j]) })
	for _, a := range assignments {
		if a.ID <= 0 {
			continue
		}
		byID[a.ID] = a
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = "Untitled assignment"
		}
		due := ""
		if a.DueAt != nil {
			due = *a.DueAt
		}
		data.Assignments = append(data.Assignments, correctionAssignment{ID: a.ID, Name: name, Due: dueLabel(due), Major: assignmentIsMajor(a, groups)})
	}
	if tray, err := svc.CorrectionsTray(ctx, course.Nickname, 0); err != nil {
		data.TrayMessage = friendlyCorrectionsError(err)
	} else {
		saved := map[string]bool{}
		for _, p := range data.Pending {
			saved[fmt.Sprintf("%d|%s", p.AssignmentID, p.Ref)] = true
		}
		for _, row := range tray.Rows {
			if saved[fmt.Sprintf("%d|%s", row.AssignmentID, row.StudentRef)] {
				continue
			}
			data.Tray = append(data.Tray, correctionTrayRow{row})
		}
	}
	if id, _ := strconv.ParseInt(r.URL.Query().Get("assignment"), 10, 64); id > 0 {
		a, ok := byID[id]
		if !ok {
			data.BoxMessage = "That assignment isn't in this course."
		} else {
			data.AssignmentID, data.AssignmentName = id, a.Name
			data.Kind, data.IsMajor = kindFrom(r.URL.Query().Get("kind"), assignmentIsMajor(a, groups))
			data.OtherKind, data.OtherKindLabel = "major", "This is a Major"
			if data.IsMajor {
				data.OtherKind, data.OtherKindLabel = "daily", "This is a Daily"
			}
			h.fillCorrectionBox(ctx, svc, &data, course, r.URL.Query().Get("tick"))
		}
	}
	h.render(w, 200, tmpl("corrections"), data)
}

func assignmentSortKey(a workflow.Assignment) string {
	if a.DueAt != nil && *a.DueAt != "" {
		return *a.DueAt
	}
	return a.CreatedAt
}

func dueLabel(due string) string {
	if t, err := time.Parse(time.RFC3339, due); err == nil {
		return t.Format("Mon Jan 2")
	}
	return ""
}

func (h *Hub) fillCorrectionBox(ctx context.Context, svc *workflow.Service, data *correctionsData, course domain.Course, tick string) {
	roster, err := svc.CorrectionsRoster(ctx, course.Nickname, data.AssignmentID)
	if err != nil {
		data.BoxMessage = friendlyCorrectionsError(err)
		return
	}
	data.PointsPossible = roster.PointsPossible
	policy, err := svc.CorrectionsPolicy()
	if err != nil {
		data.BoxMessage = friendlyCorrectionsError(err)
		return
	}
	data.CapPercent = policy.CapPercent
	pending := map[string]bool{}
	for _, p := range data.Pending {
		if p.AssignmentID == data.AssignmentID {
			pending[p.Ref] = true
		}
	}
	for _, row := range roster.Rows {
		b := correctionBoxRow{CorrectionRow: row, Tickable: true, Ticked: tick != "" && tick == row.StudentRef, Score: suggestedScore(row)}
		switch {
		case row.Done:
			b.Note = "Done"
		case data.IsMajor && pending[row.StudentRef]:
			b.Tickable, b.Ticked, b.Note = false, false, "Saved for your agent"
		case row.HandEntered:
			b.Note = fmt.Sprintf("You entered %s in Canvas", row.Entered)
		case data.IsMajor:
		case row.AboveHalfBack:
			b.Note = "Canvas already has " + row.Entered
		case !row.CanCorrect:
			b.Note = "No points back suggested"
		}
		b.Comment = renderCorrectionComment(policy.Comment, row, "{to}")
		data.Rows = append(data.Rows, b)
	}
}

// suggestedScore fills the score box: the teacher's own entered score when one
// was typed in Canvas, else what the policy suggests, else nothing. The teacher
// can type over it, on any row.
func suggestedScore(row workflow.CorrectionRow) string {
	switch {
	case row.HandEntered:
		return row.Entered
	case row.Done || !row.CanCorrect:
		return ""
	}
	return row.NewScore
}

func renderCorrectionComment(template string, row workflow.CorrectionRow, to string) string {
	return workflow.RenderCorrectionTemplate(template, map[string]string{
		"date": correctionDateLabel(), "from": row.Earned, "to": to, "earned": row.Earned,
	})
}

func (h *Hub) correctionsPost(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) {
		return
	}
	config, _, err := h.readConfig()
	if err != nil {
		h.corrFlash(w, r, correctionsPath, "", "Could not read context/courses.md.")
		return
	}
	form := r.PostForm
	course, ok := selectedCourse(config, form.Get("course"))
	if !ok || form.Get("course") == "" {
		http.Error(w, "Active course not found", http.StatusBadRequest)
		return
	}
	assignmentID, _ := strconv.ParseInt(form.Get("assignment"), 10, 64)
	kind := form.Get("kind")
	to := correctionsURL(course.ID, assignmentID, kind, "")
	switch form.Get("action") {
	case "post":
		h.postDailyCorrections(w, r, config, course, assignmentID, to)
	case "pending":
		h.savePendingFromBox(w, r, course, assignmentID, to)
	case "pending_remove":
		if removePendingCorrection(h.root, course.ID, assignmentID, form.Get("ref")) {
			h.corrFlash(w, r, to, "Removed from the saved list.", "")
		} else {
			h.corrFlash(w, r, to, "", "That entry was already gone.")
		}
	case "tray_paper":
		h.trayPaper(w, r, config, course, assignmentID)
	case "tray_call":
		h.trayMyCall(w, r, config, course, assignmentID, to)
	default:
		h.corrFlash(w, r, to, "", "Choose what to do with the corrections.")
	}
}

func (h *Hub) postDailyCorrections(w http.ResponseWriter, r *http.Request, config domain.CourseConfig, course domain.Course, assignmentID int64, to string) {
	picks := r.PostForm["pick"]
	if len(picks) == 0 || assignmentID <= 0 {
		h.corrFlash(w, r, to, "", "Tick at least one student first.")
		return
	}
	svc, _, err := h.correctionService(config)
	if err != nil {
		h.corrFlash(w, r, to, "", "Could not reach Canvas: "+err.Error())
		return
	}
	ctx, cancel := h.reqCtx()
	defer cancel()
	policy, err := svc.CorrectionsPolicy()
	if err != nil {
		h.corrFlash(w, r, to, "", friendlyCorrectionsError(err))
		return
	}
	roster, err := svc.CorrectionsRoster(ctx, course.Nickname, assignmentID)
	if err != nil {
		h.corrFlash(w, r, to, "", friendlyCorrectionsError(err))
		return
	}
	byRef := map[string]workflow.CorrectionRow{}
	for _, row := range roster.Rows {
		byRef[row.StudentRef] = row
	}
	var rows []workflow.SubmissionRow
	var held []string
	for _, ref := range picks {
		row, ok := byRef[ref]
		switch {
		case !ok:
			held = append(held, "a student who is no longer on this assignment was skipped")
			continue
		}
		score := suggestedScore(row)
		if v, ok := r.PostForm["score_"+ref]; ok {
			score = strings.TrimSpace(v[0])
		}
		if score == "" {
			held = append(held, row.Alias+" (type a new score, then post)")
			continue
		}
		value, err := domain.ParseDecimal(score)
		if err != nil || value.Rat().Sign() < 0 {
			held = append(held, row.Alias+" (the new score must be a number)")
			continue
		}
		attempt, entered := row.Attempt, row.Entered
		if v := r.PostForm.Get("entered_" + ref); v != "" {
			entered = v
		}
		if v, err := strconv.Atoi(r.PostForm.Get("attempt_" + ref)); err == nil {
			attempt = v
		}
		sr := workflow.SubmissionRow{Student: ref, Comment: renderCorrectionComment(policy.Comment, row, value.String()),
			Expected: &workflow.SubmissionExpected{Attempt: &attempt, EnteredScore: entered}}
		if current, err := domain.ParseDecimal(row.Entered); err != nil || current.Rat().Cmp(value.Rat()) != 0 {
			sr.Grade = value.String()
		}
		rows = append(rows, sr)
	}
	var posted []string
	if len(rows) > 0 {
		report, err := svc.SetSubmission(ctx, workflow.SetSubmissionInput{Course: course.Nickname, AssignmentID: assignmentID, Rows: rows})
		if err != nil {
			held = append(held, "nothing was posted: "+err.Error())
		}
		for _, dr := range report.Rows {
			alias := dr.Alias
			if alias == "" {
				alias = dr.StudentRef
			}
			switch dr.Status {
			case "changed":
				posted = append(posted, alias)
			case "nothing":
				held = append(held, alias+" (Canvas already had this)")
			default:
				reason := dr.Reason
				if reason == "" {
					reason = "Canvas did not accept it"
				}
				held = append(held, alias+" ("+reason+")")
			}
		}
	}
	notice, problem := "", ""
	if len(posted) > 0 {
		notice = "Posted for " + strings.Join(posted, ", ") + "."
	}
	if len(held) > 0 {
		problem = "Held: " + strings.Join(held, "; ") + "."
	}
	h.corrFlash(w, r, to, notice, problem)
}

func (h *Hub) savePendingFromBox(w http.ResponseWriter, r *http.Request, course domain.Course, assignmentID int64, to string) {
	picks := r.PostForm["pick"]
	if len(picks) == 0 || assignmentID <= 0 {
		h.corrFlash(w, r, to, "", "Tick at least one student first.")
		return
	}
	var entries []correctionPending
	for _, ref := range picks {
		entries = append(entries, correctionPending{AssignmentID: assignmentID, Assignment: r.PostForm.Get("assignment_name"),
			Ref: ref, Alias: r.PostForm.Get("alias_" + ref)})
	}
	added, err := addPendingCorrections(h.root, course.ID, entries, correctionsToday())
	if err != nil {
		h.corrFlash(w, r, to, "", "Could not save the list; check file access.")
		return
	}
	h.corrFlash(w, r, to, fmt.Sprintf("Saved for your agent: %d. Nothing was changed in Canvas.", added), "")
}

func (h *Hub) trayPaper(w http.ResponseWriter, r *http.Request, config domain.CourseConfig, course domain.Course, assignmentID int64) {
	ref := r.PostForm.Get("ref")
	to := correctionsURL(course.ID, assignmentID, "", ref)
	_, client, err := h.correctionService(config)
	if err != nil {
		h.corrFlash(w, r, to, "", "Could not reach Canvas: "+err.Error())
		return
	}
	ctx, cancel := h.reqCtx()
	defer cancel()
	a, err := workflow.GetAssignment(ctx, client, course.ID, assignmentID)
	if err != nil || a.ID != assignmentID {
		h.corrFlash(w, r, to, "", "Could not confirm that assignment in Canvas.")
		return
	}
	if !assignmentIsMajor(a, groupNames(ctx, client, course.ID)) {
		h.corrFlash(w, r, to, "", "")
		return
	}
	entry := correctionPending{AssignmentID: assignmentID, Assignment: a.Name, Ref: ref, Alias: r.PostForm.Get("alias")}
	if _, err := addPendingCorrections(h.root, course.ID, []correctionPending{entry}, correctionsToday()); err != nil {
		h.corrFlash(w, r, to, "", "Could not save the list; check file access.")
		return
	}
	h.corrFlash(w, r, correctionsURL(course.ID, 0, "", ""), "Saved for your agent. Nothing was changed in Canvas.", "")
}

func (h *Hub) trayMyCall(w http.ResponseWriter, r *http.Request, config domain.CourseConfig, course domain.Course, assignmentID int64, to string) {
	to = correctionsURL(course.ID, 0, "", "")
	svc, _, err := h.correctionService(config)
	if err != nil {
		h.corrFlash(w, r, to, "", "Could not reach Canvas: "+err.Error())
		return
	}
	ctx, cancel := h.reqCtx()
	defer cancel()
	policy, err := svc.CorrectionsPolicy()
	if err != nil {
		h.corrFlash(w, r, to, "", friendlyCorrectionsError(err))
		return
	}
	if strings.TrimSpace(policy.TeacherCall) == "" {
		h.corrFlash(w, r, to, "", correctionsSetupMessage)
		return
	}
	ref, from, score := r.PostForm.Get("ref"), r.PostForm.Get("from"), r.PostForm.Get("to")
	attempt := -1
	if v, err := strconv.Atoi(r.PostForm.Get("attempt")); err == nil {
		attempt = v
	}
	comment := workflow.RenderCorrectionTemplate(policy.TeacherCall, map[string]string{"date": correctionDateLabel(), "from": from, "to": score})
	exp := &workflow.SubmissionExpected{EnteredScore: score}
	if attempt >= 0 {
		exp.Attempt = &attempt
	}
	report, err := svc.SetSubmission(ctx, workflow.SetSubmissionInput{Course: course.Nickname, AssignmentID: assignmentID,
		Rows: []workflow.SubmissionRow{{Student: ref, Comment: comment, Expected: exp}}})
	alias := r.PostForm.Get("alias")
	if err != nil {
		h.corrFlash(w, r, to, "", "Held for "+alias+": "+err.Error())
		return
	}
	for _, dr := range report.Rows {
		if dr.Status == "changed" || dr.Status == "nothing" {
			h.corrFlash(w, r, to, "Noted for "+alias+": the score stays as you entered it.", "")
			return
		}
		reason := dr.Reason
		if reason == "" {
			reason = "Canvas did not accept it"
		}
		h.corrFlash(w, r, to, "", "Held for "+alias+": "+reason)
		return
	}
	h.corrFlash(w, r, to, "", "Held for "+alias+": Canvas did not answer for that student.")
}

// --- pending Major corrections (context/courses/<id>/corrections.md) ---

const pendingHeader = "# Pending Major corrections\n\nThese students handed in paper corrections on a Major. Settle each score with the teacher, post it, then remove the entry.\n\nFormat: - assignment id | assignment | student ref | alias | date ticked\n\n"

func pendingRelPath(courseID int64) string {
	return fmt.Sprintf("context/courses/%d/corrections.md", courseID)
}

func cleanPendingField(s string) string {
	s = strings.NewReplacer("|", "/", "\r", " ", "\n", " ").Replace(s)
	return strings.TrimSpace(s)
}

func parsePendingLine(line string) (correctionPending, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "- ") {
		return correctionPending{}, false
	}
	parts := strings.Split(strings.TrimPrefix(line, "- "), " | ")
	if len(parts) != 5 {
		return correctionPending{}, false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || id <= 0 {
		return correctionPending{}, false
	}
	return correctionPending{AssignmentID: id, Assignment: strings.TrimSpace(parts[1]), Ref: strings.TrimSpace(parts[2]),
		Alias: strings.TrimSpace(parts[3]), Date: strings.TrimSpace(parts[4])}, true
}

func readPendingText(root string, courseID int64) (string, string, error) {
	p, err := workspace.ResolveTeacherPath(root, pendingRelPath(courseID))
	if err != nil {
		return "", "", err
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return p, "", nil
	}
	return p, string(b), err
}

func readPendingCorrections(root string, courseID int64) ([]correctionPending, string) {
	_, text, err := readPendingText(root, courseID)
	if err != nil {
		return nil, "Could not read the saved Major corrections."
	}
	var out []correctionPending
	for _, line := range strings.Split(text, "\n") {
		if p, ok := parsePendingLine(line); ok {
			out = append(out, p)
		}
	}
	return out, ""
}

func formatPendingLine(p correctionPending, date string) string {
	return fmt.Sprintf("- %d | %s | %s | %s | %s", p.AssignmentID, cleanPendingField(p.Assignment), cleanPendingField(p.Ref), cleanPendingField(p.Alias), date)
}

// addPendingCorrections appends entries that are not already saved and
// returns how many were new.
func addPendingCorrections(root string, courseID int64, entries []correctionPending, now time.Time) (int, error) {
	p, text, err := readPendingText(root, courseID)
	if err != nil {
		return 0, err
	}
	if text == "" {
		text = pendingHeader
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if e, ok := parsePendingLine(line); ok {
			seen[fmt.Sprintf("%d|%s", e.AssignmentID, e.Ref)] = true
		}
	}
	added := 0
	for _, e := range entries {
		key := fmt.Sprintf("%d|%s", e.AssignmentID, cleanPendingField(e.Ref))
		if e.AssignmentID <= 0 || cleanPendingField(e.Ref) == "" || seen[key] {
			continue
		}
		seen[key] = true
		text += formatPendingLine(e, now.Format("2006-01-02")) + "\n"
		added++
	}
	if added == 0 {
		return 0, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return 0, err
	}
	return added, os.WriteFile(p, []byte(text), 0o644)
}

func removePendingCorrection(root string, courseID, assignmentID int64, ref string) bool {
	p, text, err := readPendingText(root, courseID)
	if err != nil || text == "" {
		return false
	}
	var keep []string
	removed := false
	for _, line := range strings.Split(text, "\n") {
		if e, ok := parsePendingLine(line); ok && e.AssignmentID == assignmentID && e.Ref == ref {
			removed = true
			continue
		}
		keep = append(keep, line)
	}
	if !removed {
		return false
	}
	return os.WriteFile(p, []byte(strings.Join(keep, "\n")), 0o644) == nil
}
