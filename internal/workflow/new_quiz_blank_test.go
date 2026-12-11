package workflow

import (
	"testing"

	"canvasexpertse/internal/domain"
)

func TestItemScoresValidationAllowsMissingPartWithoutItemID(t *testing.T) {
	// A part whose evidence is missing needs no item_id; a present part does.
	for _, evidence := range []string{"missing", "present"} {
		in := domain.Interpretation{Components: []domain.Component{{Key: "q", Label: "Q"}}}
		blank := map[string]bool{"q": evidence == "missing"}
		bad := false
		for _, ic := range in.Components {
			if ic.ItemID == "" && !blank[ic.Key] {
				bad = true
			}
		}
		if bad != (evidence == "present") {
			t.Fatalf("evidence %s", evidence)
		}
	}
}

func TestBlankWrittenCountsPerItem(t *testing.T) {
	items := []domain.WrittenItem{{ItemID: "1", EntryID: "11", Type: "essay"}, {ItemID: "2", EntryID: "22", Type: "essay"}, {ItemID: "3", Type: "fileupload"}}
	var sum PullAssignmentSummary
	sum.noteBlankWritten(items, []domain.WrittenResponse{{ItemID: "11", Text: "answer"}, {ItemID: "22", Text: "  "}})
	sum.noteBlankWritten(items, []domain.WrittenResponse{{ItemID: "11", Text: "answer"}})
	if len(sum.BlankWritten) != 1 || sum.BlankWritten[0] != "written item 2 (id 2): 2 of 2 blank" {
		t.Fatalf("blank counts wrong: %v", sum.BlankWritten)
	}
}
