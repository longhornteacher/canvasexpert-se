// Package skyward contains a source-independent comparison core. It is not a
// Skyward client; adapters must establish the meaning and scope of every value.
package skyward

import (
	"fmt"
	"math/big"
	"regexp"
)

// Observation is a normalized value from one explicitly scoped source. Key is
// an adapter-provided opaque grade-record identifier, never a student name.
// Status must be supplied by the adapter; absence of a value is not zero.
type Observation struct {
	Key, Status, Value, Possible, Scale, Period string
}

// Pair is an explicit, previously confirmed cross-system identity mapping.
// StudentRef and AssignmentRef are safe report identifiers, not source names.
type Pair struct {
	StudentRef, AssignmentRef, CanvasKey, SkywardKey string
}

type Row struct {
	StudentRef, AssignmentRef string
	Canvas, Skyward           Observation
	Status, Reason            string
}

var decimal = regexp.MustCompile(`^[+-]?[0-9]+(?:\.[0-9]+)?$`)

func number(s string) (*big.Rat, bool) {
	if !decimal.MatchString(s) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

// Compare uses only confirmed one-to-one pairs. It does not infer identities,
// map periods, convert scales, retrieve data, or make writes. Scope completeness
// and unmatched source observations must be reported by the caller.
func Compare(canvas, skyward []Observation, pairs []Pair) ([]Row, error) {
	index := func(source string, rows []Observation) (map[string]Observation, error) {
		out := make(map[string]Observation, len(rows))
		for _, r := range rows {
			if r.Key == "" {
				return nil, fmt.Errorf("%s observation has empty key", source)
			}
			if _, ok := out[r.Key]; ok {
				return nil, fmt.Errorf("%s observation has duplicate key", source)
			}
			out[r.Key] = r
		}
		return out, nil
	}
	c, err := index("Canvas", canvas)
	if err != nil {
		return nil, err
	}
	s, err := index("Skyward", skyward)
	if err != nil {
		return nil, err
	}
	usedC, usedS, usedPair := map[string]bool{}, map[string]bool{}, map[string]bool{}
	out := make([]Row, 0, len(pairs))
	for _, p := range pairs {
		if p.StudentRef == "" || p.AssignmentRef == "" || p.CanvasKey == "" || p.SkywardKey == "" {
			return nil, fmt.Errorf("mapping has an empty identity")
		}
		identity := p.StudentRef + "\x00" + p.AssignmentRef
		if usedC[p.CanvasKey] || usedS[p.SkywardKey] || usedPair[identity] {
			return nil, fmt.Errorf("mapping is not one-to-one")
		}
		usedC[p.CanvasKey], usedS[p.SkywardKey], usedPair[identity] = true, true, true
		cv, cok := c[p.CanvasKey]
		sv, sok := s[p.SkywardKey]
		// Source record keys are private matching inputs and do not belong in a
		// comparison result that may later be shown to an agent.
		cv.Key, sv.Key = "", ""
		row := Row{StudentRef: p.StudentRef, AssignmentRef: p.AssignmentRef, Canvas: cv, Skyward: sv, Status: "unavailable"}
		switch {
		case !cok || !sok:
			row.Reason = "mapped observation unavailable"
		case cv.Status != "graded" || sv.Status != "graded":
			row.Reason = "one or both values are not graded"
		case cv.Period == "" || cv.Period != sv.Period:
			row.Reason = "periods are unknown or differ"
		case cv.Scale == "" || cv.Scale != sv.Scale:
			row.Reason = "scales are unknown or differ"
		default:
			v1, ok1 := number(cv.Value)
			v2, ok2 := number(sv.Value)
			m1, ok3 := number(cv.Possible)
			m2, ok4 := number(sv.Possible)
			switch {
			case !ok1 || !ok2 || !ok3 || !ok4 || m1.Sign() <= 0 || m2.Sign() <= 0:
				row.Reason = "numeric value or maximum unavailable"
			case m1.Cmp(m2) != 0:
				row.Reason = "maximum points differ"
			case v1.Cmp(v2) == 0:
				row.Status, row.Reason = "match", ""
			default:
				row.Status, row.Reason = "different", ""
			}
		}
		out = append(out, row)
	}
	return out, nil
}
