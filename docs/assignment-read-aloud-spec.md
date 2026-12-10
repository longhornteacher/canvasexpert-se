# Assignment passage read-aloud

**Status** Assignment workflow implemented in Dev and checked in Collab Student View; New Quiz receipt workflow implemented in Dev with local tests · December 10, 2026

## Student experience

A teacher supplies an MP3 of an assigned passage. In the Canvas assignment, students see **Listen to this passage**, then a player, then the complete written passage. Playback starts on request and stays on the assignment page. Students can reach the control with a keyboard, start and pause playback, and replay the recording while following the text.

The first release covers one recording on a newly authored Canvas assignment. All students who can open the assignment can use its player. Existing-assignment edits through CanvasExpert-SE, New Quizzes, recording and speech generation, and student-specific audio permissions are outside this slice.

## Authoring contract

Reuse `upload-file` / `upload_file` to upload the teacher's MP3 to the destination course and save its receipt. For this workflow use course access. Keep the receipt with the assignment drafts under `courses/`. The teacher supplies the file and chooses the passage. The author places the marker immediately before that passage, after any general directions.

Add an optional `read_aloud_receipt` field to schema 1 assignment creates. Its value is a UserInstall-relative course upload receipt path. An opted-in assignment uses `body_format: html` and contains exactly one standalone `<!-- cse:read-aloud -->` comment. For example, the relevant header fields and body are:

```yaml
body_format: html
read_aloud_receipt: courses/ela7/river-passage-audio.json
```

```html
<p>Read the passage and answer the questions below.</p>
<!-- cse:read-aloud -->
<p>At dawn, the river was still rising.</p>
```

The marker is an authoring instruction. The Engine replaces it with the labeled player before submitting the description. Assignment drafts without this option use the regular publishing path.

## Implementation

1. **Prove the embed first.** In a Canvas sandbox course, use the Rich Content Editor to manually embed a synthetic MP3 above a short passage. Inspect the saved description to see what player markup and asset references Canvas produces. Then create a second assignment through the existing Engine HTML path using a stable, course-scoped reference from a regular CE-SE upload receipt. Check that Canvas preserves the player and that the test student can play that version. The manual embed establishes the baseline. It may use a Canvas media object that a regular file upload does not create. If a course-file-backed embed fails, check whether the native Canvas media workflow can supply a durable playable reference through a supported route. If it cannot, report the working manual method and hold the automation. An audio link alone does not meet the inline playback requirement.
2. **Resolve the receipt before assignment writes.** Add the optional field and validate the HTML marker in the assignment document, then resolve the receipt in the routed course before creating the assignment or any related Canvas content. Require a completed receipt with a file ID for that Canvas instance and course. Check the original filename and Canvas content type for MP3 and confirm the file remains course-accessible via the existing course asset lookup. Reject missing, pending, wrong-course, or inaccessible files with an error that identifies the receipt and the remedy. Resolve the stable player URL from the verified file identity. Keep signed URLs, local paths, and receipt data out of the description.
3. **Use the normal assignment push.** Bind the player at the marker and send the resulting HTML through the existing assignment description path. Show the read-aloud label and placement in draft review, with the asset identified for the teacher. Run validation and review without uploading or writing to Canvas. Preserve the current check-in and publication order. Use the resolved description for create and resume, reusing the same receipt and Canvas file ID on retry. If the receipt changes to a different file after a create attempt, hold instead of silently changing the target of that attempt. Where Canvas rewrites the embed on save, account for the observed rewrite in create recovery while preserving the existing assignment identity and content checks.
4. **Document the actual capability.** Update the assignment format reference and authoring playbook with a synthetic example. Record local tests and student-view evidence separately in the capability docs and WebUI. Start with focused tests for marker placement and passage preservation, rejection before assignment writes when the receipt is unusable, the normal path without audio, and reuse of an accepted upload on retry.

Implementation entry points include [course asset uploads](../internal/workflow/course_upload.go), [assignment validation](../internal/domain/validation.go), [assignment publishing](../internal/workflow/author.go), and [assignment review](../internal/workflow/review_author.go).

## Student-view acceptance before New Quizzes

