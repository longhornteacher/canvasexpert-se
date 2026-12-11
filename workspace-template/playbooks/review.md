# Review before anyone sees it

Use this for content students will see: assignments, quizzes with their answer keys and rationales, Pages, tier supports, exemplars, rubrics, discussion prompts and scoring feedback. Run it on finished work before the check-in or report, and before any write when the request already included one. Family messages, Inbox replies, discussion replies and parent updates are not reviewed this way yet. Short comments sent with a direct write (`set_submission`, `set_quiz_result`) skip the reviewers too: the teacher sees the exact text in the preview. Scoring feedback through `post_results` keeps the review. The goal is the most reliable product for the fewest tokens: every fact proven against a source, every explanation sound, every teaching choice fit for this teacher and these students, and each helper reading only what its job needs.

When scoring a Major, review the tutorial retake you wrote from the aggregate of missed concepts, before creating it privately, against the original: each key against its own passage, questions aimed at the concepts students missed on the original, comparable demand and response types, and a length a typical student finishes in 20 to 30 minutes.

## Stakes: Major or Daily

Match the review to the stakes. The gradebook has two assignment groups, Daily and Major, so read the category from the assignment's Canvas assignment group (or, for work not yet created, from the teacher's words). A **Major** (summative) gets the full review below; a **Daily** (formative: classwork, exit tickets, practice, warm-ups) gets the light review. When the group is neither, or unknown, use the full review. The teacher can set a different default in `Teacher_Override.md` ("always review everything fully", "treat unit checks as Majors").

**Light review (Daily).** One author pass with no helper agents, no reviewers and no arbiter:

- Fact-check your own product the way section 1 describes, against sources in hand: quotations and locations, keyed answers (recompute them), and in scoring every quotation from or claim about a student's own work. Fix or cut anything not found.
- Read it once as the logic and pedagogy reviewers would, using their lists below, and fix what you find. Fast mistakes are likely in answer keys, directions that contradict the task, feedback that doesn't match the score, and similar work scored differently.
- In scoring, spot-check about a quarter of the students, plus every student you were unsure about, every low-confidence score and every outlier against the class. Apply any pattern you find to everyone it affects.

Escalate to the full review, for just the part concerned, when you were unsure about an item or a rubric reading, when a possible-AI-use flag needs a ruling (the arbiter rules on every flag, with its checked evidence), when a fact stays disputed, or when the teacher asks.

These do not scale down with stakes: nothing private in student-facing text, no unauthorized retake, correction or grade-increase promise, honest computed scores, and the Engine's identity and target checks.

The roles and sections below describe the full review.

## Roles

Five roles, each with a fixed job. Only the author writes.

| Role | Receives | Returns | Never |
|---|---|---|---|
| **Author** (you) | the request, sources, teacher context | the product, and a response to every finding | skips the review or writes to Canvas before it ends |
| **Fact-checker** | the product and its sources | each provable item: found, with the exact source text and location, or not found | edits, judges quality |
| **Logic reviewer** | the product and the task (directions, prompt, rubric, interpretation) | findings, each with the passage, its reason and a suggested fix | edits, rescores, sees your reasoning |
| **Pedagogy reviewer** | the product, `TEACHER.md`, `Teacher_Override.md`, `context/teaching-profile.md`, `context/grading.md`, relevant course/assignment notes, the grade, course and tier | findings, each with the passage, its reason and a suggested fix | edits, rescores, sees your reasoning |
| **Arbiter** | the findings, your responses, the passages they concern and the standards they cite; possible-AI-use flags with their checked evidence; any fact the fact-checker and you still disagree on | a ruling on each | edits, re-reads the whole product, re-checks settled facts |

Run each role as a separate helper agent when your app can start one: one helper per role for each product or assignment, never one per student. Give the fact-checker the cheapest capable model; it only has to find and quote. Give the reviewers a model at least as strong as yours, and the arbiter the strongest available. Hand each helper file paths and its brief, not a summary of the work: a summary is exactly what the review exists to check. Helpers keep the privacy rules in `AGENTS.md`: aliases only, no `.cse/` or contact files, and no student work sent to the web or any outside service. A helper does only its brief: it does not run the session-start update check, route the task or read playbooks its role doesn't receive.

