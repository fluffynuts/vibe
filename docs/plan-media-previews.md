# Video and audio thumbnails (planned, not built)

Asked 2026-11-25: screen recordings sent through the clipboard page showed as bare file names. Video and audio wait for a branch of their
own, as they have edge cases to work through. Images and SVG in the file viewer were built 2026-12-09 on `feat/page-polish` (PR #47), and
moved to `docs/adr/2026-12-09-file-viewer-pictures-and-why.md` (`git show eefbf10:docs/plan-media-previews.md` for the plan as it was).

## Video and audio thumbnails on the clipboard page

Recordings are a regular way the user shows behaviour; the clipboard list shows them as bare file names. A thumbnail (and, later, the agent
able to look at a recording, which it can't decode today) needs ffmpeg, or similar, in the sandbox.

The user's guidance (2026-12-09):

- With no ffmpeg in the sandbox, the item says so, with a hint explaining why (a thumbnail needs ffmpeg in the sandbox), and an
  **Install ffmpeg** button.
- After installing: first prize, the item updates with its thumbnail; otherwise a toast: "your next video upload will get a thumbnail".
- Expect edge cases (an install that fails or is slow, a sandbox stopped meanwhile, large files, formats ffmpeg can't read, audio with no
  picture): to be worked through when it's built, not in the next branch.
