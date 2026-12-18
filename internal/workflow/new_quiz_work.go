package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"canvasexpertse/internal/canvas"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/render"
	"canvasexpertse/internal/workspace"
)

type quizReportProgress struct {
	WorkflowState string `json:"workflow_state"`
	Results       struct {
		URL string `json:"url"`
	} `json:"results"`
}
type quizReportRow struct {
	Student struct {
		ID          int64  `json:"id"`
		Attempt     int    `json:"attempt"`
		SubmittedAt string `json:"submitted_at"`
	} `json:"student_data"`
	Responses []struct {
		ItemID   json.Number     `json:"item_id"`
		ItemType string          `json:"item_type"`
		Answer   json.RawMessage `json:"answer"`
		Score    *json.Number    `json:"score"`
	} `json:"item_responses"`
}

// writtenQuizItem is one entry of the New Quizzes items list. Canvas nests the
// question type and body under "entry"; the outer id is the quiz-entry id and
// entry.id is the item id, so either may be the id other reports use.
type writtenQuizItem struct {
	ID     json.Number `json:"id"`
	Points json.Number `json:"points_possible"`
	Entry  struct {
		ID   json.Number `json:"id"`
		Type string      `json:"interaction_type_slug"`
		Body string      `json:"item_body"`
	} `json:"entry"`
	Type string `json:"-"`
	Body string `json:"-"`
}
type newQuizRow struct {
	Attempt        int
	SubmittedAt    string
	Responses      []domain.WrittenResponse
	Files          []domain.WrittenFile
	FileItemIDs    []string
	AutoScored     *domain.AutoScored
	AutoScoredNote string
}

// newQuizResponses reads Canvas's Student Analysis report and joins only the
// requested assignment's written items. The signed result file is fetched by
// the Canvas client's credential-free Download path.
func newQuizResponses(ctx context.Context, c *canvas.Client, courseID, assignmentID int64) (map[int64]newQuizRow, []domain.WrittenItem, error) {
	rows, err := readStudentAnalysis(ctx, c, courseID, assignmentID)
	if err != nil {
		return nil, nil, err
	}
	var items []writtenQuizItem
	if err = c.List(ctx, fmt.Sprintf("/api/quiz/v1/courses/%d/quizzes/%d/items?per_page=100", courseID, assignmentID), &items); err != nil {
		return nil, nil, err
	}
	prompts := map[string]writtenQuizItem{}
	fileItemIDs := []string{}
	var autoItems []writtenQuizItem
	var written []domain.WrittenItem
	for _, item := range items {
		item.Type, item.Body = item.Entry.Type, item.Entry.Body
		typ := strings.ToLower(item.Type)
		points, pointsErr := domain.ParseDecimal(item.Points.String())
		if typ != "essay" && typ != "file-upload" && typ != "file_upload" {
			if pointsErr == nil && points.Sign() > 0 {
				autoItems = append(autoItems, item)
			}
		} else if pointsErr == nil {
			written = append(written, domain.WrittenItem{ItemID: item.ID.String(), EntryID: item.Entry.ID.String(), Type: typ, Prompt: render.HTMLText(item.Body), Points: points})
		}
		for _, id := range []json.Number{item.ID, item.Entry.ID} {
			if id == "" {
				continue
			}
			prompts[id.String()] = item
			if typ == "file-upload" || typ == "file_upload" {
				fileItemIDs = append(fileItemIDs, id.String())
			}
		}
	}
	out := map[int64]newQuizRow{}
	for _, row := range rows {
		if row.Student.ID <= 0 || row.Student.Attempt < 1 {
			continue
		}
		entry := out[row.Student.ID]
		if entry.Attempt != 0 && row.Student.Attempt < entry.Attempt {
			continue
		}
		if entry.Attempt != row.Student.Attempt {
			entry = newQuizRow{}
		}
		entry.Attempt, entry.SubmittedAt = row.Student.Attempt, row.Student.SubmittedAt
		entry.FileItemIDs = append([]string(nil), fileItemIDs...)
		entry.AutoScored, entry.AutoScoredNote = autoScoredTotal(autoItems, row)
		covered := map[string]bool{}
		type orphan struct {
			id, answer string
		}
		var orphans []orphan
		for _, response := range row.Responses {
			id := response.ItemID.String()
			item, ok := prompts[id]
			if !ok {
				if strings.ToLower(response.ItemType) == "essay" {
					var answer string
					if len(response.Answer) > 0 && string(response.Answer) != "null" {
						_ = json.Unmarshal(response.Answer, &answer)
					}
					if strings.TrimSpace(render.HTMLText(answer)) != "" {
						orphans = append(orphans, orphan{id, answer})
					}
				}
				continue
			}
			if !ok || (strings.ToLower(item.Type) != "essay" && strings.ToLower(item.Type) != "file-upload" && strings.ToLower(item.Type) != "file_upload") {
				continue
			}
			var answer string
			if len(response.Answer) > 0 && string(response.Answer) != "null" {
				_ = json.Unmarshal(response.Answer, &answer)
			}
			if strings.ToLower(item.Type) == "file-upload" || strings.ToLower(item.Type) == "file_upload" {
				if answer != "" {
					entry.Files = append(entry.Files, domain.WrittenFile{ItemID: id, Name: answer, Status: "not-retrieved", Reason: "native file result unavailable"})
				}
				continue
			}
			if strings.TrimSpace(render.HTMLText(answer)) != "" {
				covered[item.ID.String()] = true
			}
			entry.Responses = append(entry.Responses, domain.WrittenResponse{ItemID: id, Prompt: render.HTMLText(item.Body), Type: "essay", HTML: answer, Text: render.HTMLText(answer)})
		}
		// A question edited after this attempt was submitted leaves the
		// attempt's answer under the earlier item ID, while the report may still
		// carry an empty row for the current item. When the answers under unknown
		// IDs and the current essay items without an answer are the same in
		// number, they pair in quiz order and replace those empty rows.
		var open []writtenQuizItem
		for _, item := range items {
			if strings.ToLower(item.Entry.Type) == "essay" && !covered[item.ID.String()] {
				open = append(open, item)
			}
		}
		if len(orphans) > 0 && len(orphans) == len(open) {
			for i, o := range orphans {
				item := open[i]
				kept := entry.Responses[:0]
				for _, old := range entry.Responses {
					if old.ItemID != item.ID.String() && old.ItemID != item.Entry.ID.String() {
						kept = append(kept, old)
					}
				}
				entry.Responses = kept
				entry.Responses = append(entry.Responses, domain.WrittenResponse{ItemID: item.ID.String(), QuizItemID: o.id, Prompt: render.HTMLText(item.Entry.Body), Type: "essay", HTML: o.answer, Text: render.HTMLText(o.answer)})
			}
		}
		out[row.Student.ID] = entry
	}
	return out, written, nil
}

