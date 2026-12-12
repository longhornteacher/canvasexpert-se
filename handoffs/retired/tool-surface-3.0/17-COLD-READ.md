> **Retired 2026-12-12.** Tool surface 3.0 ships as **2.20.0** (the developer's decision: a minor version despite the removed tools). Implementation, live checks and the cold read are done; the remaining live checks wait until school is back in session and are not limitations. Open items are recorded in [17-COLD-READ](17-COLD-READ.md). Retained as evidence, not a backlog.

# Tool surface 3.0: cold read

**Next session entry point.** Implementation slices 01–16 are retired. Live-check work is closed; [its record](../../retired/tool-surface-3.0/10-LIVE-CHECKS.md) preserves what was observed and what remains unverified. Do not treat unrun checks as passed or repeat them without developer direction.

Work in the existing Dev checkout on `tool-surface-3.0`. Read [00-BRIEF](00-BRIEF.md), fetch and compare `dev...origin/dev`, and preserve the uncommitted handoff retirement changes. Do not push, merge, release, or change UserInstall or UserSync.

## Cold read

In a fresh session run by the developer or an explicitly authorized reviewer, supply only:

- the 52 tool descriptions (`tools/list` output);
- `workspace-template/AGENTS.md`;
- the rewritten seed playbooks.

Give the reviewer this prompt:

> Plan these five jobs without executing them. Correct course-wide school-time lateness, extend personal dates, carry grades, create and assign a tutorial retake and apply credit, then score a written New Quiz and re-score one student. Give the tool calls, required inputs and teacher check-ins. Identify any ambiguity.

Compare the response against [slice 08](../../retired/tool-surface-3.0/08-RETIRE-POLICY-WORKFLOWS.md) and [slice 07](../../retired/tool-surface-3.0/07-SCORING.md). Fix misleading instructions and report unresolved gaps. Record the result; if the cold read cannot be performed, leave it pending. The developer retains merge and release decisions.

## Result — 2026-12-12

Run in Dev by a fresh subagent given only the live `tools/list` output (52 tools, from a scratch workspace), `workspace-template/AGENTS.md` and the seed playbooks, with the prompt above. It planned all five jobs with tools and parameters that exist; no doc names a removed tool. Its plans match slices 07 and 08: school-time lateness via `gradebook_facts` → `school_calendar` → `set_submission` `seconds_late` with `expected`; personal dates via `school_dates`/`shift_days` → `set_dates` with the preview `current` as `expected`; carry grades with `set_submission` `expected.entered_score`; retake creation with the five `metadata.canvas` settings, assignment by `set_dates`, publish last, credit by `set_submission` or `set_quiz_result` `fudge_points`; written New Quiz scoring with `item_scores` and explicit `fudge_points`, and a direct `set_quiz_result` for a teacher-named re-score.

**Fixed (seed text only, not yet committed):**
- `score.md`: a non-session pull was allowed only for reassessment, contradicting `quizzes.md` (retake credit needs the result version) and `gradebook.md` (disputed attempts). Now allowed for both.
- `AGENTS.md`: the general go-ahead rule for new quizzes conflicted with private retake creation. Added the Major-retake exception from `TEACHER.md`.
- `authoring.md`: “check for an existing pair” now names `gradebook_facts` `retake_of`.
- `gradebook.md`: `created_at` source named; the shared-override sentence now says `set_dates` holds it; dropped “posting grades” from carry grades, which contradicted `score.md`'s no-hiding rule.

**Unresolved, for the developer:**
- `review.md` “Light review (Daily)” (no helpers, from 8652a3b) contradicts its own table, line “Two helpers”, and both AGENTS.md files (fact-checker plus combined reviewer for scoring and Daily work). Pre-dates 3.0; which one governs is a policy call.
- Personal extensions: no rule says whether `lock_at` moves with the due date or by how much (`late_cutoff_school_days`?). Left to the teacher's saved rule; the agent asks once.
- Carry grades into a New Quiz target is not described (`set_quiz_result` would be needed). Uncommon; not added.
- Re-scoring a student after `post_results` already wrote item points: whether a second `Score:` comment appears is undocumented. Not investigated.
- `pull_work` has no student filter, so a single-student re-score pulls the class. Accepted cost.

## Decisions — 2026-12-12

The developer answered the open questions:

- **Version:** release as `2.20.0`, not `3.0.0`. `VERSION`, the CHANGELOG heading, `docs/releasing.md` and the “removed in 3.0” wording in Engine messages, capabilities and docs now say 2.20. Branch and handoff folder names keep “3.0”.
- **Review size:** the two-helper rule governs. `review.md` no longer has a light Daily review: authoring a Major and its retake gets four helpers; scoring and all other authored work, Daily included, get two.
- **Personal extensions:** the teacher states each extension (dates or school days, and any `lock_at` change); the Engine executes. `gradebook.md` no longer has the agent compute extensions from saved percentages.
- **Small gaps (agent's call):** a re-score's new comment sits beside the earlier one, so `score.md` now tells the agent to say so. Carrying grades into a New Quiz column and the class-wide pull for a single re-score are accepted as they are.
- **In-progress work on real installs:** none.
- **Open items** stay in this retired record and are not capability limitations. Remaining live checks are skipped until school is back in session.

## Gaps closed — 2026-12-12

The developer asked to close the small gaps:

- **Carry grades into a New Quiz column:** fudge points through `set_quiz_result`, with a row `comment` explaining each fudge change; the comment chain is the record agents read before the next adjustment (`gradebook.md` step 4, `score.md`, `quizzes.md`). A student with no attempt goes to SpeedGrader.
- **Single-student re-score:** `pull_work` `students` (CLI `--student`) narrows an explicit assignment pull.
- **Duplicate scoring comment:** after a reassessment's new comment lands, `post_results` deletes the Engine's own earlier scoring comment on that attempt (exact text recorded as posted); teacher-written or edited comments stay.
- Row `student` descriptions on `set_submission` and `set_quiz_result` now list Canvas user IDs, which the resolver already accepted.

Local tests only; live checks wait until school is back in session.
