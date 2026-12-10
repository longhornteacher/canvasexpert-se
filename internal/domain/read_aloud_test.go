package domain

import (
	"strings"
	"testing"
)

func TestAssignmentReadAloudRequiresStandaloneHTMLMarker(t *testing.T) {
	doc := AssignmentDocument{Schema: 1, Kind: "assignment", Operation: "create", Course: "ELA7", Title: "River", Points: MustDecimal("0"), SubmissionTypes: []string{"none"}, BodyFormat: "html", ReadAloudReceipt: "courses/ela7/river.json"}
	body := "<p>Read the passage.</p>\r\n\t" + ReadAloudMarker + "  \r\n<p>The river rose.</p>"
	if err := ValidateAssignment(doc, body); err != nil {
		t.Fatalf("valid read-aloud draft: %v", err)
	}
	for _, tc := range []struct{ name, body string }{
		{"missing", "<p>The river rose.</p>"},
		{"duplicate", body + "\n" + ReadAloudMarker + "\n<p>Another passage</p>"},
		{"inline", "<p>Read this.</p>" + ReadAloudMarker + "\n<p>The river rose.</p>"},
		{"attribute", "<p title=\"\n" + ReadAloudMarker + "\n\">The river rose.</p>"},
		{"script text", "<script>\n" + ReadAloudMarker + "\n</script>"},
		{"no passage", "<p>Read this.</p>\n" + ReadAloudMarker + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateAssignment(doc, tc.body); err == nil || !strings.Contains(err.Error(), "standalone") {
				t.Fatalf("expected marker error, got %v", err)
			}
		})
	}
	for _, tc := range []struct{ name, operation, format, ref string }{
		{"markdown", "create", "markdown", doc.ReadAloudReceipt},
		{"create only", "update", "html", doc.ReadAloudReceipt},
		{"courses only", "create", "html", "context/river.json"},
		{"no traversal", "create", "html", `courses\..\river.json`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := doc
			d.Operation, d.BodyFormat, d.ReadAloudReceipt = tc.operation, tc.format, tc.ref
			if err := ValidateAssignment(d, body); err == nil || !strings.Contains(err.Error(), "read_aloud_receipt") {
				t.Fatalf("expected receipt contract error, got %v", err)
			}
		})
	}
}
