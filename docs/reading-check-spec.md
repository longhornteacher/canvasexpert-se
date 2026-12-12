# Student read-aloud recording check

**Status** Implemented in Dev with local tests (2026-12-10); no Canvas Live run yet. As built, the command takes no COURSE argument: the packet path identifies the course. Build step 3 was added on 2026-12-10 as MCP `read_audio`: it cuts the audio track out of an MP4/MOV recording in Go (no ffmpeg, no re-encoding) and returns it as MCP audio content; no client has yet been shown to pass it to its model. The playbook is seed `playbooks/reading-check.md`; file shapes are in [formats.md](../engine-docs/formats.md).

## Teacher experience

A teacher assigns a passage, and students submit a recording of themselves reading it aloud. The teacher asks the agent to check the recordings. For each student, the agent reports whether the whole passage was read. It shows how much of the passage the recording covers and lists any skipped stretches, early stops or wrong passage, each with a timestamp. It also lists any timestamps worth a quick listen. When the teacher has a completion rule (for example, full credit at 95% coverage), the agent proposes scores under that rule. The teacher reviews them in the normal check-in before anything is posted.

The check answers one question: **was the passage read in full?** It does not give a word-accuracy score. Every listener, whether a person, a speech-capable model or a transcription tool, tends to report the word it expected, so small misreadings get smoothed over. A skipped sentence or paragraph shows up clearly. A single misread word may not. The report presents coverage as reliable evidence and isolated word differences as a reason to listen, never as a score.

## Division of work

The design works with any agent. The agent knows its own capabilities and gets the text in whatever way it can.

| Part | Owner | Work |
| --- | --- | --- |
| Recording | Engine, already built | `pull-work` saves a Canvas recording submission (`media_recording`, source `media`) or an uploaded audio file with the attempt's attachments ([pull_work.go](../internal/workflow/pull_work.go), [student_embedded.go](../internal/workflow/student_embedded.go)). |
| Transcript | Agent | An agent that can listen to audio listens directly. An agent that can't uses a transcription tool it has access to. Either way it saves a transcript file and states how the transcript was made. |
| Comparison | Engine, new | Lines up each transcript against the assigned passage, word by word, and writes coverage, skipped stretches, extra text and timing. This is exact and repeatable, so it belongs in the Engine. |
| Judgment | Playbook, new | Decides which gaps matter, proposes completion scores under the teacher's rule, picks timestamps for the teacher to spot-listen, and writes feedback. |

The Engine does not transcribe, choose a model, or call any speech service.

## Inputs

**Passage.** A UserInstall text file (`.txt` or `.md`) holding the passage exactly as assigned. Markdown formatting and headings are ignored for comparison. The agent usually extracts it from the teacher's assignment draft or the pulled assignment description. Where the assignment uses the passage read-aloud player ([assignment-read-aloud-spec.md](assignment-read-aloud-spec.md)), the passage is the text after the `cse:read-aloud` marker.

**Transcript.** One file per student attempt, saved beside that attempt's recording as `transcript.vtt` or `transcript.txt`:

- `.vtt` (WebVTT) carries segment timings. Most transcription tools can write it, and an agent that listened directly can write it too. With timings, the report gives timestamps and reading pace.
- `.txt` has no timings. The report gives coverage and skipped stretches, but no timestamps or pace.

The transcript should be verbatim: what the student actually said, including misreadings, repeats and stops, not a cleaned-up version. A transcript header records its source in one line, as a `NOTE source:` line in VTT or the first line in text, for example `source: listened directly (model name)` or `source: whisper.cpp small`. The report repeats the source so the teacher knows how the evidence was produced.

## Engine command

`check-reading COURSE PACKET --passage FILE` (MCP `check_reading`, with `course`, `packet` and `passage`) reads the packet from a `pull-work` run. For each student attempt that has a transcript, it compares the transcript with the passage. It skips attempts with no transcript and lists them as not checked. It writes no Canvas data.

