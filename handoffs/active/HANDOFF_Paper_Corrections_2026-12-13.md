# Paper corrections and scores changed in Canvas — 2026-12-13

Status: implemented in Dev 2026-12-13 ; checked in Canvas Live 2026-12-21 except the late deduction. See "Implementation record" at the end.

## Why

Students correct a lot of work on paper (handwriting practice, teacher preference, and good with families because most work is digital). Today the teacher records this by changing the score in Canvas by hand. That's fast, but agents then see an entered score that doesn't match the computed assessment, with no reason given, and get confused. Corrections done digitally aren't the problem: the agent sees the new attempt and records its history in comments.

Requirements:
- **As fast as changing the score by hand.** A conversation with the agent for each student is too slow during the crunch; that path already exists and is a pain.
- **No gradebook clutter.** No complete/incomplete column paired with each assignment.
- **Students see the history.** The teacher wants students, the teacher and agents to share one transparent record: the earned score first, then each update, as submission comments.

## Teacher decisions (2026-12-13)

1. **Dailies get half back.** Half of the missed points are returned. For 78/100: 22 missed, 11 back, entered score 89. Late points apply regardless. Canvas's late policy already deducts from `entered_score`, so post the half-back value as the entered score and let Canvas apply the deduction again (entered 78, late −10, score 68 → entered 89, score 79). It works the same on any point scale: half of (points possible − earned).
2. **Majors go through the agent.** The score is settled in agent–teacher conversation, not by formula.
3. **One round only.** There's no second correction on the same assignment.
4. **No correction window.** CE-SE no longer calculates or advertises one. Corrections happen entirely at the teacher's discretion, on any assignment, at any time.
5. **Comments are visible to students.** Each correction or teacher change gets a dated comment showing from → to.
6. **"My call" leaves a trace.** It adds a "Score updated by teacher" comment.

## Design

### A. Corrections box (WebUI)

This is the fast path when the teacher has the paper stack in hand.

