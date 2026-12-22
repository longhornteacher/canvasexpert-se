# Changelog

Notable changes are recorded here. Version names use semantic versioning; **1.0** is `1.0.0` and **1.0 beta** was `1.0.0-beta.1`.

## Unreleased

## 2.22.0 (2026-12-21)

### Changed

- **Capabilities page**: each feature now has a short plain entry saying what it does, how it was checked and its limits. The detailed evidence moved to `docs/engine-capabilities.md`.

### Added

- **File upload questions**: `max_files` limits how many files a student may upload.
- **Paper corrections page** (Cool tools → Corrections): tick students who handed back corrected paper, check or type the new score, and post it with a dated note. Majors are saved for the agent to settle with you. It also lists scores changed in Canvas without a note, to mark as paper corrections or "My call". It needs a `corrections` block in `context/grading.md`; installs with an older file get a message saying so. Checked in Canvas Live with the Canvas test student, before the limit and typed scores were added. Not checked: whether a late submission keeps its deduction.
- **Corrections limit**: `cap_percent` in the `corrections` settings holds the suggested score to a percent of the points possible (70 in the starter file). It is only a suggestion: every student's new score can be typed over on the Corrections page, including students already done or above the limit.

### Fixed

- **File type limits on quiz uploads**: `accepted_formats` was sent in a place Canvas ignores, so students could upload any type. New quizzes now carry the limit; set it by hand in Canvas on quizzes made earlier.
- **Fill-in-the-blank options**: a question with `options` but no dropdown or word bank setting became a plain typing box without warning. It is now refused with the fix named.
- **Assignment edits keep an audience restriction**: a date-only edit of an assignment limited to certain students could make Canvas open it to the whole course (seen on eight unpublished assignments, 2026-12-17) while the Engine reported success. An edit of a restricted assignment or New Quiz now restates the restriction. If Canvas's reply still shows it open, the Engine restores the restriction, and reports `partial` with a warning when it can't confirm that. Local tests only; no Canvas Live check yet.
- **Due dates on assignments with a student exception**: a pulled assignment showed the exception's date as the class due date, and a saved date edit was reported as uncertain. Both now use the class date.
- **Direct writes stop cleanly**: closing the agent app or reaching the 15-minute limit used to cut off `set_submission`, `set_dates`, `set_quiz_result` and `clear_work` mid-batch, losing the report. They now finish the student or group in progress, stop before the next, and list the rest as `not_started`; running the same request again continues. A long write no longer tells the agent it is "still pulling". Local tests only.
- The Windows build check on GitHub failed on every run from 2026-11-04 because one test compared a short Windows folder path with its long form. Test change only.

## 2.21.5 (2026-12-18)

### Fixed

- **New Quiz multi-file upload downloads**: fixed an out-of-range slice panic (`used[i]`) in `downloadNewQuizFiles` when a student uploads multiple files to a single New Quiz File Upload item, and dropped stale Student Analysis placeholders once native files for that item are retrieved (while keeping placeholders for untouched items). Verified with a new unit test (`TestSaveAndMergeNewQuizFilesHandlesMultipleUploadsPerItem`) and live Canvas pulls on three multi-photo New Quizzes (`3746960`, `3746965`, `3746968`).

## 2.21.4 (2026-12-13)

### Changed

- **Streamlined WebUI in Psychedelic Pop style**: Students, Courses, and Settings now share Home's floating-card Pop-psychedelic layout (fixing Students CSP `img-src 'self'` so the Pop background renders).
- **Home**: moved Quick tools alongside the course cards, removed the Toolbox page/tab and Hand off / empty Resume work boxes (open reviews appear only when active), and added a **Needs support** intervention card prioritizing students with current-term failing assignments (`< 70%`), missing work, or Monitored status from local CE:SE data.
- **Students**: removed Absences and Protected grades sub-tabs, added bold colorful course tabs matching Home's course colors, added at-a-glance clickable toggle badges (accommodations, notes, parent contact) and one-click filter pills, and placed Save students at both top and bottom.
- **Courses**: moved active courses to the top with a 5-column layout (`Use`, `Course`, `Honest Effort Floor`, `Not Turned In`, `Days Until Lock`), tucked unselected courses into a collapsible 2-column picker, and added Save buttons at the top and in the unsaved-edits banner.
- **Settings**: merged Connections and Preferences with consistent Home naming (`Canvas` → `Sync` → `Hide names` → `Feedback voice` → read-only `School calendar` → `System` → `Appearance`), replaced the separate Hub `/setup` page with a collapsible Canvas token box, and removed Advanced/Files and the Close CanvasExpert button. Local tests only.

## 2.21.3 (2026-12-13)

### Changed

- Updated the WebUI desktop shortcut icon (`CanvasExpert.ico` / `canvasexpert.ico`) to the psychedelic-pop winged one-eyed book mascot matching the WebUI Pop skin background, with both embedded and packaged icon files built in sync from `scripts/make-shortcut-icon.ps1`. Local tests only.

## 2.21.2 (2026-12-13)

### Changed

- The WebUI Pop skin gets a background photo (a static image served by the WebUI itself), a redrawn course edge, and prompt rows with icons and their own Copy prompt button. The Home aliases switch returns to Home with a notice, and the roster search fills in a search term from the page address. Local tests only.

## 2.21.1 (2026-12-13)

### Changed

- Student uploads have no download size cap. The 150,000,000-byte per-file cap blocked a 225,866,507-byte read-aloud video; large recordings are scoring evidence and are not kept past the session. `read_workspace_asset` ranged reads likewise accept originals of any size. Dev with local tests only: no Canvas Live download of a file over 150 MB yet.

## 2.21.0 (2026-12-13)

### Added

- **Teacher workbench WebUI**: redesigned Home with course selection, editable prompt previews (clipboard-only copy), a scoped grading queue backed by a shared workload projection (`CLI`, `MCP`, and hub cache), unified private roster lookup and printing (name key and checklist), verified private review reopening with independent review IDs and closed-state probes, organized navigation with Toolbox search, simplified student directory form handling, and a protected grade assignment picker.
- **WebUI skins**: shared appearance skin controls with `Studio` as the default fallback and an optional `Pop` skin, preserving independent Light/Dark/system mode and unknown skin values.
- **Visual styles playbook**: added `playbooks/visual-styles.md` covering page looks, picture styles, and low-ink print guidance (independent of WebUI appearance).

### Verification

- Local Go tests (`go test -count=1 ./...`), `go vet ./...`, all seven localui synthetic interaction scripts, and synthetic headless Chrome layout/print-to-PDF checks passed. Human/installed-environment acceptance, actual clipboard, native 200% zoom, interactive print preview/physical printing, UserSync provider delivery, and Canvas Live checks remain pending.

## 2.20.0 (2026-12-12)

- Canvas Live, CS8, 2026-12-12: created an unpublished disposable assignment, restricted it to one developer-chosen student, read back its settings and audience, updated a personal due date and published it after audience verification. A fresh read confirmed the date, while the write report incorrectly showed an unset override date and attributed the mismatch to another override. A local fix handles direct Canvas responses and no longer guesses the cause; on live retest it reported the saved override correctly and accurately warned that the cached date differed. A points-plus-Missing write, percent grade, excuse and excuse removal succeeded on the unsubmitted disposable assignment; grade reruns wrote nothing.

### Breaking

Released as a minor version by the developer's decision, although it removes and renames MCP tools and CLI commands. Clients and saved instructions that call an old name must switch to its replacement.

| Removed or renamed tools | Replacement |
|---|---|
| Eight individual pull tools | `pull` |
| `validate_document`, `validate_quiz` | `validate` |
| `write_draft` | `write_workspace_file` |
| `start_parent_review`, `review_status` | `start_local_ui`, `local_ui_status` |
| `list_quiz_points`, `set_quiz_points` | `pull` and `push_document` |
| `assign_modules_by_tag` | `assign_to` |
| `prepare_late_timing`, `late_sweep`, `personal_dates`, `carry_grades`, `retake` | `gradebook_facts`, `school_calendar`, `set_dates`, `set_submission`, `set_quiz_result` |
| `set_fudge_points`, `set_grade`, `set_late`, `set_item_score` | `set_submission`, `set_quiz_result` |
| `work_habits` | `gradebook_facts` with `view: turn_in` |

### Removed

Team teaching and STAD are removed. Courses use the teacher's key; existing teacher data and copy records remain usable.

### Changed

Scoring accepts explicit entered grades and absolute quiz fudge values. The agent applies the teacher's floor, minimum, lateness and retake rules. Rubrics and feedback retain the honest assessment. Scoring locks suppress automated discovery and batch posting; explicit grade writes flag locks. Reading checks return measurements for the agent to judge. Assignment and New Quiz edits support explicit settings and points.

### Added

`pull`, `validate`, `gradebook_facts`, `school_calendar`, `set_submission`, `set_quiz_result` and `set_dates` replace the narrower tools above. Changed workflows have local fake-Canvas tests; live verification remains pending except where existing capability entries identify exact earlier observed routes.

- `pull_work` `students` re-scores named students without pulling the class. A reassessment's new scoring comment replaces the Engine's own earlier one on that attempt; comments the teacher wrote or edited stay.
- `set_quiz_result` rows take a `comment` sent after the result saves, so each fudge change (retake credit, grades carried into a New Quiz column) is explained in the comment chain. Local tests only.

### Upgrade notes

- WebUI startup deletes old saved teammate keys.
- Existing `courses.md` loads unchanged. Teacher data in `context/` and UserSync is untouched.
- Replace incomplete legacy scoring marks and missing-work operations row by row; keep completed rows and outcomes.
- ZIP installs can delete `playbooks/team.md` and `playbooks/stad.md`; git installs remove them on update.

## 2.10.0 (2026-12-10)