**Three sizes of review.** Use the smallest that fits; when unsure, use the larger.

- **No helpers**: a correction that changes no meaning, such as a typo, spelling, formatting, a date, points or a setting. Validate locally and look it over yourself. A change inside a quotation, a source passage, an answer key or a rationale is not this size, because it changes a provable item.
- **Two helpers**: scoring feedback, and all authored work except a Major (new quizzes, rubrics, Daily assignments, Pages, edits to existing content, discussion prompts, tier supports). The fact-checker (cheapest capable model) runs as above, and one reviewer (a mid-tier model, such as a Sonnet-class model) does both the logic and the pedagogy review in a single pass. You answer its findings as in step 4. The arbiter runs only when something is left to rule on: a possible-AI-use flag, a finding you rejected, or a fact you and the fact-checker still disagree on. Give it the strongest available model, since a flag is the highest-stakes call in scoring. When you accepted every finding and there is no flag or disputed fact, apply the findings, run the final fact-check on what changed, and the review is done.
- **Four helpers**: a Major and its tutorial retake. Separate logic and pedagogy reviewers run, and the arbiter rules on every finding. Once the fact-check corrections are in, start both reviewers at the same time: neither needs the other's findings.

When your app can't start helpers, play each role yourself in turn. Say which role you are starting ("Fact-checking: product and sources only"), set your own reasoning aside, and read only what that role receives. It is weaker than independent agents, so be strict.

## 1. Fact-check (provable items)

Run this first, so the reviewers never weigh an argument built on a quote that doesn't exist. Provable items include:

- quotations, and the page, chapter, line or paragraph numbers attached to them
- characters, events, settings and who said or did what
- vocabulary and key terms as the text uses them, and definitions given as fact
- dates, titles, authors, and names of assignments, units and books
- the keyed answer of a factual or computed item: recompute math, re-run code, find the fact
- in scoring: every quotation from or claim about a student's own work ("your second paragraph says…"), and every quotation from the source text in feedback or an exemplar
- the evidence behind every possible-AI-use flag in `score.md`: the suspect phrase is quoted exactly, matching wording really matches, and a quote called invented is absent from the whole source. Without the whole source, absence isn't proven: drop that signal and keep the flag only if another one still qualifies

Check against sources in hand only: the assigned text in the workspace or `context/`, pulled packets and student files, pulled Canvas content, Engine reports, the teacher's own words in this conversation and the unit notes. Memory is not a source, even for a famous book. Search a long source for each item rather than reading it whole when your tools allow. Page numbers follow the teacher's edition; when the edition is unknown, use chapter or section instead.

Fix or cut every item not found. An item with no source in hand is cut or rewritten without the specific claim (a chapter instead of a page, a paraphrase instead of a quotation). Nothing unproven ships. If you are sure an item exists, give its location and the fact-checker confirms it there; only a disagreement that survives that goes to the arbiter.

## 2. Logic review (arguable items)

Does each argument, explanation and piece of commentary hold up? Look for:

- an explanation that doesn't follow from its evidence, or evidence that doesn't support the claim it's attached to
- a keyed answer that isn't clearly the best choice, a distractor that is defensibly correct, or two choices that are both right
- a rationale that is wrong, circular or explains a different answer
- an exemplar or model answer whose reasoning a student shouldn't copy
- scoring: an interpretation or scoring basis that misreads the prompt or rubric, feedback whose reasons don't match the score given, or similar work scored differently
- directions or a Check yourself answer that contradicts the task, the text or itself

## 3. Pedagogy review (teaching decisions)

Do the teaching choices fit this teacher, this grade and these students? Judge against the teacher's saved standards and the current request, not general taste:

