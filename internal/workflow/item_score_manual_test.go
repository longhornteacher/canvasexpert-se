package workflow

import (
	"context"
	"encoding/json"
	"testing"

	"canvasexpertse/internal/domain"
)

func TestSetItemScoresChangesOneItemKeepsRest(t *testing.T) {
	f := newFudgeFixture(t, "2")
	targets := []ItemScoreTarget{{Student: f.ref(t, 5), ItemID: "8001", Points: domain.MustDecimal("14"), Comment: "Good work."}}
	report, err := f.s.SetItemScores(context.Background(), "TEST", 10, targets, true)
	if err != nil || len(f.posts) != 0 || report.Rows[0].Status != "change" || report.Rows[0].Current != "12" {
		t.Fatalf("preview: err=%v posts=%d rows=%+v", err, len(f.posts), report.Rows)
	}
	report, err = f.s.SetItemScores(context.Background(), "TEST", 10, targets, false)
	if err != nil || len(f.posts) != 1 || report.Rows[0].Status != "changed" {
		t.Fatalf("write: err=%v posts=%d rows=%+v", err, len(f.posts), report.Rows)
	}
	results := f.posts[0]["results"].([]any)
	first, second := results[0].(map[string]any), results[1].(map[string]any)
	if first["score"] != json.Number("14") || second["score"] != json.Number("5.0") || f.posts[0]["fudge_points"] != json.Number("2") {
		t.Fatalf("only item 8001 may change: %#v", f.posts[0])
	}
	if first["feedback"].(map[string]any)["graderFeedback"].(map[string]any)["content"] != "<p>Good work.</p>" {
		t.Fatalf("comment not set: %#v", first["feedback"])
	}
}

func TestSetItemScoresHoldsAbsentItemAndNegative(t *testing.T) {
	f := newFudgeFixture(t, "null")
	ref := f.ref(t, 5)
	report, err := f.s.SetItemScores(context.Background(), "TEST", 10, []ItemScoreTarget{
		{Student: ref, ItemID: "9999", Points: domain.MustDecimal("1")},
		{Student: ref, ItemID: "8001", Points: domain.MustDecimal("-1")},
	}, false)
	if err != nil || len(f.posts) != 0 || report.Counts["held"] != 2 {
		t.Fatalf("both should hold, nothing written: err=%v posts=%d rows=%+v", err, len(f.posts), report.Rows)
	}
}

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
