package localui

import "testing"

func TestParseFloorAcceptsBlankOrPercent(t *testing.T) {
	for raw, want := range map[string]string{"": "", " 50 ": "50", "62.5%": "62.5", "100": "100"} {
		got, ok := parseFloor(raw)
		if !ok || floorText(got) != want {
			t.Errorf("parseFloor(%q) = %q, %v; want %q", raw, floorText(got), ok, want)
		}
	}
	for _, raw := range []string{"0", "-1", "101", "half"} {
		if _, ok := parseFloor(raw); ok {
			t.Errorf("parseFloor(%q) accepted", raw)
		}
	}
}

func TestParseMinimumKeepsTheSavedValueWhenTheBoxIsAbsent(t *testing.T) {
	for raw, want := range map[string]string{"": "", "20": "20", "0": "0", " 12.5% ": "12.5"} {
		got, sent, ok := parseMinimum(map[string][]string{"minimum_1": {raw}}, "minimum_1")
		if !ok || !sent || floorText(got) != want {
			t.Errorf("parseMinimum(%q) = %q, %v, %v; want %q", raw, floorText(got), sent, ok, want)
		}
	}
	for _, raw := range []string{"101", "-1", "abc"} {
		if _, _, ok := parseMinimum(map[string][]string{"minimum_1": {raw}}, "minimum_1"); ok {
			t.Errorf("parseMinimum(%q) accepted", raw)
		}
	}
	if _, sent, ok := parseMinimum(map[string][]string{}, "minimum_1"); sent || !ok {
		t.Errorf("an older page without the box must keep the saved minimum: sent=%v ok=%v", sent, ok)
	}
}
