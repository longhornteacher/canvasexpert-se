# 09: Descriptions, documentation sweep and release preparation

**Depends on** 01–08. **Kind of work:** editing and checking. Read [00-BRIEF](00-BRIEF.md) first.

**Outcome.**
- The 52 tool descriptions are short and accurate.
- Every document matches the code.
- The MCP check asserts the exact inventory.
- The branch is ready for the developer to cut 3.0.0. **Do not cut the release, merge or tag.**

## A. Tool descriptions

Rewrite every `addActionTool` / `addReadTool` description in `internal/mcpserver/`:
1. **Lead** with one sentence: what the tool does and when to use it.
2. **Then** the inputs that need explaining: formats, `preview`, `expected`, B2 targets. Say what comes back: row statuses, exit-3 `held` or `partial`, files versus inline.
3. **Leave out:**
   - policy, history and justification
   - which teacher rule applies
   - anything `engine_reference` already documents (point to it instead)
   - "team-taught", "(CE)", floors, minimums, timetables
4. **Destructive or external hints** must match behavior. Every Canvas write is destructive; every Canvas read is open-world.

No length quota. A description is right when an agent that reads only it picks the right tool and calls it correctly the first time. Check this with the cold read in part D.

Field descriptions in the input structs (`jsonschema:"…"` tags) follow the same rule. A field is required in the schema exactly when the tool fails without it. Check each `omitempty`.

## B. Inventory checks

- `scripts/check-mcp.mjs`: replace the count assertion with an exact sorted list of the 52 names from the brief's final inventory. Keep a count line so the failure message stays readable. Retarget any per-tool call lines to the new tools.
- Any Go test that lists tools must match the same list.
- Run the check the way CI does: build the package as in `.github/workflows/ci.yml`, then `node scripts/check-mcp.mjs dist/cse.exe`.

## C. Documentation sweep

`grep` the repository, excluding `CHANGELOG.md` history, `handoffs/retired/`, `.cache/` and `.tools/`, for:
- every removed tool name and CLI spelling (the brief's removed list)
- `team-taught`, `teammate`, `stad`, `work_habits`, `timetable`
- `honest_effort`, `blank_work`, `not_turned_in` (as a results row), `effort floor`, `Entered as`

Fix each hit or confirm it describes history. Then read these end to end, not by grep:
- `README.md`, `docs/ARCHITECTURE.md`, `docs/SCORING-RULES.md`, `docs/PRIVACY.md`
- `docs/mcp-adapter.md`: its table must list all 52 tools. The old table also omitted `check_reading` and `clear_work`.
- `docs/engine-capabilities.md` and `internal/localui/capabilities.go`
- `engine-docs/formats.md`
- `workspace-template/AGENTS.md`, `TEACHER.md` and every seed playbook
- root `AGENTS.md`: after slice 01 it has no STAD or Team paragraph. Add one sentence where the tool surface is described: "3.0 keeps grading policy in playbooks; the Engine executes stated values."

**Capabilities.**
- Set `capabilitiesReviewed` and the "Last reviewed" date in `docs/engine-capabilities.md` to the same day. `capabilities_test.go` checks they match.
- Every new or changed entry says **local tests** until slice 10 records a live check. Live evidence of a retired tool is not carried over to its replacement.

## D. Cold read

Handoffs don't authorize subagents. With the developer's go-ahead, give a fresh subagent the material below; otherwise the developer runs this in a new session. It needs no context from this branch beyond:
- the 52 tool descriptions (`tools/list` output)
- `workspace-template/AGENTS.md`
- the rewritten seed playbooks

Ask it to plan, without running anything, the five classroom jobs in [08](08-RETIRE-POLICY-WORKFLOWS.md) part B plus "score a written New Quiz and re-score one student". Fix every place it picks a wrong tool, misreads an input or needs a call the plan didn't expect. Report what changed.

## E. CHANGELOG and release preparation

- Collect the slices' `Unreleased` lines under one `3.0.0` heading, in this order:
  1. **Breaking:** the removed and renamed tools with their replacements, as a table.
  2. **Removed:** team teaching and STAD.
  3. **Changed:** the scoring behavior.
  4. **Added:** the new tools.
  5. **Upgrade notes:**
     - teammate keys are deleted when the WebUI starts
     - `courses.md` loads unchanged
     - results files with retired fields are refused, with the row-by-row fix
     - ZIP installs can delete `playbooks/team.md` and `playbooks/stad.md`
     - teacher data in `context/` and UserSync is untouched
- Leave `VERSION`, `docs/releasing.md` and `past_seeds.txt` to the developer's release preparation (`docs/releasing.md`). List in the final report anything release preparation must not miss. Seed files were deleted this release, so the playbook updater's past-seeds refresh matters.

## Done when

- `go test -count=1 ./...`, `go vet ./...`, `git diff --check` and the CI-style MCP check pass.
- `tools/list` is exactly the 52 names.
- The sweep greps are clean or every remaining hit is history.
- The cold-read fixes are committed.
- The final report lists:
  - the release-preparation items
  - anything still unverified
  - the live checks slice 10 must run
