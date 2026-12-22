package commands

import "testing"

func TestForLineResolvesPullKinds(t *testing.T) {
	if !ForLine([]string{"pull", "discussion", "C", "1"}).LongPull || ForLine([]string{"pull", "page", "C", "p"}).LongPull {
		t.Fatal("only a discussion pull gets the long limit")
	}
	if ForLine(nil) != (Spec{}) || ForLine([]string{"help"}) != (Spec{}) {
		t.Fatal("a command without a row gets the ordinary limits")
	}
}

// A clean stop leaves items unfinished, so its exit code 3 must read partial.
func TestStopsCleanlyImpliesPartial(t *testing.T) {
	for name, spec := range table {
		if spec.StopsCleanly && !spec.Partial {
			t.Errorf("%s stops cleanly but reports held", name)
		}
	}
}
