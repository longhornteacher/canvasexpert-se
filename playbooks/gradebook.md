# Late work, personal dates and grade transfers

Use the teacher's rules in `Teacher_Override.md`, `context/grading.md` and the course's settings in `context/courses.md`. A documented individual accommodation in `context/students.md` or the student's private notes takes precedence. Keep allowances and absences out of student comments, shared feedback and family reports.

## Count school time

1. Identify the first genuine submission, ignoring blank, accidental or placeholder attempts. Later drafts keep that timing unless the teacher's rule says otherwise. A timestamp alone cannot establish what was turned in. Use the pulled attempts when scoring. For a gradebook correction, pull work only for disputed attempts.
2. Read `school_calendar` with the affected `students` and `from` and `through` covering the deadlines and submissions. Check the timezone, closures, absences and saved extra time. A saved individual number or percentage takes precedence over a general allowance. The Extra time flag alone supplies no duration, and a false flag does not cancel a documented rule.
3. Check `gradebook_facts` with `view: dates` if the effective deadline may already include an allowance. A personal override often does. Apply an extension only once. Batch `school_calendar` math with `op: shift_days` from the original deadline when it must move. For an absence on the due date, use `days: 0` and the student's absences in `exclude_dates` to find the next day back. An earlier absence alone does not move a deadline.
4. Batch `op: school_time` from each resolved deadline to the counted submission, with that student's absences in `exclude_dates`. Use the returned seconds. For work already on time, use zero. Canvas calculates the point deduction.
5. If an attempt, allowance or calendar date is unresolved, explain that student's timing hold and continue independent work, including the academic assessment. Ask once for any needed rule and save a standing answer in the appropriate context.

## Lateness in a scoring session

For `score-and-late` work, use the steps above on the pulled evidence. Put `late_timing` on the corresponding grade row with `status` (`late` or `none`), `seconds_late`, the original effective Canvas `due_at`, a teacher-readable `basis` and the pulled `observed` timing fields. Keep the current attempt as the write target even when an earlier genuine submission determined the time. For shared grades follow `group-work.md`. Omit unresolved timing and report it separately.

Review the assessment and timing together with the teacher as in `score.md`. Use `post_results` for the agreed rows. A New Quiz comment-only row carries no timing write. For a requested correction to an existing mark, use the direct procedure below. See `engine_reference` topic `formats-results` for result fields.

## Fix late marks for a class

1. Read `gradebook_facts` for the course and period with `view: timing`, `only: [late]` and `history: true` when attempts matter. Include `missing` or `resubmitted` in `only` when requested. Count school time as above.
2. Prepare one `set_submission` call per assignment with `preview: true`. Give each student `seconds_late` and `expected: {attempt, seconds_late}` from the original Canvas timing row. Use zero to mark work on time. Avoid changing a Missing status or an excused student's record unless requested.
3. Tell the teacher by alias what changes, what stays, and what is held. Call out `automatic_late`, `replaces_custom_status` and `locked`. Apply the agreed rows with their original guards after the teacher's go-ahead, including a request that already authorized posting. Report actual outcomes and check Canvas before repeating an uncertain write.

## Personal dates and reopening

1. Read `gradebook_facts` with `view: dates` and `assignment_ids`. Use `pull` with `kind: assignment_dates` and `push_document` for base dates, section dates or general visibility changes.
2. The teacher says which students get which extension: new dates, or a number of school days. Don't work one out from saved extra-time settings unless the teacher asks. For school days, read `school_calendar` for those students and batch `shift_days` from each current date, with the student's absences in `exclude_dates`.
3. Move `lock_at` only as the teacher says. Check `view: dates` so an extension already in an override isn't applied twice. Reopen work only at the teacher's direction.
4. Preview `set_dates` once across all assignments. Give each row a student, assignment ID and only the intended dates with timezone offsets. Use `none` to clear a date, or `remove: true` alone to restore inherited dates. Compare current, requested and resulting dates. Keep a more generous date set by hand unless directed otherwise. Explain `earlier_than_current`, `after_lock`, `changes_visibility` and any later effective date from another override. `set_dates` holds a row whose override also covers students the request did not name; ask the teacher to split that override in Canvas.
5. Apply the agreed rows with each row's entire preview `current` copied into `expected`, including `own_override` even when null. Report any holds and the effective due dates Canvas returned.

## Carry grades into another column

1. Read `gradebook_facts` with `view: scores` for the sources and target. If the teacher wants a new column, agree on the group, points and publication before creating it through `authoring.md`.
2. Apply the teacher's conversion to completed grades. Take conflicting sources and unfinished grading to the teacher by alias. Do not silently substitute zero or deduct a late penalty twice.
3. Preview `set_submission` on the target with the converted grade and `expected: {entered_score}` from the target (`none` if blank). Show the teacher each change and any exact comment. Short direct comments are reviewed in that preview. Apply the agreed rows with the same guards and report outcomes. Publishing a new column is a separate teacher decision.
4. A New Quiz target takes no typed grade, so reach the converted total with fudge points. Use `pull_work` on the target (add `students` for a few) for each student's `quiz_result` and `comments`. Preview `set_quiz_result` with `expected_version`, the absolute `fudge_points` that brings the quiz total to the converted score (keep an earlier adjustment the comment chain explains, unless the teacher says to replace it) and a `comment` explaining it, for example `Carried from Unit 3 Quiz: 17/20. Fudge points 0 to 5.` A student with no quiz attempt has no result to adjust: list them for the teacher to enter in SpeedGrader.

## Paper corrections and hand-changed scores

Corrections are the teacher's call, on any assignment, at any time; there is no correction window. The Corrections page handles dailies (the rule and the student-visible comment wording are in the `corrections` block of `context/grading.md`). Never offer a correction to students.

**Pending Major corrections.** The page saves ticked Majors to `context/courses/<course-id>/corrections.md` (each entry: assignment, `student_ref` and alias, date ticked). At session start, or when the teacher opens that class, mention any pending ones in one line ("3 Major corrections waiting in ELA7") and move on unless the teacher wants them now. To settle one:

1. Settle the new score in conversation. If the teacher brings the paper, look at it with them. Any score you suggest stays within `corrections.cap_percent`, and one round per assignment is the default. A score or another round the teacher asks for overrides both: use it as stated, without asking them to justify it.
2. Preview `set_submission` with the new score, `expected: {entered_score}` from Canvas, and the comment filled from `corrections.comment` in `context/grading.md` (`{date}`, `{from}` the earned score, `{to}`, `{earned}`). Show it, then post after the go-ahead.
3. Remove that entry from `corrections.md`. Leave the others.

**Scores changed in Canvas by hand.** When a "Score updated by teacher" or corrections comment explains a changed entered score, it is the teacher's own choice: do not question it or post over it. For an unexplained one, say once that the Corrections page has a tray for it; the teacher marks it there as a paper correction or "My call". Never add the comment yourself unless asked.
