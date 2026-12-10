package domain

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

const ReadAloudMarker = "<!-- cse:read-aloud -->"

func validateReadAloud(d AssignmentDocument, body string) error {
	if d.ReadAloudReceipt == "" {
		if d.Created != nil && d.Created.ReadAloudFileID > 0 {
			return fmt.Errorf("restore the original read_aloud_receipt to resume this assignment")
		}
		if strings.Contains(body, ReadAloudMarker) {
			return fmt.Errorf("%s requires read_aloud_receipt", ReadAloudMarker)
		}
		return nil
	}
	if d.Operation != "create" || d.BodyFormat != "html" {
		return fmt.Errorf("read_aloud_receipt applies only to assignment creates with body_format: html")
	}
	if err := ValidateReadAloudReceiptPath(d.ReadAloudReceipt); err != nil {
		return err
	}
	if !HasStandaloneReadAloudMarker(body) {
		return fmt.Errorf("read_aloud_receipt requires exactly one standalone %s comment immediately above the passage", ReadAloudMarker)
	}
	return nil
}

// ValidateReadAloudReceiptPath checks that ref is a UserInstall-relative file
// path under courses/ without reaching the file.
func ValidateReadAloudReceiptPath(ref string) error {
	receipt := strings.ReplaceAll(ref, "\\", "/")
	parts := strings.Split(receipt, "/")
	if len(parts) < 2 || parts[0] != "courses" || parts[len(parts)-1] == "." || strings.TrimSpace(receipt) != receipt {
		return fmt.Errorf("read_aloud_receipt must be a UserInstall-relative file path under courses/")
	}
	for _, part := range parts {
		if part == "" || part == ".." || strings.ContainsAny(part, `<>:"|?*`) || strings.IndexFunc(part, func(r rune) bool { return r < 32 }) >= 0 {
			return fmt.Errorf("read_aloud_receipt must be a UserInstall-relative file path under courses/")
		}
	}
	return nil
}

// HasStandaloneReadAloudMarker reports whether body holds exactly one marker,
// alone on its line as an HTML comment, with content after it.
func HasStandaloneReadAloudMarker(body string) bool {
	if strings.Count(body, ReadAloudMarker) != 1 {
		return false
	}
	start := strings.Index(body, ReadAloudMarker)
	end := start + len(ReadAloudMarker)
	lineStart := strings.LastIndexByte(body[:start], '\n') + 1
	lineEnd := end + strings.IndexByte(body[end:], '\n')
	if lineEnd < end || strings.TrimSpace(body[lineStart:start]) != "" || strings.TrimSpace(body[end:lineEnd]) != "" || strings.TrimSpace(body[lineEnd:]) == "" {
		return false
	}
	// Inspect tokens so marker text inside an attribute, script, or nested
	// comment cannot be mistaken for the actual authoring comment.
	tokens := html.NewTokenizer(strings.NewReader(body))
	for offset := 0; offset <= start; {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		if offset == start {
			return kind == html.CommentToken && string(tokens.Raw()) == ReadAloudMarker
		}
		offset += len(tokens.Raw())
	}
	return false
}
