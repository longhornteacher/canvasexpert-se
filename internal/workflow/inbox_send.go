package workflow

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/workspace"
)

// InboxSendOptions describes a fresh Canvas Inbox message from the teacher to
// students of one configured course. Recipients are student refs or saved
// aliases, never names or email addresses.
type InboxSendOptions struct {
	Course   string
	Students []string
	Subject  string
	Body     string
}

type InboxSendResult struct {
	Status        string   `json:"status"`
	Course        string   `json:"course"`
	Recipients    int      `json:"recipients"`
	Conversations []string `json:"conversations,omitempty"`
	Note          string   `json:"note,omitempty"`
}

const inboxSubjectLimit = 255

// InboxSend starts a new conversation with each named student. Each student
// gets a private conversation (group_conversation=false), so recipients never
// see one another. The Canvas request carries only recipients, subject, body
// and the course context; no attachments or media can be supplied.
func (s *Service) InboxSend(ctx context.Context, options InboxSendOptions) (InboxSendResult, error) {
	subject := strings.TrimSpace(options.Subject)
	if subject == "" {
		return InboxSendResult{}, errors.New("subject must not be empty")
	}
	if len([]rune(subject)) > inboxSubjectLimit {
		return InboxSendResult{}, fmt.Errorf("subject must be %d characters or fewer", inboxSubjectLimit)
	}
	if strings.TrimSpace(options.Body) == "" {
		return InboxSendResult{}, errors.New("body must not be empty")
	}
	if len(options.Students) == 0 {
		return InboxSendResult{}, errors.New("name at least one student by student_ref or alias")
	}
	course, err := s.Course(options.Course)
	if err != nil {
		return InboxSendResult{}, err
	}
	store, err := workspace.OpenStudents(s.Root)
	if err != nil {
		return InboxSendResult{}, err
	}
	origin := s.Client.Origin()
	var enrollments []inboxEnrollment
	if err = s.Client.List(ctx, fmt.Sprintf("/api/v1/courses/%d/enrollments?type[]=StudentEnrollment&per_page=100", course.ID), &enrollments); err != nil {
		return InboxSendResult{}, fmt.Errorf("read the course roster before sending: %w", err)
	}
	enrolled := map[int64]bool{}
	for _, enrollment := range enrollments {
		id := enrollment.UserID
		if id == 0 {
			id = enrollment.User.ID
		}
		if id > 0 {
			enrolled[id] = true
		}
	}
	var recipients []string
	var problems []string
	seen := map[int64]bool{}
	for _, name := range options.Students {
		student, ok := inboxStudent(store, origin, strings.TrimSpace(name))
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%q is not a known student_ref or alias", name))
		case !enrolled[student.UserID]:
			problems = append(problems, fmt.Sprintf("%s is not an enrolled student in %s", student.Ref, course.Nickname))
		case !seen[student.UserID]:
			seen[student.UserID] = true
			recipients = append(recipients, fmt.Sprintf("%d", student.UserID))
		}
	}
	if len(problems) > 0 {
		return InboxSendResult{}, fmt.Errorf("nothing was sent: %s", strings.Join(problems, "; "))
	}
	payload := map[string]any{
		"recipients":         recipients,
		"subject":            subject,
		"body":               options.Body,
		"context_code":       fmt.Sprintf("course_%d", course.ID),
		"group_conversation": false,
		"force_new":          true,
		"mode":               "sync",
	}
	var response []struct {
		ID int64 `json:"id"`
	}
	err = s.Client.WriteAccepted(ctx, http.MethodPost, "/api/v1/conversations", payload, &response)
	if err != nil {
		var canvasErr *canvas.Error
		if errors.As(err, &canvasErr) && canvasErr.Uncertain {
			return InboxSendResult{}, errors.New("send outcome is uncertain; check the sent scope with inbox_list before retrying")
		}
		return InboxSendResult{}, err
	}
	result := InboxSendResult{Status: "completed", Course: course.Nickname, Recipients: len(recipients)}
	for _, conversation := range response {
		if conversation.ID > 0 {
			result.Conversations = append(result.Conversations, inboxRef(origin, conversation.ID, "conversation"))
		}
	}
	if len(result.Conversations) == 0 {
		result.Note = "Canvas accepted the message but did not return conversation refs; do not retry it. Check the sent scope with inbox_list."
	}
	return result, nil
}

// inboxStudent resolves a student_ref first, then a saved alias (unique
// case-insensitively; an ambiguous alias is not accepted).
func inboxStudent(store *workspace.StudentStore, origin, name string) (workspace.Student, bool) {
	if name == "" {
		return workspace.Student{}, false
	}
	if student, err := store.Resolve(origin, name); err == nil {
		return student, true
	}
	var found workspace.Student
	matches := 0
	for _, row := range store.Rows {
		if row.Instance == origin && strings.EqualFold(row.Alias, name) {
			found = row
			matches++
		}
	}
	return found, matches == 1
}
