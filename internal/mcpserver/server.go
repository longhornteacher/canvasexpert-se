package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"errors"
	"fmt"

	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	embedded "canvasexpertse"
	"canvasexpertse/internal/domain"
	"canvasexpertse/internal/workflow"
	"canvasexpertse/internal/workspace"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxWorkspaceFile = 1 << 20

var commandTimeout = 15 * time.Minute

// pullCommandTimeout applies to pulls, which download every student upload
// (each under 150,000,000 bytes) for a whole class and can outlast
// commandTimeout on a school connection. Each download still fails on its
// own once it stalls.
var pullCommandTimeout = 2 * time.Hour

type Server struct {
	root              string
	ctx               context.Context
	mu                sync.Mutex
	sessions          map[string]*reviewTask
	newSessionCommand func([]string) *exec.Cmd
	sessionReadyWait  time.Duration
	pulls             map[string]*pullJob
	run               func(context.Context, ...string) (TextOutput, error) // nil uses command; tests replace it
	newChild          func(args []string) *exec.Cmd                        // tests replace the child Engine
}

type TextOutput struct {
	Text                 string           `json:"text" jsonschema:"Result text"`
	State                string           `json:"state,omitempty" jsonschema:"Local session state: pending, finished, or failed"`
	SessionID            string           `json:"session_id,omitempty"`
	URL                  string           `json:"url,omitempty" jsonschema:"Local page URL; returned only while the session is pending"`
	Outcome              string           `json:"outcome,omitempty" jsonschema:"Review write outcome: completed, partial, or held"`
	ResultPath           string           `json:"result_path,omitempty"`
	RevisionNotes        []ReviewRevision `json:"revision_notes,omitempty"`
	SetupStatusAvailable bool             `json:"setup_status_available,omitempty"`
	CredentialSaved      *bool            `json:"credential_saved,omitempty"`
	ValidationSucceeded  *bool            `json:"validation_succeeded,omitempty"`
	ConnectionTested     *bool            `json:"connection_tested,omitempty"`
	SetupOutcome         string           `json:"setup_outcome,omitempty"`
}

type ReviewRevision struct {
	Ref  string `json:"ref"`
	Note string `json:"note"`
}

type ReadFileInput struct {
	Path string `json:"path" jsonschema:"Workspace-relative path; .cse and hidden folders are not accessible"`
}

type WriteFileInput struct {
	Path           string `json:"path" jsonschema:"Workspace-relative draft path under courses/"`
	Content        string `json:"content" jsonschema:"Complete UTF-8 file contents"`
	ExpectedSHA256 string `json:"expected_sha256,omitempty" jsonschema:"Required to replace an existing file; use the hash returned by read_workspace_file"`
}

type PullWorkInput struct {
	Course     string `json:"course,omitempty" jsonschema:"Configured course nickname; omit to pull current courses"`
	Assignment string `json:"assignment,omitempty" jsonschema:"Optional assignment title or ID"`
	GroupID    *int64 `json:"group_id,omitempty" jsonschema:"Optional exact collaborative group ID; requires course and assignment"`
	Session    bool   `json:"session,omitempty" jsonschema:"Pull unscored submitted work for a scoring session, including not-yet-due work; timing applies only to work being scored"`
	List       bool   `json:"list,omitempty" jsonschema:"With session: list assignments that have work to score without pulling anything"`
}

// pullWorkArgs validates a pull_work request and builds the Engine arguments.
func pullWorkArgs(in PullWorkInput) ([]string, error) {
	if in.List && (!in.Session || in.Assignment != "" || in.GroupID != nil) {
		return nil, errors.New("list requires session and cannot be combined with assignment or group_id")
	}
	args := []string{"pull-work"}
	if in.Course != "" {
		args = append(args, in.Course)
	}
	if in.Assignment != "" {
		if in.Course == "" {
			return nil, errors.New("course is required when assignment is specified")
		}
		args = append(args, in.Assignment)
	}
	if in.GroupID != nil {
		if *in.GroupID <= 0 || in.Course == "" || in.Assignment == "" {
			return nil, errors.New("positive group_id requires explicit course and assignment")
		}
		args = append(args, "--group", strconv.FormatInt(*in.GroupID, 10))
	}
	if in.Session {
		args = append(args, "--session")
	}
	if in.List {
		args = append(args, "--list")
	}
	return args, nil
}

type PrepareLateTimingInput struct {
	Packet   string                               `json:"packet" jsonschema:"Workspace-relative packet or group-packet path under courses/"`
	Students []workflow.LateTimingStudentDecision `json:"students,omitempty" jsonschema:"First-genuine choices for individual packet members"`
	Groups   []workflow.LateTimingGroupDecision   `json:"groups,omitempty" jsonschema:"Per-member first-genuine choices for group-packet entries"`
}

type LateSweepInput struct {
	Course string `json:"course" jsonschema:"Configured course nickname"`
	Period string `json:"period,omitempty" jsonschema:"Grading period name from context/school-calendar.md; default the current period"`
}

type PersonalDatesInput struct {
	Course       string `json:"course" jsonschema:"Configured course nickname"`
	AssignmentID int64  `json:"assignment_id,omitempty" jsonschema:"Canvas assignment ID; omit to cover the course's published assignments due in the last three weeks or later"`
	Preview      bool   `json:"preview,omitempty" jsonschema:"Report the planned dates without writing to Canvas"`
}

type CarryGradesInput struct {
	Course    string  `json:"course" jsonschema:"Configured course nickname"`
	TargetID  int64   `json:"target_id" jsonschema:"Canvas assignment ID of the one gradebook column that receives the scores (an ordinary points assignment, not a quiz)"`
	SourceIDs []int64 `json:"source_ids" jsonschema:"Canvas assignment IDs whose entered scores are carried; each student should have a score on exactly one"`
	Preview   bool    `json:"preview,omitempty" jsonschema:"Report the plan and save it for review without writing to Canvas"`
}

type ClearWorkInput struct {
	Course       string `json:"course" jsonschema:"Configured course nickname"`
	AssignmentID int64  `json:"assignment_id" jsonschema:"Canvas assignment ID whose grades or the teacher's comments are cleared"`
	Grades       bool   `json:"grades,omitempty" jsonschema:"Remove each student's entered grade"`
	Comments     bool   `json:"comments,omitempty" jsonschema:"Delete the teacher's own submission comments; a student's own comments are kept"`
	Preview      bool   `json:"preview,omitempty" jsonschema:"Report the plan without writing to Canvas"`
}

type SetSubmissionInput struct {
	Course       string          `json:"course" jsonschema:"Configured course nickname"`
	AssignmentID int64           `json:"assignment_id" jsonschema:"Canvas assignment ID (for a graded discussion, its assignment_id, not the discussion topic ID)"`
	Rows         []SubmissionRow `json:"rows" jsonschema:"One row per student or group; each asks for at least one of grade, lateness, excused, missing or comment"`
	Preview      bool            `json:"preview,omitempty" jsonschema:"Report current and new values without writing to Canvas"`
}