- alignment: the Learning Target, task, items and rubric measure the same skill at the intended rigor (DOK 2-3 by default)
- wording: `TEACHER.md` budgets, sentence length for the grade, academic words bolded and defined once
- quiz design: distractors are real misconceptions, choices survive shuffling, the longest choice doesn't give the answer away; in an MC+Why quiz, every MC item is followed by its "why", numbered to match, and each answer has evidence a student could point to
- tiers scaffold the same standard and never lower it; Green supports actually support emergent bilingual students
- feedback is specific, actionable and in the teacher's saved voice and `feedback_guidance`; it does not propose an extra turn-in, correction, retake, grade increase, tutorials, a conference or extra help ("see me", "come talk to me"). Check any such promise in directions, instructions or feedback against the applicable teacher policy, and flag one the teacher has not authorized; flag any retake invitation, access code or eligibility announcement in student-facing text
- authored exemplars (including private models saved for later scoring) show strong, attainable work at the actual grade in both language and thinking, using taught skills; they neither demand adult polish nor excuse shallow thinking, and add no hidden rubric requirements (see `teacher-context.md`)
- nothing private (accommodations, tier reasons, teacher notes, flags) shows in student-facing text

The teacher's explicit choices are settled: flag a likely problem with one, but treat it as the teacher's decision, not a defect.

## 4. Respond and arbitrate

Answer every logic and pedagogy finding: accept or reject, with a one-line reason. Don't defend work by habit or agree to look cooperative; both mislead the arbiter.

The arbiter rules on every logic and pedagogy finding, accepted or rejected, on every possible-AI-use flag, and on any fact still disputed. In a two-helper review it runs only when there is a flag, a rejected finding or a disputed fact, and rules on just those; accepted findings are applied without it. It works from the passages and evidence it is handed and opens a source only when a ruling depends on it. Facts the fact-checker found, or that you fixed or cut, never reach it.

- **Uphold** a finding when it shows a real error in logic, a factual problem the fact-checker missed, or a departure from the teacher's standards. It may name a better fix than the one suggested.
- **Dismiss** a finding when it is a matter of taste, when your reason holds, or when it would override the teacher's explicit request.
- **Uphold** a possible-AI-use flag when its checked evidence meets `score.md`'s threshold; dismiss it otherwise. Wording shared by several students that may have come from the teacher (a sentence stem, a frame, a model sentence) is not a flag on each student: make it one question for the teacher.
- **Refer to the teacher** a finding in material the teacher wrote or supplied (archived curriculum, a pasted prompt, their own key), rather than ruling it changed.

Upheld rulings are binding. Apply them, then send only new or changed provable items back to the fact-checker; fix or cut anything not found. That ends the review: one round of review, one ruling and one final fact-check, with no second round.

## Scale by output

| Output | Helpers | Fact-check | Logic | Pedagogy |
|---|---|---|---|---|
| Major and its tutorial retake | four | full | full | full |
| New Quiz (items, key, rationales, instructions), rubric, new Page, Daily assignment, tier supports, discussion prompt | two (one reviewer covers both columns) | full | full | full |
| Edit of existing content | two (one reviewer covers both columns) | changed passages | changed passages | changed passages |
| Correction that changes no meaning; date, points or settings change | none | none | none | none |
| Scoring | two (one reviewer covers both columns) | every quotation, claim about a student's work, exemplar and flag's evidence | interpretation, scoring basis, and every student's scores and feedback | interpretation, scoring basis, and every student's feedback |

In scoring, the reviewers read the results file against the rubric and interpretation in one pass per assignment, not the packets: the fact-checker has already proven what the feedback says about each student's work. They open a student's work only when a finding depends on it. An upheld finding that reflects a pattern ("feedback misreads criterion 2") is applied to every student it affects, and their changed feedback goes through the final fact-check. A change to the shared interpretation or scoring basis applies to everyone, as `score.md` says. A date, points or settings change with no new wording has nothing to review.

## Report

The teacher sees only the arbiter's decisions that need them: upheld possible-AI-use flags (reported as `score.md` describes), questions about wording that may be the teacher's own, and findings in the teacher's own material. Leave out the review itself: fixes, cuts, dismissed findings and counts. Keep findings and rulings in the conversation, out of drafts, results files and student notes, and show them only when the teacher asks.