**Comparison.** Both texts are normalized: lowercase, punctuation dropped, apostrophes and hyphens folded, and whole numbers treated as equal to their spelled-out forms ("1865" and "eighteen sixty-five"). The Engine then runs a word-level minimum-edit alignment. A passage of a few hundred to a couple of thousand words aligns instantly.

**Output.** One `reading-check.yaml` beside each transcript, plus a one-line-per-student summary in the command result:

| Field | Meaning |
| --- | --- |
| `transcript_source` | Copied from the transcript header. |
| `passage_words`, `transcript_words`, `matched_words`, `coverage` | Passage and transcript lengths, words matched in order, and percent of the passage matched to one decimal. |
| `skipped` | Each run of 6 or more consecutive passage words with no match: first and last passage word positions, the first and last few words of the stretch, and, with timings, the recording time where it was expected. |
| `extra` | Each run of at least six unmatched transcript words, with text, time when known, and `reread_share` from 0 to 1. This is the fraction of three-word sequences found in the passage. |
| `word_differences` | Count of isolated mismatches shorter than a skip. A count only, since these are the unreliable ones. |
| `reading_seconds`, `words_per_minute` | With timings only: time from the first to the last matched word, and matched words per minute. |
| `longest_skipped_run` | Number of words in the longest consecutive unmatched passage stretch. |
| `last_matched_position` | Position of the final matched word divided by passage length, or zero when no word matched. |

An empty transcript yields zero transcript and matched words and zero coverage. A missing recording or transcript yields an attempt-specific error. The agent judges completion against the teacher’s rule.

## Playbook

Add seed `playbooks/reading-check.md` and reference it from `score.md`:

1. Pull the work. For each recording, get a verbatim transcript in whatever way the agent can and record its source. Don't give the passage to the transcriber as a hint: that pushes it further toward reporting the expected words.
2. Run `check_reading`.
3. Report coverage, the longest skip, how far the last match falls through the passage and stretches worth listening to, by alias. Give timestamps when available. Explain each unchecked attempt.
4. Propose scores under the teacher’s completion rule using the measurements. Never score isolated word differences. Ask when the rule is unknown. Follow `review.md` and the usual teacher check-in before posting.

## Build steps

1. **Comparison and command.** Add normalization, alignment and the YAML writer in the Engine. Add focused tests with a synthetic passage: a full read, a skipped paragraph, an early stop, the wrong passage, a reread line, numerals against spelled-out numbers, a VTT transcript (timestamps are placed correctly) and a text transcript (no timing fields).
2. **Transcript placement.** Confirm the agent can write `transcript.*` beside an attempt's recording through `write_workspace_file`. If that folder is not writable, choose the nearest writable location and record it in the formats reference.
3. **Audio for MCP clients (probe first).** `read_workspace_asset` returns audio as base64 text, which a model cannot hear. Check whether any client in use passes MCP audio content to a model that can listen. Only if one does, add an option that returns audio files as MCP audio content. If none does, the agent opens the saved file through its own client.
4. **Docs.** Add the command and file shapes to [formats.md](../engine-docs/formats.md), add the playbook, and update [engine-capabilities.md](engine-capabilities.md) and [capabilities.go](../internal/localui/capabilities.go), keeping local tests and live evidence separate.

## Live check

Use Collab (`103833`), which has no real students. Make an assignment that accepts a media recording and a file upload, with a short synthetic passage. As the Test Student, submit three recordings: a full read, one with a skipped sentence, and one that stops early. If the browser has no microphone, upload audio files instead and record that the `media_recording` path is still pending. Pull, transcribe with at least two different methods if available, and run the check. It passes when the full read reports full coverage with no flags, the skip is placed at the right sentence and time, the early stop is flagged, and the two methods agree on all three.

## Outside this slice

Word-accuracy or fluency scores, prose and expression, transcription run by the Engine, recordings inside New Quizzes, and posting without the teacher's check-in. One open question: a student could submit the teacher's own read-aloud MP3. An exact file match against the assignment's read-aloud receipt would be cheap to detect, but build it only if it actually happens.
