package workflow

type DirectReport struct {
	Course       string         `json:"course"`
	AssignmentID int64          `json:"assignment_id"`
	Preview      bool           `json:"preview"`
	Counts       map[string]int `json:"counts"`
	Rows         []DirectRow    `json:"rows"`
	Notes        []string       `json:"notes"`
}

type DirectRow struct {
	StudentRef string         `json:"student_ref,omitempty"`
	Alias      string         `json:"alias,omitempty"`
	Group      string         `json:"group,omitempty"`
	Members    []DirectMember `json:"members,omitempty"`
	Status     string         `json:"status"`
	Reason     string         `json:"reason,omitempty"`
	Current    map[string]any `json:"current,omitempty"`
	Requested  map[string]any `json:"requested,omitempty"`
	Observed   map[string]any `json:"observed,omitempty"`
	Flags      []string       `json:"flags"`
}

type DirectMember struct {
	StudentRef string         `json:"student_ref"`
	Alias      string         `json:"alias"`
	Status     string         `json:"status,omitempty"`
	Reason     string         `json:"reason,omitempty"`
	Current    map[string]any `json:"current,omitempty"`
	Observed   map[string]any `json:"observed,omitempty"`
}

func appendUniqueFlag(flags []string, flag string) []string {
	for _, existing := range flags {
		if existing == flag {
			return flags
		}
	}
	return append(flags, flag)
}

func (r *DirectReport) countRows() {
	r.Counts = make(map[string]int)
	for _, row := range r.Rows {
		r.Counts[row.Status]++
	}
	r.Notes = withStoppedNote(r.Notes, r.Counts)
}
