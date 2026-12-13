package localui

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workflow"
	"canvasexpertse/internal/workspace"
)

const scoringLocksPath = "/scoring-locks"

type scoringLockStudent struct {
	ID      int64
	Attempt int
	Name    string
}

type scoringLockRow struct {
	workspace.ScoringLock
	Course, Assignment, Student string
	CanvasGrade                 string
}
type scoringLockOption struct {
	ID        int64
	Name, Due string
}

type scoringLocksPageData struct {
	Appearance              appearanceData
	Secret, Message, Notice string
	Courses                 []domain.Course
	CourseID                int64
	AssignmentID            string
	Assignment              workflow.Assignment
	Origin                  string
	Students                []scoringLockStudent
	Rows                    []scoringLockRow
	Options                 []scoringLockOption
	PickerMessage           string
}

func init() {
	register(page{
		Path: scoringLocksPath, Methods: []string{http.MethodGet, http.MethodPost},
		Template: "scoring_locks", Scripts: []string{"appearance.js"},
		Nav: []navSlot{{Primary: "Students", Label: "Protected grades", Order: 23}}, Unlocked: true, Handle: (*Hub).scoringLocksPage,
	})
}

func (h *Hub) scoringLocksPage(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if h.needWorkspace(w) {
		h.mu.Unlock()
		return
	}
	if r.Method == http.MethodPost {
		h.saveScoringLock(w, r)
		h.mu.Unlock()
		return
	}
	message, notice := h.takeFlash()
	h.mu.Unlock()
	data := scoringLocksPageData{Appearance: appearanceFor(h.root, h.secret), Secret: h.secret, Message: message, Notice: notice}
	config, err := h.scoringLockConfig()
	if err != nil {
		data.Message = err.Error()
	}
	data.Courses = config.Courses
	rawCourse := r.URL.Query().Get("course")
	data.CourseID, _ = strconv.ParseInt(rawCourse, 10, 64)
	data.AssignmentID = r.URL.Query().Get("assignment")
	if rawCourse != "" {
		course, ok := scoringLockCourse(config.Courses, data.CourseID)
		if !ok || data.CourseID <= 0 {
			data.Message = "choose one of your saved courses"
		} else if data.AssignmentID == "" {
			data.Options, err = h.scoringLockOptions(r.Context(), config.Instance, course)
			if err != nil {
				data.PickerMessage = "Could not load assignments from Canvas. Enter an assignment ID below."
			}
		}
	}
	locks, err := workspace.ReadScoringLocks(h.root)
	if err != nil {
		data.Message = err.Error()
		h.render(w, http.StatusServiceUnavailable, tmpl("scoring_locks"), data)
		return
	}
	var submissions map[int64]workflow.Submission
	if data.AssignmentID != "" {
		if submissions, err = h.scoringLockAssignment(config, &data); err != nil {
			data.Message = err.Error()
		}
	}
	roster, _ := workspace.OpenStudents(h.root)
	knownStudents := map[string]workspace.Student{}
	if roster != nil {
		for _, student := range roster.Rows {
			knownStudents[workspace.ContactKey(student)] = student
		}
	}
	for i := range data.Students {
		student := &data.Students[i]
		key := workspace.ContactKey(workspace.Student{Instance: data.Origin, UserID: student.ID})
		student.Name = scoringLockName(student.Name, knownStudents[key].Alias)
	}
	for _, lock := range locks.Rows {
		row := scoringLockRow{ScoringLock: lock, Course: fmt.Sprintf("Course %d", lock.CourseID), Assignment: fmt.Sprintf("Assignment %d", lock.AssignmentID), Student: fmt.Sprintf("Student %d", lock.UserID)}
		if course, ok := scoringLockCourse(config.Courses, lock.CourseID); ok {
			row.Course = course.Nickname
		}
		key := workspace.ContactKey(workspace.Student{Instance: lock.Origin, UserID: lock.UserID})
		student, known := knownStudents[key]
		if known {
			row.Student = scoringLockName(student.Name, student.Alias)
		}
		if data.Origin == lock.Origin && data.CourseID == lock.CourseID && data.Assignment.ID == lock.AssignmentID {
			row.Assignment = data.Assignment.Name
			if sub, ok := submissions[lock.UserID]; ok {
				row.Student = scoringLockName(sub.User.Name, student.Alias)
				row.CanvasGrade = liveScoringLockGrade(sub)
			}
		}
		data.Rows = append(data.Rows, row)
	}
	h.render(w, http.StatusOK, tmpl("scoring_locks"), data)
}