- **MCP `read_audio`**: returns a student recording's sound as MCP audio content for an agent that can listen. Canvas recordings (MP4 video, even when named `.webm`) are cut to their audio track in Go, without ffmpeg or re-encoding, usually a tenth of the size; MP3, WAV, Ogg and FLAC pass through. It reports duration and audio bitrate, which exposes recordings with no sound. Local tests, plus nine real recordings remuxed with identical audio; no client has yet been shown to pass the audio to its model.

## 2.9.0 (2026-12-10)

- A per-course **minimum grade** (Courses page, percent of points) for work not turned in and blank or non-effort work. A pull of an assignment lists students whose own due date has passed with nothing turned in and no grade; a `not-turned-in` results row enters the minimum for one student on the teacher's go-ahead after re-checking Canvas, never replacing a grade and never changing course settings (when Canvas's own missing-submission grade is on, the Engine enters nothing). Work the agent marks `blank_work` gets the minimum the way an honest attempt gets the effort floor, including New Quiz fudge points. Parent reports and work habits still say not turned in for that grade.
- **Passage read-aloud** on assignments and New Quizzes: a completed course MP3 receipt binds a labeled audio player to the passage. A New Quiz push checks the file before any Canvas write and holds on a changed or removed receipt.
- Assignments can accept **Canvas Media Recording** submissions (`submission_types: [media_recording]`, alone or with other online types), and such assignments can be pulled and edited.
- **Read-aloud recording check** (`check-reading` / MCP `check_reading`, seed playbook `reading-check.md`): the agent saves a verbatim transcript beside each pulled recording, and the Engine compares it with the passage. It reports coverage, skipped and extra stretches with timestamps, pace and flags (stopped early, wrong passage, no speech). It checks whether the whole passage was read, not word accuracy, and never writes to Canvas.
- Pulling a Media Recording no longer saves Canvas's streaming playlist as a fake recording, and skips a duplicate download when the student's video upload is already saved. The note on a saved recording points to `reading-check.md`.
- Local tests only, apart from a live pull of four real Media Recording submissions (recordings saved; playlist issue found and fixed locally). No live transcript comparison yet.

## 2.8.0 (2026-12-09)

- New Quiz item scores clear Canvas's pending review when a quiz has an extra 0-point written item outside the rubric (such as a "Replacement choice" essay): the Engine scores that item 0 in the same save. An answered unnamed written item worth points holds the student instead of leaving the attempt pending, and any written item still ungraded after the write is reported as "still pending review in Canvas". Scoring sessions no longer re-queue an attempt whose item points were accepted while Canvas still says pending review.
- An attached rubric can be edited in place: `operation: update` changing only `rubric` adds, removes or rewords criteria and ratings, changes maxima, the title or free-form comments, on assignments and New Quizzes, published or not. Only a course rubric used by that one assignment with no rubric assessments is edited; shared, read-only or assessed rubrics and changes in Canvas since the pull hold. Existing criteria keep their Canvas IDs and outcome links, and a readback confirms the result.
- Existing New Quiz settings can be changed with `new-quiz-edit` `changes.settings`: allowed attempts, multiple attempts, score to keep, cooldown, time limit, shuffling, one question at a time, backtracking and calculator. Only the touched settings are compared with the pull, and the quiz is read back afterwards.
- Local tests only; none of these has been checked in Canvas Live yet.

## 2.7.6 (2026-12-09)

- ZIP updates on a computer with shared teacher rules (UserSync) leave the local `AGENTS.md` and `CLAUDE.md` pointers in place: the update steps in `playbooks/install.md` no longer copy over them or merge them into the new guides. Playbook wording only.

## 2.7.5 (2026-12-09)

- New Quiz item scores for a question edited after some students submitted now go to the item holding the student's answer even when the quiz result also carries a row for the edited question, and that unanswered row is scored 0, so the attempt can leave Needs Grading after its score is posted. A pull that cannot match a student's quiz-report attempt to the Canvas submission now names the student and both attempt numbers. Local tests only; no Canvas Live check yet.

## 2.7.4 (2026-12-09)

- A New Quiz written item edited after some students submitted no longer reads as blank for those students: the pull pairs their answer, kept under the earlier item, with the current item and records the earlier ID, and item scores are written to that earlier item so the needs-grading flag clears. Checked live on a real quiz (nine earlier attempts pulled and scored).

## 2.7.3 (2026-12-09)

- The pull-work text report and scoring-session report now show the blank written-item counts ("written item 2 (id …): 9 of 16 blank").

## 2.7.2 (2026-12-08)

- New Quiz item scores no longer hold a whole student for a blank written item: a part marked `evidence: missing` may omit `item_id`, and a blank item absent from the quiz result is skipped (Canvas already counts it 0) while the other items, comments and the honest-effort floor are still written. If every part is blank the floor is still written.
- Pull reports `BlankWritten` (e.g. "9 of 11 blank") per written item, so blanks show before scoring.
- New `set_item_score` tool (`item-score` command): manual SpeedGrader-style points and comment for named items, with preview. Local tests only; not yet checked in Canvas Live.
- The Student Analysis report looks again twice when Canvas says completed before the results link appears.

## 2.7.1 (2026-12-07)

- New Quiz late marks can be cleared: timing-only actions (late-only posts and the late sweep) now accept New Quiz assignments through the same lateness write as ordinary assignments, so a late mark no longer needs SpeedGrader. Classic quizzes stay refused. Local tests only; not yet checked in Canvas Live on a New Quiz.
- Inbox send for fresh student messages, and rubric comment-mode edits. Local tests only.

## 2.7.0 (2026-12-06)

- Classic quiz handling is removed: assigning to tags no longer has a Classic-quiz route, and the Engine refuses a Classic quiz (submission type `online_quiz`) wherever it refuses quizzes. The repeated "is this a quiz" tests share one `isQuiz` check. Local tests only.

- Sync to SIS is now handled for assignments: assignment documents accept `post_to_sis` on create and update (and on an existing New Quiz alongside its group and dates), pulls record it, and the review card shows it. The seed authoring playbook turns it on for graded work unless `Teacher_Override.md` or the course notes say otherwise; retakes stay off. Local tests only; no Canvas Live check yet.

## 2.6.4 (2026-12-06)

- `playbooks status` no longer reports a shipped file as changed when only its line endings differ. A ZIP install stores some shipped files with Unix line endings, so `CLAUDE.md` showed as "differs" there while the playbook update already called it current.

## 2.6.3 (2026-12-06)

- Teacher-final scoring locks: in the private WebUI, **Classroom → Scoring locks** closes one attempt or makes a student's assignment grade final. The Engine skips locked work in scoring discovery even when Canvas still lists it as needing grading, and holds every write that would change it: saved results, rubric assessments, feedback, New Quiz item points and floor adjustments, late adjustments, grade transfers and tutorial-retake credit. The page shows the teacher-confirmed points beside the live Canvas grade. Local tests only.
- `clear-work COURSE ASSIGNMENT_ID [--grades] [--comments] [--preview]` (MCP `clear_work`) removes an assignment's entered grades and the teacher's own submission comments; a student's own comments and work are never touched. A write reads each student back and holds anything still present. Excused and locked students, anonymous, moderated, group-graded, closed-period and team-taught work are held or refused. A quiz's item points and fudge points are not changed. Local tests only.
- New Quiz fudge points can be set, changed or removed for named students: `fudge-points COURSE ASSIGNMENT_ID REF=POINTS ... [--preview]` (MCP `set_fudge_points`). Each value is the exact amount the result should hold, in the quiz's own points; a negative value deducts and 0 removes them. Every item score and item comment is sent back as Canvas has it. The preview shows each student's current and new fudge points and the quiz total before and after; a rerun with the same value writes nothing. Unknown or duplicate students, students with no quiz attempt, excused students, teacher-final scoring locks and unreadable results are held; anonymous, moderated, closed-period and team-taught assignments are refused. Checked in Canvas Live on the CS8 test account (+2, -1 and 0 each landed and the gradebook followed); each save sets the gradebook's graded date to the time of the save. Item comments viewed in SpeedGrader afterward and quizzes whose points differ from the assignment's are unobserved.
- UserInstall packaging finds or installs the pinned Go version when no Go executable is given, as the other build scripts do.

## 2.6.2 (2026-11-29)

- Scoring sessions now pull turned-in work whose grade was cleared in the gradebook. Canvas leaves such work marked "graded" with no score, and the session had counted it as already scored. A grade the Engine posted and the teacher later cleared also reopens the work. Read-only Canvas Live evidence for the cleared case; the fix has local tests only.
- A grade entered for missing work no longer hides a later submission: when Canvas reports the grade belongs to an earlier state, the session scores the new attempt whatever the grade's value. A session's missing count now means nothing turned in, not Canvas's Missing label.
- The session list and the session pull choose assignments the same way.

## 2.6.1 (2026-11-29)

- A grade can be points only: leave `feedback` empty and write no part feedback, and the Engine posts the grade with no comment. The Engine no longer requires feedback on every grade; whether feedback is owed (for example on late work) is the teacher's call. Local tests only.
- `validate` now shows the real YAML error when a results file's header cannot be read, instead of "unsupported document kind ''".

## 2.6.0 (2026-11-20)

- The full four-helper review (separate logic and pedagogy reviewers, arbiter on every finding) is now only for a Major and its tutorial retake. New quizzes and rubrics use the two-helper review, with the arbiter only for a flag or a dispute. In a four-helper review, the logic and pedagogy reviewers start together once the fact-check corrections are in.
- When scoring several assignments, each one's review starts as soon as its results file is valid, while the next is scored.
- Feedback, instructions and messages no longer offer tutorials, a conference or "see me" unless the teacher authorized it, alongside the existing rule against offering resubmissions, corrections, retakes or points back.

Engine:

- New online assignments are created with one submission. Canvas otherwise allows unlimited submissions. A create may set `allowed_attempts` (a number, or `-1` for unlimited) when the teacher asks for more. Local tests only; no Canvas Live check yet.

## 2.5.3 (2026-11-17)

- The assignment playbook adds dated late penalties and the closing time to the collapsed grading timetable for courses with the three-school-day policy. The dates skip weekends and school closures. Genuine work submitted by the cutoff remains eligible if extra credit is offered.
- The edit playbook keeps the dated timetable current when a deadline or point total changes.