- Pick a saved course and an assignment. The list shows the course's assignments, most recent first, with no window filter.
- The roster shows alias, earned score, and the computed new score. Type an alias prefix and press Enter to tick a student (Esc clears); clicking a row works too. Students who already have a corrections comment on this assignment show as Done and can't be ticked.
- **Daily:** the page shows a preview of the exact comment for one student, then Post. Post writes the new entered score and the comment through the existing `set_submission` path, with `expected.entered_score` guarding against a score that changed since the page loaded. Clicking Post is the teacher's go-ahead; it follows the same rule as other direct writes (the exact text is visible, so no review helpers run).
- **Major:** ticks save pending entries the agent picks up (see D). Nothing is written to Canvas.
- How a daily is told apart from a Major: use what already decides "Major" for tutorial retakes (the Canvas assignment group or the teacher's saved words; see `TEACHER.md`, Majors). The page should let the teacher flip the class of an assignment that is classified wrong.

### B. "Changed in Canvas" tray (same page, below the box)

This keeps the teacher's habit of changing scores by hand working.

- Lists submissions in saved courses whose entered score changed with no CE-SE explanation (see "Detecting an unexplained change").
- **Paper corrections** ticks that student in the box above, on the right assignment. It goes out with the next Post (a score the teacher entered by hand is kept; see Settled decisions).
- **My call** writes only a comment: `Score updated by teacher <date>: <from> → <to>`. The score is not changed.
- Once handled, a row leaves the tray because its comment now explains the change. Agents then treat the score as the teacher's choice and stop questioning it.

### C. Earned score and history (taken from Canvas, not a local file)

- **Earned** = `entered_score` of the first graded version in `submission_history` (before any late deduction). This works on every PC with no UserSync dependency. A later corrections comment never changes the earned score.
- The first scoring comment already states the earned score where the scoring playbook writes one. Corrections append a comment; nothing is edited or removed.

### D. Pending Major corrections

- Saved in the teacher's context: `context/courses/<course-id>/corrections.md`, which follows UserSync when configured, so the next session on any PC sees them. Each entry holds the assignment, the student_ref and alias, and the date ticked.
- Playbook: at session start, or when the teacher opens that class, mention pending Major corrections in one line. Settle each score in conversation and look at the paper with the teacher if they bring it. Post with the same corrections comment shape, then remove the entry.

### Detecting an unexplained change

The Engine keeps no record of the scores it posted: the `OnWrite` hook in `internal/canvas/client.go` reports paths only. Prefer a rule that works from Canvas alone, so the tray agrees across PCs:

- Read each saved course once: `GET /courses/:id/students/submissions?student_ids[]=all&graded_since=<N days>&include[]=submission_history&include[]=submission_comments`. Choose N (for example 30); this is not a correction window, just a limit on how much the tray reads.
- A version is **explained** when a teacher comment on that submission was created close to its `graded_at`. CE-SE scoring posts and corrections write the comment together with the score; a hand edit in the gradebook carries none. Pick the time gap from evidence, starting around a few minutes.
- Unexplained = the latest version's `entered_score` differs from the version before it, and the latest version isn't explained.
- Verify this rule against real CE-SE posts before trusting it: confirm `post_results` and `set_submission` always pair a score change with a comment. If they don't, fall back to a small local record of CE-SE score writes in UserInstall and state the multi-PC limit honestly.

### Wording lives in context, not Go

The comment templates (corrections, "Score updated by teacher") and the half-back rule are seeded in `workspace-template/context/grading.md`, for example `corrections: {daily: half_back, major: agent}` plus the two templates with `{date}`, `{from}`, `{to}` and `{earned}`. The Engine fills in the values and does the exact arithmetic; it holds no reader-facing wording or policy (`docs/ARCHITECTURE.md`).

## Settled decisions (teacher, 2026-12-13)

1. **The hand-entered score wins.** When the teacher typed a score in Canvas (for example 92) and half back says something else (89), "Paper corrections" keeps the 92 and adds only the comment ("Corrections completed: 78 → 92"). The row shows the difference before Post.
2. **Half back rounds up to a whole point.** For example, 77 earned means 23 missed, 11.5 back, rounded up to 12: entered 89.

## Also in scope: remove the correction window

The shipped files still describe a correction window the teacher no longer uses, which can make agents hold corrections back or bring up a window that doesn't exist. Remove or rewrite it in the same change:
- `workspace-template/context/grading.md` (`correction_school_days`, "reopening work is off unless…")
- `workspace-template/AGENTS.md` ("only under a correction window the teacher has set")
- `workspace-template/TEACHER.md` (Corrections section; keep the rule that the agent never offers corrections to students on its own)
- `workspace-template/playbooks/gradebook.md` and `workspace-template/playbooks/parent-updates.md`
- `docs/SCORING-RULES.md` (the "configured correction window" mention in the parent-report paragraph)
- any Engine reads of `correction_school_days`: find them and remove them, or leave them accepted and ignored for older files.

Keep the rule that student-facing text never invites a correction or promises points. The teacher does the offering; this feature only records what the teacher accepted.

## Checks (proportionate)

- Unit tests for the half-back arithmetic (points, not only percent; late deduction left to Canvas), Done detection (one round), and the explained/unexplained rule against fixture histories.
- The `set_submission` path is already tested; add only the new comment and expected-score wiring.
- One Canvas Live check on a test course: a hand edit appears in the tray; "Paper corrections" and "My call" each produce the right score and comment; a late submission keeps its deduction. Record it as live evidence, separate from local tests.
- Record evidence in `docs/engine-capabilities.md`, and update the short entry in `internal/localui/capabilities.go` when the status changes.

## Out of scope

- Digital corrections (already handled by the agent from the new attempt).
- Second rounds, correction windows, and offering corrections to students.
- Canvas custom grade statuses (they need a district admin).

## Implementation record (2026-12-13)

Implemented on branch `claude/paper-corrections-491c48`:
- Engine: `internal/domain` (`CorrectionsPolicy`, `HalfBack`), `internal/workflow/corrections.go` (roster read, changed-in-Canvas tray read, earned from the first graded version, Done detection by matching the context comment template, explained rule: teacher comment within 5 minutes of `graded_at`, or a later matching comment naming the new score). `correction_school_days` stays accepted and ignored.
- WebUI: `/corrections` page (box, tray, pending Majors in `context/courses/<course-id>/corrections.md`), in new files only under `internal/localui`; nav slot under Toolbox.
- Seed/docs: correction window removed from the listed files; `corrections` block and templates in `context/grading.md`; pending-Major and hand-changed-score steps in `playbooks/gradebook.md`.
- Capability records updated together (`capabilities.go`, `docs/engine-capabilities.md`).

**Explained-change rule check:** `post_results` can write points only (no comment) and `set_submission` comments are optional, so the Canvas-only rule is not exact. Kept the Canvas-only rule: such a write appears in the tray and costs one "My call" click. No local record was added.

**Checks that ran:** `go build ./...`; `go test -count=1` on workflow, domain and localui (unit tests for half-back, Done, explained/unexplained, pending-Major file, page rendering). **Not covered:** the Post and "My call" `SetSubmission` wiring, roster/tray Canvas reads and the browser script have no fixture or JS test. `GradingConfig.Validate()` does not call `CorrectionsPolicy.Validate()` (checked when the policy is read).

**Update 2026-12-21 (merged into `dev`).**
- Score history now comes from the gradebook history feed. `submission_history` keeps one version per attempt (Canvas Live 2026-10-16, and Canvas source), so the design in C and "Detecting an unexplained change" could not see a hand edit and would have used the edited score as the earned one. The tray reads the feed only for assignments with a score a person entered and no comment explaining it.
- A zero before a real score is a placeholder, not the earned score.
- Post skips a student whose explained score (a regraded new attempt, "My call") already meets half back; it used to lower it.
- The page is under Cool tools. Fixture tests now cover both writes, the changed-score hold, and the roster and tray reads. The page script still has no automated test.

**Pending:** the late-deduction part of the Canvas Live check; the rest passed 2026-12-21 (`docs/engine-capabilities.md`).