type SetDatesInput struct {
	Course  string     `json:"course" jsonschema:"Configured course nickname"`
	Rows    []DatesRow `json:"rows" jsonschema:"One row per student and assignment"`
	Preview bool       `json:"preview,omitempty" jsonschema:"Report current, requested and resulting dates without writing to Canvas"`
}

type DatesRow struct {
	Student      string         `json:"student" jsonschema:"student_ref, saved alias or Canvas user ID"`
	AssignmentID int64          `json:"assignment_id" jsonschema:"Canvas assignment ID (a graded discussion's or New Quiz's assignment ID works too)"`
	DueAt        string         `json:"due_at,omitempty" jsonschema:"RFC 3339 time with offset; none means no date; omitted keeps the current date"`
	UnlockAt     string         `json:"unlock_at,omitempty" jsonschema:"RFC 3339 time with offset; none means no date; omitted keeps the current date"`
	LockAt       string         `json:"lock_at,omitempty" jsonschema:"RFC 3339 time with offset; none means no date; omitted keeps the current date"`
	Remove       bool           `json:"remove,omitempty" jsonschema:"Delete the student's own override so section, group or base dates apply; no dates with it"`
	Expected     map[string]any `json:"expected,omitempty" jsonschema:"The preview row's current, copied whole: a changed Canvas value holds the row instead of being overwritten"`
}

type SubmissionRow struct {
	Student        string              `json:"student,omitempty" jsonschema:"student_ref or saved alias; exactly one of student or group"`
	Group          string              `json:"group,omitempty" jsonschema:"Canvas group ID or exact group name in the assignment's group set, for a shared group grade"`
	Grade          string              `json:"grade,omitempty" jsonschema:"Points (9, 9.5), a percent (85%), complete or incomplete, or a grading-scheme value such as B+, entered before Canvas's late policy"`
	DaysLate       string              `json:"days_late,omitempty" jsonschema:"Decimal 24-hour days late; 0 or none marks on time"`
	SecondsLate    *int64              `json:"seconds_late,omitempty" jsonschema:"Exact seconds late, instead of days_late"`
	Excused        *bool               `json:"excused,omitempty" jsonschema:"true excuses the student, false removes the excuse"`
	Missing        bool                `json:"missing,omitempty" jsonschema:"Set Canvas's Missing status"`
	Comment        string              `json:"comment,omitempty" jsonschema:"Plain-text comment to the student"`
	CommentAttempt *int                `json:"comment_attempt,omitempty" jsonschema:"Attach the comment to this attempt"`
	Expected       *SubmissionExpected `json:"expected,omitempty" jsonschema:"Values the row was prepared against; a row whose Canvas values differ is held"`
}

type SubmissionExpected struct {
	Attempt          *int   `json:"attempt,omitempty" jsonschema:"Must equal the submission's attempt"`
	EnteredScore     string `json:"entered_score,omitempty" jsonschema:"Decimal, or none for no grade"`
	DueAt            string `json:"due_at,omitempty" jsonschema:"The student's effective due date, RFC3339 or none"`
	SecondsLate      *int64 `json:"seconds_late,omitempty"`
	LatePolicyStatus string `json:"late_policy_status,omitempty" jsonschema:"late, missing, extended, none or unset"`
	Unsubmitted      bool   `json:"unsubmitted,omitempty" jsonschema:"Nothing has been submitted"`
	Ungraded         bool   `json:"ungraded,omitempty" jsonschema:"No grade is entered and the student is not excused"`
}

type SetQuizResultInput struct {
	Course       string          `json:"course" jsonschema:"Configured course nickname"`
	AssignmentID int64           `json:"assignment_id" jsonschema:"Canvas assignment ID of the New Quiz"`
	Rows         []QuizResultRow `json:"rows" jsonschema:"One row per student; each asks for fudge_points or items"`
	Preview      bool            `json:"preview,omitempty" jsonschema:"Report current and new values and the quiz total without writing to Canvas"`
}

type QuizResultRow struct {
	Student         string           `json:"student" jsonschema:"student_ref or saved alias"`
	Attempt         *int             `json:"attempt,omitempty" jsonschema:"Must equal the live attempt; omitted means the latest"`
	ExpectedVersion string           `json:"expected_version,omitempty" jsonschema:"The result version from pull_work or a preview; a row saved since is held"`
	FudgePoints     string           `json:"fudge_points,omitempty" jsonschema:"Exact fudge points in the quiz's points; 0 removes them; empty keeps them"`
	Items           []QuizItemChange `json:"items,omitempty" jsonschema:"Item points and comments to change; unnamed items stay as they are"`
}

type QuizItemChange struct {
	ItemID  string  `json:"item_id" jsonschema:"The item's ID in the result, as pull_work reports it"`
	Points  string  `json:"points" jsonschema:"Exact points the item should hold, 0 or more"`
	Comment *string `json:"comment,omitempty" jsonschema:"Plain-text item comment; omit to keep it, empty string clears it"`
}

type RetakeInput struct {
	Action     string   `json:"action" jsonschema:"assign: give the original's tutorial retake to every student who failed it; apply: raise each original by its scored retake (capped, never lowering)"`
	Course     string   `json:"course" jsonschema:"Configured course nickname"`
	OriginalID int64    `json:"original_id" jsonschema:"Canvas assignment ID of the original Major (not the retake)"`
	Preview    bool     `json:"preview,omitempty" jsonschema:"Report the plan without writing to Canvas"`
	Genuine    []string `json:"genuine,omitempty" jsonschema:"apply only: student_refs or aliases whose written retake you judged a genuine attempt, so the course's honest-effort floor applies inside the retake formula"`
}

type CopyAssignmentInput struct {
	SourceCourse      string `json:"source_course" jsonschema:"Configured source course nickname"`
	Query             string `json:"query" jsonschema:"Source assignment title or exact ID"`
	TargetCourse      string `json:"target_course" jsonschema:"Configured destination course nickname"`
	ModuleID          int64  `json:"module_id,omitempty" jsonschema:"Optional existing destination module ID"`
	AssignmentGroupID int64  `json:"assignment_group_id,omitempty" jsonschema:"Optional destination assignment group ID"`
	Published         bool   `json:"published,omitempty" jsonschema:"Publish only when requested; default false"`
}

type CopyModuleInput struct {
	SourceCourse string   `json:"source_course" jsonschema:"Configured nickname of the course the module is copied from, usually Collab"`
	Module       string   `json:"module" jsonschema:"Exact title of the module in the source course"`
	Courses      []string `json:"courses" jsonschema:"Configured course nicknames to copy into"`
}

type ParentReportInput struct {
	Courses    []string `json:"courses" jsonschema:"Configured course nicknames; one email can cover several courses"`
	Students   []string `json:"students,omitempty" jsonschema:"Optional student refs; omit for every active student"`
	FullPeriod bool     `json:"full_period,omitempty" jsonschema:"Accepted for compatibility; every report now covers the whole current grading period"`
	From       string   `json:"from,omitempty" jsonschema:"First inclusive local due date YYYY-MM-DD; requires through"`
	Through    string   `json:"through,omitempty" jsonschema:"Last inclusive local due date YYYY-MM-DD; requires from"`
	Period     string   `json:"period,omitempty" jsonschema:"Exact named grading period; alternative to from and through"`
	Timezone   string   `json:"timezone,omitempty" jsonschema:"IANA timezone for explicit scope; defaults to first course timezone for a range"`
}