## 2.5.2 (2026-11-15)

- Fix: the 2.5.1 seed `context/parent-updates.md` declared `canvas_parent_url` and `canvas_parent_text`, which the Engine's settings parser does not accept, so a context file created from that seed stopped the parent review page from opening ("Could not show this review"). The keys are removed; a Parent Canvas account link is written in the email body from the teacher's rules instead.

## 2.5.1 (2026-11-15)

Playbook wording only; no Engine behavior changed.

- Parent updates now send the student back to Canvas to own the next steps: look through each linked assignment, do what they can at home and bring questions and needs to tutorials. The table shows only Assignment and Score by default, the email says in general terms that some work is locked and other work might have corrections or late turn-in available (never per assignment), and a responsibility paragraph precedes the close. A teacher can save Student Handbook text and a Parent Canvas account link (`canvas_parent_url`, `canvas_parent_text`) in their own context; the seed ships both blank. The body must end with the sign-off, because the Engine adds it itself unless the body already ends with it. Checked with a saved draft only; no rendered review or send was observed.

## 2.5.0 (2026-11-14)

- Scoring-session discovery can list assignments before pulling student work; playbooks refine scoring preparation, review, update checks and retake timing. Checked locally; live and client adoption remain unverified.
- Parent report pulls support explicit date ranges or named periods, and draft tables support typed row selectors and scoped assignment evidence holds. Focused local tests only; the family-contact boundaries handoff remains incomplete.

- New Quiz push receipts now bind ordinary quizzes to their Canvas and course and retain accepted stages; older unbound receipts are checked against the course before reuse. Completed publication is retained in rerun reports. Focused local tests only; the authoring handoff remains incomplete.

## 2.4.0 (2026-11-14)

Faster, lighter scoring sessions: up to 8 Canvas requests at once, one New Quizzes sign-in per quiz, several students pulled and posted at once, fewer requests per pull, an Engine-computed score spread, smaller references for the agent, shared exemplars and a two-helper scoring review. A read-only Canvas Live comparison against 2.3.0 and a read-only throttle probe were run on one teacher's key; posting with several students at once is checked with local tests only.

- Fewer requests in scoring pulls: a New Quiz file read also records the quiz result version, and a whole-class pull without `--session` reads every submission's history and comments in the paginated list instead of one request per student. A regression test now posts twelve students concurrently with failures among them. Checked with local tests only.
- A shared exemplar per written part: `exemplar` on an `interpretation` component is written once and shown in every student's comment; a student's own `exemplar` replaces it.
- Scoring review uses two helpers: the fact-checker (cheapest model) and one reviewer covering logic and pedagogy (mid-tier model). The arbiter (strongest model) runs only for a possible-AI-use flag, a rejected finding or a disputed fact. Reviews of assignments, quizzes and Pages are unchanged.
- Less for the agent to read in a scoring session: `validate` prints the score spread (scored/held, median, middle half, range, percent bands, honest-effort count; per written part for a New Quiz) so the agent quotes the Engine's numbers; `engine_reference` / `help` add `formats-results` and `examples/NAME`; and the scoring playbook moved late timing, the late-mark sweep, personal dates and the bridge column into a new `playbooks/gradebook.md`. Checked with local tests only.
- Faster scoring: a New Quiz signs in once per quiz instead of once per student at pull and at post, New Quizzes requests share the Engine's request limit and retry reads on rate limits, and pulls and `post` / `post_results` handle several students at once. The Engine now runs up to 8 Canvas requests at once (was 4): a read-only throttle probe on one teacher key found 8 concurrent heavy reads used about 100 of the key's 700-unit quota and 32 exhausted it. Saved outcomes, holds and resume are unchanged. Checked with local tests only.

## 2.3.0 (2026-11-14)

Scoring that survives a failed assignment, original student uploads, a whole-quiz honest-effort floor on New Quizzes, and a bridge gradebook column. The floor write was checked in Canvas Live on one real student; everything else is checked with local tests only.

- New Quiz honest-effort floor: `comment_only.honest_effort` (with `item_scores` and a course `effort_floor`) raises the whole-quiz total to the floor by writing the shortfall as fudge points in the same save as the item points, only when the quiz's points equal the assignment's. The whole-assignment comment says "Fudge points added to boost the score to the honest-effort floor: +N", and a re-score removes or shrinks the Engine's own raise and keeps other adjustments. Checked in Canvas Live (one student, 35.5 raised to 50, gradebook followed, rerun wrote nothing); unequal-point quizzes, late deductions and a live re-score are unobserved.
- Scoring pulls continue independent assignments after an assignment-specific submission or New Quiz report failure. Partial reports retain available packets, distinguish failed/not-reached/filtered/skipped work and unknown eligibility, and provide scoped retries. MCP returns incomplete/partial results. Student Analysis failures include sanitized lifecycle diagnostics. Local tests only; the reported ELA7 missing-results-URL cause remains unverified.
- Student uploads of any type are saved as originals for the agent to open. Each file must be under 150,000,000 bytes and is judged on its own (the New Quiz 50 MiB per file and 500 MiB per pull limits are gone); oversize files are skipped before download and the cap holds while streaming. Downloads have no whole-request timeout and stop after 60 seconds without progress, and MCP `pull-work`/`pull-discussion` get a 2-hour limit. Attachment records add `content_type` and `size`; a failed file says `file unavailable: ...`; the pull summary field is now `UnavailableAttachments` (was `UnreadableAttachments`) and group readiness depends on whether the original was saved. `read_workspace_asset` adds ranged reads (4 MiB per call) for originals over 20 MiB. Dev with local tests only: no Canvas Live check, and no connected client has been shown to open or interpret a ranged file.
- No default offers of extra submissions, extra credit or correction points. With no explicit teacher correction policy, new assignments, quizzes and feedback offer none (the Daily "copy the rationale for points back" default and the 14-day corrections default are gone); feedback still explains how to improve, with worked examples and answer rationales. The Engine timetable shows a corrections row only for a teacher-set `correction_school_days` window and never mentions points, and `personal_dates` reopens on-time work only under that window. During Major scoring the tutorial retake is created privately (unpublished, assigned to nobody, omitted from the final grade), and `retake assign` / `retake apply` run only on explicit teacher direction. STAD rewards are team points; gradebook credit is a separate teacher choice. A teacher with customized playbooks adopts the new seed through the usual update (git pull, or `update-playbooks` for a ZIP install); `context/` and `Teacher_Override.md` are untouched. Existing Canvas assignments are not edited in bulk; an ordinary edit or copy of one removes the old correction lines from its Engine timetable when the course has no correction window. A course line of `correction_school_days: 0` turns off a shared window, and only a released (published) retake stops an original being reopened. Local tests only; not checked in Canvas Live. See `handoffs/retired/HANDOFF_Student_Uploads_and_Grading_Offers_2026-11-13.md`.
- Bridge column: `cse carry-grades` / MCP `carry_grades` copies each student's entered score from the one source assignment they have a score on into one gradebook column, with a reviewed preview before any write; it never lowers a grade or enters a zero for missing work. Assignment documents accept `submission_types: [none]`. Local tests only.

## 2.2.2 (2026-11-11)

Retake playbook wording, plus two classroom-team additions in the Engine. Checked with local tests only.

- Restricted PCs: the git updater trusts this UserInstall per call, refuses sign-in prompts and stops a stuck git call after two minutes; a stalled Engine download gives up; UserSync discovery skips network and unassigned drive letters; a printable page is saved when Edge cannot make a PDF. Local tests only.
- Classroom teams (STAD): optional recognition levels in `rules.md` (Super/Great/Good team style) replace ranks on the standings Page, so no team is shown as last, and `cse stad print-teams` / MCP `stad_print_teams` saves a printable team list with students' real names for the teacher. Local tests only.

- Playbooks: a Major's tutorial retake is now written after the Major is scored, from what the students below the retake line actually missed, and sized for a 20 to 30 minute tutorial. It is no longer a full parallel form written alongside the Major. Engine behavior is unchanged.

## 2.2.1 (2026-11-11)

Playbook wording only; the Engine is unchanged from 2.2.0.

- Playbooks no longer state "no points for copying" or "no second submission" on a Major. A Major's instructions describe only the tutorial retake for failing students and are otherwise silent on corrections; the teacher handles points back directly. Engine behavior is unchanged.

## 2.2.0 (2026-11-11)

Major tutorial retakes, always-shown exemplars and a retake policy. Checked with local tests only; not yet observed in Canvas Live.

- Majors and Dailies are different. A Major gives no points for copying rationales or exemplars and no immediate second submission; every Major gets a parallel `TUTORIAL-ONLY RETAKE - <name>` New Quiz instead. A Daily is unchanged. Set `retakes: {cap_percent, school_days}` in `context/grading.md`.
- `push_quiz` with `retake_for` creates the retake protected: unpublished, behind an access code, assigned to nobody and not counting toward the course grade.
- New `retake` tool. `assign` gives the retake to every student who failed the original, each with their own deadline counted from the day their grade was posted; `apply` raises each original to at most the cap percent, never lowering it, with one comment per student, from a reviewed preview. A later re-score cannot silently take awarded retake credit away.
- The exemplar now shows at every score. `omit_corrections: true` leaves the corrections row out of a Major's grading timetable, and `personal_dates` no longer reopens an original that has a retake.
- Not done: the honest-effort floor on a New Quiz needs an approved live probe first; for now the teacher enters that floor in SpeedGrader.

## 2.1.0 (2026-11-10)

A late-work limit per course, extra time as a percent, personal Canvas dates, and school-time late marks for a whole class.