func (h *Hub) scoringLockOptions(ctx context.Context, instance string, course domain.Course) ([]scoringLockOption, error) {
	client, err := h.canvasClient()
	if err != nil {
		return nil, err
	}
	configured, err := canvas.New(instance, "validate-origin-only")
	if err != nil || configured.Origin() != client.Origin() {
		return nil, fmt.Errorf("Canvas origin mismatch")
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	assignments, err := workflow.Assignments(ctx, client, course.ID)
	if err != nil {
		return nil, err
	}
	options := make([]scoringLockOption, 0, len(assignments))
	for _, a := range assignments {
		if a.ID <= 0 || (a.CourseID != 0 && a.CourseID != course.ID) {
			continue
		}
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = "Untitled assignment"
		}
		due := ""
		if a.DueAt != nil {
			due = *a.DueAt
		}
		options = append(options, scoringLockOption{a.ID, name, due})
	}
	sort.SliceStable(options, func(i, j int) bool {
		a, b := strings.ToLower(options[i].Name), strings.ToLower(options[j].Name)
		if a == b {
			return options[i].ID < options[j].ID
		}
		return a < b
	})
	return options, nil
}

func (h *Hub) scoringLockConfig() (domain.CourseConfig, error) {
	config, _, err := h.readConfig()
	if err != nil {
		return config, fmt.Errorf("could not read your saved courses: %w", err)
	}
	return config, nil
}

func scoringLockCourse(courses []domain.Course, id int64) (domain.Course, bool) {
	for _, course := range courses {
		if course.ID == id {
			return course, true
		}
	}
	return domain.Course{}, false
}

func (h *Hub) scoringLockAssignment(config domain.CourseConfig, data *scoringLocksPageData) (map[int64]workflow.Submission, error) {
	assignmentID, err := strconv.ParseInt(data.AssignmentID, 10, 64)
	if err != nil || assignmentID <= 0 {
		return nil, fmt.Errorf("enter the assignment ID shown in Canvas")
	}
	course, ok := scoringLockCourse(data.Courses, data.CourseID)
	if !ok {
		return nil, fmt.Errorf("choose one of your saved courses")
	}
	ctx, cancel := h.reqCtx()
	defer cancel()
	client, assignment, err := h.loadScoringLockAssignment(ctx, config.Instance, course, assignmentID)
	if err != nil {
		return nil, err
	}
	rows, err := workflow.Submissions(ctx, client, data.CourseID, assignmentID, false)
	if err != nil {
		return nil, fmt.Errorf("could not read the assignment roster from Canvas: %w", err)
	}
	data.Origin, data.Assignment = client.Origin(), assignment
	submissions := make(map[int64]workflow.Submission, len(rows))
	for _, sub := range rows {
		if sub.AssignmentID != assignmentID || sub.UserID <= 0 || sub.User.ID != sub.UserID {
			continue
		}
		submissions[sub.UserID] = sub
		data.Students = append(data.Students, scoringLockStudent{ID: sub.UserID, Attempt: sub.Attempt, Name: sub.User.Name})
	}
	sort.Slice(data.Students, func(i, j int) bool { return data.Students[i].Name < data.Students[j].Name })
	return submissions, nil
}

func (h *Hub) loadScoringLockAssignment(ctx context.Context, instance string, course domain.Course, assignmentID int64) (*canvas.Client, workflow.Assignment, error) {
	client, err := h.canvasClient()
	if err != nil {
		return nil, workflow.Assignment{}, err
	}
	configured, err := canvas.New(instance, "validate-origin-only")
	if err != nil || configured.Origin() != client.Origin() {
		return nil, workflow.Assignment{}, fmt.Errorf("%s", workspace.OriginMismatchMessage(instance, client.Origin()))
	}
	assignment, err := workflow.GetAssignment(ctx, client, course.ID, assignmentID)
	if err != nil || assignment.ID != assignmentID || assignment.CourseID != course.ID {
		return nil, assignment, fmt.Errorf("Canvas could not confirm this assignment in the selected course")
	}
	if assignment.Anonymous || assignment.Moderated {
		return nil, assignment, fmt.Errorf("scoring locks cannot be added here for anonymous or moderated grading")
	}
	return client, assignment, nil
}

