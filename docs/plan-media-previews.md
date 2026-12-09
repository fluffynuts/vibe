# Previews of images, SVG, video and audio (planned, not built)

Asked 2026-12-04 (an agent-offered `src/icons/icon.svg` opened as plain source) and 2026-11-25 (screen recordings sent through the clipboard
page showed as bare file names). Images and SVG go in the next branch (agreed 2026-12-09); video and audio wait for a branch of their own,
as they have edge cases to work through.

## 1. Images and SVG in the file viewer (next branch)

- **SVG** is treated like markdown: rendered first, with a Rendered/Source switch (`file-view-mode` in `internal/companion/ui/app.js`).
- **png, jpg, gif, webp** are shown as the image.
- **State today:** `readWorkspaceFile` (`internal/companion/viewfile.go`) refuses non-UTF-8 or NUL-containing files as "notText", and the
  check that makes a file name a button skips files with a NUL in their first bytes, so a png the agent names isn't even a button. The
  viewer's limit is 1 MB (`maxViewedFile`).
- **How:**
  - Render SVG through `<img>` (a data: or blob URL), never inline in the DOM, so its scripts don't run.
  - Serve images as bytes, with a content type from the extension (checked against the bytes), still within the workspace rules and the
    size cap.
  - Let image names through the button check by extension.
- **Tests:** Go (bytes served, types, refusals: outside the workspace, too large, a non-image with an image's name); jsdom (the switch, the
  image shown, SVG never inlined).

## 2. Video and audio thumbnails on the clipboard page (later: a branch of its own)

Recordings are a regular way the user shows behaviour; the clipboard list shows them as bare file names. A thumbnail (and, later, the agent
able to look at a recording, which it can't decode today) needs ffmpeg, or similar, in the sandbox.

The user's guidance (2026-12-09):

- With no ffmpeg in the sandbox, the item says so, with a hint explaining why (a thumbnail needs ffmpeg in the sandbox), and an
  **Install ffmpeg** button.
- After installing: first prize, the item updates with its thumbnail; otherwise a toast: "your next video upload will get a thumbnail".
- Expect edge cases (an install that fails or is slow, a sandbox stopped meanwhile, large files, formats ffmpeg can't read, audio with no
  picture): to be worked through when it's built, not in the next branch.
