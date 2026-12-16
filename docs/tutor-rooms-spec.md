# Tutor rooms: course-aware AI tutors in MagicSchool

**Status** Design, decided with the teacher 2026-12-16. Nothing is implemented. The MagicSchool facts below were read from the teacher's account in the in-app browser on 2026-12-16 without saving anything; the open questions are answered during the first build, not before it.

## Teacher experience

The teacher keeps a small team of portable AI tutors: Montessori (steps), Callimachus (where to look in a text) and Quintilian (writing), plus the teacher-facing Pinakes (evidence indexes) and Vygotsky (differentiation). Today the teacher fills each tutor's TEACHER SETTINGS by hand and keeps one MagicSchool room per tutor or per book.

With this feature the teacher says "set up the tutor rooms" or "refresh the tutors". CE-SE builds and maintains one MagicSchool room per course. Each room holds a new course guide, **Hermes**, which knows the grading period's assignments, due dates, links and directions, alongside the three student tutors, filled for the current assignment. Before anything is saved the teacher sees one summary of the changes for both rooms and approves it once. Students reach their room through a join link posted in their Canvas course.

## Decisions

| Topic | Decision |
|---|---|
| First deliverable | Hermes, the course guide. The three student tutors are also filled for the current assignment in the same version. |
| Rooms | One per Canvas course: PAP LANG ARTS 7 (section 04, 4/5 block) and LANG ARTS 7 (section 06, 6/7 block). Each course has a single section, so a room maps to a course. |
| Tools in a room | Hermes, Montessori, Quintilian, and one Callimachus per active book (for example "Callimachus - Ghost"). |
| Hermes scope | The whole current grading period, with each assignment's full student-facing directions. |
| Grades | Hermes has no grades. It sends grade, missing-work and late-penalty questions to Canvas Grades or the teacher. |
| Student tutors | TEACHER SETTINGS filled from one current assignment the teacher picks per course. |
| Tutor masters | Move from the teacher's OneDrive "Portable Tutors - Generic" folder into UserSync `tutors/`. |
| Who builds | CE-SE does everything in the in-app browser: rooms, tools, settings, room status, and posting the join link in Canvas. The MagicSchool MCP connector is not approved for the district. |
| Joining | The room's join link or code is posted in that Canvas course, as the teacher does today (student.magicschool.ai plus a room code). No roster, name or email passes through the agent. MagicSchool assignments (the Canvas LTI assignment picker) are not used; only rooms and their tools. |
| Evidence indexes | Try a file upload through the browser; if it is unreliable, paste the index text into Callimachus's Knowledge box. |
| Old rooms | Once the new rooms are live, CE-SE sets the old single-tutor rooms inactive, with the teacher's confirmation. Their history stays. |
| Refresh | Offered after CE-SE's own Canvas writes for the course, and when the teacher asks or once a week if Canvas changed since the last push. |
| Confirmation | One review per refresh, covering every tool in both rooms; then CE-SE saves each tool. |
| First run | Build both real rooms inactive; the teacher uses "Preview as Student" on each, then turns both on. |

## MagicSchool facts (observed 2026-12-16)

- The tutors are MagicSchool's **Custom Chatbot** tool. Its fields are Tool Name, Tool Description, Grade level, **Instructions for the chatbot** (textarea, no client-side length cap; Callimachus - Ghost holds about 3,900 characters) and **Specific knowledge the chatbot should have** (textarea plus file attachments).
- Attached files share a **75,000-word** total per tool ("Total file word count: 8,970/75,000" with one `.txt` index attached).
- A room can hold several tools ("Save one or more tools to a room"; "Add a new tool to this room"). Rooms have a schedule, a Require SSO switch (on), Active/inactive status, "Preview as Student", and Invite students.
- Fields have stable form names, for example `roomTools.0.toolCustomization.json_config.inputs.instructions.value` and `...inputs.knowledge.value`. Fill by name, not by screen position.
- Rooms flag and pause student sessions for safety or content concerns. Those flags and the student lists are teacher-only: CE-SE never reads student chats, flags or the room's student list.

