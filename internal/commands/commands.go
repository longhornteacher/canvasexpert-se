// Package commands holds the facts about each Engine command that both the CLI
// and the MCP adapter need. Add a command here once; it is a plain table, and
// the code that runs a command stays in cmd/cse.
package commands

// Spec is one command's row. The zero value of a field is the ordinary case.
type Spec struct {
	// Args is the least and most arguments the command accepts.
	Args [2]int
	// LongPull allows two hours instead of the ordinary time limit, for pulls
	// that download every student upload in a class.
	LongPull bool
	// StopsCleanly marks a batch writer that checks workflow.StopRequested
	// between items. The adapter asks it to stop on a cancel or the time limit;
	// it kills any other command. Set it only with that check in the loop.
	StopsCleanly bool
	// Partial names exit code 3 "partial" (some items not completed) instead of
	// "held" (the one target was held).
	Partial bool
}

// table is keyed by command name; "pull" kinds are keyed "pull:KIND".
var table = map[string]Spec{
	// Local commands that check their own arguments in cmd/cse/main.go.
	"students":      {},
	"results-init":  {},
	"check-reading": {},
	"validate":      {},
	"draft-pdf":     {},

	// Reads and local files.
	"courses":                {Args: [2]int{0, 0}},
	"modules":                {Args: [2]int{1, 1}},
	"external-resources":     {Args: [2]int{1, 5}},
	"inbox-list":             {Args: [2]int{0, 6}},
	"inbox-read":             {Args: [2]int{1, 2}},
	"groups":                 {Args: [2]int{1, 6}},
	"rubrics":                {Args: [2]int{1, 2}},
	"page-history":           {Args: [2]int{2, 6}},
	"prepare-audience":       {Args: [2]int{2, 3}, Partial: true},
	"audience-report":        {Args: [2]int{1, 3}},
	"tags":                   {Args: [2]int{1, 1}},
	"api":                    {Args: [2]int{1, 1}},
	"parent-report":          {Args: [2]int{1, 200}},
	"school-calendar":        {Args: [2]int{1, 3}},
	"gradebook-facts":        {Args: [2]int{1, 3}},
	"family-contact-prepare": {Args: [2]int{1, 1}},
	"parent-review":          {Args: [2]int{1, 1}},
	"student-report":         {Args: [2]int{1, 1}},
	"pull-work":              {Args: [2]int{0, 200}, LongPull: true, Partial: true},
	"pull":                   {}, // the kind's own row applies
	"pull:assignment":        {Args: [2]int{2, 2}},
	"pull:assignment_dates":  {Args: [2]int{2, 2}},
	"pull:quiz":              {Args: [2]int{2, 2}},
	"pull:page":              {Args: [2]int{2, 4}},
	"pull:discussion":        {Args: [2]int{2, 4}, LongPull: true},
	"pull:rubric":            {Args: [2]int{2, 2}},
	"pull:group_set":         {Args: [2]int{2, 2}},
	"pull:group_memberships": {Args: [2]int{2, 2}},

	// Batch writes that finish the item in progress when asked to stop.
	"post":            {Args: [2]int{1, 1}, StopsCleanly: true, Partial: true},
	"push-quiz":       {Args: [2]int{2, 3}, StopsCleanly: true, Partial: true},
	"set-submission":  {Args: [2]int{1, 3}, StopsCleanly: true, Partial: true},
	"set-quiz-result": {Args: [2]int{1, 3}, StopsCleanly: true, Partial: true},
	"set-dates":       {Args: [2]int{1, 3}, StopsCleanly: true, Partial: true},
	"clear-work":      {Args: [2]int{2, 6}, StopsCleanly: true, Partial: true},

	// Other writes; a cancel or the time limit kills these.
	"push":                {Args: [2]int{1, 2}, Partial: true},
	"set-tags":            {Args: [2]int{1, 2}, Partial: true},
	"assign-to":           {Args: [2]int{1, 2}, Partial: true},
	"quiz-accommodations": {Args: [2]int{3, 4}, Partial: true},
	"upload-file":         {Args: [2]int{3, 12}, Partial: true},
	"inbox-set-state":     {Args: [2]int{3, 200}, Partial: true},
	"inbox-reply":         {Args: [2]int{4, 4}},
	"inbox-send":          {Args: [2]int{4, 200}},
	"copy-module":         {Args: [2]int{3, 200}},
	"copy-assignment":     {Args: [2]int{3, 8}},
	"set-file-access":     {Args: [2]int{2, 4}},
	"replace-text":        {Args: [2]int{5, 200}},
}

// Find returns the row for a command name. A command without a row (such as
// "help" or "doctor") gets the ordinary limits and false.
func Find(name string) (Spec, bool) {
	spec, ok := table[name]
	return spec, ok
}

// ForLine returns the row for a full command line, resolving "pull KIND".
func ForLine(args []string) Spec {
	if len(args) == 0 {
		return Spec{}
	}
	if args[0] == "pull" && len(args) > 1 {
		return table["pull:"+args[1]]
	}
	return table[args[0]]
}