// autoScoredTotal sums one report row's auto-scored items. Any item without a
// numeric score leaves the total unknown rather than guessed.
func autoScoredTotal(items []writtenQuizItem, row quizReportRow) (*domain.AutoScored, string) {
	if len(items) == 0 {
		return nil, ""
	}
	scores := map[string]string{}
	for _, response := range row.Responses {
		if response.Score != nil {
			scores[response.ItemID.String()] = response.Score.String()
		}
	}
	earned, possible := new(big.Rat), new(big.Rat)
	missing := 0
	for _, item := range items {
		score, ok := scores[item.ID.String()]
		if !ok {
			score, ok = scores[item.Entry.ID.String()]
		}
		d, e := domain.ParseDecimal(score)
		if !ok || e != nil {
			missing++
			continue
		}
		earned.Add(earned, d.Rat())
		possible.Add(possible, domain.MustDecimal(item.Points.String()).Rat())
	}
	if missing > 0 {
		return nil, fmt.Sprintf("%d of %d auto-scored items have no score in Canvas's report", missing, len(items))
	}
	return &domain.AutoScored{Earned: domain.RoundRat(earned, 2), Possible: domain.RoundRat(possible, 2), Items: len(items)}, ""
}

// downloadNewQuizFiles saves each answer file under the per-file limit; one
// file's failure never stops the others or later students. grading is the
// attempt's current quiz result when the file read saw it for the
// submission's own quiz session, so the pull needs no second read for it.
func (s *Service) downloadNewQuizFiles(ctx context.Context, sessions *quizSessions, relDir, studentRef string, userID int64, courseID, assignmentID int64, attempt int, row newQuizRow, participantSessionID, quizSessionID string) (written []domain.WrittenFile, grading *canvas.NewQuizGrading) {
	var read canvas.NewQuizFilesRead
	var err error
	if len(row.FileItemIDs) == 0 {
		err = &canvas.Error{Kind: "validation"}
	} else if session, e := sessions.get(ctx, s, courseID, assignmentID); e != nil {
		err = e
	} else {
		read, err = session.Files(ctx, userID, attempt, sliceSet(row.FileItemIDs), participantSessionID, quizSessionID)
	}
	if err != nil {
		for i := range row.Files {
			row.Files[i].Status = "not-retrieved"
			row.Files[i].Reason = unavailable(err.Error())
		}
		return row.Files, nil
	}
	files := read.Files
	if participantSessionID != "" {
		grading = read.Result
	}
	return s.saveAndMergeNewQuizFiles(ctx, relDir, studentRef, attempt, row.Files, files), grading
}