- Late-work limit and personal dates. A course can set how many school days after the due date late work is accepted (0 = none; school policy: ELA7 and ELA7PAP 3 days, CS8 none) on the Courses page or as `late_cutoff_school_days`; new assignments lock at the cutoff. The Students page can save extra time as a percent of the school days between assigned and due. New `personal_dates` (CLI `personal-dates`) gives extra-time, absent and on-time students their own Canvas due and lock dates, with a preview first. Local tests only; Canvas Live and the courses' missing-work policies are unchecked.
- Fix late marks for a class. Canvas counts lateness in calendar time; CE-SE can now recount it in school time for a whole course. New **Absences** page in the WebUI (Classroom): tick who was out for a day or several days in a row. The **Students** page has a number of extra school days beside Extra time. When late time is counted, weekends, calendar days off and a student's absent days don't count, work due on an absent day is due the next day back, and saved extra days are added. Ask "Fix the late marks for <course>": the new `late_sweep` (CLI `cse late-sweep COURSE [--period NAME]`) reads every late mark on ordinary assignments due this grading period, reports what would change, and saves late-only results to post after the teacher's go-ahead. Scoring sessions use the same absences and saved days. Group assignments, New Quizzes, excused work and work never turned in are left out. Local tests only; not yet checked in Canvas Live.
- New assignments with a due date end with a collapsed grading timetable (due date, late penalty start, last day for corrections, close date), counted in school days from `late_work` in `context/grading.md`. An unpublished CS8 assignment kept the block byte-for-byte (2026-11-04); the student view and a full create are not yet checked.

- New Quiz feedback for a missed question now sits where students see it: Canvas reliably shows only the picked choice's feedback, so `push_quiz` adds the correct choice's explanation (green, naming it) under every distractor's own feedback. MC questions no longer repeat it as question-level incorrect feedback; MA keeps it there for a student who left out a correct choice. The New Quiz content edit flow (`pull_quiz` / `push_document`) can now change one choice's feedback (`answer_feedback`, keyed by choice ID, other choices preserved), so existing quizzes are fixed in place. Canvas Live, 2026-11-09: 28 questions on an unpublished quiz updated in place, one read back with its answer key and choices unchanged; the student view is not yet checked.

## 2.0.0 (2026-11-09)

Classroom team points (STAD), parent update emails written from the playbook, and the MC+Why quiz style.

**Breaking:** parent update drafts made before 2.0 are refused with a message to re-draft them, and the Engine no longer offers the old default or weekly email layouts. Re-draft any unsent parent update after updating.

- Classroom team points (Student Teams–Achievement Divisions, STAD), new playbook `stad.md`: the agent proposes mixed teams of 4–5 and CE-SE creates them as a Canvas group set; students earn points each week for turning work in and for beating their own recent level, and team scores are the average of members' points. Teacher awards are recorded with a reason, rounds can be reshuffled, and one standings Page per course shows team names and totals only, never anything about one student. STAD points never touch the gradebook; they are recalculated from Canvas and the saved teams, rules and awards files. Includes a weekly work-habits turn-in record. Local tests only; not yet checked in Canvas Live.
- Parent update emails take their wording from the playbook: the Engine supplies the facts (a whole-term report with each assignment's status, released score, exact percent and turned-in evidence) and draws the assignment table; the draft supplies the subject, body, cutoff, columns and labels. The Engine still holds incomplete evidence and refuses aliases, student refs or addresses in the wording. The automatic AI notice on emails and printed sheets is removed. Local tests only.
- New quiz style, **MC+Why**: every multiple-choice question is followed by a 1-point written "Why is that answer the best? Use evidence from the text." Ask for "MC+Why" when making a quiz; plain **MC** stays the default. The "why" earns its point for reasoning backed by specific evidence, scored on its own even when the choice was wrong, and goes through the usual written-item scoring.

## 1.9.0 (2026-11-05)

Real New Quiz stimulus blocks, faster parent reports, a second PC that finds its UserSync folder, safer updates and cancels, and reteach tracking.

- New Quiz stimulus blocks: a QuizForge `STIMULUS` now becomes a real Canvas stimulus with its questions attached, instead of the passage being copied into every question. It takes an optional student-facing `title` and `layout` (`"beside"`, the default, or `"below"`). Canvas's public API cannot create stimuli, so the Engine uses the New Quizzes editor's own calls; a rerun finishes an attachment a stopped push left undone, and if that editor session will not open, the push copies passages into their questions as before and says so. Canvas Live CS8, 2026-11-05: an unpublished quiz read back with its stimulus and attached questions. How the stimulus looks in Preview and to students is not yet checked; editing an existing stimulus stays in Canvas.
- An open Students page no longer overwrites newer student settings. If a roster refresh or an assistant update changed the table after the page opened, Save stops, shows the newest settings and fills the teacher's typed changes back in to check and save again.
- Parent reports pull about twice as fast or more: assignments the bulk Canvas feed leaves out are now read once per assignment for the whole class instead of once per student, and the two whole-course feeds are read at the same time. A full-term ELA7 pull went from 2–4 minutes to under a minute.
- Agents now ask which class you mean when a short name such as "ELA7" could be more than one course, and go straight to the grade-sheet steps for a progress report.
- Printed grade sheets are now a plain grade check: each student's page lists every assignment by due date with its current grade, and a check box for work not yet due. Printing needs only the pulled report, so missing or imperfect drafts no longer stop it.
- Parent update emails no longer stop over bookkeeping slips in the drafts (a skip without a reason, a student left out, an assignment not in the report, a note with numbers). Checks that protect families stay.
- Full-period parent reports pulled more than two weeks into a grading period can be printed and sent again. Print and send had rejected them with "recent_start_at does not match the saved period and as_of", because they recalculated the default two-week window instead of checking the saved window against the period.
- Two connected apps on one PC can no longer both replace the same version of a draft, asset or teacher-context file; the second is told the file changed.
- Parent notices at the end of emails and printed grade sheets no longer mention the student's Pokémon alias.
- Parent email wording comes from `context/parent-updates.md` (class name, failing cutoff, grade-portal and tutoring links) with general defaults; older school-specific keys still work.
- Late-work decisions can carry an approved "+N school days" allowance, counted by the Engine on the school calendar.
- A second PC finds an unconnected UserSync folder in its OneDrive or Google Drive and offers one-click connect on Home, instead of running on empty local setup. Connecting to a UserSync folder that already has files copies every missing shared file once, never overwriting UserSync.
- Cancelling a post or quiz push, or hitting the time limit, finishes the item in flight and stops before the next; the rerun continues where it stopped. A quiz push stopped between create and saving its ID adopts the quiz on rerun instead of holding on "already exists".
- Updates check every hold before installing the new Engine and restore the old one if they cannot finish. Git installs refuse agent writes to git-owned playbooks and guides and point to `Teacher_Override.md` or `context/`; `install.md` gains steps for moving a ZIP install to git.
- The WebUI uses the right Canvas key for each course or stops, never silently using the operator key. Engine-written New Quiz item scores treat timeouts, redirects and server errors as uncertain, like other writes. A family review reopened after a reconnect keeps the reviewed file as its subject.
- Release builds refuse to replace an already released set of files.
- Scoring check-ins name trends: a gap shared with another class or one already open for this class.
- Reteach needs by class in `context/reteach.md` (UserSync when configured). After scoring, the agent records skills a class needs retaught, with counts, assignment evidence, a spiral idea and status, and tells the teacher. Planning, unit-quiz spiral items and later scoring read the class's open entries. No student names, aliases or individual scores are stored there.

## 1.8.1 (2026-10-29)

Reusable teacher preferences, course notes and assignment expectations in UserSync.

- Agents remember standing preferences and clear ongoing corrections in `Teacher_Override.md` or the relevant course/assignment scope, with a date and source. One-task decisions stay scoped; uncertain observations are tentative rather than new policy.
- Course notes live in `context/courses/<course-id>/notes.md`; assignment expectations and authored written-response models live in `context/courses/<course-id>/assignments/<assignment-id>.md`. These paths use configured UserSync, or UserInstall when no Sync folder is selected. The Engine seeds outlines without replacing existing teacher files. Drafts, student submissions, results and session records stay in UserInstall.
- Authoring prepares and reviews models for strong, attainable work at the actual grade in both language and thinking, then saves reusable expectations after accepted creation. Editing updates affected guidance after accepted substantive changes. Scoring checks the saved origin, assignment/item IDs, prompt, sources and rubric against the normal current pull before reuse; models add no hidden requirements. Explicit local scoring bases and interpretations can be reused across PCs without sharing student results.
- Standing instructions and the authoring, editing, scoring, setup and review playbooks now follow `teacher-context.md`. The Capabilities page distinguishes local file-routing evidence from pending agent adoption, provider delivery and classroom calibration.
- ZIP installs update from a temporary extraction rather than extracting over the teacher's folder, preserving teacher context and unfinished work.

## 1.8.0 (2026-10-29)

Engine-written New Quiz item scores and item comments, working uploaded-file pulls, agentic review of student-facing content, hot-spot quiz items, small text corrections and hidden student names in raw Canvas reads.

- New Quiz item scores: `comment_only.item_scores: true` (now the default in the results scaffold and `score.md`) writes each part's item points and its own item comment (the part's feedback and, below 90%, its hand-copy model) into the quiz result. Each item comment leads with the item's `X/Y`, then the explanation, then `Exemplar:` below 90%; the whole-assignment comment is `Score: X/Y (attempt N)` with the total Canvas returns from the write, then any closing remarks. Grades post as written, without hiding, in the teacher's own courses. It follows the SpeedGrader save captured on the CS8 test account (an undocumented internal New Quizzes call), keeps the teacher's fudge points, holds when Canvas was graded since the pull, and reconciles an uncertain write instead of repeating it. All eight planned Canvas Live checks passed on 2026-10-29 (a real PAP ELA7 student at the teacher's direction and the CS8 test account): first writes, re-scores, holds after a teacher's SpeedGrader edit, kept fudge points, a stale attempt, an essay plus file upload, and a hidden grade staying hidden. Pulls record each attempt's quiz result version for that hold. Teachers enter points in SpeedGrader only where a part cannot name one item or a student is held. The New Quiz launch now also follows a `sessionless_launch` reply that names a one-time URL.
- New Quiz uploaded-file pulls work again (the 1.7.0 known open item): the participant session comes from the submission's launch URL instead of the participants route (404 live), numeric session and file IDs are accepted, the file list is read through the grading read, and `sessionless_launch` replies naming a one-time URL are followed. Canvas Live on the CS8 test account, 2026-10-29: the uploaded DOCX downloaded at its full size.
- New Quiz accommodations now have student-side evidence: on 2026-10-29 the teacher confirmed with the CS8 test account that a student received the extra time and the extra attempt in their own session. Course/quiz combination is still unobserved.
- New Quiz feedback for a missed question: Canvas shows a choice's feedback only for the choice picked, so `push_quiz` now also puts each correct MC/MA choice's rationale in the question's incorrect feedback, green and naming the choice. A student who misses a question sees why their answer isn't right and why the correct one is. Local tests only; the quiz player's display is not yet viewed. Existing quizzes can be fixed through the New Quiz content edit flow.
- Per-item scoring feedback: a component may carry its own `feedback` and a hand-copy `exemplar`. The comment then reads one block per item (`Q11 Remote execution 10/12`, its feedback, and the exemplar only when the item earned under 90% of its points) instead of a score summary followed by repeated criterion lines.
- New Quiz hot-spot items: a QuizForge `HOTSPOT` item names a local image and the correct region (oval, square or polygon); `push_quiz` uploads the image once through the New Quizzes media flow, never sending the Canvas token to storage, and a rerun reuses it. Hot-spot items carry a correct-answer rationale like other auto-scored items. Local fake-Canvas tests only; no hot-spot item has been created in Canvas Live.
- Agentic review of student-facing content (`playbooks/review.md`, draft one): the author's finished work goes to a fact-checker (every quotation, page reference, character, term, date and keyed answer proven against a source in hand, or cut), then independent logic and pedagogy reviewers, then an arbiter that rules on every reviewer finding, every possible-AI-use flag and any still-disputed fact. Upheld rulings are applied and the changes fact-checked again, ending in one round. Assignments, quizzes, Pages, edits and scoring reference it; in scoring the reviewers read every student's feedback against the rubric in one pass. The teacher sees only the arbiter's decisions that need them: upheld flags, questions about wording that may be the teacher's own, and findings in the teacher's own material. Helper agents are used where the app supports them, one per role, with a role-by-role fallback. Family messages, Inbox, discussion replies and parent updates are outside it for now. Playbook guidance only; not yet exercised in a teacher session.
- Scoring sessions flag possible AI use or copying for the teacher's review: `score.md` sets out the signals, the threshold, and the private in-conversation report with quoted suspect phrases. Writing far above grade level is flagged, strongly when the student is known to work at or below it (on-level section, Silver/Green tier, weaker earlier work). A flag never changes the score or reaches students or families.
- Small text corrections: `replace_text` / `cse replace-text` makes exact find/replace edits in a course Page body or assignment description, holding without writing when a find matches nothing or several places or the baseline changed. Page fixes push directly; assignment fixes wait for the teacher's go-ahead in the conversation. Canvas Live CS8, 2026-10-20 (branch build): holds wrote nothing, and Page and assignment edits changed only the body.
- Student names stay hidden from the agent's raw Canvas reads: with "Hide student names" on, `canvas_get` / `cse api` replace names in Canvas user objects with the student's saved Pokémon alias (or "(name hidden)") and drop logins, SIS IDs and emails. The teacher instructions (`AGENTS.md`, `TEACHER.md`, MCP server instructions) now tell the agent that students appear by alias and to ask the teacher for an alias instead of searching Canvas for a real name. Names written inside messages, student work and file names are unchanged. Local tests only.

