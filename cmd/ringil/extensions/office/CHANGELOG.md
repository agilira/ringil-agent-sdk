# Office Viewer 0.1.1

Release Date: 2026-12-30
Type: Fixes to what an Excel sheet shows.

FIXED - Excel
-------------
- Shapes that take the fill of their group are drawn with it, also in groups
  inside groups. They were left empty.
- A slicer lays its items out in the columns, and with the row height, that the
  file states. They were in one column, and those that did not fit were
  missing.

FIXED - charts in Excel, Word and PowerPoint
--------------------------------------------
- A pie of pie and a bar of pie show their data labels, with percentages of the
  whole. The slice that stands for the second plot is named "Other", in every
  language: the file does not state its name.
- That slice keeps its own color and label when rows of the source are hidden.

COMPATIBILITY
-------------
SlicerAnchor has two new optional fields, columnCount and rowHeight. Nothing
else of the API changes.

VERIFIED
--------
- The tests of the parsers, 2737, and of the viewers, 26,962, all pass on the
  release's own machine; 143 of the viewers' are skipped there.
- Two builds on separate machines give the same bytes.
- 115 Excel files and about 30 Word and PowerPoint files look the same as with
  v0.1.0, on their first screen; one Word file is at times drawn differently,
  with v0.1.0 too. This was seen with a trial build of the same sources.
- Not compared with Office itself, but for one budget sheet by eye.

[All versions](https://github.com/agilira/office-viewer/tree/v0.1.1/changelog)