type SchoolCalendarInput struct {
	Course   string         `json:"course,omitempty" jsonschema:"Configured course nickname; needed only with roster"`
	Students []string       `json:"students,omitempty" jsonschema:"student_refs or aliases whose absences and saved extra-time allowances to return"`
	Roster   bool           `json:"roster,omitempty" jsonschema:"Return every student on the course's saved roster (reports roster_as_of, or roster unavailable)"`
	From     string         `json:"from,omitempty" jsonschema:"First date YYYY-MM-DD for the absences listed"`
	Through  string         `json:"through,omitempty" jsonschema:"Last date YYYY-MM-DD for the absences listed"`
	Math     []CalendarCalc `json:"math,omitempty" jsonschema:"Exact school-day calculations, each with a caller-chosen id"`
}

type CalendarCalc struct {
	ID           string   `json:"id" jsonschema:"Caller-chosen label returned with the result"`
	Op           string   `json:"op" jsonschema:"school_time (late time between two instants, skipping weekends and closures), school_dates (school days from start through end) or shift_days (move a time by school days, keeping its wall clock)"`
	Start        string   `json:"start,omitempty" jsonschema:"RFC 3339 time (school_time deadline, shift_days base) or a date (school_dates)"`
	End          string   `json:"end,omitempty" jsonschema:"RFC 3339 time (school_time submitted) or a date (school_dates)"`
	Days         *int     `json:"days,omitempty" jsonschema:"shift_days: above 0 is that many school days after the base date; 0 is the base date if it is a school day, else the next; below 0 is that many before"`
	ExcludeDates []string `json:"exclude_dates,omitempty" jsonschema:"Extra YYYY-MM-DD dates to treat as non-school for this calculation, such as a student's absences"`
}

type GradebookFactsInput struct {
	Course        string   `json:"course" jsonschema:"Configured course nickname"`
	Period        string   `json:"period,omitempty" jsonschema:"A grading period name from the school calendar; exactly one of period, from with through, or assignment_ids"`
	From          string   `json:"from,omitempty" jsonschema:"First inclusive local due date YYYY-MM-DD; requires through"`
	Through       string   `json:"through,omitempty" jsonschema:"Last inclusive local due date YYYY-MM-DD; requires from"`
	AssignmentIDs []int64  `json:"assignment_ids,omitempty" jsonschema:"Explicit assignments, taken as given; may include unpublished or undated work"`
	Students      []string `json:"students,omitempty" jsonschema:"student_refs or aliases; default every active student"`
	View          string   `json:"view" jsonschema:"scores, timing, dates or turn_in"`
	Only          []string `json:"only,omitempty" jsonschema:"Row filters matched with OR: late, missing, unsubmitted, ungraded, excused, resubmitted"`
	GradedSince   string   `json:"graded_since,omitempty" jsonschema:"RFC 3339 time or YYYY-MM-DD date; keeps rows graded at or after it, combined with only by AND"`
	History       bool     `json:"history,omitempty" jsonschema:"timing view: add every attempt's number and submitted_at"`
	Overrides     bool     `json:"overrides,omitempty" jsonschema:"Add each assignment's overrides (without titles)"`
}

type StudentReportsInput struct {
	Folder string `json:"folder" jsonschema:"Workspace-relative parent-update run folder under courses/ holding report.json (drafts.json adds optional intros)"`
}

type FamilyContactInput struct {
	Folder string `json:"folder" jsonschema:"Workspace-relative family-contact run folder under courses/ holding contact.json and local assets/"`
}

type ReplaceTextInput struct {
	Course           string                     `json:"course" jsonschema:"Configured course nickname"`
	Target           string                     `json:"target" jsonschema:"page or assignment"`
	Query            string                     `json:"query" jsonschema:"Exact Page ID or Canvas Page link; for an assignment, its exact assignment ID"`
	Replacements     []workflow.BodyReplacement `json:"replacements" jsonschema:"Exact find/replace pairs applied in order to the stored Canvas HTML; each find must match once unless all is true"`
	ExpectUpdatedAt  string                     `json:"expect_updated_at,omitempty" jsonschema:"Optional baseline: updated_at from a prior pull or replace report; holds if Canvas changed since"`
	ExpectBodySHA256 string                     `json:"expect_body_sha256,omitempty" jsonschema:"Optional baseline: body_sha256 from a prior replace report; holds if the body changed since"`
	Push             bool                       `json:"push,omitempty" jsonschema:"Send the edit now. Pages: true. Assignments: true only after the teacher's go-ahead in the conversation, or when the request already asked for the change"`
}

type PageRevisionsInput struct {
	Course     string `json:"course" jsonschema:"Configured course nickname"`
	PageID     int64  `json:"page_id" jsonschema:"Exact numeric Canvas Page ID"`
	GroupID    int64  `json:"group_id,omitempty" jsonschema:"Optional exact collaborative group ID"`
	RevisionID int64  `json:"revision_id,omitempty" jsonschema:"Optional revision ID; selected revision includes its historical body"`
}

type PullInput struct {
	Course  string `json:"course" jsonschema:"Configured course nickname"`
	Kind    string `json:"kind" jsonschema:"assignment, assignment_dates, quiz, page, discussion, rubric, group_set or group_memberships"`
	Target  string `json:"target" jsonschema:"assignment: exact title, ID or Canvas link; assignment_dates, quiz, discussion, rubric, group_set, group_memberships: the positive Canvas ID (quiz: the New Quiz's assignment ID; discussion: the topic ID; group_memberships: the group set ID); page: the page URL slug, ID or Canvas link"`
	GroupID int64  `json:"group_id,omitempty" jsonschema:"page and discussion only: a collaborative group's own page or discussion"`
}

type ValidateInput struct {
	Path string `json:"path" jsonschema:"Workspace-relative file under courses/: an Engine document, results file or QuizForge quiz (envelope or bare JSON), or one of the named context files"`
	Show string `json:"show,omitempty" jsonschema:"results files only: a student_ref or alias whose exact rendered feedback to preview"`
}

type CourseInput struct {
	Course string `json:"course" jsonschema:"Configured course nickname"`
}

type GroupSetsInput struct {
	Course string `json:"course" jsonschema:"Configured course nickname"`
}
type GroupsInput struct {
	Course         string `json:"course" jsonschema:"Configured course nickname"`
	GroupSetID     int64  `json:"group_set_id,omitempty" jsonschema:"Optional exact collaborative group-set ID"`
	GroupID        int64  `json:"group_id,omitempty" jsonschema:"Optional exact collaborative group ID"`
	IncludeMembers bool   `json:"include_members,omitempty" jsonschema:"Return stable student refs and aliases for this exact group only"`
}
type PathInput struct {
	Path string `json:"path" jsonschema:"Workspace-relative document path"`
}

type CheckReadingInput struct {
	Packet  string `json:"packet" jsonschema:"Workspace-relative packet.md from pull_work"`
	Passage string `json:"passage" jsonschema:"Workspace-relative .txt or .md file holding the passage exactly as assigned"`
}

