# Office Viewer 0.1.2

Release Date: 2026-12-30
Type: One new option of the Word scroll viewer.

ADDED - Word
------------
- maxFitScale, an option of DocxScrollViewer: the largest scale the automatic
  fit to the width gives, on opening and on resize. With 1 a page narrower
  than the window opens at its own size, drawn once. An application that set
  the scale after load() had the first pages drawn twice, and saw the first
  drawing shrunk, less sharp, until the second came: seconds, when a long
  table was being laid out.

COMPATIBILITY
-------------
Without the option nothing changes.

VERIFIED
--------
- The tests of the parsers and of the viewers pass on the release's own
  machines: it is not published otherwise. Two builds give the same bytes.
- In WebKit, with the option, one Word file with a long table opened 20 times
  gave the same picture 20 times, as sharp at once as at the end. With v0.1.1
  and a scale set after load() it differed in 5 of 28.
- 4 PowerPoint and 3 Word files, the window narrowed and widened again, look
  the same as with v0.1.1. These were seen with a trial build of the same
  sources.

KNOWN LIMIT
-----------
A zoom while a long table is being laid out shows the page stretched until the
layout reaches a pause, seconds in the worst file seen.

[All versions](https://github.com/agilira/office-viewer/tree/v0.1.2/changelog)
