package workflow

import (
	"context"
	"fmt"
	"html"
	"path/filepath"
	"strings"

	"canvasexpertse/internal/domain"
)

// quizReadAloud pins the verified recording and its stimulus in the quiz
// sidecar before the first Canvas write, so a resume uses the same file and
// passage.
type quizReadAloud struct {
	FileID     int64  `json:"file_id"`
	StimulusID string `json:"stimulus_id"`
}

// readAloudStimulus is the id of the STIMULUS whose prompt holds the marker.
func (q *QuizForge) readAloudStimulus() string {
	for _, it := range q.Items {
		if it.Type == "STIMULUS" && strings.Contains(it.Prompt, domain.ReadAloudMarker) {
			return it.ID
		}
	}
	return ""
}

// validateReadAloud checks the marker and receipt path without reading the
// receipt or contacting Canvas.
func (q *QuizForge) validateReadAloud(ref string) error {
	count := strings.Count(q.Instructions, domain.ReadAloudMarker)
	for _, t := range q.Tiers {
		count += strings.Count(t.Supports, domain.ReadAloudMarker)
	}
	for _, it := range q.Items {
		count += strings.Count(it.Prompt, domain.ReadAloudMarker) + strings.Count(it.Header, domain.ReadAloudMarker)
	}
	if ref == "" {
		if count > 0 {
			return fmt.Errorf("%s requires metadata.canvas.read_aloud_receipt", domain.ReadAloudMarker)
		}
		return nil
	}
	if err := domain.ValidateReadAloudReceiptPath(ref); err != nil {
		return fmt.Errorf("metadata.canvas.%v", err)
	}
	stim := q.readAloudStimulus()
	want := fmt.Errorf("metadata.canvas.read_aloud_receipt requires exactly one standalone %s comment on its own line directly above the full passage in the prompt of a STIMULUS that a question names in stimulus_id", domain.ReadAloudMarker)
	if count != 1 || stim == "" {
		return want
	}
	linked := false
	for _, it := range q.Items {
		if it.Type == "STIMULUS" && it.ID == stim && !domain.HasStandaloneReadAloudMarker(it.Prompt) {
			return want
		}
		linked = linked || (it.Type != "STIMULUS" && it.StimulusID == stim)
	}
	if !linked {
		return want
	}
	return nil
}

// bindReadAloud replaces the marker in the stimulus with player.
func (q *QuizForge) bindReadAloud(stimulusID, player string) {
	for i := range q.Items {
		if it := &q.Items[i]; it.Type == "STIMULUS" && it.ID == stimulusID {
			it.Prompt = strings.Replace(it.Prompt, domain.ReadAloudMarker, player, 1)
		}
	}
}

// prepareQuizReadAloud checks the local receipt against the pinned recording,
// verifies the live course file, pins it in rec and binds the player into q.
// It returns a held message when the draft no longer matches the started quiz.
// It writes nothing to Canvas.
func (s *Service) prepareQuizReadAloud(ctx context.Context, q *QuizForge, ref string, courseID int64, rec *quizSidecar) (string, error) {
	pinned := rec.ReadAloud
	if ref == "" {
		if pinned != nil {
			return fmt.Sprintf("this quiz was started with a read-aloud recording (Canvas file %d) above passage %s; restore metadata.canvas.read_aloud_receipt and the marker before resuming", pinned.FileID, pinned.StimulusID), nil
		}
		return "", nil
	}
	receipt, err := assignmentReadAloudReceipt(s.Root, ref)
	if err != nil {
		return "", err
	}
	stim := q.readAloudStimulus()
	if pinned != nil && (pinned.FileID != receipt.File.ID || pinned.StimulusID != stim) {
		return fmt.Sprintf("read_aloud_receipt %q or its passage differs from the quiz already started (Canvas file %d above passage %s); restore the original before resuming", ref, pinned.FileID, pinned.StimulusID), nil
	}
	if pinned == nil && (rec.AssignmentID > 0 || rec.Creating != "") {
		return fmt.Sprintf("this quiz was started without a read-aloud recording, so read_aloud_receipt %q cannot be added on resume; remove it, or delete the quiz in Canvas and push again", ref), nil
	}
	if err = s.verifyAssignmentReadAloud(ctx, ref, receipt, courseID); err != nil {
		return "", err
	}
	rec.ReadAloud = &quizReadAloud{FileID: receipt.File.ID, StimulusID: stim}
	q.bindReadAloud(stim, readAloudPlayer(s.Client.Origin(), courseID, receipt.File.ID))
	return "", nil
}

// reviewQuizReadAloud shows the recording in place in an offline review and
// returns the fact identifying it.
func reviewQuizReadAloud(root string, q *QuizForge, ref string) (ReviewFact, error) {
	receipt, err := assignmentReadAloudReceipt(root, ref)
	if err != nil {
		return ReviewFact{}, err
	}
	file := filepath.Base(filepath.FromSlash(strings.ReplaceAll(receipt.SourcePath, "\\", "/")))
	stim := q.readAloudStimulus()
	q.bindReadAloud(stim, "<p>"+readAloudLabel+"</p>\n<p>[MP3 player for "+html.EscapeString(file)+"]</p>")
	return fact("Read-aloud recording", fmt.Sprintf("%s (Canvas file %d) · above passage %s · %s", file, receipt.File.ID, stim, ref)), nil
}