type HelpInput struct {
	Topic string `json:"topic,omitempty" jsonschema:"Optional reference topic: formats, formats-assignment, formats-page, formats-module, formats-quiz, formats-inbox, formats-results, fields, examples, or examples/NAME for one example (such as examples/synthetic-results-two)"`
}

type DraftPDFInput struct {
	Path    string `json:"path" jsonschema:"Workspace-relative assignment, Page, QuizForge quiz or results file"`
	Handout bool   `json:"handout,omitempty" jsonschema:"Keep only what students see (directions, questions, posted feedback) for printed copies"`
}

func Run(ctx context.Context, root string) error {
	server, close := NewServer(ctx, root)
	defer close()
	return server.Run(ctx, &mcp.StdioTransport{})
}

// NewServer creates the same adapter for stdio and in-process transports.
// Close stops any child review or private UI sessions.
func NewServer(ctx context.Context, root string) (*mcp.Server, func()) {
	ctx, cancel := context.WithCancel(ctx)
	if _, err := workspace.Scaffold(root, embedded.WorkspaceTemplate, "workspace-template"); err != nil {
		fmt.Fprintf(os.Stderr, "Could not add some CE-SE starter files: %v\n", err)
	}
	s := &Server{root: root, ctx: ctx}
	server := mcp.NewServer(&mcp.Implementation{Name: "canvasexpert-se", Version: AdapterVersion()}, &mcp.ServerOptions{Instructions: "Before any teacher task, read AGENTS.md using read_workspace_file, then read the relevant playbook. Commands and grading/planning session files remain in UserInstall. Reusable teacher setup, including course configuration, student settings/notes, instructions, playbooks, guides and preferences, uses UserInstall by default or the explicitly configured UserSync authority. Private roster and contact files also use that authority but are never model context; UserSync is a provider-synchronized local directory, and reads always use its current contents. Check engine_info operation rules-location if the active authority is unclear. Read list_courses with its default configured source for saved nicknames and current selections; request source canvas only for connection testing or additional course discovery. Treat the structured courses list as setup status and ignore obsolete starter text in a preserved document body. Use engine_reference for Engine commands and file contracts. Keep .cse files and private teacher-only browser pages out of model context. Students appear as a stable student_ref and a saved alias (a Pokemon name) while the teacher has student names hidden; refer to students by alias and ask the teacher for the alias rather than searching Canvas for a real name. Preserve honest computed grades, unsent work, and the teacher's requested scope. Before posting scores, creating assignments or quizzes, or editing assignments, report the work in the conversation and wait for the teacher's go-ahead there, unless the request already included the write."})
	addReadTool(server, "list_courses", "Read saved course nicknames, IDs, current selections and timezone locally (default source configured); source canvas discovers the authorized Canvas catalog using the saved connection.", func(ctx context.Context, _ *mcp.CallToolRequest, in ListCoursesInput) (TextOutput, error) {
		return s.listCourses(ctx, in)
	})
	addReadTool(server, "engine_reference", "Read CE-SE command help, document formats, Canvas field limits, or synthetic examples. Use formats-assignment, formats-page, formats-module, formats-quiz, formats-inbox or formats-results for a smaller focused contract, and examples/NAME for one example.", func(ctx context.Context, _ *mcp.CallToolRequest, in HelpInput) (TextOutput, error) {
		if in.Topic == "" {
			return s.command(ctx, "help")
		}
		if !embedded.IsEngineReferenceTopic(in.Topic) {
			return TextOutput{}, errors.New("topic must be formats, formats-assignment, formats-page, formats-module, formats-quiz, formats-inbox, formats-results, fields, examples, or examples/NAME")
		}
		return s.command(ctx, "help", in.Topic)
	})
	addActionTool(server, "pull_work", "Pull current Canvas work using the CE-SE Engine. Set session for targeted scoring discovery (Canvas needs-grading counts) Student identity is pseudonymized by the Engine; never access .cse. Group assignments produce group-packet/group-work evidence while preserving each member's submission identity. A group_id requires an explicit assignment. With session and list, it only lists the assignments that have work to score (no assignment or group_id) and downloads nothing; then pull the chosen ones with session. A long pull returns state pending; call again with the same inputs to keep waiting on the same run.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in PullWorkInput) (TextOutput, error) {
		args, err := pullWorkArgs(in)
		if err != nil {
			return TextOutput{}, err
		}
		return s.longCommand(ctx, args...)
	})
	addActionTool(server, "prepare_late_timing", "Check first-genuine submission and deadline decisions against a pulled packet, compute school time from the active calendar when needed, and return proposed/unchanged/held actions. This only prepares a reviewable result; it never writes to Canvas.", false, func(_ context.Context, _ *mcp.CallToolRequest, in PrepareLateTimingInput) (TextOutput, error) {
		var config domain.CourseConfig
		if _, err := workspace.ReadTeacherDocument(s.root, "context/courses.md", &config); err != nil {
			return TextOutput{}, err
		}
		prepared, err := (&workflow.Service{Root: s.root, Config: config}).PrepareLateTimingDecisions(workflow.LateTimingDecisionsDocument{Schema: 1, Kind: "late-timing-decisions", Packet: in.Packet, Students: in.Students, Groups: in.Groups})
		if err != nil {
			return TextOutput{}, err
		}
		encoded, err := json.MarshalIndent(prepared, "", "  ")
		if err != nil {
			return TextOutput{}, err
		}
		return TextOutput{Text: string(encoded)}, nil
	})
	addActionTool(server, "late_sweep", "Recompute a course's late marks in school time. For every submission Canvas shows as late on an ordinary individual assignment due in the grading period, the Engine times the earliest attempt against the student's deadline, skipping weekends, calendar closures and the teacher's saved absences, and adding saved extra-time days. Returns proposed, unchanged and held rows by student_ref and alias, and saves one late-only results file per assignment under courses/<course>/late-sweeps/ to send with post_results after the teacher's go-ahead. Read-only: it never writes to Canvas. A long sweep returns state pending; call again with the same inputs.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in LateSweepInput) (TextOutput, error) {
		args := []string{"late-sweep", in.Course}
		if in.Period != "" {
			args = append(args, "--period", in.Period)
		}
		return s.longCommand(ctx, args...)
	})
	addActionTool(server, "personal_dates", "Give students their own Canvas due and lock dates on an assignment, as single-student Canvas overrides. A student with saved extra time gets a later due date (saved school days, or a saved percent of the school days from the assigned date to the due date, rounded up); a student absent on the due date is due the next day back; where the course has a late-work limit the lock date follows the student's own due date. Only when the teacher has configured a correction window (late_work.correction_school_days) are students whose work was on time kept open through it, and never on an assignment whose grading timetable leaves corrections out or whose tutorial retake has been released. Dates only move later, a student who already has a personal Canvas due date keeps it, and group assignments are skipped. Returns planned, written and held rows by student_ref and alias; the why list is private. Use preview first, then write after the teacher's go-ahead.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in PersonalDatesInput) (TextOutput, error) {
		args := []string{"personal-dates", in.Course}
		if in.AssignmentID > 0 {
			args = append(args, strconv.FormatInt(in.AssignmentID, 10))
		}
		if in.Preview {
			args = append(args, "--preview")
		}
		return s.longCommand(ctx, args...)
	})
	addActionTool(server, "retake", "Tutorial retakes for Major assignments. Action assign, run after the Major's grades are posted: finds the protected retake quiz paired with the original (its hidden marker names the original), re-checks it is visible only to overrides, needs an access code and does not count, then gives every student whose entered grade (before any late deduction) is below the cap percent in context/grading.md `retakes` their own override with a deadline of retakes.school_days school days from the day their grade was posted (extra time is taken from that window), applies saved quiz accommodations, comments on the original, and publishes the retake. Students with no graded attempt or an unposted grade are listed and skipped; a rerun does only what is unfinished. Action apply, after retakes are scored: each student's original becomes max(original entered grade, original points x min(retake percent, cap) / 100), never lower; a student with a written retake you judged genuine (genuine) gets the course floor inside the retake percent. One comment per student says what the retake earned and what was entered, and the late deduction on the original still applies. The first apply run saves the reviewed values in the course drafts folder and writes nothing; the second writes exactly those, holding any student whose retake or original changed since. A New Quiz original is held with the number to enter in SpeedGrader. Shared group grades are held. Use preview first, then write after the teacher's go-ahead. The teacher hands out the access code.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in RetakeInput) (TextOutput, error) {
		args := []string{"retake", in.Action, in.Course, strconv.FormatInt(in.OriginalID, 10)}
		if in.Preview {
			args = append(args, "--preview")
		}
		if len(in.Genuine) > 0 {
			args = append(args, "--genuine")
			args = append(args, in.Genuine...)
		}
		return s.longCommand(ctx, args...)
	})
	addActionTool(server, "carry_grades", "Carry scores from several assignments into one gradebook column (a bridge), for example five per-book quizzes into one \"Book Club Quiz 1\" column. Each active student's value is the score entered on the one source they have a score on, before any late deduction, scaled to the target's points when they differ. Held, with the reason and nothing entered: no source score, excused, an attempt not fully graded, different scores on more than one source, a target not assigned to the student, and a target grade already higher than the source (a grade is never lowered). The first run saves the reviewed values in the course drafts folder and writes nothing; the second writes exactly those, holds any student whose source score or target grade changed since, and reads the grades back. A rerun writes nothing new. It never enters a zero for missing work and does not change posting: grades stay hidden under a manual posting policy. The target must be an ordinary points assignment (on_paper or none), not a quiz. The sources still count toward the course grade until they are moved to a no-weight assignment group with an assignment update. Use preview first, then write after the teacher's go-ahead.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in CarryGradesInput) (TextOutput, error) {
		args := []string{"carry-grades", in.Course, strconv.FormatInt(in.TargetID, 10)}
		for _, id := range in.SourceIDs {
			args = append(args, strconv.FormatInt(id, 10))
		}
		if in.Preview {
			args = append(args, "--preview")
		}
		return s.longCommand(ctx, args...)
	})
	addActionTool(server, "clear_work", "Remove the entered grades and/or the teacher's own comments from one assignment's submissions, so the gradebook and comments are empty again. Students' own comments, submitted work and files are never touched. An excused student keeps the excuse (no grade write; their teacher comments are still deleted), a teacher-final scoring lock is flagged `locked` rather than held, and a shared group grade is cleared once per group with its members listed. Refused: anonymous, moderated and closed-grading-period assignments. Preview first to see each row's grade and number of comments to delete (statuses change/nothing/held); then write after the teacher's go-ahead (changed/nothing/held/uncertain). After writing it reads the submissions back and holds any row whose grade or comment is still present. A quiz's item points and fudge points are not changed, so check quizzes in SpeedGrader.", true, func(ctx context.Context, _ *mcp.CallToolRequest, in ClearWorkInput) (TextOutput, error) {
		args := []string{"clear-work", in.Course, strconv.FormatInt(in.AssignmentID, 10)}
		if in.Grades {
			args = append(args, "--grades")
		}
		if in.Comments {
			args = append(args, "--comments")
		}
		if in.Preview {
			args = append(args, "--preview")
		}
		return s.longCommand(ctx, args...)
	})
	addActionTool(server, "set_submission", "Write grade, lateness, excuse, Missing status and comments for named students or groups on an ordinary assignment or graded discussion, writing only the requested fields. The Engine checks all affected rows against their original values before changing excuses. A grade is points, a percent, complete/incomplete or a grading-scheme value, entered before Canvas applies its own late policy. A group row writes a shared group grade once and sends its comment to every member; an already-excused member keeps the excuse (flag kept_excused). A row combining an excuse change with a grade, lateness or comment runs the excuses first, then the grade or lateness, then the comment, and stops at the first step that fails or is uncertain. Preview shows current and new values, flags and holds; the apply never retries, and a timeout is reported uncertain. Held with the reason and nothing written: bad input, an unknown or duplicate student, no submission, a changed expected value, a typed grade on a New Quiz (use set_quiz_result), or a grade on a not-graded assignment. Refused: anonymous, moderated, closed-period, checkpointed-discussion and classic-quiz assignments.", true, func(ctx context.Context, _ *mcp.CallToolRequest, in SetSubmissionInput) (TextOutput, error) {
		args, err := s.batchInputArgs(in)
		if err != nil {
			return TextOutput{}, err
		}
		return s.longCommand(ctx, append([]string{"set-submission"}, args...)...)
	})
	addActionTool(server, "set_dates", "Write exact personal due, unlock and lock dates for named students across any number of assignments, as each student's own ad hoc override: an existing own override is updated (omitted fields keep their values) and otherwise one is created carrying all three dates, the unrequested ones taken from the student's current effective dates. remove deletes the student's own override. preview shows current effective dates, requested and resulting dates (a section or group override can keep a later date; the row says so) and flags earlier_than_current, after_lock and changes_visibility. Pass a preview row's current as expected so a date changed in Canvas meanwhile holds the row. Held with the reason and nothing written: bad input, an unknown student, a shared override or an unassignment (change those in Canvas), a checkpointed discussion, or a Canvas refusal such as a closed grading period. A rerun writes nothing for rows already done; a timeout is reported uncertain, never retried.", true, func(ctx context.Context, _ *mcp.CallToolRequest, in SetDatesInput) (TextOutput, error) {
		args, err := s.batchInputArgs(in)
		if err != nil {
			return TextOutput{}, err
		}
		return s.longCommand(ctx, append([]string{"set-dates"}, args...)...)
	})
	addActionTool(server, "set_quiz_result", "Set New Quiz item points, item comments and fudge points on named students' results, as the teacher would in SpeedGrader. Each value is exact, not an amount to add. Items and fudge go in one save per student; unnamed items, comments and fudge points stay as Canvas has them. Preview shows each row's current values, quiz total and version; a row whose version changed since is held. Held with the reason and nothing written: an unknown or duplicate student, no attempt, attempt or version mismatch, an item not in the result (a blank answer has no row and already counts 0), negative points, or an unreadable result. Refused: not a New Quiz, anonymous, moderated and closed-period assignments. Locks and excuses are flagged, not held.", true, func(ctx context.Context, _ *mcp.CallToolRequest, in SetQuizResultInput) (TextOutput, error) {
		args, err := s.batchInputArgs(in)
		if err != nil {
			return TextOutput{}, err
		}
		return s.longCommand(ctx, append([]string{"set-quiz-result"}, args...)...)
	})
	addActionTool(server, "pull_parent_report", "Read Canvas assignment facts for parent updates into a pseudonymized report. Defaults to the current grading period; choose an inclusive date range or named period for another scope. Released scores and submission evidence are current as of the pull; future work is listed separately. No contacts are included.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in ParentReportInput) (TextOutput, error) {
		args := append(append([]string{"parent-report"}, in.Courses...), in.Students...)
		if in.FullPeriod {
			args = append(args, "--full-period")
		}
		for _, opt := range []struct{ name, value string }{{"--from", in.From}, {"--through", in.Through}, {"--period", in.Period}, {"--timezone", in.Timezone}} {
			if opt.value != "" {
				args = append(args, opt.name, opt.value)
			}
		}
		return s.longCommand(ctx, args...)
	})
	addReadTool(server, "school_calendar", "Read the school calendar and the student facts that go with it, from local files (no Canvas call): timezone, start and end dates, grading periods, the current period and closures. With students or roster, each student's absences in the date range and saved extra-time allowances (days or percent, null when none saved); quiz accommodations and real names are never returned. Math does exact school-day calculations by id: school_time (late time between two instants, skipping weekends, closures and exclude_dates), school_dates (school days in a range) and shift_days (move a time by school days, keeping its wall-clock time across daylight saving). Each math result is {id, ...result} or {id, error}.", func(ctx context.Context, _ *mcp.CallToolRequest, in SchoolCalendarInput) (TextOutput, error) {
		args, err := s.batchInputArgs(in)
		if err != nil {
			return TextOutput{}, err
		}
		return s.command(ctx, append([]string{"school-calendar"}, args...)...)
	})
	addActionTool(server, "gradebook_facts", "Read compact Canvas facts for a grading period, a date range or named assignments, without writing to Canvas. Views: scores (entered and posted scores, status flags), timing (effective due date, attempt, submitted_at, lateness; history adds every attempt), dates (effective unlock, due and lock dates per student, the override that supplied the due date, and canvas_due_at when Canvas's own cached due date disagrees) and turn_in (due, submitted, submission types, lateness, graded, and before_enrollment for work due before the student's enrollment began; submission_types plus submitted_at tell offline work from a missing submission). Output is columnar tables of students (student_ref and alias, never names), assignments and rows with coverage and gaps; a Canvas null is null and a field Canvas did not return is the string unknown. Filters only (OR) and graded_since (AND) narrow rows. A result over 48 KB is written as one file per assignment plus manifest.json under courses/<course>/gradebook-facts/<run>/ and the reply carries the tables and the manifest. No submission bodies, attachments, comments or override titles are read out.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in GradebookFactsInput) (TextOutput, error) {
		args, err := s.batchInputArgs(in)
		if err != nil {
			return TextOutput{}, err
		}
		return s.longCommand(ctx, append([]string{"gradebook-facts"}, args...)...)
	})
	addActionTool(server, "copy_module", "Copies one module, by exact title, into each listed course using the teacher's key. A confirmed repeat proceeds with a note; an uncertain prior copy is held for reconciliation. State the module and the course list to the teacher before calling.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in CopyModuleInput) (TextOutput, error) {
		return s.longCommand(ctx, append([]string{"copy-module", in.SourceCourse, in.Module}, in.Courses...)...)
	})
	addActionTool(server, "copy_assignment", "Copy a plain assignment between configured courses, copying embedded Canvas files and preserving directions, points, dates and any rubric. Defaults unpublished. Optional module and assignment group IDs belong to the destination. Reuse the saved receipt to resume without duplicate assignments; no submissions, grades or overrides are copied.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in CopyAssignmentInput) (TextOutput, error) {
		if in.ModuleID < 0 || in.AssignmentGroupID < 0 {
			return TextOutput{}, fmt.Errorf("module_id and assignment_group_id must be positive when supplied")
		}
		args := []string{"copy-assignment", in.SourceCourse, in.Query, in.TargetCourse}
		if in.ModuleID != 0 {
			args = append(args, "--module-id", strconv.FormatInt(in.ModuleID, 10))
		}
		if in.AssignmentGroupID != 0 {
			args = append(args, "--assignment-group-id", strconv.FormatInt(in.AssignmentGroupID, 10))
		}
		if in.Published {
			args = append(args, "--published")
		}
		return s.longCommand(ctx, args...)
	})
	addActionTool(server, "prepare_family_contact", "Resolve a free-form contact.json audience against current Canvas courses and collaborative groups. Save audience.json and return pseudonymized recipients, message counts, warnings and blocking conflicts. Refreshing preserves outcomes. No email is sent and no addresses or Canvas user IDs are returned.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in FamilyContactInput) (TextOutput, error) {
		dir, err := s.coursePath(in.Folder)
		if err != nil {
			return TextOutput{}, err
		}
		return s.longCommand(ctx, "family-contact-prepare", dir)
	})
	addActionTool(server, "print_student_reports", "Save one PDF of student reports from a parent-update run folder (only report.json is needed; drafts.json adds optional intros), one student per page: assignment, due date and current grade, with a check box for work not yet due, in the teacher's Downloads folder, and open it for printing. Every student gets a page. Returns the file path and count only; the PDF holds student names and is outside the workspace. Nothing is sent or written to Canvas.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in StudentReportsInput) (TextOutput, error) {
		dir, err := s.coursePath(in.Folder)
		if err != nil {
			return TextOutput{}, err
		}
		return s.command(ctx, "student-report", dir)
	})
	addActionTool(server, "save_draft_pdf", "Save a printable Draft PDF of an assignment, Page, QuizForge quiz or results file in the teacher's Downloads folder and open it, laid out for paper from the shared draft rendering. The teacher copy includes settings, answer keys and private notes; handout: true keeps only what students see, for physical copies. Returns the file path only; a results PDF can hold student names and work and is outside the workspace. Nothing is written to Canvas.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in DraftPDFInput) (TextOutput, error) {
		path, err := s.coursePath(in.Path)
		if err != nil {
			return TextOutput{}, err
		}
		if in.Handout {
			return s.command(ctx, "draft-pdf", path, "--handout")
		}
		return s.command(ctx, "draft-pdf", path)
	})
	addReadTool(server, "list_modules", "List a configured course's Canvas modules through the CE-SE Engine.", func(ctx context.Context, _ *mcp.CallToolRequest, in CourseInput) (TextOutput, error) {
		return s.command(ctx, "modules", in.Course)
	})
	addReadTool(server, "list_group_sets", "List collaborative group sets in a configured course. Differentiation tags are excluded; use list_tags for those.", func(ctx context.Context, _ *mcp.CallToolRequest, in GroupSetsInput) (TextOutput, error) {
		return s.command(ctx, "groups", in.Course)
	})
	addReadTool(server, "list_groups", "List collaborative clubs. An exact group-set read includes stable-ref memberships and unassigned students; an exact group read includes memberships only when requested. Private names, logins and contact data are never returned.", func(ctx context.Context, _ *mcp.CallToolRequest, in GroupsInput) (TextOutput, error) {
		args := []string{"groups", in.Course, "--groups"}
		if in.GroupSetID > 0 {
			args = append(args, "--set", strconv.FormatInt(in.GroupSetID, 10))
		}
		if in.GroupID > 0 {
			flag := "--group"
			if in.IncludeMembers {
				flag = "--members"
			}
			args = append(args, flag, strconv.FormatInt(in.GroupID, 10))
		}
		return s.command(ctx, args...)
	})
	addActionTool(server, "replace_text", "Make a small exact correction in an existing course Page body or assignment description without regenerating it. Reads the live item into a fresh pulled file, holds if the optional baseline no longer matches or any find text matches zero or several places (unless all), and saves an edit of only the body. With push, the existing Page/assignment push sends it and keeps the edit if Canvas changed again; without push, the returned path waits for push_document after the teacher's go-ahead. Report held outcomes and their fresh version honestly.", true, func(ctx context.Context, _ *mcp.CallToolRequest, in ReplaceTextInput) (TextOutput, error) {
		args, err := replaceTextArgs(in)
		if err != nil {
			return TextOutput{}, err
		}
		return s.command(ctx, args...)
	})
	addReadTool(server, "list_page_revisions", "Read revision metadata for an exact course or group Page. Set revision_id to also read that revision's historical body; this does not identify every contributor or simultaneous edits.", func(ctx context.Context, _ *mcp.CallToolRequest, in PageRevisionsInput) (TextOutput, error) {
		args := []string{"page-history", in.Course, strconv.FormatInt(in.PageID, 10)}
		if in.GroupID != 0 {
			args = append(args, "--group", strconv.FormatInt(in.GroupID, 10))
		}
		if in.RevisionID != 0 {
			args = append(args, "--revision", strconv.FormatInt(in.RevisionID, 10))
		}
		return s.command(ctx, args...)
	})
	addReadTool(server, "read_workspace_file", "Read a root .md/.txt teacher reference, workspace instruction, playbook, context file, or course work file through its active authority. Returns authority metadata and the file hash. Hidden folders, .cse, and Engine files are blocked.", func(_ context.Context, _ *mcp.CallToolRequest, in ReadFileInput) (TextOutput, error) {
		path, err := s.readablePath(in.Path)
		if err != nil {
			return TextOutput{}, err
		}
		b, err := readLimited(path, maxWorkspaceFile)
		if err != nil {
			return TextOutput{}, err
		}
		if len(b) > maxWorkspaceFile {
			return TextOutput{}, fmt.Errorf("file exceeds the %d-byte read limit", maxWorkspaceFile)
		}
		h := sha256.Sum256(b)
		location, authority, locationErr := s.rulesMetadata(in.Path)
		if locationErr != nil {
			return TextOutput{}, fmt.Errorf("teacher rules location unavailable: %w", locationErr)
		}
		return TextOutput{Text: fmt.Sprintf("path: %s\nmode: %s\ninstall_root: %s\nrules_root: %s\nauthority_root: %s\nsha256: %x\n\n%s", filepath.ToSlash(in.Path), location.Mode, location.InstallRoot, location.RulesRoot, authority, h, string(b))}, nil
	})
	addActionTool(server, "init_results", "Start a results file for a pulled individual packet under its assignment's scoring/ folder: the packet path and assignment snapshot, component/criterion field examples, each student's work-file path, exact current attempt, allowed operation and any discussion-evidence digest. An earlier interpretation and scoring_basis are reused; remaining judgment is blank and must be filled. For feedback without scores use comment-only with header none and omit components. Never writes to Canvas.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in PathInput) (TextOutput, error) {
		if _, err := s.coursePath(in.Path); err != nil {
			return TextOutput{}, err
		}
		return s.command(ctx, "results-init", in.Path)
	})
	addActionTool(server, "check_reading", "Check student read-aloud recordings for completion. For each attempt in a pull_work packet that has a verbatim transcript saved beside its recording (attachments/<student_ref>/attempt-N/transcript.vtt or transcript.txt, written with write_workspace_file and a first-line source note), align it with the passage file and write reading-check.yaml: coverage, skipped and extra stretches with timestamps (VTT), reading pace, a count of isolated word differences, and flags (stopped_early, wrong_passage, no_speech). Attempts without a transcript are listed as not checked. It measures whether the passage was read in full, not word accuracy. Never writes to Canvas.", false, func(ctx context.Context, _ *mcp.CallToolRequest, in CheckReadingInput) (TextOutput, error) {
		for _, p := range []string{in.Packet, in.Passage} {
			if _, err := s.coursePath(p); err != nil {
				return TextOutput{}, err
			}
		}
		return s.command(ctx, "check-reading", in.Packet, "--passage", in.Passage)
	})
	s.registerOperationTools(server)
	s.registerWorkspaceTools(server)
	s.registerAudioTool(server)
	s.registerSessionTools(server)
	return server, func() { cancel(); s.stopSessions() }
}

