# Visual styles: page looks and picture styles

Read this before building or restyling a Canvas Page, an HTML assignment body, a handout, a worksheet, a slide deck or a generated picture.

A teacher picks one **page look** (how pages, boxes and text look) and one **picture style** (how generated illustrations are drawn). They can be paired freely, and a teacher may choose a different page look for each course. Every preset has exact values so pages come out the same each time. Every preset also has a **print version**: many pages get printed or copied in black and white at high volume, and toner is a real cost.

## Where a page's look comes from

1. The teacher's request for this piece of work.
2. The saved choice in `context/teaching-profile.md` ("Visual style"), with any override in `Teacher_Override.md`.
3. If nothing is saved, ask once on the first page build, with one line per option (see "Asking" at the end). Until they answer, use **Plain**.

Build from the preset's values, not from the look of existing course pages or the last page you made. When editing an existing page, keep its current look unless the teacher asks to restyle it. A teacher who describes their own look gets a custom preset: write it into `teaching-profile.md` using the same headings as below, with exact colors, fonts and a print version.

## Rules every page look follows

**Structure comes from borders, type and space, not fills.** Browsers leave out background colors when printing unless the reader changes a setting, and copiers wash out light fills. So:

- Every box has a visible border (at least 1px). A fill is optional decoration on screen; the box must still read as a box without it.
- Text is always dark on a light background. Light text on a colored fill turns white-on-white when printed.
- Headings stand out by size and weight. Color can add to that but never carries it alone.
- Color never carries meaning alone; pair it with a word or label (as in `TEACHER.md`).
- Any color used for text is dark enough to read as dark gray when copied: at least 4.5:1 contrast against white. Light borders are fine on screen; the print version darkens them.

**Canvas:** inline styles only, full width (`TEACHER.md`, Layout). Fonts are limited to ones already on student laptops; every font list ends in a generic family (`serif`, `sans-serif`, `monospace`).

## Print version: low ink, still clear

Use the print version whenever the work will be printed or copied: the teacher says print, copies, handout or worksheet, or asks for a handout Draft PDF. Canvas Pages that students might print should already survive printing, by the rules above.

- **White page.** No page fill, no full-width bands, no dark title bars, no reversed (white-on-dark) headings.
- **Thin, mid-gray lines.** Box borders 1px `#777`; answer lines 1px `#999`. Black only for text and the few lines that must stand out.
- **No light-gray text.** Small text (labels, line numbers, captions) is `#555` or darker; lighter grays drop out on a copier.
- **Large solid areas are where toner goes.** A filled area stays smaller than a thumbnail. Use a light `#eee` fill only where it truly helps, such as a single "Remember" box, and never behind long text.
- **Sizes:** body 11–12pt, headings 14–18pt, never below 9pt.
- **Pictures:** use the picture style's print version (line art on white). Drop decorative photos; keep a photo only when students need what it shows.
- **Space for writing.** Answer lines about 0.35in apart. Leave margins; don't shrink text to fit one page.

## Page looks

### Plain
Clean school handout. Good default for anything; prints as-is.
- Page: no fill (`#ffffff`). Text `#1a1a1a`; secondary text `#555555`.
- Boxes: no fill, 1px `#c8c8c8` border, 4px radius, 16px padding.
- Accent: links and box titles `#1f4e9c`.
- Fonts: `Arial, Helvetica, sans-serif` throughout. Title 28px bold, box titles 19px bold, body 16px, line-height 1.5.
- Print: borders `#777`; otherwise unchanged.

### Book
Quiet, like a printed book. Good for poems, passages and long reading.
- Page: `#f8f7f4`. Text `#2b2b2b`; secondary text and line numbers `#9a968e`.
- Boxes: `#fffefb` fill, 1px `#dcd8cf` border, 2px radius.
- Accent: links `#3d4f5c`.
- Fonts: reading text and titles `Georgia, serif`; labels, numbers and captions `Segoe UI, Arial, sans-serif`. Title about 30px, box titles 19px, passages 18px, line-height 1.6.
- Numbered lines: 12px, in a left margin column, every 3rd line for texts under 30 lines and every 5th for longer; number the text only.
- Print: white page, no box fill, borders `#777`, line numbers and secondary text `#555`.

### Bold Classroom
High contrast, readable from across the room. Good for directions, agendas and projected pages.
- Page: no fill. Text `#111111`.
- Boxes: no fill, 2px `#111111` border, square corners, 16px padding.
- Course color, one per course, saved with the course: navy `#1f3a68`, forest `#1f5f3a`, brick `#8a2b1f`, or slate `#3b4a5a`. Use it for heading underlines (4px bottom border) and box title text only, never as a fill.
- Fonts: headings `Arial Black, Arial, sans-serif`, 30px; body `Verdana, Arial, sans-serif`, 16px, line-height 1.5.
- Print: border 1.5px, underline 2px; the course color prints as dark gray, which is intended.

### Composition Notebook
Feels like the student's own notebook. Good for journals, warm-ups and writing practice.
- Page: no fill. Text `#1a1a1a`.
- Boxes: no fill, 1px `#9db8d9` border, with a 2px `#c0504d` left border as the margin line.
- Answer lines: 1px `#9db8d9` bottom borders, 32px apart.
- Fonts: headings only `Segoe Print, Bradley Hand, cursive`, 24px; body `Georgia, serif`, 17px.
- Print: lines and borders `#999`, margin line `#777`; headings stay handwriting-style.

