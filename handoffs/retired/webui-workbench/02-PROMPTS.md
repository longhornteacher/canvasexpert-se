> **Retired 2026-12-13.** Local workbench implementation and synthetic acceptance are complete. Human and installed-environment evidence remains explicitly recorded in the brief; this packet is retained as evidence, not a request to repeat the work.

# 02 · Make delegation visible and teachable

Start in commands.go, assets/home.js, templates/home.html and workspace-template/context/commands.md. Reuse schema 1 name/about/prompt and {course}. Read customized commands from the same authority. Do not infer intent from translated display names or rewrite saved strings.

- Home shows up to three command rows in saved order. Each has a descriptive task name, a disclosure labelled View prompt and a Copy prompt button. All tasks opens the full searchable list with the same controls. Include a single plain instruction near the first copy interaction, “Paste this into your connected AI chat. You can change it first.” Keep it available through Help.
- Preview is the exact text copied. Use a plain editable textarea. Edits are temporary, keyed by command and scope for this page only. Reset restores the source. Switching courses never transfers edits into another scope. Copy uses the current value even when collapsed. Explicit course uses its unambiguous nickname, with course ID for duplicates. All uses “all my active courses” only for the built-in scoring action in slice 04. For general templates with {course} and multiple courses, require an explicit course or retain the existing “one of my courses” wording with a visible “TA will ask which course” hint. Never fan out a creation request.
- Use text nodes, escape HTML, preserve Unicode and line breaks. No prompt in query strings, analytics or browser storage. On success announce Copied. On clipboard denial expose selected text and keyboard copy instructions. No simulated completion. No agent deep link required.
- Surface a useful empty state and repair link for invalid commands. Keep seed customization guidance in Help. Existing command files win over defaults. If adding optional stable task IDs for later deduplication, accept old files without IDs and preserve order. Use only explicit IDs or exact stock template equality for stock replacements.

## Done when

Test custom order, single and repeated placeholders, no placeholder, unsafe markup, edited text, reset, duplicate names, no selected course, copy denial, missing and malformed configuration. Verify copied text in a synthetic browser session. Copy causes zero requests to Canvas, an agent or the hub.

## Fixed interaction contract

Use the same named Go template for each task on Home and later Toolbox. Use native details, summary and a textarea, plus a Copy prompt button outside details. Keep one page-local Map keyed by [original array index, course ID or all] serialized with JSON.stringify. Read textarea.value when copying. Switch scope by preserving the old draft, then loading the new draft or applying split("{course}").join(label). This avoids replacement-string special characters. Announce success via role=status after the promise resolves. A rejected promise expands, focuses and selects the text. No success on failure.

Do not add task IDs to saved YAML. Match a stock scoring starter only when its name, prompt and description equal the parsed embedded seed entry for “Scoring session”. Retain the existing homeCommands fallback to embedded seed and surface its warning. Use the first three saved entries for Home before status arrives. Until 07 provide All tasks through an inline disclosure containing the remaining rows. In 07 replace the disclosure with /toolbox and keep each task present just once per view. Search the full catalog there. Always keep a literal Copy prompt label. Test a dollar sign in the course nickname and literal angle brackets in the prompt.