## 1.7.0 (2026-10-28)

New Quiz accommodations, differentiation tags, shared rubrics, content edits and a conversation-only scoring check-in.

- New Quiz accommodations: `set_quiz_accommodations` / `cse quiz-accommodations` sets named students' extra time, extra attempts and fewer choices. A Canvas Live probe on CS8 (disposable unpublished quiz, read back on Moderate) showed that a request merges into the student's existing setting, `0` and `false` clear, and extra attempts are absolute, so only supplied fields are sent and a repeat is safe. Saved Quiz time and Fewer choices settings (Classroom > Students) are applied by `push_quiz` and by `from_saved` before publication; an unconfirmed request holds publication and a rerun resends it. Whether extra time and attempts take effect in a student's own session is not yet observed, and course-level sync stays off.
- Bulk differentiation-tag management (`kind: tags`, `set_tags`), with previews, drift holds and submitted-work protection.
- Shared rubrics: `list_rubrics` / `pull_rubric`, rubric references by ID or personal library key, and reuse across assignments and New Quizzes, with CS8 Canvas Live evidence.
- Existing-content edits: inherited Page audiences, exact module-item removal and replacement, narrow New Quiz text/link edits with fresh pulls and three-way conflict checks, and New Quiz assignment-group and date edits.
- The scoring and authoring review page (`start_review`) is gone; the check-in happens in the conversation with an Engine-rendered sample. The private family review and send page is unchanged.
- Direction images now download through the authenticated Canvas client.
- Known open item: a 2026-10-28 read found Canvas's `sessionless_launch` returning JSON with a `url` where the New Quiz file-download path expects the launch page, and a 404 from the participants route. Neither is confirmed against the Engine; check an uploaded-file pull before relying on it. Posting New Quiz item scores through the Engine remains blocked on a captured SpeedGrader request.

## 1.6.0 (2026-10-26)

Weekly ELA parent updates, a printable student reference and wider WebUI pages. This release also carries the 1.5.1 Canvas Inbox work below, which was tagged but not published on its own.

- Weekly ELA parent updates: an optional full-period pull (`cse parent-report --full-period`, MCP `full_period`) and a weekly update layout. The Engine lists Missing and Failing work from the saved report, adds each course's teacher announcement, can send an "all caught up" update and goes to enabled parents only. The default grade-update email and printable report are unchanged.
- Parent reports confirm submission visibility against each assignment, which fixes empty work-due lists seen in two ELA courses. A read-only check on 2026-10-26 returned complete inventories for all 51 students; Outlook draft inspection and delivery remain pending.
- Classroom > Students can print a compact, alphabetized table of the selected course's student names and privacy aliases. Notes, contacts and settings are left out, and printing does not save or discard form edits.
- The desktop shortcut icon is redrawn as a retro robot brain.
- Wide WebUI hub pages use the browser width (up to 120rem); an open contact editor fits without sideways scrolling, and the review page is wider with comments kept at reading width.
- Docs and developer probes no longer carry real course IDs or the teacher's name.

## 1.5.1 (2026-10-25, not published separately)

Canvas Inbox conversations.

- Added teacher-directed Canvas Inbox list, thread read, existing-thread reply, and per-conversation read/archive state operations through CLI and MCP. Thread refs hide Canvas IDs, reads do not mark messages read by default, replies contain only the message body and refuse stale threads, and the Inbox playbook keeps message judgment in the teacher conversation.
- Corrected state writes to send nested `conversation.workflow_state`, as Canvas requires. The public `inbox` action returns an archived thread to the inbox as read. Per-thread failures remain independent, and accepted writes need no confirmation reads. Focused regression fixtures reject the old flat payload and cover read, unread, archived and inbox-to-read translation.
- Canvas Live on 2026-10-25: list/read succeeded and the teacher confirmed three replies appeared in Canvas. After the repair, Canvas accepted read and archive for four selected conversations (eight outcomes); no replies were replayed or confirmation reads made. Unread, return-to-inbox and notifications remain unverified live. See [Engine capabilities](docs/engine-capabilities.md) for build-specific evidence and limits.

## 1.5.0 (2026-10-24)

Honest-effort floor grades.

- A course can set an honest-effort floor on the WebUI Courses page, as a percent of the assignment's points (`effort_floor` in `context/courses.md`). When the agent judges a submission a genuine attempt (`honest_effort: true` on the grade row) and the earned score is lower, the Engine enters the floor as the Canvas grade. The rubric and earned score stay as assessed, and the comment adds "Entered as N/P (class minimum for an honest attempt)" under the earned overall line. Review previews show the entered grade. Canvas applies any late deduction to the entered grade; shared group grades do not use the floor.

## 1.4.0 (2026-10-24)

Teacher check-ins move into the conversation, and drafts can be printed.

- Scores, new assignments, new quizzes and assignment edits are reported in the chat, and the agent writes to Canvas on the teacher's go-ahead there. Scoring reports give each assignment's score range, general impressions, held students and timing notes; the teacher can ask for changes, see a student's feedback or hold a student back before posting. "Score and post" still posts first and then reports. The review page remains available when the teacher asks for it or saves that as a preference.
- Draft PDF (`cse draft-pdf FILE [--handout]`, MCP `save_draft_pdf`) prints an assignment, Page, quiz or results file to Downloads, laid out for paper from the review page's rendering. The teacher copy includes settings, answer keys and private notes; the handout keeps only what students see, with one student's posted feedback per page for scores.
- The CanvasExpert WebUI desktop shortcut shows the original CanvasExpert easel icon. Installs carry `engine/canvasexpert.ico`, and setup sets it on a new shortcut or an existing one for the same folder.

## 1.3.0 (2026-10-24)

Teaching defaults a new install starts with, plus scoring and WebUI refinements.

### Teaching defaults (playbooks)

- Plain, grade-level wording rules for everything students read: word budgets, verb-first steps, sentence length by grade, a cut test and inline definitions ("hard thinking, easy reading").
- Every writing prompt gets a Canvas rubric by default, shaped like the STAAR rubric with a rating between each STAAR level. A writing assignment's rubric totals its points (100 by default); a New Quiz with written items gets one rubric whose criteria total each item's points, named by item number. Mixed quizzes give written items about 40% of the points.
- Quiz choices are written to survive shuffling, distractors match the answer's length, and spiral items are offered for unit quizzes.
- Accessibility basics (alt text, descriptive links, real headings, header rows, no color-only meaning) and a "Check yourself" section with collapsible answers at the end of substantial teaching Pages. Whether Canvas keeps the collapsible boxes is checked on the first real Page.
- Support tiers use two tag sets: **Green** (ELPS) is added automatically when the course's Green tag has students; **Silver**, **Red** and **Blue** readiness tiers (STAAR Did Not Meet, Approaches/Meets, Masters) are offered. Tier links show only the color name.

