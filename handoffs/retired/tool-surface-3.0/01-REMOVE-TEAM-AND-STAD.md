> **Retired 2026-12-12.** Implementation complete; retained as historical evidence. Live-check evidence and unverified observations are recorded in [slice 10](10-LIVE-CHECKS.md); the [cold read](../../retired/tool-surface-3.0/17-COLD-READ.md) remains the next step.

# 01: Remove team teaching and STAD

**Depends on** the branch setup in [00-BRIEF](../../retired/tool-surface-3.0/00-BRIEF.md). **Kind of work:** wide and mostly deletion; careful at the upgrade points marked **Keep**. Make two commits: **STAD first** (Part B), then team teaching (Part A). STAD code calls team code (`ForCourse` in `stad.go:142`, `stad_page.go:85`, `stad_standings.go:121`), so the other order doesn't compile.

**Outcome.**
- Every course uses the teacher's own Canvas key, with no routing, consent tags, hidden-for-teammate grades or teammate Reply-To.
- STAD is gone.
- Files teachers already have keep working (B7).
- `copy_module` stays, as an own-courses tool.

Line numbers below are from the branch point. Find the code by the quoted symbol if they have moved.

## Part A: team teaching

### Keep: the `owner` field and automatic discovery

`context/courses.md` is decoded strictly (`workspace/document.go:191`, `KnownFields(true)`). Deleting `Course.Owner` would make every command fail on a PC whose file has `owner:`.

- **Keep** `Owner string \`yaml:"owner,omitempty" json:"owner,omitempty"\`` in `domain.Course` (`internal/domain/types.go:19-20`). Change its comment to: legacy, preserved on save, not used for routing.
- **Keep** the one condition in automatic discovery, `pull_work.go:233-239`: `if c.Current && c.Owner == ""`.
  - A former teammate course stays out of course-less session and list pulls, as today. It is scored only when named.
  - Without this, every former teammate course joins automatic sessions. Where the teacher isn't enrolled, `StudentEnrollments` fails and aborts the whole session.