**Open, answered during the first build:** whether pasted Knowledge text counts toward the 75,000 words; whether a server-side length limit exists for Instructions; whether browser file upload works in the in-app pane; the exact form of the join link or code in the Invite dialog; how adding a second tool to a room is saved.

## Division of work

**Engine (one small read):** `tutor_snapshot COURSE` returns the student-visible facts for the current grading period and a fingerprint of them. This filter lives in code because it is the one wrong-audience check worth making cheap and certain: unpublished items, items locked or hidden from students, quiz questions and answer keys, rubric content not attached to a published assignment, and per-student or per-section due-date overrides never appear. Everything else uses existing tools (`list_modules`, `school_calendar`, `list_rubrics`, `push_document` for the join-link Page).

**Playbook (all judgment):** seed `playbooks/tutor-rooms.md` covers choosing the current assignment, suggesting "Off-limits today", writing the filled settings, the review, the change summary, the browser steps, and retiring old rooms.

**Browser:** only in the Claude desktop app's in-app browser, with the teacher already signed in to MagicSchool. In any other agent app, the agent writes the filled text of each tool for the teacher to paste by hand, shown with Copy buttons on the WebUI Tutor rooms tab.

## Files

All reusable setup lives in UserSync, so any of the teacher's PCs can refresh the rooms:

```
UserSync/tutors/
  Hermes - Course Guide (Student-Facing).txt
  Montessori - Steps Tutor (Student-Facing).txt
  Callimachus - Evidence Finder (Student-Facing).txt
  Quintilian - Writing Tutor (Student-Facing).txt
  Pinakes - Evidence Index Builder (Teacher-Facing).txt
  Vygotsky - Differentiator (Teacher-Facing).txt
  indexes/<Title>_Evidence_Index.txt
  rooms.json
```

`rooms.json` records, per course: the course id, the MagicSchool room URL, the current assignment, the active books, and per tool: its master file, the room-tool id, a fingerprint of the last text saved, and the snapshot fingerprint it was built from. It holds no student data.

## Settings block contract

Each master file stays the teacher's. CE-SE changes only the values after the colon of known keys inside the `TEACHER SETTINGS` block, which ends at the first blank line. Other lines in the block (such as Quintilian's "If something is OFF…") are kept as written. Unknown keys are left blank and reported. Text below the block is never edited.

| Key | Filled from |
|---|---|
| Grade/course | Course nickname and grade |
| Assignment | Title and Canvas link of the current assignment |
| Today's task | The teacher's pick, usually the current module item |
| Rubric or checklist | The rubric attached to that assignment, as text |
| Your stems or frames / Your steps… | Saved course stems in `context/`, if any |
| Off-limits today | Suggested from open quizzes and Majors; the teacher confirms |
| Texts in your files | The book title and the index's numbering basis |
| ON/OFF switches | Left as the teacher set them in the master |

The three student tutors share a "SHARED RULES" team line. Adding Hermes means adding "Hermes = what's due, where to find it, which tutor to use" to that line in all three masters. That is an edit to the teacher's text, so the teacher approves it once when the masters move into UserSync.

## Hermes

Hermes is new student-facing text, written as a fourth tutor in the same voice and shape as the others: a settings block, the shared rules, an opening, and sections for what's due, finding things, and choosing a tutor. Its rules:

- Answers only from its Knowledge snapshot, and says "as of <date>; check Canvas for the latest" whenever it gives a date.
- May restate an assignment's directions word for word and give the link. For breaking the work into steps it hands off to Montessori; for the text to Callimachus; for writing to Quintilian, using the shared HANDOFF line.
- Never discusses grades, missing work for a particular student, late penalties or accommodations; it sends students to Canvas Grades or the teacher.
- Keeps the same safety line as the other tutors.

The snapshot goes in Hermes's Knowledge box as plain text:

