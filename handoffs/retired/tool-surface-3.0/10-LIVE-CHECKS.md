> **Retired 2026-12-12.** Live-check work is closed at the direction of the developer. Unrun observations remain unverified; this record does not authorize further checks.

# 10: Canvas Live checks

**Depends on** 09. **Run by** the developer, or an agent with the developer present who approves each write batch in the conversation. Read [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md) first. This is the only slice allowed to write to Canvas.

**Outcome.** Each new or changed Canvas write has one recorded live observation, or is explicitly listed as still pending. Local tests are never written up as live proof.

## Results and developer decision — 2026-12-12

The developer selected CS8 and one named real student for a disposable assignment, approved the individual live writes, and subsequently approved deferring checks that need a student submission. Those checks remain **not verified**, but are not a blocker to completing the slices or the larger process. The developer retains release and merge decisions.

- Created and published one disposable ordinary assignment, restricted it to the named student, excluded it from the final grade and SIS sync, and set manual grade posting. A fresh read confirmed the sole audience and settings before grade writes.
- On the unsubmitted assignment, `set_submission` entered points plus Missing, entered a percent, excused and unexcused the student; grade reruns returned `nothing`. A wrong score baseline held in preview. This does not verify submitted-work behavior, comments, lateness, New Quizzes or grade deductions.
- `set_dates` updated the student's own override, a fresh preview returned `nothing`, and a stale baseline held a different request. The initial write report misrepresented a direct Canvas response and incorrectly attributed a cached-date mismatch. The local correction (`0fe5fa2`) passed tests and a live retest: the direct response reported the requested override date and warned of the temporary cache mismatch; a later read confirmed the cache caught up. Create, clear, remove and competing overrides remain unverified.
- `pull` assignment and assignment-dates and a scoped `gradebook_facts` dates-view read succeeded on that disposable assignment. The course-wide timing/filter/manifest check and other pull kinds remain pending.
- Cleanup: Canvas confirmed the named student's assignment was unsubmitted; the disposable assignment was deleted and a subsequent read returned 404. No test object from this check remains. No student comment was sent.
- Pending observations include actual submitted work, New Quiz item/fudge writes, explicit results posting, student views and notifications, remaining date operations, real-gradebook coverage, and the optional sandbox module copy. The [cold read in slice 09](../../retired/tool-surface-3.0/17-COLD-READ.md) also remains pending. None is claimed as live proof.

## Ground rules

- **Course: CS8.** It contains real students. Confirm the live audience. Every graded test object must be
  - disposable, titled `[CSE 3.0 DISPOSABLE] <UTC stamp>`
  - restricted to the **test student** before publication (`only_visible_to_overrides` with one override for that student only)
  - `omit_from_final_grade: true` and `post_to_sis: false`
- **The test student.** Use the built-in Test Student when it can exercise the behavior: anything that needs a submission it makes in Student View.
  - The Test Student often can't: it has no saved private settings, no alias, and no ordinary place in a section or group.
  - For those checks, **ask the developer which real student to use**, by alias, for that check. Never pick one yourself.
  - **With a real student:**
    - Use only disposable objects visible to that student alone. Never write to the student's real coursework.
    - Set the disposable assignment's grade posting to **manual** in Canvas before any grade or comment write, and verify visibility with the developer. Do not assume manual posting suppresses all notifications.
    - Keep the object unpublished unless the check needs it published. Before publishing, tell the developer the student will see it and may get a Canvas notification, and wait for the go-ahead.
    - Delete the object as soon as that check is recorded.
- **Never widen the audience.** No section, group or "everyone" override that covers a real student beyond the one test student. Before writing such an override, read the target's enrollments or memberships to confirm it.
- **Reads of real data:** the `gradebook_facts` check reads the real gradebook, with refs and aliases only. Ask the developer first. Never paste its rows into a committed file.
- **Workspace:** use a scratch workspace, not the developer's UserInstall or UserSync. The 3.0 WebUI deletes saved teammate keys when it starts (slice 01). Pointed at a real install, it would do that for real.
- **Cleanup:** delete every object afterward. Anything Canvas won't let you delete goes in [`docs/cs8-test-objects.md`](../../../docs/cs8-test-objects.md). Exact private IDs go in the private dev reference, as earlier probes did.
- **Network failures.** Retry a failed read once. For an uncertain write, stop dependent steps and inspect Canvas before considering any repeat. Never replay a batch automatically. Record unresolved outcomes and cleanup as pending.

## Checks

Use the built-in Test Student first. Keep the ordinary graded assignment from 1 for the `entered_grade` check and a separate unpublished quiz for 5–6. Finish pairing and any needed reads before deleting the original. Run the real-student publication check separately and clean it up immediately. If a prerequisite is unavailable, mark only that observation pending.