func addReadTool[In any](server *mcp.Server, name, description string, fn func(context.Context, *mcp.CallToolRequest, In) (TextOutput, error)) {
	addTool(server, name, description, mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPointer(externalTool(name))}, fn)
}

func addActionTool[In any](server *mcp.Server, name, description string, destructive bool, fn func(context.Context, *mcp.CallToolRequest, In) (TextOutput, error)) {
	addTool(server, name, description, mcp.ToolAnnotations{DestructiveHint: &destructive, OpenWorldHint: boolPointer(externalTool(name)), ReadOnlyHint: false}, fn)
}

func externalTool(name string) bool {
	switch name {
	case "set_quiz_accommodations", "set_tags", "list_tags", "assign_to", "audience_report", "set_file_access", "list_external_resources", "copy_assignment", "engine_info", "prepare_audience", "prepare_family_contact", "list_courses", "list_modules", "list_group_sets", "list_groups", "pull_work", "pull_parent_report", "gradebook_facts", "late_sweep", "personal_dates", "retake", "carry_grades", "clear_work", "set_submission", "set_quiz_result", "set_dates", "pull", "copy_module", "list_rubrics", "replace_text", "list_page_revisions", "inbox_list", "inbox_read", "inbox_reply", "inbox_set_state", "print_student_reports", "start_local_ui", "push_document", "post_results", "push_quiz", "upload_file", "list_quiz_points", "set_quiz_points", "canvas_get":
		return true
	default:
		return false
	}
}

