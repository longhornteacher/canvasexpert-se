package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"canvasexpertse/internal/workspace"
)

const readAloudLabel = "Listen to this passage"

func assignmentReadAloudReceipt(root, ref string) (CourseUploadReceipt, error) {
	var receipt CourseUploadReceipt
	rel := strings.TrimPrefix(strings.ReplaceAll(ref, "\\", "/"), "courses/")
	courses, err := workspace.ConstrainPath(root, "courses")
	path := ""
	if err == nil {
		path, err = workspace.ConstrainPath(courses, rel)
	}
	if err == nil {
		var data []byte
		data, err = os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(data, &receipt)
		}
	}
	if err != nil || receipt.Schema != 1 || receipt.Kind != "course-file" {
		return receipt, fmt.Errorf("read_aloud_receipt %q is missing, unreadable, or invalid; use the receipt from upload-file with course access", ref)
	}
	if receipt.Status != "completed" || receipt.File.ID <= 0 || receipt.Instance == "" || receipt.CourseID <= 0 {
		return receipt, fmt.Errorf("read_aloud_receipt %q does not record a completed upload; finish upload-file and reuse its completed receipt", ref)
	}
	if !strings.EqualFold(filepath.Ext(receipt.SourcePath), ".mp3") || !mp3ContentType(receipt.File.ContentType) {
		return receipt, fmt.Errorf("read_aloud_receipt %q must identify a Canvas audio/mpeg upload of an MP3 file; upload the original .mp3", ref)
	}
	if receipt.Access != "course" {
		return receipt, fmt.Errorf("read_aloud_receipt %q does not record course access; upload the MP3 with --access course", ref)
	}
	return receipt, nil
}

func mp3ContentType(value string) bool {
	contentType, _, err := mime.ParseMediaType(value)
	return err == nil && contentType == "audio/mpeg"
}

func (s *Service) verifyAssignmentReadAloud(ctx context.Context, ref string, receipt CourseUploadReceipt, courseID int64) error {
	if receipt.Instance != s.Client.Origin() || receipt.CourseID != courseID {
		return fmt.Errorf("read_aloud_receipt %q belongs to a different Canvas instance or course; upload the MP3 to the assignment's course and use that receipt", ref)
	}
	file, folder, err := s.readCourseAssetWithFolder(ctx, courseID, receipt.File.ID)
	if err != nil || !fileAccessMatches(file, "course") || !fileUploadReady(file) || !mp3ContentType(file.ContentType) {
		return fmt.Errorf("read_aloud_receipt %q refers to file %d, which Canvas did not confirm as a course-accessible MP3; check the file and its access or upload the MP3 again", ref, receipt.File.ID)
	}
	// Canvas can restrict a published file through a locked parent folder.
	seen := make(map[int64]bool)
	for err == nil && !seen[folder.ID] && !folder.Locked && folder.LockAt == "" && folder.UnlockAt == "" {
		if folder.ParentID == 0 {
			return nil
		}
		seen[folder.ID] = true
		folder, err = s.assetFolder(ctx, courseID, folder.ParentID)
	}
	return fmt.Errorf("read_aloud_receipt %q refers to file %d in an unverified or locked course folder; choose a course-accessible folder and upload the MP3 there", ref, receipt.File.ID)
}

// readAloudPlayer is the labeled player for a verified course MP3. An
// assignment description uses a course-relative path (origin ""); a New Quiz
// stimulus needs the full Canvas origin, as the Collab probe used.
func readAloudPlayer(origin string, courseID, fileID int64) string {
	return `<p id="read-aloud-label">` + readAloudLabel + "</p>\n" + fmt.Sprintf(`<audio controls="" aria-label="%s" src="%s/courses/%d/files/%d/download?download_frd=1"></audio>`, readAloudLabel, origin, courseID, fileID)
}

// Canvas adds a file verifier to the URL on save. Accept that rewrite only on
// our generated player, leaving the rest of the description for the normal
// recovery comparison. The verifier never enters intended or saved HTML.
func removeReadAloudVerifier(source, player string) string {
	const closing = `"></audio>`
	prefix := strings.TrimSuffix(player, closing)
	withVerifier := regexp.MustCompile(regexp.QuoteMeta(prefix) + `&amp;verifier=[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}` + closing)
	if match := withVerifier.FindStringIndex(source); match != nil {
		return source[:match[0]] + player + source[match[1]:]
	}
	return source
}