### Scoring and WebUI

- Teacher-visible WebUI text rewritten as plain, step-by-step help; Connect Canvas explains how to make an access token; Home buttons for family email, grade reports and book clubs.
- Scoring sessions score every packet in one conversation rather than a subagent per packet.
- Results validation and review resolve omitted assignment metadata in memory without rewriting drafts or invalidating their hashes. New results scaffolds include the packet's assignment snapshot, exact component/criterion examples and per-student work paths. Reuse of an earlier scoring interpretation also resolves omitted metadata, preserving handwritten results compatibility.
- Feedback-only comments use `comment-only` with `header: none` and no components, rubric or scoring basis. Review/post retain identity, attempt, evidence and duplicate checks; these comments do not suppress unscored New Quiz work. Supplied scores still require valid arithmetic.
- Results schema errors explain where criterion points belong and show the feedback-only form. Draft conflicts report the current hash while requiring a fresh read.
- Easier new-user installs. `get-engine.cmd` retries a download once with `--ssl-revoke-best-effort` when the network cannot reach certificate revocation servers (seen on district PCs); checksums still verify every file. Without git, the agent downloads and unpacks the release ZIP with Windows' `curl` and `tar` rather than installing git. When district security blocks the program ("Access is denied"), the install playbook confirms the cause from the Windows log and drafts a note for IT instead of offering the ZIP, which holds the same program. The teacher script now covers a missing token button, a token pasted into chat, finding the Canvas address and quitting an app fully. Claude Desktop's Store version is found by its launcher alias. The READMEs no longer name a version, and the developer `AGENTS.md` points installing agents to the README.

## 1.2.0 (2026-10-22)

Team teaching: teammates' Canvas keys on one team PC.

### Slice 07 live checks, Part A so far (2026-10-22)

- Checked live: operator-key routing on an owned course (A1), the untagged-assignment refusal (A2), and copy-once from Collab to CS8 (A7): all three items and the file arrived unpublished, the assignment and New Quiz landed in a new "Imported Assignments" group, a repeat copy and a (CE)-tagged item were refused. Hidden grades (A3) and the already-visible hold (A4) were also checked live with the Test Student: manual posting set through GraphQL with the legacy ID, grade and comment hidden until posted, then visible, and a later post held. The New Quiz comment (A5) waits for first real use because Canvas cannot open a New Quiz as the Test Student; family Reply-To (A6) needs a report with work to send.

### Assign To by differentiation tag (2026-10-22)

- `cse tags COURSE` lists a course's differentiation tag sets and tags with member counts (no students). A `kind: assign-to` document sets Assign To on modules, pages, New Quizzes, assignments, discussions and classic quizzes by tag, by name or ID, with replace or add, per-target dates for assignments and quizzes, and a `--preview` that shows each target's current -> new audience. `cse assign-modules` assigns each module to its same-named tag in one call, and `cse audience-report` shows who can see each module and item and flags items in more than one module. MCP: `list_tags`, `assign_to`, `assign_modules_by_tag`, `audience_report`.
- Names match across courses ignoring case and a trailing `s`; a missing or ambiguous name holds only that target. Writes are read back, reruns write nothing when Canvas already matches, removing access from submitted work is held unless authorized, native group assignments refuse tags, and tags are never created or edited.
- `cse set-file-access COURSE FILE_ID --access course|hidden|locked` (MCP `set_file_access`) changes an existing file, including files copied by `copy_module`. Fixed upload `--access hidden`: the access write now sends only what is needed, the readback accepts the `inherit` visibility Canvas reports, and a rejection shows Canvas's reason.
- Checked live in LANG ARTS 7 on disposable unpublished objects: tag listing, preview, module/page/assignment assignment with read-back and a no-write rerun, hidden upload, and set-file-access. New Quizzes, ungraded and graded discussions, add mode, reset and the apply_to_items cascade were also checked live. Classic quizzes, the group-assignment refusal, the submitted-work hold and clear_item_overrides are not. Live runs fixed tag listing (Canvas omits `non_collaborative` on categories) and the inherited-row report. No review page for assign-to yet; use `--preview`.

### Teammate keys and Team page (2026-10-22)

- The hub has a Team page under Classroom. On the team PC, a teammate pastes their own Canvas key and the date it expires; CE-SE checks it, saves it in Windows Credential Manager (never in a file) and lists the teammate in `context/team.md`. You then choose which of the teammate's Canvas courses to add to `context/courses.md`, each marked with an `owner`. The page can also test a key, rename a teammate, remove one, and shows expiry warnings (also on Home) and each teammate's recent actions from `.cse/team-log.jsonl`. Nothing uses a teammate's key yet. Local tests only.

- Each teammate card on the Team page has an "Email for family replies" box, and the Add page takes an optional school email that wins over the Canvas profile email. A card without an email says family emails about that teammate's students are held until one is added. Local tests only.

### Per-course key routing (2026-10-22)

- Courses marked with an `owner` now use the right Canvas key. Your own courses behave exactly as before, with no extra requests. For a teammate's course CE-SE asks Canvas once, with your key, whether you are an active teacher there: if so it keeps using your key; if Canvas says you are not (or refuses), it uses the teammate's saved key. Any other answer (Canvas busy, network trouble) stops that course instead of guessing. This covers the commands, the agent tools and the hub's roster and tag reads. A missing key says "Ms. Turner's Canvas key isn't on this PC. Add it on the Team page, or run this on the team PC."; a rejected key names the teammate and course. Every write made with a teammate's key is appended to `.cse/team-log.jsonl` without student names or comments, and the status line notes a key that expires soon. A scoring session with no course pulls only your own courses; a teammate's course is pulled only when named. `cse courses --as turner` lists that teammate's courses, and `list_courses` shows each course's `owner` and a `team` list (key on this PC, expiry) without any key. `cse api` and `canvas_get` still use only your key. Local tests only.

### Scoring consent and hidden grades (2026-10-22)

- In a teammate's course, CE-SE pulls and posts only assignments whose name contains `(CE)`: an explicit pull of an untagged assignment is refused, a session skips untagged assignments with a count line, and posting re-checks the live name. Before writing anything, posting sets the assignment to manual posting through Canvas GraphQL and posts nothing unless Canvas confirms it. A student whose grade is already visible (or whose visibility Canvas doesn't report) is held, for grades, comments, rubrics, late timing and group posts alike. The post result and review page say the grades are hidden and that the teammate posts them. Your own courses are unchanged. Local tests only; whether Canvas accepts the assignment ID, hides comments and handles re-grades of posted work as expected is pending live check (07).

### Copy a Collab module (2026-10-22)