func boolPointer(v bool) *bool { return &v }

func addTool[In any](server *mcp.Server, name, description string, annotations mcp.ToolAnnotations, fn func(context.Context, *mcp.CallToolRequest, In) (TextOutput, error)) {
	// Results are prose or Markdown, so they go out as one plain text block. Out is
	// any on purpose: the SDK then adds no output schema to the tool list and no
	// second structured copy of every result.
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description, Annotations: &annotations}, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := fn(ctx, req, in)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: resultText(out)}}}, nil, nil
	})
}

// staleAdapterNotice is returned instead of running a command when this adapter is older than
// the Engine now installed. After an update, os.Executable still names the old path, which now
// holds the new Engine, so an old adapter would start new child Engines (mixed versions) until
// the app is restarted. Status and update commands stay allowed so the agent can still explain.
const staleAdapterNotice = "CanvasExpert was updated. Close and reopen this app so it loads the new version; nothing was run."

func (s *Server) staleAdapter(args []string) error {
	if BuildKind != "release" || len(args) == 0 || args[0] == "version" || args[0] == "update" {
		return nil
	}
	m, ok, err := workspace.ReadEngineManifest(s.root)
	if err != nil || !ok || m.Identity == "" {
		return nil
	}
	if workspace.ArtifactIdentity(Version, BuildKind, Revision, BuiltAt) != m.Identity {
		return errors.New(staleAdapterNotice)
	}
	return nil
}