### Field Guide
Calm and earthy, like a naturalist's notebook. Good for science, research and nonfiction units.
- Page: `#fbfaf6`. Text `#2a2a24`; secondary text `#5c5648`.
- Boxes: no fill, 1px `#8a7f68` border, square corners. Box titles in small caps (`font-variant: small-caps`), `#3e5b3a`.
- Accent: links `#6b4f2e`.
- Fonts: body `Georgia, serif`, 17px; labels and captions `Trebuchet MS, Arial, sans-serif`, 14px.
- Print: white page, borders `#777`, box titles black.

### Terminal
Dark code-editor look, for computer science only.
- Screen: one full-width container with fill `#1e1e1e`, text `#e6e6e6`, accent `#7fd77f` (green) or `#ffb000` (amber), boxes 1px `#555555` border.
- Fonts: code and short labels `Consolas, Courier New, monospace`, 15px; directions and longer text `Segoe UI, Arial, sans-serif`, 16px.
- Print: always switch to light. A dark page is the heaviest toner use of any preset. White page, black text, code boxes with a 1px `#555` border and no fill, monospace kept for code.

### Zine
Loud and playful, for project launches, book-club kickoffs and events, not everyday pages. Pairs with the Psychedelic Pop-Art picture style.
- Page: no fill. Text `#111111`.
- Boxes: flat color fills with a 3px `#111111` outline, square corners. Fills from mustard `#f2c12e`, electric blue `#5b8cff`, slime green `#9ad14b`, tangerine `#ff8a3d`, hot pink `#ff6fb5`. Text inside stays `#111111`, so every fill must be light enough to read black text on it.
- Fonts: headings `Impact, Arial Black, sans-serif`, 34px; body `Verdana, Arial, sans-serif`, 16px.
- Print: the fills drop out and the 3px outlines carry the look, like a coloring book. Outlines go to 2px, and headings stay heavy.

## Picture styles

Generated pictures, slide art and posters use the teacher's picture style. Describe a style by its visual traits and the era or art movement it comes from. Never name a specific film, show, comic or character: that invites copying, and some image tools refuse it.

Every picture style has a **print version**, used by default for anything printed: black line art on white, so the main lines read clearly when copied and nothing relies on color. Areas that need weight get a pattern (dots, stripes, cross-hatching) or one small light-gray fill. If two colors in a screen picture are about equally light, separate them with an outline so they don't merge in gray.

### Psychedelic Pop-Art Surrealism
Playful 1960s–70s pop art and underground-comics surrealism.
- Flat color fills only, one solid color per shape; depth comes only from overlapping shapes.
- A bold, uniform black outline around every shape.
- Bendy, noodle-like "rubber-hose" limbs with no rigid joints; exaggerated hands, feet and faces.
- Bright, saturated colors set directly against each other: electric blue, hot pink, slime green, mustard yellow.
- Dreamlike twists on everyday things: floating hands, melting shapes, extra eyes.
- Print: outlines only on white, like a coloring page; students can color it. A few shapes may take a dot or stripe pattern.

### Woodcut / Linocut
Carved-print look: strong silhouettes, carved-line texture, two or three ink colors. Good with classic poems, folk tales and history.
- Black plus one or two flat colors (deep red, ochre or blue-gray). Texture comes from carved parallel lines, not shading.
- Print: keep black areas small. Show texture with lines on white rather than large solid blacks, so very little of the picture is solid ink.

### Clean Diagram
Clear teaching diagrams: flat icons, labeled parts, nothing decorative. Good for science, processes and code concepts.
- Simple flat shapes, 2px dark outlines, labels in place with thin leader lines (no legend), one accent color for the part that matters.
- Print: line only; the accent becomes a heavier or dashed line.

### Comic Panel
Inked comic panels with speech bubbles. Good for sequencing, dialogue and point of view.
- Bordered panels, inked outlines, flat colors, halftone dots for shade, round speech bubbles with pointed tails.
- Print: line art and bubbles; halftone only in small areas and at light density.

### Paper Cutout
Layered construction-paper shapes. Friendly and clear at small sizes.
- Flat shapes with soft, slightly uneven edges, stacked in layers. Each layer has a thin darker edge so layers stay distinct.
- Print: outlines only, with layers told apart by line patterns.

### Vintage Poster
1930s travel-poster look: three or four flat colors, big simple shapes, bold title lettering. Good for unit openers and classroom displays.
- Limited flat palette, strong silhouettes, a horizon or single focal point, title in heavy block letters.
- Print: outline version; at most one mid-gray area, and no full-bleed background.

## Asking

When nothing is saved, ask once on the first page build, in plain words, one line per page look, for example:

> "How should your pages look? Plain (clean handout), Book (quiet, for reading), Bold Classroom (big and high-contrast), Composition Notebook, Field Guide, Terminal (for coding classes) or Zine (loud, for special events). You can also describe your own."

Ask about a picture style only when the work first needs a picture. Save each answer to `context/teaching-profile.md` under "Visual style", with the course when it applies to only one.