- `cse copy-module SOURCE "MODULE TITLE" COURSE [COURSE...]` (MCP `copy_module`) copies one module, matched by exact title, with its items into each listed course using Canvas's selective course copy and each course's own teacher key. Dates and published state are copied as Collab has them. If any item in the module is tagged `(CE)`, the whole command stops before any copy, because each teacher adds `(CE)` in their own course.
- A module is copied into a course only once. CE-SE keeps a record by Canvas IDs under `courses/_team-copies/` and refuses any course that already has an entry (succeeded, failed, uncertain or interrupted). It saves the entry before asking Canvas to copy, never retries a copy, and holds a lock so two runs can't overlap. Copies run from the team PC; the records are not synced. A course whose teacher's key isn't on this PC is reported and skipped while the others proceed.
- The result is one line per course with its status, Canvas's copy warnings and any message; the command exits 3 when any course didn't succeed.
- After a copy succeeds and the new module is found, CE-SE reads each copied item once (read-only, routed with the course's own key) and prints a `Check after copy` block: items assigned to no one, items whose text still links to Collab (Canvas doesn't rewrite those, so students can't open them), and a count of items, published and unpublished. The facts are saved in the copy record; nothing is fixed. An item that can't be read adds the note "Some copied items couldn't be checked." and the copy stays succeeded. Local tests only.
- Local tests only; the selective-copy property shape, New Quiz and file behavior, and assignment-group placement are pending live check (07).

### Family replies go to the actual teacher (2026-10-22)

- Family Contact messages and parent grade updates for a student in a teammate's course now set the Outlook Reply-To to that teammate's Team page email and add one plain note just before the sign-off, for example "Please reply to Ms. Turner, your child's teacher, at turner@school.org. Replies to this email go to Ms. Turner." When one parent update covers courses with different teachers, Reply-To lists each teacher (plus you if one course is yours) and the note has one line per course.
- Emails about only your own courses are unchanged. The note appears in emails and on the review page, never on printed student report sheets, and the parent-update grade content and playbook are untouched. The test email to yourself shows the same note and Reply-To a family would get.
- If a teammate has no email on the Team page, that student's email is not sent and is recorded as skipped ("Ms. Turner has no email on the Team page, so replies couldn't be routed."); a later run sends it once the email is added. Review cards show "Replies go to" or "Held", and Family Contact previews are grouped as "Your students" / "Ms. Turner's students" when a message reaches both.
- Local tests only; Reply-To on a real Outlook draft is pending live check (07). No family email was sent.

### Team playbook and docs (2026-10-22)

- New seed playbook `playbooks/team.md` explains team courses to the agent: how a request maps to teammates' courses, the `(CE)` scoring rule and hidden grades, copying a Collab module once, and family replies. Short routing sentences in `AGENTS.md`, `score.md`, `family-contact.md`, `setup.md` (Add a teammate, on the team PC) and `authoring.md` point to it. `parent-updates.md` is unchanged.
- Developer docs (`AGENTS.md`, `docs/ARCHITECTURE.md`, `docs/PRIVACY.md`, `.github/SECURITY.md`) describe the team storage locations, key routing, consent and family-reply behavior, and the 1.2b1 handoffs. The WebUI Capabilities page and `docs/engine-capabilities.md` add a Team teaching group, status yellow, with local tests and pending live checks kept separate. Local tests only.

### Quiz feedback colors set by the Engine (2026-10-22)

- New Quiz student feedback is now formatted by the Engine: every auto-scored item must have a rationale (MC/MA for every choice, correct and distractor; TF, NUMERICAL, FITB, MATCHING, ORDERING and CATEGORIZATION a `rationale`), so those items need an `id`, and validation refuses a quiz without them. The Engine renders correct MC choices green ("Why this is the best answer:") and distractors red ("Why this isn't the best answer:"), MA with "Why this choice is correct / isn't correct:", other items as green "Why this is correct:", and keeps an MC/MA general rationale uncolored; authored wrappers, styles, color tags and an earlier "Why this ...:" label are stripped so authors write plain text. Local tests only; rendering in the quiz player not yet viewed.

### Quizzes tell students their feedback is there (2026-10-22)

- The quizzes playbook has the agent end each quiz's instructions with one plain line saying every question explains why the correct answer is best and why the others aren't.
- Quiz corrections for points are a default: the instructions also say students earn points back by copying the correct answer's rationale for every question they missed. Quizzes default to one attempt with no retakes. The agent follows both defaults without asking; a teacher's later choice (retakes, points amount, turn-in method, no corrections) is saved in `Teacher_Override.md`. Listed on the Capabilities page. Playbook only.

## 1.1.0-beta.4 (2026-10-21)

Review pages stay open when the agent app restarts, and CI fixes.

### Review pages survive an app restart (2026-10-21)

- A review page started by `start_review` or `start_parent_review` used to close when the agent app restarted the tool connection, losing the teacher's Approve click (observed on the home PC; nothing posted). Review pages now keep running past the adapter, so the approval still posts; setup and students pages still close with it. Calling `start_review` again for the same file reconnects to the page that is still open, and once it closes `review_status` reports revision notes and points to the saved outcomes. Local tests and a compiled-Engine restart check; not yet observed with a real app restart.

### CI fixes (2026-10-21)

- The compiled MCP check expects the 41 tools that include `init_results`, and the audience privacy test matches roster IDs as whole numbers so random refs cannot trip it.

## 1.1.0-beta.3 (2026-10-21)

Lighter scoring reads, Engine-run updates for git installs, and results files that start from the packet.

### Results files start from the packet (2026-10-21)

- `cse results-init PACKET` (MCP `init_results`) writes `scoring/results-<YYYYMMDD>-<HHMM>.md` beside the assignment with the packet path, each student's exact current attempt, the operation the assignment allows (grade, or comment-only for a New Quiz) and any discussion-evidence digest, with short flags for excused, late, unreadable-file and partial-discussion students. It reuses an earlier results file's interpretation and scoring basis for the same assignment, so a scoring basis stays consistent across sessions and sections. Interpretation, components and feedback stay blank and fail validation until the agent fills them; it never overwrites an existing results file. Local tests only.

### Engine-run updates for git installs (2026-10-21)

- `cse update status|stage [--if-due]|apply [--archive-edits]` (MCP `engine_info` `update-status`, `update-stage`, `update-apply`) replaces the git and batch steps the install playbook asked the agent to run. Staging checks at most once a day and verifies the new Engine without live change. Applying holds while a review, setup or students page is open (pages now record themselves under `.cse/open-pages/` while they answer) or while shipped files carry local edits, archives those edits after the agent moves the teacher's choices into `Teacher_Override.md`, fast-forwards only, installs the Engine and checks its checksum. Local tests with real git repositories, a throwaway two-release trial with the real `get-engine.cmd`, and a GitHub clone check; no agent has run it for a teacher yet.

### Lighter packets for the agent (2026-10-21)

- Pulls no longer write assignment directions HTML twice into each packet or repeat each submission's HTML beside its readable text. Packets carry readable directions in the body (`directions_html` names the original HTML file) and student files carry `readable_text` with `body_html_path`; group pulls do the same for shared artifacts. Readable text now keeps code indentation inside ``` fences, link addresses, table cells and `[image: alt]` markers. On this PC's 441 existing pulled files the new layout is 67% smaller for packets and 22% for student files. Grading-basis checks never used the directions HTML; older packets and student files still read as before. Local tests only.

## 1.1.0-beta.2 (2026-10-21)

The Groups update, published as the latest release for all users. It carries every development note below since 1.0: book-club group work, Family Contact emails, current-period parent reports, school-calendar late timing, targeted scoring sessions, and installation and quiet updates by git (the `userinstall` branch with `get-engine.cmd`), with the Windows ZIP kept as the fallback.

## Development notes

### 1.1 beta 2 version and live session evidence (2026-10-21)

- `VERSION` is `1.1.0-beta.2`. The `userinstall` branch ignores `install-log.jsonl`. The Capabilities page records the 2026-10-21 Haiku scoring session: New Quiz comment-only students were not pulled again, and one graded-discussion entry was scored and posted. Before/after counts, resubmission and group-assignment session checks remain pending.

### Targeted scoring sessions (2026-10-21)

- Scoring sessions target unscored submissions using Canvas needs-grading counts, include not-yet-due work, report closed periods, and leave already-scored timing alone. Concurrent detailed lists replace individual submission fetches; one local results index suppresses completed attempts and reminds teachers when New Quiz comments are posted but item points still await entry. Explicit pulls without `--session` retain reassessment behavior.
- The compact report includes assignment group/weight, due state, workload and count explanations. Local tests pass. Read-only CS8 observations confirm assignment-list counts and reconcile the earlier Hotline Miami mismatch as a later submission; a read-only Dev session pull on CS8 produced the expected two-row report. Attachment downloads now run concurrently at the client's 4-request cap (CS8 fetch 19.8s to 5.6s). Broader live session checks remain pending. No release or UserInstall/UserSync adoption.

### Family Contact (2026-10-20)

- The existing private family review and Outlook delivery accept general class messages alongside unchanged grade updates. `prepare_family_contact` resolves course, group and stable-ref audiences for `contact.json`; the teacher reviews each version and recipient, then sends or fills Outlook Drafts. Markdown/HTML messages support local inline images and attachments, optional parents-only routing and the saved closing. Duplicate/stale audiences hold sending; accepted and uncertain outcomes retain their no-replay protections.
- General and book-club family-contact playbooks keep message choices in teacher guidance. Local fixtures establish Engine behavior. A 2026-10-20 classic Outlook check saved a synthetic draft with verified CID HTML/MIME, a visibly rendered inline image and a visible ordinary file attachment; no Send was called or real-family data used. Local classic Outlook with a configured profile is the machine requirement. The Outlook attachment Position argument was removed so ordinary files remain visible. Cloud synchronization and installed-client adoption remain unobserved.

### Group, timing and parent-report regression fixes (2026-10-19)

- Individual group grade/rubric writes renew live mode, basis and student evidence at each numeric action, preserving accepted stages when later actions are held. Discussion fallback retains `recent_replies`; missing-response scoring requires complete relevant evidence at pull and post while independent club conversations continue.
- Comment-only recovery retains the exact original attempted text and never blindly repeats uncertain writes. Shared late-only recovery checks every reviewed member; fresh full-audience timing still uses one representative write. Timing and academic discovery recognize accepted local result contents regardless of extension or ordinary local folder, with exact identity/attempt checks and private/link exclusions.
- Parent packets withhold comments for explicit null posting timestamps even without numeric grades, retaining awaiting-grading inventory and legitimate correction availability. Placeholder-only submission records permit structural group edits; genuine later-page work still holds structure. Group-set updates send only changed fields and preserve explicit clears.
- All nine review failures now have tracked normal-suite regressions, including prepared school-time/member provenance. Group-work guidance and capability records match delivered graded discussions, individual review cards and the recorded CS8 live scope. These are local fixes; no new Canvas Live requests, UserInstall/UserSync adoption, family delivery or distribution is claimed.

### Club units in a shared module (2026-10-19)

- One club audience can produce a course Page, an individual assignment and a New Quiz, each prepared, reviewed and pushed on its own so a held resource never blocks the others. Each resource is created unpublished, restricted to the selected clubs, placed in the requested existing module and published last. The module is a navigation list and carries no audience; each child keeps its own restriction, and an existing module keeps its unrelated entries while gaining one native entry per resource in the requested order. Membership refresh is per resource: assignment and quiz removals are work-protected, Page removals are not. Local synthetic evidence only; Canvas Live module-list, direct-access and student-rendering observations remain separate.

### New Quiz audiences from clubs (2026-10-19)

- A QuizForge file can carry the shared individual club audience in `metadata.canvas.audience`. The restriction targets the quiz's exact associated assignment, so the quiz stays one gradebook column and each student answers independently; a quiz whose assignment is native group work is refused. Push creates the quiz, adds items, applies settings and module placement, applies the audience and publishes last, so a refused or uncertain audience never publishes. The sidecar records accepted stages and a resume repeats only unfinished work; a sidecar bound to another Canvas or course is refused, and older sidecars keep working. Audience-only refresh returns an `assignment-dates` action and sends no quiz, item or settings write, while New Quiz attempts and grades protect removals. Local synthetic evidence only; Canvas Live club-audience quiz and student-view observations remain separate.

### Course Page audiences from clubs (2026-10-19)

- A course Page can carry the shared individual club audience. Push creates it unpublished, applies the complete date-details restriction, finishes requested module placement and publishes last; a refused or uncertain audience never publishes. Unrelated override rows and availability dates survive the collection replacement, `204` is accepted, and an audience-only update sends no stale body. Explicit refresh recomputes the managed student row while preserving manual rows and newer teacher edits. Local synthetic evidence only; Page/quiz student access observations remain separate.

### Explicit assignment audience refresh (2026-10-19)

- Agents can prepare and review a current-club audience refresh through the saved assignment receipt or latest action. The returned assignment-dates path preserves exact owned rows, manual exceptions, date semantics and original create receipts. Current/history work and grades protect access; safe independent changes still proceed with accurate partial results. Pending/uncertain writes are retained without replay. Local synthetic evidence only; Page/quiz authoring integration and student access observations remain separate.


### Individual book-club assignment audiences (2026-10-19)

- Dev can prepare a dated private-ref audience from selected collaborative clubs and create or initially target an individual assignment. Review shows recipients and preserved manual exceptions; empty, incomplete or changed snapshots hold publication. Student-only audiences need no artificial date, accepted/uncertain override writes are retained, and ordinary assignment-date updates preserve all overridden date values. Explicit refresh, course Page audiences and New Quiz audiences are delivered in the entries above. Local synthetic evidence only; no Canvas Live access check is claimed.

### Parent dates and private extra-time evidence (2026-10-18)

- Parent classification now preserves an explicit null student due date instead of falling back to the general assignment deadline. Completion/classification regressions cover null and empty dates, malformed dates, omitted-date fallback and individualized dates; the current-term/14-day reporting gate is unchanged.
- New individual and group scoring pulls include the saved private Extra time flag as true/false, using stable student identity and the active teacher-setup authority. Older absent fields remain unknown. The scoring/group playbooks resolve only established allowances to an absolute deadline, avoid double extensions already in Canvas and hold only timing when a flagged student has no documented rule. Local preparation checks cover calendar seconds, first-genuine attempts and preservation of Canvas's due-date guard. No duration is implied by the checkbox, and this does not edit Canvas deadlines. Packaging, installed playbook adoption and Canvas Live observation remain separate.

### School calendar and parent-report scope (2026-10-18)

- The school calendar now supports named inclusive grading periods and timezone-based current-period resolution. Late timing can be prepared from a first-genuine attempt decision, with school-time, skipped-date and current-Canvas timing provenance; `late-only` updates timing fields without changing grades or feedback. Local focused tests pass. Canvas Live timing writes and destination-client adoption remain pending.
- Parent reports now require a saved current-period scope and complete due-based inventory for the 14-day retrospective window, with Due Soon limited to the next 7 calendar days and clipped at the period boundary. Student-specific effective dates, explicit undated overrides, visibility evidence and unreleased-grade privacy are handled; all inventory rows appear in email and print. Empty windows are skipped, and legacy reports remain preserved but require a fresh pull before send or print. Focused local parent and calendar tests pass; Canvas Live, delivery and destination-client adoption remain pending.

### Parent-report classifications (1.1.0-beta.1)

- Parent reports resolve stale Canvas missing/no-submission indicators using positive teacher-entered grades before drafting. Current recorded zeros lead under Missing/0, retain grade history and never repeat under Corrections. The Engine computes skip eligibility after classification: every included course must meet the configured cutoff (90 by default), with no Missing/0 items. Playbook and context seeds carry these standing rules. Verification is local; no new Canvas Live or delivery claim.

### Collaborative group sets

- Dev can list collaborative group sets and clubs, pull an exact-ID baseline, and create or edit group-set settings and club names/descriptions. Canvas differentiation tags remain excluded. Local implementation checks do not establish live or student access behavior.
- Dev can read stable-ref membership rosters, pending self-sign-up requests, and unassigned students, save explicit add/move/remove plans, and request synchronous even allocation. Membership changes are per-student and conflict-checked; pending requests hold explicit placements, submitted-work moves/removals require specific authorization, accepted writes are never replayed, and uncertain writes reconcile from a fresh roster without blind retry. Successful allocation reports map refs from Canvas's response without a membership read-back. No CE-SE Canvas membership writes or allocations have been run.
- Dev can create and edit collaborative group Pages, pull exact group Page baselines, and read revision history. Group Pages use exact group routes and identity checks, default to teacher-only editing, and preserve student body edits on conflict. Local operation-path tests cover routing, scoped reads, publication ordering, and unsent body preservation; student access and editor behavior remain unobserved in Canvas Live.
- Dev can create ungraded course, distributed club, and direct group discussion topics, and explicitly requested announcements; `pull-discussion` saves editable topic baselines and returned distributed child IDs. Collaborative set/group identity is checked; announcements require recorded intent and audience. Settings-only changes preserve newer live topic content, while requested title/body replacement is held on conflict. Slice 05a clearly rejects linked graded discussions. Local checks only; no CE-SE Canvas discussion writes or student views were tested.
- Group-set, club and discussion authoring now send Canvas REST fields at the documented top level. Discussion edits hold without writing when a fresh pull shows the audience group set, linked assignment, or announcement identity changed, preserving the unsent draft and recording the live baseline. Strict local fixtures reject wrapped payloads; no CE-SE Canvas Live writes were run.
- Dev can pull a complete/partial discussion packet beside the existing editable `topic.md`, including verified distributed club children, full replies merged by source identity, stable-ref/alias attribution, deleted markers, and attachment status. `discussion-reply` creates an explicitly requested teacher entry/reply after exact topic and parent checks; accepted IDs/outcomes persist without read-back, while uncertain replies are never replayed. Local operation-path and compiled MCP checks only; no Canvas pulls or replies were run.
- Dev can add native course Discussion and titled external URL items to ordered modules. Group links are course-checked, equal-titled destinations remain distinct on resume, and `external-resources` reads paginated collaboration/conference metadata without exposing raw participant IDs or provisioning provider resources. Local checks only; no CE-SE module writes or metadata reads were run against Canvas Live.
- The UserInstall seed now includes a Phase 1 book-club workflow playbook covering only the shipped group sets/memberships, shared Pages, ungraded discussions, written evidence, teacher replies, module links and existing resource metadata. Graded group work and later optional group tools remain clearly out of scope.
- Phase 2 slice 08 adds group assignment authoring with explicit grading mode, group-aware snapshots and resume identity, guarded structural edits, plus exact per-row assignment override creation/edit/removal and effective-date pulls. Student IDs are mapped only through existing private refs; group scoring and shared submission pulls remain later slices. Focused local checks and MCP smoke fixtures cover the paths; no CE-SE Canvas Live writes or student access were tested.
- Assignment-date resume records accepted override-create IDs and visibility outcomes. Uncertain date and visibility writes remain unresolved across resumes and are not replayed; no Canvas Live writes were run.
- Phase 2 slice 09 adds typed shared-artifact submission pulls for group assignments, with per-member attempts and grades, effective dates, comments, rubric data, and deduplicated attachments that retain their source associations. Broad pulls preserve completion filtering; explicit group/assignment pulls remain available for reassessment. Local operation-path checks cover scope, member identity, attachment handling, and unsent-result preservation; Canvas Live pulls and student access remain untested.

## 1.0.0 (2026-10-17)

First stable release.

### Install and update from one link

- An agent can install or update CanvasExpert from the repository link: the README tells it to download the newest Windows ZIP from a permanent release link, extract it to a local folder, and run `cse.cmd playbooks update`.
- The ZIP no longer carries playbooks, `TEACHER.md` or teacher files. The Engine lays them down on first run, so extracting a newer ZIP over an existing folder never overwrites a teacher's settings or choices. With UserSync, update restores the local pointer files.
- `cse playbooks update` (MCP `update-playbooks`) keeps each shipped version under `shipped/`, replaces playbooks a teacher never edited (including older versions recognized by fingerprint), and keeps edited ones for the agent to reconcile.

### Teacher choices

- `Teacher_Override.md` holds a teacher's overrides of shipped defaults, read after the playbooks and never replaced. Standing preferences such as "always skip review when I ask to post" are saved there.
- Shipped defaults no longer include one district's grade-portal and tutoring links; teachers supply their own. The school calendar starter includes a bell schedule.

### Feedback and scoring

- Feedback leads with `Overall: X/Y` (marked `(late)` when late), then one line per item. New Quiz feedback never carries an overall line.
- Class exemplars: two anonymous excerpts per prompt, sent as a comment-only follow-up once the last matching student is scored. `comment-only` now works on ordinary assignments and never changes a grade.
- Parent updates list corrections as soon as work is finished, not only after feedback is posted.
- Rationales are required only for auto-scored quiz items.

### Verification

Comment layout, the lateness write and the comment-only follow-up were verified in Canvas Live on Test-Student-only CS8 assignments; install and update were verified locally and on the developer's own install. A colleague's install from the link has not yet been observed. See the [capability record](docs/engine-capabilities.md).

## 1.0.0-beta.1

This beta brings together the current Engine, teacher playbooks and portable Windows Install. This entry describes the release scope; it does not claim a public release date or complete client validation.

### Teacher-first installation

- Bundled selected-client installation for local Work/Codex or Cowork, without a separate Codex CLI.
- Private WebUI launch independent of destination restart, plus local MCP diagnostics that distinguish saved configuration from destination tool access.
- Configuration preservation, repeat-install behavior and an explicit choice before replacing another Install's connection.
- Thin Cowork extension launcher targeting Install's Engine rather than carrying a second Engine.
- Three-step onboarding, a short teaching-assistant starter and an optional teaching profile consulted by scoring and authoring.

### Teaching workflows

- Assignment creation/editing, rubric attachment, native Pages, course assets and Module assembly.
- QuizForge New Quiz authoring, including essay and file-upload items and differentiated support pages.
- Scoped work pulls, rubric/local-basis assessment, exact score arithmetic, review and ordinary assessment/feedback posting.
- New Quiz written-response review and comment-only feedback; item points remain teacher-entered in SpeedGrader.
- Authoritative editable teacher rules in Install or optional Sync, with preservation of existing preferences and unsent work.

### Beta limits

Fresh-user installation under a standard Windows account, destination-client adoption of the new routes and a teacher-judged lesson/feedback example remain pending. Selected Canvas operations have separate recorded live evidence; local tests do not prove student rendering, client compatibility or every district configuration. See the [capability record](docs/engine-capabilities.md) for current evidence and limitations.
