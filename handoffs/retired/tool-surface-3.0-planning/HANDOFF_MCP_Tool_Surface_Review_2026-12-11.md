> **Retired 2026-12-11.** Planning history for Engine tool surface 3.0 (Passes 1-6), kept as evidence. The execution handoffs in [handoffs/active/tool-surface-3.0/](../../active/tool-surface-3.0/00-BRIEF.md) supersede it; where they differ, they win. Code links point at `dev` as of `f99df5b` and break as 3.0 removes code.

# MCP tool surface review

Review started 2026-12-11 in Dev. This handoff records findings and candidates for discussion.

## Baseline

The working-tree adapter exposes **76 unique tools**, including the uncommitted `set_late`. Committed `dev` (`f99df5b`, in sync with `origin/dev`) has **75** by source count. Built the working-tree Engine and queried stdio `tools/list` from an isolated copy of the seed workspace. All returned names matched the source inventory. Each MCP registration appears once below. CLI-only commands, browser actions, and sub-operations within a tool are outside the count. [Core registrations](../../../internal/mcpserver/server.go#L373) · [Operations](../../../internal/mcpserver/operations.go#L158) · [Workspace](../../../internal/mcpserver/workspace_files.go#L40) · [Sessions](../../../internal/mcpserver/sessions.go#L45) · [Audio](../../../internal/mcpserver/audio.go#L30)

| Area | Count | Names |
| --- | ---: | --- |
| Workspace, reference and private UI | 11 | `list_workspace_files`, `read_workspace_file`, `write_workspace_file`, `write_draft`, `write_asset`, `read_workspace_asset`, `engine_reference`, `engine_info`, `start_local_ui`, `local_ui_status`, `read_audio` |
| Canvas discovery and routing | 5 | `list_courses`, `list_modules`, `canvas_get`, `list_external_resources`, `copy_module` |
| Authoring and file delivery | 19 | `pull_assignment`, `pull_quiz`, `pull_page`, `pull_discussion`, `pull_assignment_dates`, `list_page_revisions`, `list_rubrics`, `pull_rubric`, `copy_assignment`, `replace_text`, `push_document`, `push_quiz`, `validate_document`, `validate_quiz`, `upload_file`, `set_file_access`, `save_draft_pdf`, `list_quiz_points`, `set_quiz_points` |
| Groups and differentiation | 11 | `list_group_sets`, `list_groups`, `pull_group_set`, `pull_group_memberships`, `list_tags`, `set_tags`, `assign_to`, `assign_modules_by_tag`, `audience_report`, `prepare_audience`, `set_quiz_accommodations` |
| Scoring, gradebook and timing | 14 | `pull_work`, `init_results`, `post_results`, `prepare_late_timing`, `late_sweep`, `personal_dates`, `retake`, `carry_grades`, `clear_work`, `set_fudge_points`, `set_grade`, `set_late`, `set_item_score`, `check_reading` |
| Turn-in facts and STAD | 6 | `work_habits`, `stad_teams`, `stad_standings`, `stad_publish`, `stad_push_teams`, `stad_print_teams` |
| Family contact and Inbox | 10 | `pull_parent_report`, `prepare_family_contact`, `start_parent_review`, `print_student_reports`, `review_status`, `inbox_list`, `inbox_read`, `inbox_reply`, `inbox_send`, `inbox_set_state` |

## Strongest candidates

1. **Lateness.** Keep one dedicated explicit write. `set_late` already converts decimal days into Canvas late status and a seconds override. `prepare_late_timing` applies school-time rules to the agent's first-genuine choice. `late_sweep` selects the earliest recorded attempt, applies saved absences and extra time, and stages corrections. Move policy application to the playbooks. Before retiring those two tools, establish that the agent can read effective deadlines, attempts, current timing, and relevant calendar and attendance facts without pulling unrelated work. Let `post_results` use the same underlying explicit write for reviewed scoring, retaining its stale-attempt and due-date checks. Canvas calculates deductions. [Scoring playbook](../../../workspace-template/playbooks/score.md) · [Gradebook playbook](../../../workspace-template/playbooks/gradebook.md#L23) · [Sweep](../../../internal/workflow/late_sweep.go#L119) · [Direct write](../../../internal/workflow/set_late.go#L143)
2. **Module-to-tag assignment.** `assign_modules_by_tag` generates an `assign-to` draft from a map or naming pattern and runs the same workflow. The agent can use `list_modules` and `list_tags` to build the draft and keep the existing preview and write checks through `assign_to`. No exact-name use turned up in the shipped template. The shortcut still saves calls when used. [Tag handlers](../../../internal/mcpserver/operations.go#L282)
3. **Offline validation.** One entry point could route Engine documents and QuizForge drafts to their existing parsers. Preserve bare and enveloped QuizForge JSON, plus the per-student feedback preview on `validate_document.show`. The authoring handoff already covers useful shared QuizForge validation. [Quiz validator](../../../internal/mcpserver/operations.go#L394) · [Document validator](../../../internal/mcpserver/server.go#L724) · [Authoring handoff](../../active/HANDOFF_Assignment_Quiz_Authoring_2026-11-14.md)
4. **Text writes.** `write_draft` delegates to the same write machinery as `write_workspace_file`. A common interface could dispatch by path while preserving expected hashes, git-owned file protections, and routing of course drafts to UserInstall and teacher context to the active authority. Both names are in active playbooks. Binary asset access and range reads serve different inputs. [Workspace handlers](../../../internal/mcpserver/workspace_files.go#L40) · [Draft delegation](../../../internal/mcpserver/workspace_files.go#L362) · [Teacher context](../../../workspace-template/playbooks/teacher-context.md)

## Policy embedded in shared or specialized workflows

| Workflow | Current Engine decision | Boundary to preserve if simplified |
| --- | --- | --- |
| `personal_dates` and assignment publishing | Determine who gets later due and lock dates or a correction window. Publishing can calculate, describe and apply a late-work cutoff. | Accept explicit dates and targets. Compare with `pull_assignment_dates` and `push_document`. Preserve override identity and protection for students on a shared override. [Personal dates](../../../internal/workflow/personal_dates.go) · [Timetable](../../../internal/workflow/timetable.go) |
| `retake` | Applies configured eligibility thresholds and deadlines, then computes capped or floored replacement credit. | Separate eligibility, dates and awards from protected quiz identity, explicit release, freshness checks and partial-write recovery. [Assign](../../../internal/workflow/retake_assign.go#L75) · [Apply](../../../internal/workflow/retake_apply.go#L103) |
| `post_results` | Applies saved honest-effort and minimum-grade rules, including New Quiz adjustments. | Distinguish policy inputs from exact arithmetic, honest assessment feedback, missing-work rechecks, and preservation of teacher-authored adjustments. This could change behavior without changing the tool count. [Scoring rules](../../../docs/SCORING-RULES.md#L7) |
| `set_quiz_accommodations` and QuizForge publication | Accept either named settings or settings derived privately from saved accommodations. Publishing also plans and applies saved settings. | Preserve private access, exact audience, native field merge, confirmation and publish ordering. Both manual and saved modes already share one MCP name. [Tool and modes](../../../internal/mcpserver/operations.go#L241) · [Saved settings](../../../internal/workflow/quiz_saved_accommodations.go#L183) |
| STAD | `stad_standings` applies configured caps, improvement and recognition rules. `stad_publish` and `stad_push_teams` overlap with Page and group writes. | Playbooks own scoring choices. Preserve exact arithmetic, team-safe output, Page freshness and additive group reconciliation. [Tools](../../../internal/mcpserver/server.go#L530) · [STAD scope](../../../docs/stad/README.md) |
| `carry_grades` | Selects an eligible source, scales the grade and applies a never-lower rule. | A direct `set_grade` call would lose the reviewed source/target recheck and exact scaling. The gradebook playbook calls this flow. [Transfer workflow](../../../internal/workflow/carry_grades.go) · [Gradebook](../../../workspace-template/playbooks/gradebook.md#L45) |

## Similar tools with distinct contracts

- **Authoring.** `push_quiz` owns QuizForge creation and recovery, including prepublication accommodations. `push_document` already covers many edit and authoring types. `replace_text` keeps a short path for exact text edits. The quiz-point tools could fold into quiz pull/edit after that path supports explicit point edits and preserves item identity, totals and readback. [Authoring](../../../workspace-template/playbooks/authoring.md) · [Quizzes](../../../workspace-template/playbooks/quizzes.md#L57) · [Text edits](../../../workspace-template/playbooks/edit.md#L35)
- **Scoring and direct changes.** `init_results` supplies exact attempts, allowed operations and evidence. `set_item_score` is a fresh, explicit New Quiz item correction after the regular scoring path holds. The scoring rules name it, while the shipped scoring playbook still directs held rows to SpeedGrader. Resolve that guidance before inferring redundancy from no playbook callers. `clear_work` has deliberately destructive semantics. [Direct item tool](../../../internal/mcpserver/server.go#L495) · [Scoring rules](../../../docs/SCORING-RULES.md#L13) · [Scoring playbook](../../../workspace-template/playbooks/score.md#L95)
- **Groups and audiences.** List tools discover sets and groups. Pull tools create editable baselines within the selected scope. `prepare_audience` captures dated membership for a particular draft, and `audience_report` reports effective visibility across module paths. Collaborative groups and differentiation tags serve different purposes. [Group scope](../../../docs/group-work/README.md) · [MCP reference](../../../docs/mcp-adapter.md)
- **Family and Inbox.** A teacher-only page handles family sends. Inbox new sends and thread-bound replies have different recipient scope and freshness rules. Grade-report print, team sheets and draft PDFs have different audiences and privacy requirements. The existing family handoff covers content and scope policy. [Family handoff](../../active/HANDOFF_Parent_Family_Contact_Engine_Boundaries_2026-11-14.md) · [Family contract](../../../docs/family-contact-flow.md)
- **Discovery, private UI and reading.** `list_courses` already serves both configured and live discovery. Scoped reads preserve pagination, references and edit baselines beyond the `canvas_get` escape hatch. The UI start/status pair returns the teacher's private page status without the page contents. `read_audio` returns audio evidence while `check_reading` aligns a saved transcript. [MCP reference](../../../docs/mcp-adapter.md) · [Reading playbook](../../../workspace-template/playbooks/reading-check.md)

## Evidence for the next pass

The MCP adapter reference table omits six registered names: `check_reading`, `clear_work`, `set_fudge_points`, `set_grade`, `set_item_score` and working-tree `set_late`. Some appear in task-specific guidance. Use `tools/list` for counts and check both places when tracing discoverability. [MCP reference](../../../docs/mcp-adapter.md) · [Scoring playbook](../../../workspace-template/playbooks/score.md)

The count is verified for this snapshot. Candidate findings come from the registrations, shipped playbooks and selected handlers. Teacher usage, client discovery cost and replacement call counts are open. For a selected change, compare the ordinary workflow with its proposed replacement, including targeting, facts the agent needs and how many extra calls it takes. Start with a scoring timing correction, a course late-work sweep, a module/tag assignment and mixed-format draft validation.

## Second pass: execution-only recommendations

Added 2026-12-11 after a second survey (registrations, shipped playbooks, selected handlers; no tests or live `tools/list` run). Principle from the developer: the teacher/agent conversation decides policy, rights and rules; the Engine executes against Canvas for efficiency or privacy and decides nothing about what is right. A tool earns its place when it reaches Canvas, keeps identity private, does exact arithmetic, protects student or unsent work, or checks freshness. Choosing who, when or how much belongs in playbooks. This refines Strongest candidates 1 and the `carry_grades` row above. Taken together: **76 → about 52 tools**.

The longest descriptions are the policy tools (`retake` 1,565 characters, `carry_grades` 1,232, `personal_dates` 955). Descriptions total about 32k characters, plus about 15k in parameter descriptions (roughly 12k tokens wherever a client loads tools eagerly).

### Policy out of the Engine

1. **Calendar read replaces Engine-side school-time policy.** `late_sweep`, `prepare_late_timing`, `personal_dates`, retake deadlines and the assignment grading timetable each count school days inside the Engine and apply their own rules (a deadline on an absence moves to the next day back, the extra-time percent rounds up, the correction window). The counting functions already exist ([AddSchoolDays](../../../internal/workspace/school_calendar.go#L263), [SchoolDaysBetween](../../../internal/workspace/absences.go#L173)). Add one read, e.g. `school_calendar`: school time between two instants, or N school days added to a date; for named student refs, also their saved absences and extra-time setting in the window. Absences live in private `.cse/absences.csv` and today reach the agent only through the policy tools. Then retire `late_sweep`, `prepare_late_timing` and `personal_dates`. The agent decides per `gradebook.md` and writes explicitly: lateness through `set_late`, personal dates through `pull_assignment_dates` + `push_document` (create rows with `student_refs` are [already supported](../../../internal/workflow/assignment_dates.go#L215)). The Engine composing student-facing late-policy text in new assignments ([timetable](../../../internal/workflow/timetable.go)) is the clearest breach; the agent writes that sentence.
2. **One direct gradebook write.** `set_grade`, `set_late`, `set_fudge_points` and `set_item_score` share one shape: named students, exact values, preview then write. Merge into one tool with per-student `grade`, `days_late`, `fudge` and `items[]`, an optional comment, and an optional expected current value (compare-and-set). Then retire `carry_grades`: `canvas_get` already [attaches `student_ref`](../../../cmd/cse/api.go#L105) to user objects, so the agent reads source scores, applies "never lower" and source selection from the playbook, and writes with the expected value, which replaces the reviewed source/target recheck. `retake apply` reduces the same way.
   - **Settle before `set_late` is committed:** `set_late` ignores scoring locks and the team-taught rule ([set_late.go](../../../internal/workflow/set_late.go#L49)); `set_grade` holds on both ([set_grade.go](../../../internal/workflow/set_grade.go#L181)), as do `set_fudge_points`, `set_item_score` and `clear_work`. [SCORING-RULES](../../../docs/SCORING-RULES.md) says locks govern CanvasExpert decisions only, so a teacher-directed write should report a lock in preview, not hold. Decide separately whether the team-taught refusal is routing (wrong key) or policy.
3. **`retake` keeps mechanics only.** `assign` takes explicit students, a deadline and comment text, and keeps protected-quiz identity checks, override/accommodation/publish ordering and partial-write resume. Eligibility (`cap_percent`), the window (`school_days`) and the credit formula move to the playbook; the `retakes` block in `grading.md` becomes playbook-read, not Engine-read. [Assign](../../../internal/workflow/retake_assign.go) · [Apply](../../../internal/workflow/retake_apply.go)
4. **`post_results` enters an explicit grade.** The Engine currently reads `effort_floor` and `minimum_grade` from `courses.md` and enters them itself ([post.go](../../../internal/workflow/post.go), [not_turned_in.go](../../../internal/workflow/not_turned_in.go)). Instead the results row states the grade to enter; the Engine still posts the honest rubric/assessment, validates its arithmetic and keeps the not-turned-in freshness recheck. "Retake credit not lowered" is the same kind of rule. Behavior change only, no count change; `minimum_grade` landed 2026-12-09.
5. **STAD** (local tests only, no Canvas Live check, so cheapest to reshape now). Keep `work_habits` (facts) and `stad_print_teams` (real names, privacy). Retire `stad_teams`, `stad_standings`, `stad_publish` and `stad_push_teams`: the agent tallies from `rules.md` and `work_habits`, publishes through the Page push and places teams through the group-set/membership push. Costs: the arithmetic for about 28 students moves to the agent, and the "no student named on the Page" check becomes a playbook rule.

### Merges with no behavior change

- The 8 pulls (`pull_assignment`, `pull_page`, `pull_quiz`, `pull_discussion`, `pull_rubric`, `pull_group_set`, `pull_group_memberships`, `pull_assignment_dates`) become one `pull {kind}`, mirroring `push_document`. `pull_work` stays separate.
- `validate_document` + `validate_quiz` become one, and `write_draft` + `write_workspace_file` become one (Strongest candidates 3 and 4).
- Retire `assign_modules_by_tag` (Strongest candidate 2).
- Fold `list_quiz_points` + `set_quiz_points` into the `pull_quiz`/new-quiz-edit path once it supports explicit point edits.
- `start_local_ui` + `start_parent_review` become one open tool, and `local_ui_status` + `review_status` one status tool.
- These three have no reference in the seed workspace: `assign_modules_by_tag`, `list_quiz_points`, `set_quiz_points`.
- Leave the `list_*` tools: their compact output beats raw `canvas_get` JSON.

### Description diet

Descriptions say what the tool does, its inputs, and what the Engine holds mechanically. Conduct moves to playbooks: 17 descriptions repeat the go-ahead rule already in the server instructions and `AGENTS.md`, and others carry "show the teacher first", "never infer a level" or "only for an adjustment the teacher asked for".

### Keep as is

`set_quiz_accommodations` `from_saved` (saved settings computed privately), the family-contact flow (addresses stay out of model context), `inbox_*`, `read_audio`, `check_reading`, `copy_module`, `copy_assignment`, `clear_work`, `canvas_get`, `engine_info`, `work_habits`.

### Suggested order

1. Direct-write merge and the lock stance, while `set_late` is uncommitted.
2. Calendar read, then retire the timing tools and the timetable text.
3. STAD.
4. Merges with no behavior change.
5. Description diet.
6. `post_results` explicit grade.

Each step updates `internal/localui/capabilities.go` and [engine-capabilities.md](../../../docs/engine-capabilities.md).

### Open checks

- Does `work_habits` carry enough timestamps (first attempt, effective due, current late seconds) to replace the sweep's bulk read, or does it need a small extension?
- Can the dates push move a student off a shared student override cleanly?
- Is agent-side STAD arithmetic reliable enough, or should `stad_standings` survive as arithmetic only?

## Third pass after developer discussion, 2026-12-11

Design for an agent that understands the teacher's context well and can plan across an entire class. Reusable guidance can stay in ordinary language in UserSync when configured, or in UserInstall otherwise. “Usually carry the higher score, but ask me about students who redid only part of the work” is already a usable rule. The conversation resolves today's exception. The Engine earns its place by resolving Canvas identities, keeping private data local, reading efficiently, doing exact arithmetic where useful, and executing the resulting instructions. A good test for a proposed tool is what the teacher would still gain from it as the agent gets better. The target tool count can follow from those answers.

### Grade transfers and direct writes

Favor retiring `carry_grades` once a compact read and a batch grade write can handle an ordinary class transfer efficiently. The agent can select the source, scale the score, apply the teacher's exceptions, and supply a comment such as “I carried your 18/20 from the original assignment, which gives you 9/10 here.” Let the writer accept the grade and optional comment together. The teacher decides when an explanation helps.

One correction to the second pass: checking the destination value cannot detect a change to the source. Retiring the saved transfer preview would deliberately give up that check. For an ordinary, reversible grade transfer, the possibility of a later source edit is too little reason to keep a dedicated workflow. Checking the destination student, assignment, and any requested attempt still matters because those identify what the teacher actually asked to change. Retake assignment has a separate reason to retain specialized execution: releasing the right protected quiz to the named students involves override, accommodation, and publication ordering. If direct gradebook edits share a tool name, select one operation per call so its target and effect stay clear. [Current transfer check](../../../internal/workflow/carry_grades.go#L347) · [Retake release](../../../internal/workflow/retake_assign.go)

### Implications for the other proposals

- **Assignment publishing.** Put the actual closing date and correction wording in the authored draft. Today the timetable code can supply both during publication. Moving those choices into the conversation gives the teacher control even if the tool count stays the same. [Timetable](../../../internal/workflow/timetable.go#L248)
- **Lateness and dates.** Keep the sweep's economical bulk read. It already gathers attempt history and observed timing without student work. A `work_habits` item contains only assignment ID, title, and due date. Return the timing facts the agent needs to choose the genuine attempt and apply the calendar rule, then accept explicit corrections in a batch. The dates writer sets student membership on creation only. The existing personal-dates flow directs a shared-override change to Canvas, which is an adequate fallback for that case. [Timing facts](../../../internal/workflow/late_sweep.go#L249) · [Work-habits fields](../../../internal/workflow/work_habits.go#L68) · [Override write](../../../internal/workflow/assignment_dates.go#L237) · [Shared override](../../../internal/workflow/personal_dates.go#L366)
- **Locks and team teaching.** Whether a later explicit edit supersedes the teacher's own scoring lock is a teacher-policy choice. A teammate has independently chosen when scoring may occur and who releases it. The documented team flow includes late-timing writes even when the operator's key works. Honor that existing instruction when settling the working-tree `set_late` behavior. [Direct lateness write](../../../internal/workflow/set_late.go#L46) · [Team decisions](../../../docs/team/README.md#L28)
- **STAD and scoring.** Keep class-wide arithmetic when it saves calls and work. A teacher who selected the baseline, bands, and caps has made the scoring decision. Make substantive defaults such as first-item credit visible in the saved rules. Keep the team-only publication data. Similarly, the agent can specify an earned assessment and intended entered grade while the New Quiz writer calculates the adjustment against the live result and preserves the teacher's existing adjustment. [STAD rules and output](../../../docs/stad/README.md#L166) · [Scoring behavior](../../../docs/SCORING-RULES.md#L7)
- **Reading checks.** Keep transcript alignment. The helper currently turns coverage below 25% into `wrong_passage`. Reporting matched words, coverage, and skipped spans gives the agent evidence to interpret with the teacher. This is another opportunity to remove an Engine judgment while keeping a useful tool. [Reading check](../../../internal/workflow/reading_check.go#L516)

### Suggested first changes

Start with shorter descriptions, a common validator, a common text writer, and retirement of the module-to-tag shortcut. Then trace “publish this assignment” and “correct lateness across this course” end to end. Compare the facts the agent sees, the number of calls for a class, and whether the final write matches the teacher's request. Use the same comparison before combining eight pull tools or several gradebook writes under one name. These recommendations come from source inspection and discussion. The runtime count and Canvas Live evidence remain as recorded in the earlier sections.
