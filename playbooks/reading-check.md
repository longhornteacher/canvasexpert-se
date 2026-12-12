# Check read-aloud recordings

Use this when students submitted a recording of themselves reading a passage aloud and the teacher wants to know who read it all. Read `score.md` for the scoring session, posting and check-in; this playbook covers only the reading check.

The check answers one question: **was the whole passage read?** It does not score word accuracy. Every listener, person or tool, tends to hear the word it expected, so a missed sentence or paragraph shows up clearly but a single misread word may not. Present coverage as the evidence and small word differences only as a reason to listen.

## 1. Pull the work

Use `pull_work` as in `score.md`. Each recording, whether Canvas Media Recording or an uploaded audio or video file, is saved under the packet folder at `attachments/<student_ref>/attempt-<N>/`. For a video, only the audio matters. Don't judge a recording's length from its file name, size or submission time: Canvas names a recording when it started, not when it ended. Only the file itself shows how long it is.

## 2. Get a verbatim transcript for each recording

Use whatever you have: listen to the file yourself if you can hear audio, or run a transcription tool you have access to. `read_audio` returns the recording's sound (its audio track only, much smaller than the video) as audio content, for a client that passes audio to you; `read_workspace_asset` returns bytes as text, which you cannot hear. A shell or transcription tool can also open the saved file directly.

`read_audio` reports `audio_kbps`. A recording minutes long at only a few kbps (speech is usually near 128) almost certainly has no sound: the microphone was off or blocked. Report it to the teacher as "no sound recorded", with its length, and don't transcribe it.

If you can neither listen nor transcribe here, say so in one sentence and offer the teacher two ways forward: open this folder in an agent app that can run a transcription tool or hear audio, or listen in SpeedGrader and say which parts each student read. Don't score from guesses.

- Write down what the student actually said, including misreadings, repeats, restarts and stops. Don't clean it up.
- Never give the transcriber the passage, its title or a word list as a hint: that pushes it toward reporting the expected words.
- Prefer timings. A WebVTT file gives timestamps and reading pace; plain text gives coverage and skipped stretches only.

Save it with `write_workspace_file` beside the recording, as `attachments/<student_ref>/attempt-<N>/transcript.vtt` (or `transcript.txt`) under the packet folder. State how it was made:

- VTT: a line `NOTE source: listened directly (your model name)` after `WEBVTT`.
- Text: first line `source: whisper.cpp small` (or whatever you used).

A missing source shows as "not stated" in the report. To replace a transcript, read it first and pass its `sha256`.

## 3. Save the passage

Save the passage exactly as assigned with `write_workspace_file`, for example `courses/<course>/assignments/<id>-<slug>/passage.md`. Take it from the teacher's draft or the pulled assignment directions; with a read-aloud player, it is the text after the `cse:read-aloud` marker. Put the title and any section titles as `#` headings: headings and Markdown formatting don't count as passage words. Leave out directions, questions and anything students weren't asked to read aloud.

## 4. Run the check

Run `check_reading` with the packet path and the passage path (CLI `.\cse.cmd check-reading PACKET --passage FILE`). It works only on local files and never writes to Canvas. It writes `reading-check.yaml` beside each transcript and prints one line per student, then the students it could not check and why.

The Engine treats digits and spoken numbers as the same ("1958" and "nineteen fifty-eight"), ignores case, punctuation and apostrophes, and splits hyphenated words.

## 5. Report to the teacher

Per student, by alias, in plain classroom terms (no file or field names):

- **Coverage**: the share of the passage read, in order (for example 97.4%).
- **Skipped stretches**: where they start and end in the passage and, with timings, the recording time.
- **Extra stretches**. Use the share of repeated three-word sequences (`reread_share`) and the audio to distinguish a reread from possible side talk.
- **Completion**. Judge from coverage, `longest_skipped_run` (the longest consecutive stretch of unmatched passage words), and `last_matched_position` (the last match's position as a share of the passage). Compare transcript and passage word counts. An empty transcript yields zero matched words. A missing recording or transcript is an unchecked attempt.
- **Timestamps worth a listen** include long skips, possible side talk and places where the reader may have stopped. Times within a cue are approximate.
- The transcript source, so the teacher knows how the evidence was made.

List every attempt that wasn't checked and why (no recording, no transcript yet, a recording you couldn't open). Don't guess its result. Reading pace (`words_per_minute`) is background only.

## 6. Scores

Apply the teacher’s completion rule to the measurements before proposing scores. Never use `word_differences` for a score or an accuracy comment. Without a rule, report the evidence and ask what counts as complete. Follow `teacher-context.md` to save a rule the teacher wants to keep.

Scoring feedback goes through the scoring review in `review.md` and the normal check-in in `score.md` before anything is posted.