Use a sandbox course without real students. Use a short passage and a recognizable MP3 that reads it verbatim. Keep the manual Canvas assignment as a reference, then publish a separate disposable assignment using the normal CanvasExpert-SE flow and the uploaded MP3 receipt. Canvas requires an assignment to be published before its Test Student can view it. [Canvas media upload guide](https://community.instructure.com/en/instructure/kb/articles/662920-how-do-i-upload-and-embed-a-media-file-from-my-computer-in-the-rich-content-editor) · [Canvas Student View guide](https://community.instructure.com/en/instructure/kb/articles/661143-unknown)

| Check | Pass condition |
| --- | --- |
| Find the recording | In **View as Student**, open the assignment from Assignments. The labeled player sits directly above the correct passage and the full passage is readable. |
| Play the right file | Nothing autoplays. Press Play and hear the expected recording in the assignment, without a download or separate login. Pause, resume, and replay. |
| Use the keyboard | Tab to the player and activate its playback controls with the keyboard. Focus is visible and the control has an understandable accessible name. |
| Reopen as a student | Reload or reopen the assignment in Student View and play it again. Playback still works using the saved assignment. |
| Check the classroom device | Repeat playback on the device and browser students use for assignments. Use an enrolled sandbox test account if the target client does not support teacher-side Student View. |

Record the sandbox assignment ID, test date, student role, device and browser, and the result for each check. Keep the manual and Engine-authored results distinct. A valid receipt, a saved HTML readback, or playback in instructor view is useful for debugging. The feature passes when the Engine-authored assignment plays in student view on the classroom device. Use that result to inform a separate New Quizzes investigation, which will need its own playback check inside a quiz attempt.

## Collab probe on December 10, 2026

Collab (`103833`) had zero real students. The probe used the built-in Test Student in the ChatGPT in-app Chromium browser on Windows. The fixture was a synthetic passage and a matching 8.5-second MP3 made with Windows speech synthesis and encoded with FFmpeg. Both probe assignments were published with SIS sync off.

| Check | Manual Canvas editor assignment `3738175` | Existing Engine HTML assignment `3738176` |
| --- | --- | --- |
| Find the recording | Student View showed the label, Canvas media player, and full passage in order. | Found in Assignments. Student View showed the label, audio player, and full passage in order. |
| Play | Enter on Play started the native iframe player, which showed the expected eight-second duration. | Idle at zero on open. Space started playback and time advanced. The same control paused and resumed playback on the page. |
| Use the keyboard | Enter on Play moved focus to Pause. | Tab from Details reached the audio element with visible focus. The accessibility tree exposed its label and a Play button. |
| Reopen | After reload, Enter restarted playback and elapsed time advanced. | Reload restored paused playback at zero. Space started it again and time advanced. |
| Classroom device | Pending. | Pending. |

The manual editor saved a Canvas media attachment iframe. The Engine probe used a normal course-access upload, Canvas file `19651006`, with `audio/mpeg` content type. Its HTML carried the course-scoped path `/courses/103833/files/19651006/download?download_frd=1`. Canvas preserved the player, dropped `preload`, normalized the boolean `controls` attribute, and added its own verifier in saved HTML. In Student View the browser exposed the stable course path and decoded the audio. The probe observed player state and elapsed time. Audible confirmation on the classroom device remains pending.

### Receipt workflow in the implemented Engine

The Dev Engine used the same receipt for a new assignment (`3738177`) with the `cse:read-aloud` marker. Offline validation accepted the draft, and the normal push published it with SIS sync off. Canvas saved the player at the marker above the full passage. The saved authoring record pinned file `19651006`. Repeating the upload command verified and reused that file without uploading, and repeating the completed push reused assignment `3738177`.

The Test Student opened the assignment from Assignments in the same Windows browser. **Listen to this passage** and the whole passage were visible. The player stayed idle on page load. Tab showed focus and Space played, paused, and resumed. The clip reached its end at 8.48 seconds. Space replayed it from zero, and playback again reached the end after reload. Classroom-device playback and audible confirmation remain pending.

## New Quizzes follow-up

On December 10, 2026, the Dev Engine made disposable New Quiz `3738178` in Collab with the same course MP3 (`19651006`). The stimulus used the full Canvas origin and the stable course-file download path. The quiz stayed unpublished with SIS sync off.

In the Windows in-app Chromium browser, New Quizzes **Preview as a student** showed the inline player above the full stimulus passage. Playback stayed idle on entry. Tab reached the player and Space played, paused, resumed, and replayed the eight-second clip. Playback reached the end on the page, including after exiting and reopening Preview. New Quizzes kept the visible **Listen to this passage** text and exposed a native Play control. It stripped the audio element's `aria-label`.

This evidence is from a Quiz Preview attempt. Enrolled-student access and classroom-device listening remain pending. [Canvas guidance on Quiz Preview](https://community.instructure.com/en/instructure/kb/articles/661072-how-do-i-preview-a-quiz-in-new-quizzes)

After verification, the three disposable assignments, the New Quiz and its associated assignment, and both Canvas copies of the MP3 were deleted from Collab. The API confirmed each object was absent.

### New Quiz receipt workflow

**Checkpoint.** The assignment receipt workflow is implemented. The Collab New Quiz probe above verified playback through the existing stimulus HTML path. The New Quiz receipt workflow below is implemented in Dev with local tests only; it has no Canvas Live run of its own yet. The shipped contract is in `engine-docs/formats.md` (New Quiz passage read-aloud).

A new QuizForge draft will take one optional read-aloud recording under `metadata.canvas.read_aloud_receipt`. Reuse the completed receipt from an assignment in the same course, or use `upload-file COURSE FILE --access course --receipt PATH` (MCP `upload_file`). Keep the receipt with the draft under `courses/` and use its UserInstall-relative path. Put one standalone `<!-- cse:read-aloud -->` comment directly above the full passage in the prompt of a `STIMULUS` referenced by at least one question.

```json
{
  "quizforge_version": "3.0-json",
  "title": "The rising river",
  "metadata": {
    "canvas": {
      "read_aloud_receipt": "courses/ela7/drafts/river-passage-audio.json"
    }
  },
  "items": [
    {
      "type": "STIMULUS",
      "id": "river",
      "title": "The rising river",
      "layout": "below",
      "prompt": "<!-- cse:read-aloud -->\n<p>At dawn, the river was still rising. Mira tied a blue ribbon to the bridge rail.</p>"
    },
    {
      "type": "ESSAY",
      "id": "ribbon",
      "stimulus_id": "river",
      "points": 1,
      "prompt": "<p>What could Mira learn by watching the ribbon?</p>"
    },
    {"type": "STIMULUS_END"}
  ]
}
```

1. Extend QuizForge validation and draft review. Without contacting Canvas, enforce one marker in a linked stimulus and show the recording and its location. Reserve the marker for drafts that supply a receipt.
2. Reuse the assignment checks for the local receipt, MP3, routed Canvas origin and course, and live file and folder access. Resolve the file before creating a quiz or its related tier Pages. Use the full Canvas origin and the verified course-file download path that played in Collab. Replace the marker with **Listen to this passage** and the inline player. Keep the full passage in place and keep signed URLs and local paths out of the payload.
3. Pin the verified file ID and stimulus ID in the quiz sidecar before the first Canvas write. Resume using that same file and stimulus. Hold an in-progress quiz when either changes or the receipt is removed. Use the native stimulus builder for this workflow. If it cannot open, hold the draft before publication and resume it through the same sidecar. Keep the existing copy-into-questions fallback for ordinary quizzes.
4. Test offline validation and review, rejection before writes, placement and passage preservation, unavailable native builder, and same-file resume with changed-receipt rejection. Then document the shipped contract in `engine-docs/formats.md` and `workspace-template/playbooks/quizzes.md` and update both capability views. The authoring playbook should include the usual teacher check-in with the recording and passage identified. Record receipt-binding tests separately from the earlier playback probe.

The main Engine entry points are `internal/workflow/quizforge.go`, `internal/workflow/quiz_author.go`, `internal/workflow/review_author.go`, `internal/mcpserver/operations.go`, and the assignment receipt helpers in `internal/workflow/assignment_read_aloud.go`.