- Everything else treats an owned course like any other course, using the teacher's key. That includes explicit pulls, which no longer filter by the `(CE)` tag.
- **Courses page:** remove the read-only "Teacher" column (`courses.go:21, 74, 85, 88-91`; `templates/courses.html:17-18`). On a row with a legacy owner, show one muted note instead: "Former teammate course: scored only when named". `saveCourses` already keeps `Owner` through the struct round trip; keep it that way.
- `list_courses` keeps returning `owner` where it is set (the struct's json tag). Remove the `team` array.

### Keep: delete saved teammate keys, once, where the teacher sees it

Teammate keys are in Windows Credential Manager under `CanvasExpert-SE/Canvas/v1/teammate/<canvas_user_id>`. Nothing can list them, so they are found through `context/team.md`. Add `workspace.RetireTeammateKeys(root string) (deleted []string, err error)`:
1. Find `context/team.md` with `workspace.ResolveTeacherPath` (`rules_location.go:136`), so a UserSync copy is found. Split the header with the same `documentHeader` that `ParseDocument` uses (`document.go:180`), then decode it **leniently** (a `yaml` decoder without `KnownFields`) into a local struct with only `teammates[].canvas_user_id` and `name`. Do not use `ReadTeacherDocument`. It always decodes strictly (`document.go:191`) and would fail on the file's other fields (`schema`, `label`, `email`, `key_expires`), so no key would ever be deleted. A missing file returns nothing.
2. For each teammate, call `platform.DeleteTeammateCredential(id)`. It already treats "not found" as success.
3. Return the names whose credential existed and was deleted. To tell "deleted" from "was never there", load first with the existing load call, then delete.

Call it **only from the WebUI hub start** (`internal/localui/hub.go`).
- When names come back, Home shows one notice for that hub session: "Team teaching was removed in 3.0. The saved Canvas keys for Ms. Turner and Mr. Diaz were deleted from this PC. Your own key is unchanged."
- The next start finds nothing, so there is no notice. That is the "told once".
- Each PC cleans its own store when its WebUI starts.

**Leave** `context/team.md`, `context/team/*.md` and `.cse/team-log.jsonl` on disk. Leave `courses/_team-copies/`; `copy_module` keeps its records there.

From `internal/platform`, keep only `TeammateTarget`, `DeleteTeammateCredential` and the load call the retire step uses. Delete `SaveTeammateCredential` and the "no teammate credential" error. Mark the retire function and its platform calls for removal in a later major release.

### Delete whole files

- `internal/workflow/team_route.go`, `team_consent.go`, `family_reply.go`
- `internal/workspace/team.go`, `teamlog.go`
- `internal/localui/team.go`
- templates `team.html`, `team_add.html`, `team_courses.html`
- `workspace-template/playbooks/team.md`
- their tests: `team_route_test.go`, `team_consent_test.go`, `workspace/team_test.go`, `localui/team_test.go`, `domain/consent_test.go`
- `domain.HasConsentTag` (`types.go:835-837`)

Move `docs/team/README.md` to `handoffs/retired/team-1.2b1/PRODUCT-README.md`, with the dated retirement banner other retired files carry. The evidence stays reachable.

### Replace call sites

**`ForCourse` callers.** Use the receiver and its `Client`. The full list:
- `cmd/cse/remote.go:619`
- `internal/localui/hub_shared.go:100`
- `internal/workflow/`:
  - `assign_to.go:912`
  - `assignment_copy.go:76,80`
  - `assignment_dates.go:29,146`
  - `audience.go:155`
  - `author.go:114`
  - `carry_grades.go:78`
  - `clear_work.go:50`
  - `course_upload.go:134,202`
  - `discussion.go:60`
  - `discussion_pull.go:425`
  - `external_resources.go:64`
  - `family_contact.go:241`
  - `fudge_points.go:115`
  - `group_memberships.go:44,231`
  - `group_post.go:244`
  - `groups.go:52,87,175,232`
  - `late_sweep.go:128`
  - `module_author.go:86`
  - `page.go:89`
  - `parent_report.go:172`
  - `personal_dates.go:114`
  - `post.go:88`
  - `pull_work.go:131,271`
  - `quiz_accommodations.go:106`
  - `quiz_author.go:305`
  - `quiz_edit.go:127,232`
  - `quiz_points.go:59`
  - `retake_apply.go:111`
  - `retake_assign.go:83`
  - `rubric_read.go:45`
  - `set_grade.go:59`
  - `set_late.go:61`
  - `tag_manage.go:673`
  - `tags.go:37`
  - `team_copy.go:220,300`
  - `work_habits.go:106`
  - `workspace_reads.go:145`

**`Owned` refusals** ("team-taught (owner set)"). Delete each block, and its `outer := s` where that only served the check:
- `carry_grades.go:81-85`
- `clear_work.go:53-57`
- `fudge_points.go:119-123`
- `retake_apply.go:114-118`
- `retake_assign.go:86-90`
- `set_grade.go:62-66`

**`(CE)` consent filtering.** Remove it from:
- `pull_work.go:152-156, 167-171, 276-279, 321-323, 330-341, 546-553`
- `group_pull.go:115-119`
- `late_sweep.go:167-170, 209-212, 336-338`
- `personal_dates.go:132-135, 206-209, 222-224`
- `assignment_copy.go:126-130`
- `localui/scoring_locks.go:176-178`

**Hidden grades.** Remove:
- `post.go:84-93, 101-102, 173-191, 378-383`
- `group_post.go:240-258, 300-315, 708-709`
- `groupVisibleHold` (`group_post.go:751-760` and its callers)
- `late_timing.go:91-95`
- `PostReport` / `GroupPostReport` `Owner`, `Course`, `Assignment`, `Hidden`, `HeldVisible`, and the `OwnerSummary` printing in `remote.go:1497-1499, 1527-1529`
- `ownerReviewNotice` (`review.go:136-162`, callers `review.go:323`, `group_post.go:1309-1311`)
- `canvas.Client.SetAssignmentPostManually`. Its only caller was `hideGrades`. The later grade-visibility step adds what it needs.

**Request counting.** `requestCount()` becomes `s.Client.Requests()` at:
- `author.go:84,86`
- `group_post.go:208,210`
- `post.go:50,52`
- `pull_work.go:134,158,163,176,180,206`

`RoutedRequests` (`remote.go:170`) goes.

**`Service` fields** (`workspace_reads.go:22-38`): remove `Team`, `Keys`, `InstallRoot`, `route`, `team`, `scoring`. Keep `Status` and `copyTiming`.

**CLI:**
- Remove `ReadTeam`/`CheckOwners` on every command (`remote.go:134-139`) and the team fields in the `Service` literal (`remote.go:167`).
- Remove `courses --as` (`remote.go:592-603`). Its arity at `remote.go:27` becomes `{0, 0}`; fix the help line at `main.go:56`.
- Remove the team bits of `cmd/cse-probe/main.go:265-273`.
- Remove the `copy-module` "each teacher's own key" help and the Teacher column (`main.go:115`, `remote.go:864-867`).

**WebUI:**
- `hub_shared.go:63-107`: `hubKeys` and `clientForCourse` collapse to the plain client. Update the callers at `hub_shared.go:55`, `scoring_locks.go:164`, `students.go:460`.
- Remove the hub seams (`hub.go:56-61`), the Home team warning (`home.go:30,103`; `templates/home.html:20`) and the `/team` nav item.

**MCP:**
- Remove `configuredCourses.Team`, `teamStatus` and `teamStatuses` (`server.go:922, 928-959`).
- Remove "team-taught" and "(CE)" wording from every description (`server.go:380, 431, 442, 452, 465, 475, 495, 560`; `operations.go:421`).

**Leave** `canvas.Client.OnWrite` / `MapError` (generic hooks with their own tests) and Outlook's `ReplyTo` support.

### Family and parent messages: the teacher is the sender and the Reply-To

Remove teammate routing:
- `family_contact.go:241-249, 363-381`
- `family_review.go:55-90` (`anyOwned` grouping), `:111, 173-175`
- `parent_send.go`: `applyReplyNotes`, `replyFact`, the `Courses` closure, and `replyFor`/`msg.ReplyTo`. Keep `SelfAddress`.
- the always-empty `noteHTML` parameter (`family_render.go:59-62, 71, 111`; `parent_drafts.go:559`)

**Keep: outstanding reviews must still open.** If any saved run, draft or outcome format carries a team-only field (`ParentRun.ReplyNotes` at `parent_drafts.go:123-125`, `familyMailTask.Courses`, or any other field written to disk), keep it in the Go type, ignore it on read, and stop writing it. Add one test that loads a pre-3.0 run file containing the field and opens its review.

### `copy_module`: own courses, no once-only refusal

In `team_copy.go`:
- Remove the `(CE)` item refusal (`:249-253`), the `Owned`/Teacher label (`:281-289`), `CopyDestination.Teammate` (`:98, 369`), `CopyOutcome.Teacher` (`:130`) and `copyOne`'s label parameter (`:331`).
- **The "already sent" refusal (`:291-299`) becomes a note** in that destination's result: "copied before on <date>; this made another copy". The copy proceeds.
- **Keep:**
  - the `.copy.lock` concurrency lock
  - the copy records in `courses/_team-copies/`
  - polling
  - the rule that an **uncertain** earlier copy (sent, never confirmed) holds until it is reconciled
- Rename the file to `module_copy.go` and its test to match. Rewrite `team_copy_test.go`'s cases for the new behavior.

## Part B: STAD

- **Delete:**
  - `internal/workflow/stad.go`, `stad_improvement.go`, `stad_page.go`, `stad_print.go`, `stad_rules.go`, `stad_standings.go`, `stad_test.go`
  - CLI `stad` (`remote.go:887-977`, its arity, `main.go:109-113` help, `known`)
  - the five MCP registrations and input types (`server.go:242-262, 530-553`) and their `externalTool` names
  - `localui/print.go` `SaveTeamSheet` (`:72-76`)
  - `workspace-template/playbooks/stad.md`
  - the STAD home commands in seed `workspace-template/context/commands.md:33-38`
- **Keep** `work_habits` until slice 04 replaces it. Keep the shared group, page, printing and parent-report helpers the agent listed as shared: everything STAD used that has another caller.
- Move `docs/stad/` to `handoffs/retired/stad/`, with a dated retirement banner.
- Teacher data stays untouched: `context/stad/`, `courses/<c>/stad/`, `.cse/stad-pages.json`. An existing install's own `context/commands.md` may still show the two STAD home commands. That's fine: an agent asked to run one finds no STAD tool and says the feature was removed.

## Documentation (B8)

- **Links to moved docs:** after moving `docs/team/README.md` and `docs/stad/`, fix every link that pointed to them. `grep -rn 'docs/team/\|docs/stad/'`; the retired `team-1.2b1` brief links to it.

- **Root `AGENTS.md`:** delete the STAD paragraph (`:40`) and the Team teaching paragraph (`:42`).
- **`workspace-template/AGENTS.md:9`:** the `stad.md`, owner, teammate, Team page and Collab-course references.
- **Seed playbooks:**
  - `score.md:11`
  - `setup.md:13`, step 3a
  - `family-contact.md:17`
  - `authoring.md:81`: Collab is just another configured course; use `copy_module`
- **`docs/ARCHITECTURE.md`** `:112, 127, 134`; **`docs/PRIVACY.md`** `:23-25, 37`; **`.github/SECURITY.md:10`**.
- **`docs/mcp-adapter.md`:**
  - `:37`: `copy_module` warns and proceeds on a repeat
  - `:39-46`: the STAD rows and "team-taught"
- **`docs/missing-work-grade-spec.md`** `:59, 71`; **`docs/parent-update-flow.md`** `:20, 40`; **`engine-docs/formats.md:236`**.
- **Capabilities:**
  - `capabilities.go`: `:35`, the STAD rows `:82-86` (keep `work_habits` `:81`, minus its "docs/stad" mention), "team-taught" in `:100, 101, 106, 107`, and the Team group `:175-186`. **Move** that group's two surviving entries to the authoring group first: "Copy an assignment between courses…" (`:182`) unchanged, and "Copy a Collab module once" (`:183`) reworded to "Copy a module to your other courses" with the repeat behavior above.
  - the matching `docs/engine-capabilities.md` rows: `:132-136, 210-220, 234, 271-295`, keeping the work-habits row until 04
  - add one entry: "Team teaching and STAD removed in 3.0; existing course files, family reviews and copy records keep working; teammate keys deleted when the WebUI starts"
- **`CHANGELOG.md`:** one `Unreleased` line per part. Also note that ZIP installs can delete `playbooks/team.md` and `playbooks/stad.md` themselves; git installs lose them on update.

## Tests

- **Keep or rewrite:**
  - a `courses.md` with `owner:` loads and saves with the owner intact
  - course-less discovery skips it
  - a named pull includes untagged assignments
- **New:**
  - `RetireTeammateKeys`: deletes the listed IDs and returns only the names that existed; a missing `team.md` does nothing
  - Home shows the notice only when something was deleted
  - `copy_module` repeat: a note, and the copy proceeds
  - `copy_module` with an uncertain earlier copy: held
  - a pre-3.0 family run with team fields opens
- Edit the mixed test files the inventory names:
  - `hub_routing_test.go:14-40`
  - `family_reply_test.go`
  - `new_quiz_item_scores_test.go:270-315`
  - `group_post_test.go:31-36`
  - `durable_routing_test.go:34, 49-53`
  - `courses_test.go:33-34, 68-110`

## Done when

- Tests, vet, diff check and the MCP check pass at **71** tools (76 − 5). Set `check-mcp.mjs` to 71 deliberately; that it already says 71 is a coincidence.
- `grep -ri` finds no `teammate`, `ForCourse`, `Owned(`, `HasConsentTag`, `stad` (as a feature) or `team-taught` outside:
  - CHANGELOG history
  - retired handoffs
  - the legacy `Owner` field
  - the key-retirement step
  - `courses/_team-copies` paths
