package localui

import (
	"net/http"
)

type capabilityStatus string

const (
	capabilityGreen  capabilityStatus = "green"
	capabilityYellow capabilityStatus = "yellow"
	capabilityRed    capabilityStatus = "red"
)

type capability struct {
	Title, Detail string
}

type capabilityGroup struct {
	Title, Summary string
	Status         capabilityStatus
	Items          []capability
}

// This page is the teacher-facing status: for each feature, what works, its main limit, and whether
// it was checked in Canvas Live, tested locally only, or is pending. Edit it when one of those changes.
// Dates, IDs, observations and test details belong only in docs/engine-capabilities.md.
const capabilitiesReviewed = "2026-12-21"

var capabilityGroups = []capabilityGroup{
	{
		Title: "Working with recorded evidence", Status: capabilityGreen,
		Summary: "The tools below have recorded checks within each feature's stated scope. These checks do not establish every client or student workflow.",
		Items: []capability{
			{"Discover teacher courses and read modules", "Lists your Canvas courses and their modules. Checked in Canvas Live."},
			{"Write New Quiz item points and item comments", "Saves points and a comment for each written question, and Canvas computes the total. Checked in Canvas Live. It uses an undocumented Canvas call; if Canvas changes it, scoring stops and you enter points in SpeedGrader. How students see the item comments has not been checked, and later fixes for edited questions and 0-point essays are tested locally only."},
			{"Collaborative group sets, clubs, and Pages", "Creates, reads and updates group sets, clubs and their members, and Pages the group can edit. Checked in Canvas Live. Student self sign-up and the student view have not been checked."},
			{"Git-managed install (release tooling and Engine support)", "Installs and updates CanvasExpert from GitHub while keeping your own choices. Installs and updates ran on the developer's PC. No teacher has yet updated this way with their own agent, no district PC has tried it, and the newest update steps are tested locally only."},
			{"Individual assignments for selected book clubs", "Gives an assignment to the students in chosen book clubs, with each student submitting their own work. Tested locally only; direct access, shared modules and the student view have not been checked in Canvas Live."},
			{"Course Pages for selected book clubs", "Limits a course Page to chosen book clubs and keeps its other access settings. Reading an affected Page was checked in Canvas Live; changes are tested locally only, and the student view has not been checked."},
			{"Remove or replace module items", "Removes a module item or swaps in another at the same position. The content itself stays in the course. Tested locally only; not yet checked in Canvas Live."},
			{"New Quizzes for selected book clubs", "Gives a New Quiz to the students in chosen book clubs, with one gradebook column and independent answers. Tested locally only; not yet checked in Canvas Live or from the student view."},
			{"A whole club unit in one shared module", "Puts a Page, an assignment and a New Quiz for the same clubs into one module, each limited to those clubs. Tested locally only; the module list and student view have not been checked in Canvas Live."},
			{"Manage book clubs and collaborative group work", "Runs book club groups, Pages, discussions, shared assignments and group or individual grades. The main steps were checked in Canvas Live; later fixes are tested locally only. Self sign-up, excused or hidden members and the student view have not been checked. Peer critique, group calendars and conference slots are not built."},

			{"Create assignments with directions, points, dates, and submission settings", "Creates assignments with directions, points, dates and submission settings. Checked in Canvas Live. The newer default of one submission is tested locally only."},
			{"Publish assignments when requested", "Publishes when you ask, after any requested rubric and module placement succeed. Checked in Canvas Live."},
			{"Edit existing assignments while preserving unrelated content", "Changes only what you ask for. If the assignment changed in Canvas meanwhile, it stops and keeps your unsent edit. Checked in Canvas Live."},
			{"Create and attach assignment rubrics", "Builds a rubric and attaches it to an assignment. New rubrics never calculate the Canvas grade by themselves. Creating and attaching were checked in Canvas Live; later fixes are tested locally only."},
			{"Sync to SIS on assignments and New Quizzes", "Turns Sync to SIS on or off for assignments and New Quizzes. It is on by default for graded work. Tested locally only; not yet checked in Canvas Live."},
			{"Edit an attached rubric (criteria, ratings, title, comment mode)", "Changes the criteria, ratings, title or comments setting of a rubric used by one assignment and not yet used for scoring. Shared or already used rubrics are left alone. Tested locally only; not yet checked in Canvas Live."},
			{"Edit a New Quiz's rubric, assignment group and base dates", "Attaches a rubric to a New Quiz, checked in Canvas Live. Changing its assignment group and dates, and keeping its limit to certain students, are tested locally only."},
			{"Read Canvas data no command covers (cse api)", "Lets the agent look up Canvas information no other tool covers. It cannot change anything. Checked in Canvas Live. Hiding student names in these results is tested locally only, and names written inside messages or student work are not hidden."},
			{"Place newly created assignments in existing modules", "Adds new assignments to a module you already have, without duplicates. Checked in Canvas Live."},
			{"Pull text submissions and prior attempts", "Brings in typed work, earlier attempts and images from the directions. Checked in Canvas Live. The newer, smaller file layout is tested locally only."},
			{"Author ungraded group discussions", "Creates group discussions, reads whole threads and posts teacher replies. Checked in Canvas Live. The student view, attachments and notifications have not been checked."},
			{"Author graded discussions", "Creates a graded discussion with a rubric and group set. Checked in Canvas Live. Discussions that belong to one group, and announcements, cannot be graded. Checkpoints and the student view have not been checked."},
			{"Assess graded discussion work individually", "Scores each student on their own posts, with the thread as context. One entry was scored and posted in Canvas Live. Attachment handling and later fixes are tested locally only. Checkpoints and the student view have not been checked."},
			{"Group work verified in Canvas Live", "Group sets, clubs, Pages, discussions, modules, shared submissions, and shared or individual grades worked in Canvas Live on test content. Self sign-up, checkpoints, excused or hidden members, and student views and notifications have not been checked."},
			{"Pull shared group assignment submissions", "Brings in a group's shared submission with its members. Checked in Canvas Live. If members' files differ or are missing, the shared score waits. That newer file check is tested locally only."},
			{"Post shared group grades and feedback", "Posts one grade and rubric to the whole group, with group or private comments. Checked in Canvas Live. Later timing fixes are tested locally only, and excused or hidden members have not been checked."},
			{"Post individual grades on a shared group product", "Gives students different grades and private comments on shared work. Checked in Canvas Live. Later safety checks are tested locally only. Late timing for each student and the student view have not been checked."},
			{"Download file submissions and expose readable text", "Saves every file a student turns in, whatever its type or size, and reads small text files directly. A small text file was checked in Canvas Live. Other types on ordinary assignments and very large files are tested locally only. Whether the agent can open a file depends on your agent app."},
			{"Calculate component scores, unequal weights, and rubric-to-assignment scaling", "Adds up parts, unequal weights and different point scales exactly. The math is tested locally."},
			{"Grade assignments without a Canvas rubric", "Scores with a rubric you describe, without adding one to Canvas, and posts the grade and feedback. The newer results setup is tested locally only."},
			{"Post honest grades, rubric assessments, and feedback", "Posts grades, rubric scores and feedback. Checked in Canvas Live with real classes. A write Canvas accepts counts as done; the current posting steps are tested locally only."},
			{"Feedback layout: overall, items, late marker and exemplar follow-up", "Leads the comment with the score, then each part, then feedback, and can send an exemplar later without touching the grade. An earlier layout was checked in Canvas Live; the current layout is tested locally only."},
			{"Post correctly when Canvas automatically grades from the rubric", "Handles rubrics that Canvas uses to calculate the grade. An earlier version was checked in Canvas Live; the current version is tested locally only."},
			{"Revise a selected feedback comment without changing the grade", "Changes one feedback comment and leaves the grade alone. Checked in Canvas Live, with no duplicate comment."},
			{"Apply supplied lateness timing and let Canvas calculate deductions", "Records how late work was and lets Canvas take the deduction. If the due date changed, timing waits while grading continues. Checked in Canvas Live for assignments; clearing a late mark on a New Quiz is tested locally only."},
			{"Create New Quizzes from QuizForge files", "Builds an unpublished New Quiz with all common question types, reading passages, settings and answer feedback. Creating quizzes and passages was checked in Canvas Live. Later feedback and resume changes are tested locally only, and the student view has not been checked."},
			{"Differentiated hub: restricted tier pages linked from an assignment or quiz", "Creates a Page for each level that only the matching students can open, linked from the assignment. Checked in Canvas Live for assignments; New Quizzes are tested locally only. Levels can be added only when creating. What students see has not been checked."},
			{"Recover interrupted work, avoid duplicate writes, and continue independent students", "Picks up where it stopped without posting twice, and one student's problem does not stop the others. Repeats and recovery were checked in Canvas Live; continuing with other students is tested locally only."},
			{"Keep teacher-final scoring decisions", "Under Students, Protected grades marks a grade as final so scoring skips it. Tested locally only; not yet checked in Canvas Live."},
		},
	},
	{
		Title: "Partial or awaiting meaningful validation", Status: capabilityYellow,
		Summary: "This group includes implemented features awaiting validation and features with partial support. Each entry states its limits and remaining checks; pending evidence alone does not prevent supported use.",
		Items: []capability{
			{"Grading timetable on new assignments", "Removed in 2.20. Your directions now state any closing dates. Tested locally only."},
			{"School calendar reader (school_calendar)", "Reads your school calendar, closures, grading periods, saved absences and extra time to count school days exactly. Tested locally only. It does not contact Canvas."},
			{"Personal dates (set_dates)", "Previews and sets individual due dates for students across assignments. Updating one student's existing date was checked in Canvas Live. Creating, removing and other date changes are not yet checked there."},
			{"Compact Canvas facts (gradebook_facts)", "Gives the agent short tables of scores, dates and turn-in status, without student names. Only the dates table was checked in Canvas Live, on one assignment; the rest is tested locally only."},
			{"Classroom team points removed", "Removed in 2.20. Your existing files and records are untouched. Tested locally only."},
			{"Team teaching and STAD removed in 2.20", "Removed in 2.20. Your existing course files and records still work. Tested locally only."},
			{"Copy an assignment between courses, paper assignments, assignment groups", "Copies an assignment, its rubric and its files to another of your courses, without student work or grades. Also sets up paper assignments and assignment groups. Tested locally only; not yet checked in Canvas Live."},
			{"Copy a module to your other courses", "Copies a module to your other courses. If an earlier copy may have gone through, it stops so you can check. Tested locally only; the current version is not yet checked in Canvas Live."},
			{"Reusable teacher preferences, course notes and assignment exemplars", "Remembers your preferences, course habits, model answers and skills to reteach. Saving and sharing the files is tested locally only. How well agents use them in real classes has not been checked."},
			{"Print a student Pokémon reference", "Prints a private key of real names and made-up names, or a roster checklist. Tested locally and in a browser with made-up students; printing on paper has not been checked."},
			{"Send a new Canvas Inbox message to students", "Starts a private Canvas message to each student you name in one course. If any name does not match the roster, nothing is sent. No attachments. Tested locally only; not yet checked in Canvas Live."},
			{"Read and manage existing Canvas Inbox threads", "Reads Inbox threads, replies, marks them read and archives them. Checked in Canvas Live. Mark unread, return to inbox and notifications have not been checked."},
			{"Results drafts and feedback without scores", "Sends feedback alone when there is no score or rubric. Tested locally only; not yet checked in Canvas Live."},
			{"Assign To by differentiation tag", "Assigns modules, Pages, quizzes, assignments and discussions to differentiation tags by name, with a preview first. Checked in Canvas Live. Protecting submitted work when a tag is removed is tested locally only."},
			{"Quiz corrections for points (default)", "Removed. Quizzes no longer offer points back unless you set a corrections policy. This is agent guidance, not a Canvas feature."},
			{"Timing and parent-report limits found in review", "Fixes to group late timing, saved timing history and hidden grades in family reports. Tested locally only; not yet checked in Canvas Live or with families."},
			{"Calendar-backed late timing and late-only operations", "Uses your school calendar to work out how late work was, then records it. Tested locally only; not yet checked in Canvas Live."},
			{"Late-work limit and personal dates", "Applies your late-work rules, including each student's own dates. Tested locally only; not yet checked in Canvas Live."},
			{"Paper corrections page and changed-in-Canvas tray", "Under Cool tools, fill in half the missed points back on daily work, up to the limit in your grading notes, or type your own score; save corrections on majors for later, and see scores changed in Canvas without a comment. Posting was checked in Canvas Live with the Canvas test student; the limit and typed scores are tested locally only. Late penalties are unchecked."},
			{"Fix late marks for a class: extra days, absences and the sweep", "Corrects late marks for a class after extra days or absences, with a preview first. Tested locally only; not yet checked in Canvas Live."},
			{"One gradebook column from several assignments (bridge)", "Combines scores from several assignments into one column using your rule, with a preview first. Tested locally only; not yet checked in Canvas Live."},
			{"Major retakes, honest-effort floor and exemplars", "Sets up a private retake quiz with its own dates, and applies retake credit or your minimum score. Tested locally only; the current version is not yet checked in Canvas Live."},
			{"Remove grades and teacher comments (clear-work / clear_work)", "Clears an assignment's grades and your comments, with a preview first. Student work and student comments stay. Tested locally only; not yet checked in Canvas Live, including whether a New Quiz grade clears."},
			{"Write New Quiz item points, item comments and fudge points (set-quiz-result / set_quiz_result)", "Changes question points, question comments and fudge points for a student in one save. Fudge points were checked in Canvas Live; saving points and comments together with them is tested locally only."},
			{"Re-score one student; explain each fudge change", "Re-scores only the students you name, replaces the agent's earlier scoring comment and explains a fudge change. Your own comments stay. Tested locally only; not yet checked in Canvas Live."},
			{"Current-period parent report inventory", "Lists each student's work for the grading period or dates you choose, with scores and turn-in status. Earlier versions read real classes in Canvas Live without changing anything; the current version is tested locally only. Selecting undated or upcoming work exactly is unfinished."},
			{"Group-work limits found in follow-up review", "Fixes to group grading, comments, discussion replies and group settings. Tested locally only; the fixes are not yet checked in Canvas Live."},
			{"CanvasExpert WebUI desktop shortcut", "Setup puts a CanvasExpert shortcut on your Windows desktop and leaves a different shortcut of the same name alone. Tested locally only; a teacher's own setup and district PCs have not been checked."},
			{"Home page commands", "Home shows your courses, a grading queue, quick tools and task prompts to copy into your agent. You can edit the prompts. Nothing is sent to Canvas or an agent from Home. Tested locally and in a browser with made-up data; not yet checked by a teacher."},
			{"Write grade, lateness, excuse, Missing and comments on an assignment or graded discussion (set-submission / set_submission)", "Writes a grade, late time, excuse, Missing status or comment directly, with a preview first. Grade, Missing and excuse were checked in Canvas Live for one student with nothing turned in. Submitted work, late deductions, comments and group grades are not yet checked there."},
			{"Cool tools: name picker and team builder", "Picks names at random or splits the class into teams, full screen if you like, skipping students marked absent. Nothing goes to Canvas. Tested locally and in a browser; not yet used in a classroom."},
			{"Cool tools: seating chart", "Draw your room, then shuffle seats with private rules such as keep apart or near the front. Nothing goes to Canvas. Tested locally and in a browser with a made-up class. Print and full screen have not been checked."},
			{"Light/Dark WebUI appearance", "Switches the pages between light and dark, with two styles to choose from. Tested locally and in a browser; not yet checked by a teacher."},
			{"Native Windows UserSync folder chooser", "Browse opens the normal Windows folder window to choose your shared folder. Tested locally only; not yet confirmed on a teacher's install."},
			{"Portable startup without PATH changes", "Runs from its own folder, with nothing extra to install. If you move the folder, reconnect your agent apps. Tested locally only; not yet checked with real agent apps."},
			{"Restrictive district Windows 11", "On one district desktop, Microsoft Defender blocked CanvasExpert, and only IT can allow it. On one district laptop the program started, but full setup was not tried. Setup explains the block and drafts a note to IT. Later fixes are tested locally only."},
			{"Dev Hub launcher", "Opens the pages from the development copy. For developers only. Startup is partly tested locally; the full start was not checked."},
			{"Family Contact", "Prepares one Outlook email for each family about an activity or reminder. You check them on a private page and choose Send or Drafts only. Needs classic Outlook. A draft with made-up data was checked in Outlook; no real family email has been sent this way."},
			{"Parent updates by Outlook", "Prepares a grade update email for each family. You check them on a private page before anything goes out. Needs classic Outlook. Earlier versions read a real class and saved Outlook drafts; the current version is tested locally only and has not been sent to families."},
			{"Printable student reports", "Makes a PDF with one grade-check page for each student, saved in Downloads. An earlier version made a PDF for a real class list; the current sheet is tested locally only, and printing on paper has not been checked."},
			{"Private student and parent contact setup", "Under Students, keep each student's made-up name, Goes By name and family contacts. Agents never see contacts. Tested locally and in a browser with made-up data; sharing between PCs has not been confirmed. Texting is not available."},
			{"Automatic Canvas connection check in Home and Connections", "Home and Settings show whether Canvas is connected. A connected result was checked in Canvas Live; rejected and unavailable results are tested locally only."},
			{"Choose and test the saved teacher-rules UserSync folder", "Choose the shared folder for your rules and test that this PC can read it. Tested locally and in a browser; syncing by OneDrive or Google Drive has not been confirmed."},
			{"Set up an agent connection", "Connects CanvasExpert to Claude, ChatGPT or Antigravity and checks the setup. Tested locally only, except that Antigravity listed the tools on a real PC. A trial on a new laptop hit problems that have since been fixed in local tests; a complete first setup has not been confirmed."},
			{"Use reusable teacher setup across PCs", "Shares your rules, courses, student settings and contacts between PCs through a OneDrive or Google Drive folder. Student work and grading files stay on each PC. Tested locally only; syncing to a second real PC has not been confirmed."},
			{"Local MCP adapter for agent connections", "Gives your agent app the CanvasExpert tools. Tested locally only for the current version; an earlier version was used from a cloud Claude session. Stopping most grade and quiz writes finishes the current student or quiz first, but other tools stop at once."},
			{"Dev, UserInstall, UserSync and MCP configuration", "Keeps the development copy, your own folder and the optional shared folder separate, and leaves your other app settings alone. Tested locally only; not yet confirmed with real agent apps."},
			{"Keep teacher choices across updates", "Updates replace only playbooks you have not edited, and never touch your overrides or saved context. Worked on the teacher's own install. A colleague's update has not been checked."},
			{"New Quiz written items (essay, file upload) in push-quiz", "Creates essay questions with word limits and file upload questions with allowed file types and a file count. Checked in the Canvas Live quiz editor. Whether Canvas stops students at the limits has not been checked."},
			{"New Quiz hot-spot questions with a local image in push-quiz", "Creates a question where students click a spot on your picture. Tested locally only; not yet checked in Canvas Live or from the student view."},
			{"Score New Quiz written work (ECR/SCR)", "Reads essays and uploaded files, then posts points and feedback for each question. Reading work and posting feedback were checked in Canvas Live with real classes. Saving fudge points with question points, and the newer feedback layout, are tested locally only."},
			{"Author standalone Pages and rich assignment directions", "Creates and edits course Pages and assignment directions with tables, images, links and code. An assignment with an audio player was checked in Canvas Live. Page display and wider student access have not been checked."},
			{"Download Canvas direction images with authentication", "Saves images from the directions so the agent can see them. The current sign-in fix is tested locally only; not yet checked in Canvas Live."},
			{"Small text corrections in Pages and assignment directions", "Fixes exact words in a Page or assignment and leaves everything else alone. If the words are missing or appear more than once, it stops. Checked in Canvas Live. The student view has not been checked."},
			{"Upload course assets with reusable receipts", "Uploads files to your course and reuses them instead of uploading twice. Hidden files still open for anyone with the link. Tested locally only, apart from one hidden upload checked in Canvas Live; student access to files, video and captions has not been checked."},
			{"Assemble native modules from existing content", "Adds Pages, files, assignments, discussions, links and headings to a module in order. Headings, discussions and links were checked in Canvas Live; other items are tested locally only. Placing an item does not publish it or give students access."},
			{"Missing and blank work", "Records Missing status and the score you choose for blank work. Tested locally only; not yet checked in Canvas Live for this scoring path."},
			{"Teacher-directed adjustments", "Posts the grade you direct while the feedback and rubric keep the honest score. Tested locally only; not yet checked in Canvas Live."},
			{"Print a Draft PDF of an assignment, Page, quiz or scores", "Saves a PDF of an assignment, Page, quiz or scores to look over or hand out. It is close to the Canvas version, not an exact copy. Tested locally only; not yet checked on a school PC."},
			{"Native New Quiz file-read launch compatibility", "Downloads files students upload to a New Quiz. One Word file was checked in Canvas Live and arrived complete."},
			{"Explicit New Quiz accommodations", "Gives named students extra time, extra attempts or fewer choices on a quiz. Checked in Canvas Live, and the test student received the extra time and attempt. Settings for a whole course have not been checked."},
			{"Private saved quiz settings", "Under Students, save each student's quiz time and fewer-choices settings. New quizzes apply them before publishing. Tested locally only; not yet checked in Canvas Live from start to finish."},
			{"Exact feedback sample in the conversation", "Shows you one student's exact comment in the conversation before posting. Tested locally only; not yet confirmed in every agent app."},
			{"Manage differentiation tags on request", "Creates, renames and deletes tags and moves students between them, with a preview first. Submitted work is protected. Tested locally only; the full tool is not yet checked in Canvas Live."},
			{"Reuse existing and personal library rubrics", "Attaches a rubric you already have in Canvas or in your own library. Checked in Canvas Live. How it looks in Canvas and rubrics shared by the school have not been checked."},
			{"Inspect and pull existing Canvas rubrics", "Lists rubrics and saves a copy to your library. Checked in Canvas Live without changing anything. Rubrics shared by the school are tested locally only."},
			{"Edit existing New Quiz text, links and settings", "Changes a quiz's title, directions, question wording and feedback. Directions, wording and feedback were checked in Canvas Live. Changing settings such as time and attempts is tested locally only. Passages and question banks cannot be edited, and the student view has not been checked."},
			{"Assignment and New Quiz edits", "Changes question points and access codes, leaves an assignment out of the final grade, or publishes a quiz after saved accommodations. Tested locally only; not yet checked in Canvas Live."},
			{"Add a passage read-aloud to a new assignment", "Puts an audio player for the passage in a new assignment. Playback started in Canvas Live as the Test Student on Windows. Nobody has yet confirmed the sound, and student devices have not been checked."},
			{"Create an assignment that takes a Canvas Media Recording", "Creates an assignment where students record audio or video in Canvas. Tested locally only; not yet checked in Canvas Live or on student devices."},
			{"Add a passage read-aloud to a new New Quiz", "Puts an audio player for a passage in a new quiz. Playback worked in Canvas quiz Preview, but the current steps are tested locally only. Student access and devices have not been checked."},
			{"Read-aloud measurements", "Compares a student's reading transcript with the passage and reports skipped, extra and repeated words. The agent judges whether it is complete. Tested locally only; not yet checked in Canvas Live."},
			{"Read PDF, Word, image, and other non-text attachment contents", "Saves the original file for the agent to open. Whether it can read a PDF, slides, image or scan depends on your agent app. From Canvas Live, one Word file downloaded complete and one directions image was read. When the agent cannot see enough to score, it should say so."},
			{"Faster scoring pulls and posts", "Reads and posts several students at once. Faster reading was checked in Canvas Live without changing anything. Posting several students at once and quiz file uploads are tested locally only."},
			{"Score spread and smaller scoring references", "Shows the range of scores before you approve them, and lets the agent read shorter instructions. Tested locally only."},
			{"Continue scoring pulls after an assignment fails", "If one assignment cannot be read, the others still come through and the problem is named. Tested locally only; not yet checked in Canvas Live."},
			{"List a scoring session before pulling", "Lists what needs scoring so you can choose before any student work is brought in. Tested locally only; not yet checked in Canvas Live."},
			{"Discover submitted attempts after an earlier grade", "Finds work turned in after a grade was entered, or whose score was cleared. Cleared scores were seen in Canvas Live. The current behavior is tested locally only."},
			{"Discover unfinished work, skip completed attempts, and find resubmissions", "Finds ungraded work and resubmissions, and skips what is already scored. Finding and skipping work was checked in Canvas Live with real classes. Resubmissions and group assignments found this way have not been checked there."},
			{"What Canvas keeps and shows in each field", "A reference for agents on what formatting Canvas keeps in quizzes, assignments and comments. Most of it was checked in Canvas Live and teacher Preview. How SpeedGrader shows comment paragraphs has not been checked."},
			{"Student experience of quizzes and hub pages", "Quizzes were viewed in Canvas quiz Preview only, because the Test Student cannot open New Quizzes. What enrolled students see in quizzes and level Pages has not been checked."},
			{"Produce useful educational judgments and feedback in the teacher's voice", "The playbooks guide this, but only a teacher can judge it. Teaching quality and how students use the feedback have not been checked."},
		},
	},
	{
		Title: "Future capabilities", Status: capabilityRed,
		Summary: "These are things we want CE-SE to do. The requested operations are not implemented yet.",
		Items: []capability{
			{"Compare Canvas and Skyward grades", "Not available yet. Only the comparison math exists, tested locally. Nothing connects to Skyward or writes grades there."},
			{"Set up peer reviews, group calendars, or conference sign-up", "Not available. CanvasExpert can read existing collaborations and conferences, but cannot set up peer reviews, group calendars or sign-ups."},
			{"Add hub tiers to an existing assignment or quiz", "Not available. Level Pages can be added only when creating a new assignment or New Quiz."},
			{"Apply individual extensions or accommodations to Canvas deadlines", "CanvasExpert does not change Canvas deadlines from a saved Extra time setting by itself. You can ask the agent to set personal dates or count approved extra days when it works out lateness; see those entries for what was checked."},
			{"Import a QuizForge QTI ZIP", "Not available. A trial in Canvas made an empty quiz with no error. Quiz content must be converted to the QuizForge file format first."},
			{"Edit existing Canvas rubric definitions", "Shared rubrics and rubrics already used for scoring cannot be edited; a change makes a new copy. A rubric used by one assignment and not yet scored can be edited; see Edit an attached rubric."},
			{"Synchronize or reorganize existing module structure", "Not available beyond adding, removing or replacing single items. Prerequisites and completion requirements cannot be set."},
			{"Apply grading curves", "Not available as its own tool."},
		},
	},
}

func init() {
	register(page{Path: "/capabilities", Template: "capabilities", Scripts: []string{"appearance.js"},

		Handle: (*Hub).capabilitiesPage})
}

func (h *Hub) capabilitiesPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, http.StatusOK, tmpl("capabilities"), struct {
		Appearance appearanceData
		Reviewed   string
		Groups     []capabilityGroup
	}{appearanceFor(h.root, h.secret), capabilitiesReviewed, capabilityGroups})
}