func scoringLockName(name, alias string) string {
	if alias == "" || alias == name {
		return name
	}
	return name + " (" + alias + ")"
}

func liveScoringLockGrade(sub workflow.Submission) string {
	if sub.Excused {
		return "Excused"
	}
	if sub.EnteredScore != nil {
		return sub.EnteredScore.String()
	}
	if sub.Score == nil && sub.Grade == nil {
		return "Blank"
	}
	return "Entered grade unavailable"
}

func (h *Hub) saveScoringLock(w http.ResponseWriter, r *http.Request) {
	if !h.checkPost(w, r) {
		return
	}
	form := r.PostForm
	courseID, _ := strconv.ParseInt(form.Get("course"), 10, 64)
	assignmentID, _ := strconv.ParseInt(form.Get("assignment"), 10, 64)
	key := workspace.ScoringLockKey{Origin: form.Get("canvas_origin"), CourseID: courseID, AssignmentID: assignmentID}
	to := scoringLocksPath
	if courseID > 0 && assignmentID > 0 {
		to = fmt.Sprintf("%s?course=%d&assignment=%d", scoringLocksPath, courseID, assignmentID)
	}
	var err error
	var notice string
	switch form.Get("action") {
	case "reopen":
		key.UserID, _ = strconv.ParseInt(form.Get("student"), 10, 64)
		key.Attempt, err = strconv.Atoi(form.Get("attempt"))
		if err == nil {
			err = workspace.ReopenScoringLock(h.root, key)
		}
		notice = "Scoring reopened."
	case "lock":
		err = h.recordScoringLock(r, key)
		notice = "Scoring lock saved."
	default:
		err = fmt.Errorf("choose a scoring lock action")
	}
	if err != nil {
		h.redirect(w, r, to, "", err.Error())
		return
	}
	h.redirect(w, r, to, notice, "")
}

func (h *Hub) recordScoringLock(r *http.Request, key workspace.ScoringLockKey) error {
	config, err := h.scoringLockConfig()
	if err != nil {
		return err
	}
	course, ok := scoringLockCourse(config.Courses, key.CourseID)
	if !ok {
		return fmt.Errorf("choose one of your saved courses")
	}
	form := r.PostForm
	user, pickedAttempt, _ := strings.Cut(form.Get("student"), ":")
	key.UserID, _ = strconv.ParseInt(user, 10, 64)
	attempt, err := strconv.Atoi(pickedAttempt)
	if key.AssignmentID <= 0 || key.UserID <= 0 || err != nil || attempt < 0 {
		return fmt.Errorf("choose an assignment and student")
	}
	switch form.Get("scope") {
	case "assignment":
	case "attempt":
		if attempt <= 0 {
			return fmt.Errorf("this student has no submitted attempt to close")
		}
		key.Attempt = attempt
	default:
		return fmt.Errorf("choose whether to close the attempt or make the assignment grade final")
	}
	points, err := domain.ParseDecimal(strings.TrimSpace(form.Get("points")))
	if err != nil || points.Sign() < 0 {
		return fmt.Errorf("enter the final points, including 0 when applicable")
	}
	ctx, cancel := h.reqCtx()
	defer cancel()
	client, assignment, err := h.loadScoringLockAssignment(ctx, config.Instance, course, key.AssignmentID)
	if err != nil {
		return err
	}
	if client.Origin() != key.Origin {
		return fmt.Errorf("the connected Canvas site changed; reload the assignment")
	}
	maximum, err := domain.ParseDecimal(assignment.Points.String())
	if err != nil || maximum.Sign() < 0 {
		return fmt.Errorf("Canvas did not provide the assignment's maximum points")
	}
	sub, err := workflow.GetSubmission(ctx, client, key.CourseID, key.AssignmentID, key.UserID)
	if err != nil || sub.UserID != key.UserID || sub.AssignmentID != key.AssignmentID {
		return fmt.Errorf("Canvas could not confirm this student's submission")
	}
	if key.Attempt != 0 && sub.Attempt != key.Attempt {
		return fmt.Errorf("the student submitted a different attempt; reload the assignment")
	}
	return workspace.SaveScoringLock(h.root, workspace.ScoringLock{ScoringLockKey: key, Points: points, Maximum: maximum})
}