func (s *Server) command(ctx context.Context, args ...string) (TextOutput, error) {
	if err := s.staleAdapter(args); err != nil {
		return TextOutput{}, err
	}
	full := append([]string{"--workspace", s.root}, args...)
	// A stalled Canvas call must not hold the client's tool call forever.
	timeout := commandTimeout
	if len(args) > 0 && (args[0] == "pull-work" || (args[0] == "pull" && len(args) > 1 && args[1] == "discussion")) && pullCommandTimeout > timeout {
		timeout = pullCommandTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	graceful := len(args) > 0 && gracefulStop[args[0]]
	var cmd *exec.Cmd
	switch {
	case s.newChild != nil:
		cmd = s.newChild(full)
	default:
		exe, err := os.Executable()
		if err != nil {
			return TextOutput{}, err
		}
		if graceful {
			cmd = exec.Command(exe, full...)
		} else {
			cmd = exec.CommandContext(ctx, exe, full...)
		}
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var err error
	if graceful {
		err = runGraceful(ctx, cmd)
	} else {
		err = cmd.Run()
	}
	result := strings.TrimSpace(stdout.String())
	if stderr.Len() > 0 {
		if result != "" {
			result += "\n"
		}
		result += strings.TrimSpace(stderr.String())
	}
	// A graceful stop that ran out of time is a normal, resumable result.
	if graceful && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		note := "Stopped at the time limit after finishing the item in progress; nothing was lost. Run the same tool again to continue with the items that were not started."
		if result != "" {
			result += "\n"
		}
		return TextOutput{Text: result + note, State: "incomplete", Outcome: exit3Outcome(args)}, nil
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 3 {
			// Exit 3 means some items were held, stopped or not completed: the outcomes are the
			// result, not a tool failure.
			return TextOutput{Text: result, State: "incomplete", Outcome: exit3Outcome(args)}, nil
		}
		return TextOutput{}, fmt.Errorf("CE-SE command failed: %w\n%s", err, result)
	}
	return TextOutput{Text: result}, nil
}

// gracefulStop lists the batch writers whose child Engine finishes the item in flight and stops
// before the next one when its stdin is closed. Other commands are killed on cancel as before.
var gracefulStop = map[string]bool{"post": true, "push-quiz": true}

// stopGrace is how long a stopping child may finish its item before it is killed.
var stopGrace = 2 * time.Minute

// runGraceful runs cmd with a stdin pipe the child watches. When ctx ends (the client cancelled
// or the time limit passed) the pipe is closed so the child stops between items; a child that
// does not exit within stopGrace is killed, and the receipts reconcile on the next run.
func runGraceful(ctx context.Context, cmd *exec.Cmd) error {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "CSE_STOP_ON_STDIN_CLOSE=1")
	if err = cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
	}
	_ = stdin.Close()
	select {
	case err = <-done:
		return err
	case <-time.After(stopGrace):
		_ = cmd.Process.Kill()
		return <-done
	}
}