```
ELA7 (PAP) - COURSE SNAPSHOT - as of 2026-12-16
[LLM_TASK] Use only this snapshot. Dates may change; tell students to check Canvas. [/LLM_TASK]
[CALENDAR] no-school days and testing windows in the grading period [/CALENDAR]
[UNITS] module | dates [/UNITS]
<<<ASSIGNMENT title="..." due="..." points="..." link="..." status="upcoming|past">>>
student-facing directions, word for word
<<<END_ASSIGNMENT>>>
```

## Flows

**Build (first run).** Read `rooms.json` (or start it). For each course: create the room inactive with Require SSO on; add each tool with its name, description, grade level, Instructions (master with filled settings) and Knowledge (snapshot, or the book's index); record the ids. Show the teacher one summary, then ask them to preview both rooms as a student. After the teacher's yes, turn both rooms on, post the join link in each course (a short Canvas Page linked from the course's start, through `push_document` and its normal review), then offer to set the listed old rooms inactive.

**Refresh.** Rebuild the snapshot and filled settings, compare fingerprints with `rooms.json`, and list only what changed ("PAP: Hermes adds Major 3 and moves Essay 2 to Friday; Callimachus - Alone retired"). After one approval, save each changed tool, then reopen it and confirm the saved text matches. If a save fails, the room keeps its earlier text; report that tool and continue with the rest.

**Drift.** If the text in MagicSchool differs from the last saved fingerprint, the teacher edited it there. Show the difference and ask which to keep. Never overwrite it silently.

## WebUI

The WebUI never drives MagicSchool; saving, building rooms and posting join links stay with the agent. It shows where the rooms stand, for the times the teacher has no agent open:

- **Courses > Tutor rooms** (a sub-tab registered under "Courses"): read-only, from `rooms.json`. Per course: the room link, its tools, the current assignment, the active books, and when each tool was last saved. A tool is marked **out of date** when the course's `tutor_snapshot` fingerprint differs from the one it was built from, with a one-line reason ("Major 3 added").
- **Home nudge:** when a tool is out of date, one line such as "Tutors out of date: PAP, Major 3 added", pointing to the agent ("ask CE-SE to refresh the tutors"). This is the weekly reminder in the refresh decision.
- **Copy text:** for agent apps without the in-app browser, the agent writes each tool's filled Instructions and Knowledge to the course's tutor folder, and the Tutor rooms tab shows them with a Copy button per box. This replaces pasting long text out of chat.

Not in the WebUI: the refresh approval (it stays in chat, where the agent that saves is), editing tutor masters (plain files in UserSync), and choosing the current assignment (a conversation with the agent in this version).

## Review

Hermes's master text and each new tutor setup are student-facing, so they go through seed `playbooks/review.md` (fact-checker plus one combined reviewer) before the first build. A refresh that only changes facts gets the fact-checker alone: directions match Canvas word for word, and dates, links and points match.

## Build steps

1. Move the tutor masters into UserSync `tutors/`; add Hermes to the team line (the teacher approves once).
2. Engine `tutor_snapshot` with local tests for the student-visible filter and the fingerprint.
3. Draft Hermes; run it through review.
4. Seed playbook `playbooks/tutor-rooms.md` and the `rooms.json` shape in the format reference.
5. First build in the teacher's account: both rooms inactive; settle the open MagicSchool questions.
6. Teacher preview, turn on, post join links, retire old rooms.
7. WebUI Tutor rooms tab, Home nudge and copy text, built against the `rooms.json` the live build produced.
8. Update `internal/localui/capabilities.go` and [engine-capabilities.md](engine-capabilities.md), keeping local tests separate from the live MagicSchool run.

## Live check

Done when both rooms were built and previewed by the teacher, one refresh after a real Canvas change updated only the affected tools, and each saved tool was read back and matched.

## Outside this slice

The MagicSchool MCP connector (not approved for the district); MagicSchool assignments through the district's Edlink LTI 1.3 tool (installed, with a student-visible "MagicSchool" course tab in both ELA7 courses, checked 2026-12-16; the tab is left as it is); other tutor platforms (the masters stay platform-neutral, so paste-by-hand works anywhere); filling the student tutors per student or per accommodation; reading student chats or flags; Pinakes and Vygotsky as room tools (they are teacher-facing).