| # | Object | What to observe |
|---|---|---|
| 1 | Ordinary assignment, 10 points, Test Student submission | `set_submission`: <ul><li>grade as points, then as a percent</li><li>`days_late: 1.5`, then `none`</li><li>`missing: true` on an unsubmitted copy</li><li>excuse, then un-excuse (`unexcuses` flag in preview)</li><li>a comment, then the same comment again (`nothing`)</li><li>a wrong `expected.entered_score` with a genuinely different requested grade (held)</li><li>a full rerun (`nothing`)</li></ul> Read back with `gradebook_facts`. |
| 2 | Same assignment | Automatic lateness: the submission is late with a null status. Preview shows `automatic_late` with the actual seconds. |
| 3 | New Quiz with one essay item and one auto-scored item; Test Student attempt | `set_quiz_result`: <ul><li>item points plus comment</li><li>fudge `3`, then `0` (cleared)</li><li>a stale `expected_version` with a genuinely different requested change (held)</li><li>the quiz saved in SpeedGrader between pull and write (held)</li></ul> Refresh the pull before `post_results`. Verify `entered_grade` on a fresh ordinary results row from 1 and explicit `fudge_points` on a quiz `item_scores` row. |
| 4a | Ordinary assignment with base dates; Test Student | `set_dates`: <ul><li>create (all three dates sent)</li><li>update the due date only</li><li>`"none"` on lock</li><li>an own override changed in Canvas between preview and apply (held, nothing overwritten)</li><li>remove</li><li>rerun with the original `expected` (`nothing`)</li></ul> Compare `cached_due_date` with the predicted effective date. Keep at least one verified audience restriction throughout. If removing the last override would violate the audience rule, use an isolated sandbox or mark removal pending. |
| 4b | Two overrides that both cover the test student, one with a later due date | Confirm Canvas keeps the later date (slice 04's most-lenient rule) and the preview's `resulting` predicted it. Record what Canvas actually did, either way. Run it only where the second override covers nobody else, in this order: <ol><li>an isolated sandbox course the developer owns</li><li>a disposable group set with one group holding only the test student, on a disposable group assignment, with a group override</li><li>a section verified by an enrollment read to contain only the test student</li></ol> Otherwise record it as pending. |
| 5 | New Quiz, unpublished, visible only to the test student | Through `pull(kind=quiz)` + `push_document`: <ul><li>access code required and set; the code never appears in any output</li><li>item points on a non-editable entry</li></ul> Through `pull(kind=assignment)`: <ul><li>verify `omit_from_final_grade: true` without enabling grade impact</li><li>publish, which applies the test student's saved quiz settings first</li></ul> The Test Student has no saved settings, so this part uses the real student the developer names: save one setting for them in the scratch workspace's Students page, publish only after the go-ahead above, and delete the quiz once it's observed. |
| 6 | Retake of the unpublished quiz in 5 | `push_quiz` with `metadata.canvas.retake_for`, `published: false`, `only_visible_to_overrides: true`, `omit_from_final_grade: true` and `post_to_sis: false`. Verify the marker is present and `gradebook_facts` shows `retake_of`. |
| 7 | Every `pull` kind | One read each, on the disposable objects from checks 1–6 where possible: <ul><li>assignment, assignment_dates, quiz, page, discussion</li><li>rubric, group_set, group_memberships</li></ul> Keep auxiliary objects private and unpublished where supported. Use an isolated sandbox for anything that may expose students or notify them. Reading any real object needs the developer's OK first. Run `validate` on supported editable draft files only. Inspect read-only reports directly. |
| 8 | CS8 gradebook (read only, with the developer's OK) | `gradebook_facts`: <ul><li>current period in `view: timing`, checking coverage and any file manifest</li><li>with `only: [late]`, checking the filtered rows and actual output mode</li></ul> Record file or inline mode as observed. No real name or override title in the output. |
| 9 | `copy_module`, only if the developer owns a second sandbox course | Copy a disposable module twice. The second copy proceeds with the repeat note. Otherwise pending. |

Teammate key retirement is checked locally in slice 01's tests, and once by hand in the scratch workspace: save a credential under a fake teammate ID, list that ID in a scratch `context/team.md`, start the WebUI and observe the Home notice and the deleted credential. A scratch folder alone may still share the operating system credential store. Use an isolated account or credential store with fake entries only. Otherwise leave the manual check pending.

## Recording

- **For each check that passed,** update its capability entry in **both** `internal/localui/capabilities.go` and `docs/engine-capabilities.md`. Give the date, actual course type (“Canvas Live, CS8” or “Canvas Live, sandbox”), who the test student was ("Test Student" or "a developer-chosen student, disposable object") and what was observed, in the style of the existing entries. Update the review date in both.
- **Checks not run, or not observed,** stay "local tests; live check pending".
- **CHANGELOG:** one line under 3.0.0 summarizing the live evidence.
- **Hand-off:** report to the developer, who then cuts the release. List:
  - what passed
  - what is pending, and why
  - the cleanup status
- **After the release, with the developer:** retire the remaining active handoffs and update the `Active` entry in `handoffs/README.md`.