// exit3Outcome names exit code 3: batch commands report partial progress, single-target
// commands report that they held.
func exit3Outcome(args []string) string {
	if len(args) > 0 {
		switch args[0] {
		case "pull-work", "post", "push", "push-quiz", "set-tags", "assign-to", "quiz-accommodations", "upload-file", "prepare-audience", "inbox-set-state", "set-submission", "set-quiz-result", "set-dates":
			return "partial"
		}
	}
	return "held"
}

type ListCoursesInput struct {
	Source string `json:"source,omitempty" jsonschema:"configured (default) reads saved selections without Canvas; canvas discovers the live catalog"`
}

type configuredCourses struct {
	Source      string          `json:"source"`
	Root        string          `json:"root"`
	InstallRoot string          `json:"install_root"`
	RulesRoot   string          `json:"rules_root"`
	Mode        string          `json:"mode"`
	Instance    string          `json:"instance"`
	Courses     []domain.Course `json:"courses"`
	// FoundSync lists shared folders this PC could use but doesn't yet.
	FoundSync []string `json:"found_sync,omitempty"`
	SyncNote  string   `json:"sync_note,omitempty"`
}

func (s *Server) listCourses(ctx context.Context, in ListCoursesInput) (TextOutput, error) {
	switch in.Source {
	case "canvas":
		return s.command(ctx, "courses")
	case "", "configured":
		path, err := s.readablePath("context/courses.md")
		if err != nil {
			return TextOutput{}, err
		}
		var config domain.CourseConfig
		if _, err := workspace.ReadDocument(path, &config); err != nil {
			return TextOutput{}, err
		}
		if config.Courses == nil {
			config.Courses = []domain.Course{}
		}
		location, _ := workspace.GetRulesLocation(s.root)
		found := workspace.DiscoverUserSync(s.root)
		b, err := json.Marshal(configuredCourses{Source: "configured", Root: s.root, InstallRoot: location.InstallRoot, RulesRoot: location.RulesRoot, Mode: location.Mode, Instance: config.Instance, Courses: config.Courses, FoundSync: found, SyncNote: workspace.UnconnectedSyncNote(found)})
		return TextOutput{Text: string(b)}, err
	default:
		return TextOutput{}, errors.New("source must be configured or canvas")
	}
}

// replaceTextArgs builds the replace-text command; arguments go to the Engine
// directly, never through a shell.
func replaceTextArgs(in ReplaceTextInput) ([]string, error) {
	if err := requireCourse(in.Course); err != nil {
		return nil, err
	}
	if in.Target != "page" && in.Target != "assignment" {
		return nil, errors.New("target must be page or assignment")
	}
	if len(in.Replacements) == 0 {
		return nil, errors.New("at least one replacement is required")
	}
	args := []string{"replace-text", in.Course, in.Target, in.Query}
	for _, r := range in.Replacements {
		args = append(args, "--find", r.Find, "--replace", r.Replace)
		if r.All {
			args = append(args, "--all")
		}
	}
	if in.ExpectUpdatedAt != "" {
		args = append(args, "--expect-updated-at", in.ExpectUpdatedAt)
	}
	if in.ExpectBodySHA256 != "" {
		args = append(args, "--expect-sha256", in.ExpectBodySHA256)
	}
	if in.Push {
		args = append(args, "--push")
	}
	return args, nil
}