func (s *Service) saveAndMergeNewQuizFiles(ctx context.Context, relDir, studentRef string, attempt int, existing []domain.WrittenFile, files []canvas.NewQuizFile) []domain.WrittenFile {
	result := append([]domain.WrittenFile(nil), existing...)
	used := make([]bool, len(result))
	seenItem := map[string]bool{}
	nameCounts := map[string]int{}
	for _, f := range files {
		seenItem[f.ItemID] = true
		base := workspace.SafeFilename(path.Base(strings.ReplaceAll(f.Name, "\\", "/")))
		nameCounts[base]++
		item := s.saveNewQuizFile(ctx, relDir, studentRef, attempt, f, nameCounts[base])
		replaced := false
		for i, old := range result {
			if !used[i] && old.ItemID == f.ItemID && old.Name == f.Name {
				result[i], used[i], replaced = item, true, true
				break
			}
		}
		if !replaced {
			result = append(result, item)
			used = append(used, true)
		}
	}
	if len(seenItem) > 0 {
		kept := result[:0]
		for i, f := range result {
			if !used[i] && seenItem[f.ItemID] {
				continue
			}
			kept = append(kept, f)
		}
		result = kept
	}
	return result
}

// saveNewQuizFile saves one answer file. A positive declared size is checked
// exactly; size 0 means Canvas did not say, and only the per-file limit
// applies while streaming.
func (s *Service) saveNewQuizFile(ctx context.Context, relDir, studentRef string, attempt int, f canvas.NewQuizFile, duplicate int) domain.WrittenFile {
	item := domain.WrittenFile{ItemID: f.ItemID, Name: f.Name, Size: f.Size, Status: "not-retrieved"}
	if f.URL == "" {
		item.Reason = unavailable("Canvas did not return a download address for it")
		return item
	}
	if f.Size >= maxStudentUpload {
		item.Reason = unavailable(fmt.Sprintf("Canvas reports %d bytes; files must be under %s. Open it in SpeedGrader", f.Size, studentUploadLimitText()))
		return item
	}
	base := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
	name := workspace.SafeFilename(base)
	dir := filepath.Join(relDir, "students", studentRef, "files", fmt.Sprintf("attempt-%d", attempt))
	for n := duplicate; ; n++ {
		if n < 1 {
			n = 1
		}
		candidate := name
		if n > 1 {
			ext := filepath.Ext(name)
			candidate = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext)
		}
		rel := filepath.Join(dir, candidate)
		dest, e := workspace.ConstrainPath(s.Root, rel)
		if e != nil {
			item.Reason = unavailable("no safe place in UserInstall to save it")
			return item
		}
		st, e := os.Stat(dest)
		if os.IsNotExist(e) {
			item.Path = filepath.ToSlash(rel)
			break
		}
		if e == nil && f.Size > 0 && st.Size() == f.Size {
			item.Path = filepath.ToSlash(rel)
			item.Status = "downloaded"
			return item
		}
	}
	dest, e := workspace.ConstrainPath(s.Root, filepath.FromSlash(item.Path))
	fail := func(why string) domain.WrittenFile {
		item.Path = ""
		item.Reason = unavailable(why)
		return item
	}
	if e != nil {
		return fail("no safe place in UserInstall to save it")
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
		return fail("its folder could not be created in UserInstall")
	}
	partial := dest + ".partial"
	out, e := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fail("a temporary file could not be created in UserInstall")
	}
	limit := maxStudentUpload - 1
	if f.Size > 0 {
		limit = f.Size // a declared size is never exceeded
	}
	n, e := s.Client.DownloadUnauthenticatedLimited(ctx, f.URL, out, limit)
	if closeErr := out.Close(); e == nil && closeErr != nil {
		e = &canvas.Error{Kind: "local"}
	}
	why := ""
	var ce *canvas.Error
	switch {
	case f.Size > 0 && errors.As(e, &ce) && ce.Kind == "too_large":
		why = fmt.Sprintf("Canvas sent more than the %d bytes it declared", f.Size)
	case e != nil:
		why = downloadFailure(e)
	case f.Size > 0 && n != f.Size:
		why = fmt.Sprintf("Canvas declared %d bytes but sent %d", f.Size, n)
	}
	if why == "" && os.Rename(partial, dest) != nil {
		why = "the original could not be saved in UserInstall"
	}
	if why != "" {
		_ = os.Remove(partial)
		return fail(why)
	}
	item.Size = n
	item.Status = "downloaded"
	item.Reason = ""
	return item
}
func sliceSet(ids []string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func unsupportedNewQuizSubmission(s Submission) string {
	if s.Excused {
		return "excused work skipped"
	}
	if s.AssignmentVisible != nil && !*s.AssignmentVisible {
		return "work not currently assigned to student"
	}
	if s.SubmittedAt == nil || s.Attempt < 1 {
		return "missing work has no actual submission; no automatic zero"
	}
	return ""
}

func canvasAPIPath(c *canvas.Client, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid Canvas report URL")
	}
	base, _ := url.Parse(c.Origin())
	if u.IsAbs() {
		if !strings.EqualFold(u.Scheme, base.Scheme) || !strings.EqualFold(u.Host, base.Host) {
			return "", fmt.Errorf("report progress URL is outside Canvas")
		}
	} else {
		u = base.ResolveReference(u)
	}
	if !strings.HasPrefix(u.Path, "/api/") {
		return "", fmt.Errorf("invalid Canvas report progress path")
	}
	return u.String(), nil
}
