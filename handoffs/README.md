# Handoffs

Open implementation lives in `active/`; completed or superseded instructions live in `retired/` with a dated banner. Retired text is evidence, not a backlog or permission to repeat work.

## Active

- [Winter-break audit](active/HANDOFF_Winter_Audit_2026-12-21.md): remaining work from the 2026-12-21 architecture audit, in suggested order. Start here.
- [Paper corrections and scores changed in Canvas](active/HANDOFF_Paper_Corrections_2026-12-13.md): WebUI corrections box, a tray of scores changed in Canvas, half back for dailies, and removing the correction window. Implemented on the local branch `claude/paper-corrections-491c48`; merge and Canvas Live check pending.

The [WebUI workbench](retired/webui-workbench/00-BRIEF.md) is retired after local synthetic acceptance; its human and installed-environment evidence remains open in that record.

Engine tool surface 3.0, released as **2.20.0**, is [retired](retired/tool-surface-3.0/00-BRIEF.md): implementation, live checks and the [cold read](retired/tool-surface-3.0/17-COLD-READ.md) are done, and its open items stay in that record. Remaining live checks wait until school is back in session. The developer handles merge and release. [Planning history](retired/tool-surface-3.0-planning/SPEC_Engine_Tool_Surface_Minimalism_2026-12-11.md) is retired.

## Execution

Read root `AGENTS.md`, `docs/ARCHITECTURE.md`, `docs/SCORING-RULES.md`, then the selected handoff. Fetch and compare `dev...origin/dev`; pull if behind before editing. Preserve existing changes and inspect current symbols rather than trusting historical line numbers.

Keep judgment in playbooks/context and mechanical Canvas work in the Engine. Use existing operations and typed CLI/MCP adapters. Update reachable contracts, formats/examples and seed instructions together. Preserve accepted writes and unsent work. Follow the selected handoff's proportionate checks, and distinguish local tests from Canvas Live and human/client evidence. Update both capability records when behavior or evidence changes.

Work sequentially unless the user requests delegation. Handoffs themselves authorize no subagents, release, push, install, UserInstall/UserSync mutation, real grading or family sends. Record implementation and actual checks, then retire completed instructions while preserving unresolved evidence explicitly.

## Cleanup record — 2026-11-14

- All five playbook-orchestration slices are committed: `c8b5a17`, `612629d`, `23202b2`, `9631f84`, `5dc068c`. Their source [Astra review](retired/Astra-overview.md) is retired too; unselected proposals are not approved work.
- Timetable and personal-date/reconciliation work is delivered in the 2.1 line (`39157e2`, `0503603`; see release history). Old uncommitted/untested instructions are historical.
- Assessment policy, upload/offer changes and scoring isolation/floor work are delivered or superseded in 2.2–2.3. Evidence includes `44e9b7a`, `65e10ca`, `1304b71`, `cad1610`, `666c029`, `5f39eb7` and dated scoring records. Current scoring policy supersedes the earlier automatic-retake and correction-offer proposals.
- Accommodation/item-score implementation instructions are retired; completed work and dated live evidence remain intact. Open observations are linked above; course accommodation sync stays frozen.
- The [unified architecture review](retired/Unified%20Architecture%20Review.md) joins its completed A–I slices in `retired/`.

This cleanup preserves evidence and repairs references. It does not rerun historical tests or promote pending observations to verified behavior. Current authority remains root `AGENTS.md` and architecture/scoring contracts; [Engine capabilities](../docs/engine-capabilities.md) records supported behavior and limits.
