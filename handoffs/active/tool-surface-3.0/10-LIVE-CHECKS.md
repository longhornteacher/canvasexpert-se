# 10: Canvas Live checks

**Depends on** 09. **Run by** the developer, or an agent with the developer present who approves each write batch in the conversation. Read [00-BRIEF](00-BRIEF.md) first. This is the only slice allowed to write to Canvas.

**Outcome.** Each new or changed Canvas write has one recorded live observation, or is explicitly listed as still pending. Local tests are never written up as live proof.

## Ground rules

- **Course: CS8.** It has 28 real students, so every object is:
  - disposable, titled `[CSE 3.0 DISPOSABLE] <UTC stamp>`
  - restricted to the **test student** before publication (`only_visible_to_overrides` with one override for that student only)
  - `omit_from_final_grade: true` and `post_to_sis: false`
- **The test student.** Use the built-in Test Student when it can exercise the behavior: anything that needs a submission it makes in Student View.
  - The Test Student often can't: it has no saved private settings, no alias, and no ordinary place in a section or group.
  - For those checks, **ask the developer which real student to use**, by alias, for that check. Never pick one yourself.
  - **With a real student:**
    - Use only disposable objects visible to that student alone. Never write to the student's real coursework.
    - Set the disposable assignment's grade posting to **manual** in Canvas before any grade or comment write, so nothing reaches the student unless the developer posts it.
    - Keep the object unpublished unless the check needs it published. Before publishing, tell the developer the student will see it and may get a Canvas notification, and wait for the go-ahead.
    - Delete the object as soon as that check is recorded.
- **Never widen the audience.** No section, group or "everyone" override that covers a real student beyond the one test student. Before writing such an override, read the target's enrollments or memberships to confirm it.
- **Reads of real data:** the `gradebook_facts` check reads the real gradebook, with refs and aliases only. Ask the developer first. Never paste its rows into a committed file.
- **Workspace:** use a scratch workspace, not the developer's UserInstall or UserSync. The 3.0 WebUI deletes saved teammate keys when it starts (slice 01). Pointed at a real install, it would do that for real.
- **Cleanup:** delete every object afterward. Anything Canvas won't let you delete goes in [`docs/cs8-test-objects.md`](../../../docs/cs8-test-objects.md). Exact private IDs go in the private dev reference, as earlier probes did.
- **Network:** a check that fails for network reasons is retried once. If it fails again, it is recorded as pending, not passed.

## Checks

| # | Object | What to observe |
|---|---|---|
| 1 | Ordinary assignment, 10 points, Test Student submission | `set_submission`: <ul><li>grade as points, then as a percent</li><li>`days_late: 1.5`, then `none`</li><li>`missing: true` on an unsubmitted copy</li><li>excuse, then un-excuse (`unexcuses` flag in preview)</li><li>a comment, then the same comment again (`nothing`)</li><li>a wrong `expected.entered_score` (held)</li><li>a full rerun (`nothing`)</li></ul> Read back with `gradebook_facts`. |
| 2 | Same assignment | Automatic lateness: the submission is late with a null status. Preview shows `automatic_late` with the actual seconds. |
| 3 | New Quiz with one essay item and one auto-scored item; Test Student attempt | `set_quiz_result`: <ul><li>item points plus comment</li><li>fudge `3`, then `0` (cleared)</li><li>a stale `expected_version` (held)</li><li>the quiz saved in SpeedGrader between pull and write (held)</li></ul> Then `post_results` with `entered_grade` on an ordinary row and `fudge_points` on an `item_scores` row. |
| 4a | Ordinary assignment with base dates; Test Student | `set_dates`: <ul><li>create (all three dates sent)</li><li>update the due date only</li><li>`"none"` on lock</li><li>an own override changed in Canvas between preview and apply (held, nothing overwritten)</li><li>remove</li><li>rerun with the original `expected` (`nothing`)</li></ul> Compare `cached_due_date` with the request. |
| 4b | Two overrides that both cover the test student, one with a later due date | Confirm Canvas keeps the later date (slice 04's most-lenient rule) and the preview's `resulting` predicted it. Record what Canvas actually did, either way. Run it only where the second override covers nobody else, in this order: <ol><li>a sandbox course the developer owns</li><li>a disposable group set with one group holding only the test student, on a disposable group assignment, with a group override</li><li>a section verified by an enrollment read to contain only the test student</li></ol> Otherwise record it as pending. |
| 5 | New Quiz, unpublished, visible only to the test student | Through `pull(kind=quiz)` + `push_document`: <ul><li>access code required and set; the code never appears in any output</li><li>item points on a non-editable entry</li></ul> Through `pull(kind=assignment)`: <ul><li>`omit_from_final_grade`</li><li>publish, which applies the test student's saved quiz settings first</li></ul> The Test Student has no saved settings, so this part uses the real student the developer names: save one setting for them in the scratch workspace's Students page, publish only after the go-ahead above, and delete the quiz once it's observed. |
| 6 | Retake of the quiz in 5 | `push_quiz` with `retake_for` and the four fields: the marker is present and `gradebook_facts` shows `retake_of`. |
| 7 | Every `pull` kind | One read each, on the disposable objects from checks 1–6 where possible: <ul><li>assignment, assignment_dates, quiz, page, discussion</li><li>rubric, group_set, group_memberships</li></ul> Create a disposable page, discussion, rubric and group set if needed. Reading any real object needs the developer's OK first. `validate` on each result. |
| 8 | CS8 gradebook (read only, with the developer's OK) | `gradebook_facts`: <ul><li>for the current period in `view: timing`: the file mode and coverage</li><li>with `only: [late]`: inline</li></ul> No name or override title in the output. |
| 9 | `copy_module`, only if the developer owns a second sandbox course | Copy a disposable module twice. The second copy proceeds with the repeat note. Otherwise pending. |

Teammate key retirement is checked locally in slice 01's tests, and once by hand in the scratch workspace: save a credential under a fake teammate ID, list that ID in a scratch `context/team.md`, start the WebUI and observe the Home notice and the deleted credential. Never use the developer's real Credential Manager entries for this.

## Recording

- **For each check that passed,** update its capability entry in **both** `internal/localui/capabilities.go` and `docs/engine-capabilities.md`. Give the date, "Canvas Live, CS8", who the test student was ("Test Student" or "a developer-chosen student, disposable object") and what was observed, in the style of the existing entries. Update the review date in both.
- **Checks not run, or not observed,** stay "local tests; live check pending".
- **CHANGELOG:** one line under 3.0.0 summarizing the live evidence.
- **Hand-off:** report to the developer, who then cuts the release. List:
  - what passed
  - what is pending, and why
  - the cleanup status
- **After the release, with the developer:** move this folder to `handoffs/retired/tool-surface-3.0/`, with a dated banner, and update the `Active` entry in `handoffs/README.md`.
