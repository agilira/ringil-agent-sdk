# Office Viewer 0.92.0-1

Minor release. It adds a heading outline for Word documents, cancellation of
`load()` with an `AbortSignal`, equations and picture reads in Node,
stand-alone rendering of EMF and WMF pictures, Word run effects, vertical text
in Excel shapes, more conditional-format formulas, and chart types that used to
show "Unsupported chart". Fallbacks for missing fonts are chosen from the font
data in the document. Word line breaking, line height, page ends and vertical
text, equations, the text and fills of slides, and the axes, legends and labels
of charts follow Office in more cases. More DOC, XLS and PPT files open. It
also contains the fixes of 0.91.1 and 0.91.2. Most applications need no code
change; read the next section before upgrading.

### Changes to check when upgrading

- **Pagination and line breaks:** Word documents can break lines and pages at
  other places than in 0.91, because of the font, line-breaking, line-height,
  page-end and table changes below. Update stored page numbers and image
  baselines.
- **Korean documents:** Word text whose East Asian language is Korean breaks
  its lines between words, at spaces and after dashes, and no longer between
  any two syllables, unless `w:wordWrap` is off. Hangul in a run of another
  language or of none also stays together (#2943).
- **Chart images:** most charts change in some detail, such as axis ranges and
  steps, legend and label positions, automatic colours or title places, and
  some charts without a title text now show an automatic title (#3018). Update
  image baselines that contain charts. 3-D charts change their place, size and
  angle (#3025).
- **Charts that leave out switches:** most switches that a chart does not
  state, such as `c:delete`, `c:varyColors` or, inside a stated `c:dLbls`,
  `c:showVal`, now count as on, as in Office, unless the file names an Office
  application with a version below 13 (Office 2007). Charts written by some
  programs, such as openpyxl 3.1.4 and later, can therefore show data labels or
  lose an axis, as they do in Excel. State the switch with `val="0"` to turn it
  off (#3028).
- **Slides:** text in preset shapes, text shrunk by autofit, two-colour
  gradients, tiled pictures and links change in many presentations. Update
  image baselines that contain slides. In the model, a shape whose picture fill
  is tiled or states no fill mode is now a `ShapeElement` with an image fill,
  and no longer a `PictureElement`. A slide that hides the background graphics
  no longer shows the shapes of its layout, nor lists them in the model
  (#3010).
- **Equations:** equations in all three formats change in size, spacing or
  place. Update image baselines that contain equations. In the model, `display`
  of an equation now says how it is drawn: it is true for an equation that
  stands alone in its Word paragraph or on its line in a PowerPoint or Excel
  shape, and in PowerPoint and Excel false beside text. In Word it stays true
  for every `m:oMathPara`. It used to say whether the file has an `m:oMathPara`
  (#3030, #3038, #3046).
- **Equation nodes in the model:** in an equation that mixes font sizes or
  colours, each object, such as a fraction or a root, now stands inside a node
  of kind `'group'` (`MathGroup`), at every level. A linear fraction, written
  a/b, is now a group that holds three groups, the numerator, a `/` and the
  denominator, instead of a `'fraction'` node. The type is not new, but the
  parser did not write it before. Code that reads equation nodes must also read
  the `items` of groups (#3008).
- **Shadows, glows and soft edges:** these effects change their size on the
  slides of PPTX, PPT and ODP files. In charts, shadows and soft edges change
  in all formats, and glows do not. Update image baselines that contain them
  (#3065).
- **Word final view:** without `showTrackedChanges`, a deleted paragraph mark
  now joins its paragraph with the next one, and deleted table rows and section
  breaks are gone. They used to leave empty lines, list numbers and blank rows.
  Pages, search, copied text, the outline and Markdown all follow this (#2827).
  Footnotes and endnotes take the number format, start and restart of the
  section that remains, and locations that the library reports, such as those
  of text runs, headings, comments and changes, still refer to the paragraphs
  of `document` (#3000, #3006).
- **Style separators in Word:** in the body text, a paragraph that ends in a
  style separator and the paragraph after it are now one paragraph on one line,
  also in `document`, so later paragraphs have a lower index. Framed
  paragraphs, a paragraph that ends a section and a following paragraph that
  starts a page stay apart. `getOutline()` and Markdown still keep each heading
  (#3020, #3021).
- **Lines without `c:smooth`:** a 2-D line or scatter series that leaves the
  element out is drawn as a curve, as in Office, and has `smooth: true` in the
  model. Files saved by Office 2007 and series with `c:smooth val="0"` keep
  straight segments (#2807).
- **Order of horizontal bars:** clustered horizontal bars start with the first
  series at the bottom of each category, and at the top only when the category
  axis is reversed (#2835).
- **Order of doughnut rings:** the first series is the innermost ring (#2912).
- **Numbers and dates that do not fit:** an Excel number, date or time that is
  wider than its cell shows `#`, as in Excel. The test now uses the digit width
  of the cell's own font, so some cells change between a value and `#`. Text
  callbacks and search still report the value (#2592, #2612, #2742).
- **Fonts without data in the document:** these defaults changed. CSV and TSV
  previews use the generic sans-serif fallback instead of Calibri. Excel cells
  that name no font use the workbook's default font, and text in Excel shapes
  that names none uses the font of the workbook theme (#3167). PowerPoint text
  that no font slot or theme resolves uses the generic sans-serif fallback.
  Word text whose Latin or complex-script font is left out by document defaults
  that are present (`w:rPrDefault`) uses Times New Roman. A font that is not
  installed, and for which the document records no family, pitch or PANOSE
  data, falls back to a sans-serif face, also when it is a serif or monospaced
  font; the `fonts` option supplies the real one. Pass `fonts` or install the
  fonts if a document must keep a certain face (#2496, #2502, #2853).
- **Line feeds in Excel cells:** a line feed breaks the line only when the cell
  has Wrap Text. Without it the value is painted on one line; `onTextRun`
  still reports the line feeds (#2607).
- **Pictures that cannot be decoded:** in a Word document, such a picture
  leaves its box empty instead of making `renderPage` reject. TIFF decode
  errors, resource limits and invalid effect data still reject (#2926). A
  picture that by itself is over the pixel or per-axis limit now also leaves
  its box empty in a Word document, a PowerPoint slide and an Excel sheet,
  instead of an `OoxmlDecodedImageLimitError` for the whole page (#3173). When
  the parser worker is lost, times out or crashes, the render of a slide or
  sheet that needs pictures from it now rejects, as that of a Word page already
  did, instead of painting without them (#2932).
- **Missing shared strings:** an Excel workbook whose declared shared-string
  table is missing sets `parseError` and `partFailures` instead of only showing
  blank cells (#2934).
- **Idle workers after `destroy()`:** the worker of a destroyed document can
  stay idle for up to 30 seconds for the next load, with at most two idle
  workers in all. Code or tests that expect the worker to be gone directly
  after `destroy()` need to allow for this (#2556).
- **Node, TypeScript:** `openDocxDocument` can now also be called without a
  canvas factory and no longer throws a `TypeError` then. A wrapper typed as
  `typeof openDocxDocument` must accept both call forms (#2507).
  `DocxDocumentSession` has the new required method `getOutline()`. TypeScript
  code that implements the type itself, such as a test double, must add it
  (#2999).
- **Custom line-breaking characters:** `DocSettings.noLineBreaksBefore` and
  `noLineBreaksAfter` are deprecated. Use `DocSettings.kinsokuCustomTables`
  (type `DocKinsokuCustomTables`), which keeps each set with its language as a
  `DocKinsokuCustomTable` (#2669).
- **Chart models:** for code that reads or builds a `ChartModel`, the parser
  now applies the linear Chart Colors methods (`withinLinear`, `acrossLinear`
  and their reversed forms). `chartexColorPalette` holds the resulting colour
  of each object, and the renderer no longer reads `chartexColorStyleMethod`.
  Parse stored or self-built models again, or give them the resolved colours
  (#2731).
- **Chart dates and labels beyond the axis:** in Word and PowerPoint files, a
  chart without `c:date1904` counts its dates from 1904, unless Office 2007
  saved the file; its dates move by four years and a day. Charts in a workbook
  always use the date system of the workbook. Data labels of values beyond the
  range of the axis are shown, unless `c:showDLblsOverMax` is off or Office
  2007 saved the file (#2732, #2743, #2764).
- **Comment marks in the Word model:** where a paragraph is split at a page or
  column break, `commentMarks` of each piece holds only the marks of that
  piece, with run indices of that piece. Every piece used to hold all marks
  with the indices of the whole paragraph (#3000).
- **ODF and legacy readers that cannot start:** when the browser cannot create
  the WebAssembly instance, for example because too many documents are open,
  DOC, XLS, PPT and OpenDocument sources now reject with the browser's own
  error, often a `RangeError`, as DOCX, XLSX and PPTX files do. The error used
  to have the code `parser-crashed`, which now stands only for a crash of the
  parser. Every open document holds its own WebAssembly memory until
  `destroy()` (#3050).
- **Legacy file detection:** DOC, XLS and PPT files are recognised by the
  streams directly under the root of the file, without regard to case. An
  embedded object of another type no longer hides the type of the file. An
  input that is no longer claimed reports `legacy-binary-format` or
  `not-ooxml` instead of a companion error (#2540).

### Added

- **Word heading outline:** `DocxDocument.getOutline()` lists the body headings
  with level, text and page as `DocxOutlineEntry` items, in main and worker
  mode. The Node session that `openDocxDocument` returns with a canvas factory
  has the same method. Thanks to @samli-jolli for the contribution this builds
  on (#2355, #2506, #2999).
- **Cancelling a load:** `DocxDocument.load`, `PptxPresentation.load` and
  `XlsxWorkbook.load` accept `signal` (type `LoadSignalOptions`). An abort
  before `load()` settles releases the fetch and the worker and rejects with an
  `AbortError`; with `progressiveLayout` the signal applies until the first
  pages are published. Use `destroy()` afterwards (#2674, #2678).
- **Equations in Node:** `openDocxDocument`, `openPptxPresentation` and
  `renderSlideNode` take the optional `math` engine of `@silurus/ooxml/math`.
  It needs a global `Path2D` from the canvas package (#2733).
- **Pictures in Node without a canvas:** `openDocxDocument` without a canvas
  factory returns a `DocxPictureSession` with `getImage`, `resourceUsage` and
  `close`, for DOCX, DOC and ODT. This form takes the session options,
  `legacyDoc` and `odt`; options that only layout and rendering read, such as
  `math` and `currentDate`, are a type error there. XLS sessions without a
  factory now keep pictures anchored to cells. Thanks to @samli-jolli for the
  contribution this builds on (#2356, #2507, #2999).
- **Stand-alone EMF and WMF pictures:** the new entry `@silurus/ooxml/metafile`
  renders the bytes of an EMF or WMF picture to a bitmap, in browsers and, with
  the canvas shims of `@silurus/ooxml/node`, in Node. A target size that is not
  a positive finite number rejects with a `RangeError`, and a picture whose
  records exceed a processing limit with an `OoxmlDecodedImageLimitError`. The
  entry exports this error with its guard `isOoxmlDecodedImageLimitError`, and
  the types `MetafileRenderer` and `MetafileRenderOptions`. In Node the result
  is a canvas of the package behind the shims, and its `close()` frees nothing.
  Documents draw such pictures without it. Thanks to @samli-jolli (#2676,
  #2677, #2876, #2999, #3170).
- **Mixed area, column and line charts:** the groups combine in any order, on
  the primary or secondary value axis, clustered, stacked or percent-stacked
  (#2739).
- **Horizontal bars on a secondary axis:** charts whose horizontal bars use two
  pairs of axes are drawn, except with date axes (#2825). Lines and areas over
  horizontal bars stand where Office draws them (#2749, #2758, #2805).
- **Columns on two visible category axes:** such charts are drawn, also with a
  line on either pair of axes, unless the second category axis is a date axis
  or reversed (#2859, #2872, #2892, #2896, #2908).
- **Combination charts with a deleted second date axis:** such charts are
  drawn; the group of the deleted axis stands on the dates of the first axis
  (#3100).
- **Radar data labels:** radar charts draw their data labels (#2834).
- **Trendline equations:** exponential, logarithmic, power and polynomial
  trendlines show their equation and R², and exponential and polynomial ones
  follow a set intercept. Trendlines are drawn on date axes and in plain area
  and stock charts, and forward and backward periods widen the category axis
  (#2822, #2829).
- **Letter spacing of chart titles:** the spacing of a title is drawn in Word,
  PowerPoint and Excel files, also where the defaults of its paragraph or of
  the chart state it. In the model it is the optional field
  `ChartTextRun.letterSpacing` (#3107).
- **Date axes in charts:** an automatic category axis over dates becomes a date
  axis (#2906), and automatic units, crossings, ticks and bounds follow Office
  (#2709, #2828, #2889, #2901, #2918).
- **Word run effects:** outline, shadow, emboss and imprint are rendered, and
  runs carry them as `effects` (`DocxRunEffects`) (#2453, #2513).
- **Word horizontal rules:** the lines of Insert > Horizontal Line and of
  converted HTML documents are rendered (#2601).
- **Word clearing breaks:** `w:br` with `w:clear` continues the text below or
  beside floating objects as its value says (#2600).
- **Word line-start punctuation:** `w:topLinePunct` compresses a full-width
  opening mark at the start of a line (#2630, #2917, #2923).
- **Vertical text in shapes:** Excel shapes render `vert`, `vert270`, `eaVert`
  and `mongolianVert` text, and PowerPoint renders `mongolianVert` (#2532,
  #2535, #2536, #2539).
- **Lists in Excel shapes:** text in shapes shows its bullets and numbers with
  their colour, size and font, on all levels. Margins, alignment and text
  defaults also come from the list styles of the shape. Pictures as bullets are
  not drawn. In the model, a paragraph has the new optional field
  `ShapeParagraph.bullet` (#3109). All number schemes of the format are drawn
  (#3157).
- **Excel conditional-format formulas:** many more are evaluated from the
  cached cell values: lookup functions such as MATCH, INDEX and VLOOKUP;
  SUMPRODUCT, RANK, PERCENTILE, COUNTIFS, SUMIFS and related functions; date
  functions such as EDATE, NETWORKDAYS and WEEKNUM, and the date rules; whole
  columns, `^`, `%` and element-wise arrays; and formulas as thresholds and as
  operands of "cell value" rules. Dates follow the workbook's 1900 or 1904 date
  system. COUNTIF, SUMIF and AVERAGEIF take a text such as `007` as the number
  that it spells when they test for equality, and compare `>` and `<` only with
  cells of the same type, as Excel does. A rule that cannot be evaluated does not
  apply its format; the README lists what is not covered (#1547, #2516, #2528,
  #2695, #2804, #2880).
- **Type names in Excel models:** `@silurus/ooxml/xlsx` exports the types
  `Bullet`, for the list marker in `ShapeParagraph.bullet`, and
  `DrawingAnchorTag`, for the anchor kind in `anchorTag` (#3170).
- **Model fields:** all are optional.
  - Word: `DocParagraph.topLinePunct` and `continuesParagraph`;
    `DocSettings.kinsokuCustomTables` and `eastAsiaLanguage`.
  - PowerPoint: `PictureElement.textShape` and
    `ShapeElement.custGeomTextRect`.
  - Excel: `CellFont.family`, `RunFont.charset` and `family`,
    `ShapeTextRun.fontCharset`, `Worksheet.defaultFontFamilyClass` and
    `defaultFontCharset`, and `explicitBreaks` on text cell values.
  - Excel shapes: `ShapeText.vertOverflow` and `horzOverflow`, and `fontSize`
    on a break in `ShapeTextRun`. `DrawingAnchorTag` has the new value
    `'absoluteAnchor'`; TypeScript code that handles every value of the type
    needs a case for it (#3066).
  - Charts: `titleOverlay`, `counterClockwise`, `firstAreaInFront`,
    `catAxisAutoType` and `SecondaryValueAxis.autoType`.

### Changed

- **Font fallbacks and metrics:** the fallback for a missing font is chosen
  from the family, pitch, character set and PANOSE data that the document gives
  for it. The built-in table of metrics for certain families is removed: line
  heights, widths and decorations come from the face that is drawn and from the
  document, with the two exceptions below. The table of substitute fonts, such
  as Carlito for Calibri, is unchanged. Pages set in a font that is neither
  installed nor served can paginate differently (#2496, #2502, #2512, #2590).
- **Missing East Asian fonts in Word:** when a Chinese, Japanese or Korean font
  of the document is neither installed nor served, its single line is 1.3 times
  the font size, whichever font draws the text. This is the height that MS
  Mincho and MS Gothic have in Word; Yu Mincho, Yu Gothic and Meiryo have
  higher lines there, so lines of these fonts come out lower when they are
  missing. This also holds for a font served as a declared substitute. An
  installed alternate font keeps the line of its own face (#2960, #2971,
  #2976).
- **Symbol fonts in Word:** where the host has no symbol-encoded Symbol,
  Wingdings, Wingdings 2, Wingdings 3 or Webdings, text and bullets in these
  fonts are drawn with Unicode characters of another font. Their lines now take
  the height of the symbol font. The library holds the ascent and descent of
  these five fonts for this (#2974).
- **Latin fallback face:** in PowerPoint files, Latin text of a missing font
  names Arial, Times New Roman or Courier New, by the class of the font, before
  the browser's generic font, as the other formats already did. In a browser
  set to Japanese it is no longer drawn in a Japanese face (#2726).
- **Word fonts by alternate name:** an unavailable font is looked up by its
  `w:altName` names (#2546).
- **Tracked changes in Word:** with `showTrackedChanges`, inserted and deleted
  text takes the author's colour, not only its line. Moved text whose source
  and destination are paired by name is green with double lines. Authors take
  their colours in order of appearance; after 13 authors the colours start
  again. The number of an inserted paragraph is marked. Thanks to @wadimk for
  the contribution of the double lines (#2680, #2682, #2723).
- **Automatic chart colours:** from six series or points on, the accent colours
  are varied in lightness as in Office; the parser no longer writes
  `fillSemanticFallbackIndices` and `lineSemanticFallbackIndices` (#2904).
  Outside pie and doughnut charts, `c:varyColors` colours single points only
  when the chart has one series (#2912). The "Monochromatic" palettes apply to
  chart extensions (#2731).
- **Chart legends, titles and labels:** legends, titles, axis labels and data
  labels of 2-D charts take the places, spacing and wrapping of Office (#2750,
  #2756, #2762, #2768, #2777, #2783, #2789, #2792, #2794, #2799, #2851, #2864,
  #2922).

### Performance

The times and memory below compare 0.91.2 with this release on generated files,
as medians in headless Chromium on Linux.

- **Opening:** a Word document with 50 pages of text opens in 4.82 instead of
  5.59 seconds, and drawing all its pages takes 764 instead of 899 ms. A
  workbook with 45,000 rows of five numbers opens in 239 instead of 290 ms, and
  a presentation with 100 slides in 261 instead of 321 ms.
- **Reloading:** a load can reuse the worker of a destroyed document, which
  saves starting a worker and compiling WebAssembly (#2529, #2556). Opened again
  directly after it was destroyed, the same Word document takes 3.93 instead of
  5.21 seconds and the same presentation 136 instead of 283 ms. DOC, XLS, PPT
  and OpenDocument files gain less or nothing. When a Word document is loaded
  again after an edit, most unchanged text paragraphs reuse their measurements
  for up to 30 seconds after the previous document is destroyed (#2725, #2755,
  #2888, #2969, #2989). A Word reload in main mode with `progressiveLayout` no
  longer waits for the previous document to finish its layout (#2544, #2597).
- **Slower than in 0.91.2:**
  - A Word document with a REF or PAGEREF field in every paragraph opens in 2.02
    instead of 1.59 seconds, because the page numbers are now computed (#3082).
  - A DOC file whose notes restart on each page opens in 12.7 instead of 5.2
    seconds. The numbers of its notes used to be wrong (#3068).
  - The first drawing of four pages with 200 equations takes 120 instead of 71
    ms; the document itself opens faster (see Equations).
  - Glows and soft edges take longer, because they are drawn as PowerPoint draws
    them (#3065): about 15 instead of 7 ms for a slide with twelve glows, and
    100 instead of 61 ms to draw a slide with 120 soft edges again.
- **Word layout:** tables without fields, notes or anchors are laid out once
  when the pages of a document need several passes, table layouts are copied
  less often, and European and Cyrillic text is segmented faster (#2703,
  #2704). Thanks to @azarenkovg for contributions to this (#2670, #2671,
  #2672). Very long words and unbroken chains of text no longer take time that
  grows with the square of their length (#2665, #2681, #2738).
- **Equations:** the picture of an equation is drawn with less work, and equal
  equations of a slide or sheet share one picture. A Word document converts and
  draws equal equations once (#3017, #3053). A document with 200 equations opens
  in 1.44 instead of 2.14 seconds.
- **Word documents with many footnotes:** a note is laid out once for each
  width, no longer for every page, and the search for the space of the notes
  does not repeat layouts. Documents with several columns gain most: one with 400
  footnotes in two columns opens in 13.6 instead of 20.0 seconds (#3058).
- **Paragraphs kept with the next one:** a paragraph that is tried on a page and
  then placed at the same position is measured once. Rounding could make it
  count as two positions (#3060).
- **Vertical text in Word:** the characters of vertical text are measured once
  per font and format instead of for every line and table that is tried, in
  browsers and in Node (#2973, #2979).
- **Excel charts:** a workbook with 30 charts opens in 240 instead of 379 ms, and
  switching to a sheet whose charts read other sheets is faster (#2138, #2509,
  #2729).
- **Excel cells:** painting a sheet builds each cell font once, measures fewer
  numbers and skips the right-to-left pass for texts that do not need it
  (#2987). Some sheets with charts take a little longer to repaint after a zoom.
  Rows without a stated height in a sheet with its own default height are now
  measured, once (#3028).
- **PPT pictures:** pictures with outlines are drawn in 85 instead of 171 ms in
  a test file.
- **Excel search and narrow Word columns:** searching a workbook with many
  number formats, showing many matches, and laying out Word tables with many
  narrow columns take less time (#3094).
- **Measuring with the drawn fonts:** without the built-in font metrics (see
  Changed), documents need more text measurements. To limit them, the text of
  slides, charts and Word documents is measured in whole runs instead of single
  characters, and the results are kept. The alternate font names of a Word
  document are requested together with its other fonts. With a font source, a
  document whose missing font names an alternate can load one more web font
  than before, so its first page can appear a little later (#2546, #2569,
  #2736, #2986, #2989, #2991).
- **Memory:** an open Word document keeps about 2 to 14 MB more, so that it opens
  again faster, and its kept measurements stay in memory for a while after
  `destroy()` (see Reloading). In Node, peak memory is lower.
- **Parsing:** Word, PowerPoint and ODP files are parsed a little faster (#3121).
- **Download size:** with gzip, the PowerPoint entry goes from 333 to 321 KiB,
  because the built-in font metrics are gone (#2512). New features outweigh that
  in the Excel entry, which grows from 338 to 344 KiB, the Word entry, from 652
  to 751 KiB, and the Node entry, from 672 to 771 KiB. The chart renderer, which
  loads on demand, grows from 121 to 150 KiB. The PowerPoint parser is about 7%
  and the Excel parser about 4% smaller (#2987, #2988, #3121), and the Word
  parser about 1% larger. The readers for ODP, ODS, ODT and PPT files are 23%,
  19%, 7% and 7% smaller. The npm package grows from 7.41 to 7.66 MB. The
  bundle-size page of the site has all numbers.

### Fixed: Word

- **Documents that did not open:** a document with a "next column" section
  followed by a continuous section on the same page opens; it used to fail with
  a `RangeError` (#2967). A tracked deletion that holds an inline drawing, or a
  text box in a footnote or endnote, no longer stops a document from opening
  (#3006). Documents also open when a table lies over the footnotes of the next
  column (#3013).
- **Line breaking:** the characters that cannot start or end a line follow
  tables per East Asian language and also apply across spaces (#2669). Lines do
  not break beside a no-break space or another no-break character (#2663,
  #2681). Breaks at hyphens and dashes depend on the compatibility settings
  (#2675). A change of colour, highlight or underline inside a word no longer
  affects breaks, kerning or justification (#2679), and no break is taken
  beside a curly quotation mark or before an ellipsis inside a word (#2570). A
  word of several runs that is wider than the line is broken instead of running
  past the margin (#2664), and very long condensed words no longer fail
  (#2662). Long URLs break only after hyphens, as other text does, and no
  longer after `/`, `?` or `&` (#3015). A `w:br` that stands directly in a
  paragraph, as some programs write it, breaks the line (#3015, #3020). With
  `w:wordWrap` off, Latin words break at any character. In compatibility mode
  15, a justified line can keep a hyphenated word up to one of its hyphens
  (#3024).
- **Fitting text to the line:** which spaces and full-width marks give way for
  the last word of a line, and in which order, follows the compatibility mode,
  the alignment, `w:kern` and the default East Asian font (#2557, #2629, #2724,
  #2747, #2773, #2775, #2778, #2787, #2793, #2821, #2831, #2869, #2903).
  Justified lines widen their spaces before other gaps (#2836, #2874, #2913,
  #2940). Closing marks can hang past the line end (#2791, #2814, #2832), also,
  below compatibility mode 15 and with an East Asian font as the default East
  Asian font of the document, the full stop or comma of a word with an accented
  letter or a curly apostrophe, which used to move to the next line (#3039).
  The full stop or comma of a Latin word can also hang in two more cases. Below
  mode 15 it hangs where compressed punctuation makes the room; on lines with
  only Latin text this needs such a default font. In mode 15, with such a
  default font, it hangs in a justified line whose narrowed spaces make the
  room. Below mode 15, spaces also give way on a `linesAndChars` grid, on lines
  with only Latin text again with such a default font (#3047). Lines end inside
  symbols of an East Asian font (#2812). The full stop, comma and middle dot of
  Korean text keep their width in justified lines (#2943). In a justified line
  with a tab, spaces before the last tab are no longer narrowed to fit another
  word, so the line ends as in Word and the text after the tab stays at its
  stop (#3001).
- **Lines wider than their space:** a centred or right-aligned line that is
  wider than its space, for example with a wide picture, starts at the edge of
  the text and runs out at its end only, as in Word. It used to run out at both
  sides or at the start. Right-to-left lines are unchanged (#3097).
- **Distributed lines of one character:** below compatibility mode 15, a
  distributed line that holds one character is centred. The character used to
  stand at the start of the line (#3098).
- **Spaces between scripts:** the automatic gap between East Asian and Latin
  text takes its width from the character before it (#2873, #2916). With
  `w:balanceSingleByteDoubleByteWidth`, a single space beside East Asian text
  is half a cell wide (#2808), and run spacing counts twice after a
  double-width character (#2623).
- **Line height:** lines on a document grid, lines with `atLeast` or
  proportional spacing, with raised or lowered text, with tabs, with floating
  anchors or with only a break take Word's height (#2684, #2707, #2782, #2800,
  #2816, #2843, #2844, #2850, #2924). Spaces no longer make a line higher than
  its text or its inline pictures, and superscript and subscript count with the
  full size of their run (#2981). One character that a font lacks no longer
  changes the height of the other lines of its run (#2956). A list label that
  is taller than its text raises its line on a document grid too (#2962). Web
  fonts split into Unicode ranges and East Asian fonts that the document does
  not describe are measured (#2776, #2788). Lines that mix Arabic, Hebrew, Thai
  or Devanagari with other scripts are measured with the fonts that draw them
  (#2523, #2526). Text with ideographic spaces keeps its line height in Chrome
  159 (#2858). Lines in fonts that the page or a font source loads are measured
  more exactly, so that a full page does not lose its last line to rounding
  (#3014). A `w:line` value with decimals is read. A line multiple such as 1.5
  no longer multiplies the height of an inline chart, and lines that hold only
  a thin drawing group keep their height (#3015). The line of an equation takes
  its height from the equation and its math font, as in Word (#3008). Below
  compatibility mode 15, `w:noLeading` leaves the line gap of the font out of
  the line height, also in DOC files (#3023). Lines with a VML horizontal rule
  take Word's height (#3024).
- **Character grid:** the cells of `snapToChars` and balanced `linesAndChars`
  grids take Word's widths, also in text boxes (#2830, #2845, #2915) and with
  web fonts that are loaded in parts (#2980).
- **Character grid in headers and footers:** the character grid of a section no
  longer changes the spacing of its headers and footers, as in Word.
  Right-aligned lines there stand at the margin again (#3069).
- **Line ends on a document grid:** one closing mark can hang past the end of a
  line, but no longer a pair such as `。）`. Spaces after a full line stay on
  that line instead of starting a new one. They are underlined, struck through
  or shaded only where the document asks for underlined trailing spaces
  (#3093).
- **Tabs, borders and decoration:** tabs whose stop lies at or past the end of
  the line are placed as in Word (#2887). Paragraph borders and fills end where
  Word ends them, and the space between two paragraphs of one box is painted
  (#2823, #2867). Backgrounds, strikes, thick underlines, raised text and
  change bars are corrected (#2689, #2710). Text of automatic colour turns
  white only on darker cell and paragraph shading than before (#3032).
- **Tabs beside pictures and text boxes:** in compatibility mode 15, a tab in
  the gap beside a floating object moves on together with the word after it
  when the gap cannot hold both. The text used to be squeezed into the
  following lines, which pushed the page down. In all modes, an anchored object
  before a tab no longer moves the tab to a line of its own (#3116).
- **Page ends:** the last line of a page or column is kept when only its extra
  line spacing or the free space of its grid cell does not fit, on pages
  without footnotes, also above a tall footer and in vertical sections (#2656,
  #2952, #2958, #2964). A paragraph with "keep with next" that does not fit is
  divided between the pages instead of moving whole with the paragraphs before
  it (#2949). In a document without a default paragraph style, as some programs
  generate them, a single line of a paragraph can stand alone at the end or
  start of a page, as in Word (#2983). An outline level alone no longer keeps a
  paragraph with the next one (#3015). An empty paragraph at the end of a
  document no longer opens an extra page where Word has none, and a floating
  object after the last page break of a paragraph stays on the page before the
  break (#3020). The first line of a paragraph with contextual spacing is no
  longer drawn over the last line of a full page. Paragraphs kept together that
  are longer than a page start on a new page and then fill the pages (#3029).
  The space after the last paragraph of a page must fit above the footnotes: in
  compatibility mode 15 above all footnotes of the page, before that only where
  the last lines of the paragraph, which stay together, refer to a footnote
  (#3032). An empty last paragraph of a section stays on the full page and no
  longer opens a page of its own, also with "keep with next", on a page with a
  footnote and before odd-page and even-page sections (#3034).
- **Spacing at the top of pages and sections:** a paragraph with inline
  pictures that moves to a new page starts at the top of the page, as text
  does. The space before the first paragraph of a continuous or next-page
  section, or of a column that starts in the middle of a page, is reduced by
  the space after the paragraph before it. The same applies to a paragraph with
  "page break before" where Word keeps its space before (#3033).
- **Pagination:** blank pages before odd-page and even-page sections follow the
  displayed page numbers (#2658). A paragraph with only a page break, or with
  spaces before one, takes the line it needs (#2617, #2661), and a paragraph
  continues correctly after a page or column break inside it (#2824). An
  equation, an underlined tab or a tab with a leader that stands alone before
  or after such a break no longer disappears (#3000). A section mark no longer
  opens an extra page or fails on a full page (#2564, #2566, #2572, #2683,
  #2885). A next-column section with another column count starts on the next
  page instead of dropping the rest of the document (#2620, #2641).
- **Sections that end with a floating drawing:** below compatibility mode 15, a
  paragraph that ends a section and holds only floating drawings takes no line
  before a continuous section. The next section starts in its place, as in
  Word, so a document can have fewer pages (#3081).
- **Empty paragraphs between sections:** an empty paragraph that is all its
  section shows keeps its line before a continuous section. In compatibility
  mode 15, so does an empty paragraph that ends a section below a table. The
  text after it used to stand one line too high, so a document can have one
  page more. Where the page has no room left, the paragraph still ends that
  page and the next section starts on the next one (#3102).
- **Tables across pages:** rows, header rows, merged cells and nested tables
  are split, moved, kept whole or cut according to the compatibility mode, and
  no longer fail to lay out (#2500, #2504, #2605, #2608, #2614, #2615, #2640,
  #2644, #2723, #2802, #2820, #2838, #2847, #2852, #2894, #2914, #2920). Header
  rows of a nested table are not repeated (#2611), and a repeated header row
  keeps the page number of its first page (#2606). Before compatibility mode
  15, a single line of a paragraph can stand alone where a table row is
  divided, except in header rows (#3020). A repeated header row that does not
  fit at the end of a page starts whole on the next page (#3026).
- **Minimum height of divided table rows:** each part of a row that is divided
  between pages has at least the minimum height that the file states. The parts
  after the first used to be as high as their content, so what follows the
  table stood too high. Rows with footnotes are laid out as before (#3125).
- **Tables in balanced columns:** before a continuous section, the rows of a
  table are divided over the columns as in Word in more cases. The first
  columns used to hold too few rows and the last one too many (#3144).
- **Tall rows of floating tables:** a row of a floating table that is taller
  than a page continues on the next pages. Its lines used to be printed twice
  or lost. A row that Word keeps whole moves to the next page and, as in Word,
  loses the lines that do not fit there: before compatibility mode 15 a row
  with `w:cantSplit`, a minimum height or an exact height, and in mode 15 only
  one with an exact height (#3083).
- **Merged cells of floating tables:** a floating table whose merged cells do
  not fit on the page is cut between its rows, like a table in the text. It
  used to move to the next page as a whole. In compatibility mode 15, "Allow
  row to break across pages" has no effect in a floating table, as in Word
  (#3084).
- **Cells with nested floating tables:** a paragraph beside a nested floating
  table goes on correctly on the next page. Some of these documents did not
  open, and in others lines of the paragraph were lost. Paragraphs in cells
  whose page number fields change their length from page to page go on correctly
  as well (#3150).
- **Tables that continue in a column of another width:** the text of a cell goes
  on where it was cut, in lines of the new width, also right-to-left text. Words
  used to be lost or printed twice, or the document did not open (#3165, #3168).
- **Floating tables placed from the margin or the page:** in sections with
  several columns, a table that does not fit on the page continues on the next
  page. Its parts used to be printed over one another. Such documents can have
  more pages (#3165).
- **Documents with values out of range:** a reference to a footnote that the
  file does not hold, margins or columns beyond the edge of the page, negative
  space after a paragraph, negative frame sizes, a drawing without a position,
  and a group of drawings without a width or height no longer keep a document
  from opening. In all formats, neither does a corner limit of 0 of a line
  (#3158, #3165).
- **Floating tables that move to the next page:** a floating table of which no
  row fits on the page keeps its distance from its paragraph on the next page.
  It used to start at the top of the text there (#3085).
- **Table widths and cells:** grid columns without a width take the width the
  table leaves (#2559), a table wider than the text keeps its width (#2863),
  and AutoFit columns measure tabs, indents, lists and marks beside words
  (#2779, #2895). Rows that repeat the properties of the table lay out (#2861).
  `w:contextualSpacing` applies across cell edges (#2795), and before
  compatibility mode 15, documents that ask for it with
  `w:allowSpaceOfSameStyleInTable` keep the space between paragraphs of one
  style in cells (#2948). Rotated cells take Word's row and column sizes and
  keep their pictures upright (#2685, #2746, #2770, #2772). The minimum height
  of a row applies inside its cell margins, so rows with such margins are
  higher. Before compatibility mode 15, a table whose cells state a start
  margin hangs into the page margin as it does with a left margin (#3013).
  Double, triple and thin/thick borders take the room of all their lines, and
  corner cells take the borders that the table style gives their row. Before
  compatibility mode 15, a percentage width includes the outer cell margins
  (#3024). All cells of a row share its largest top and bottom margins, so
  their texts start at the same height (#3029). A `w:start` margin is the left
  margin of the cell in right-to-left tables too (#3032).
- **Pictures and floating objects:** lines beside square-wrapped pictures and
  below floating tables, floating tables that must not overlap, and body text
  beside positioned tables in headers and footers are placed as in Word (#2687,
  #2688, #2690, #2761, #2780, #2857). Where a picture has text on both sides,
  the left part of a justified line stays in its own space; it could run under
  the picture (#3002). Before compatibility mode 15, positioned tables hang
  into the margin by one cell margin, and empty paragraphs beside them stand
  where Word puts them (#3020, #3021). A VML shape whose `w10:wrap` names no
  type no longer pushes the text aside (#3015). The size of a picture tile
  follows the resolution of the picture and no longer the `dpi` value of the
  fill, also in charts (#3022).
- **Inline pictures as wide as their line:** a picture that is wider than the
  rest of its line by less than a twentieth of a point stays on the line, as in
  Word. It used to move to the next line with everything after it (#3140).
- **Inline pictures beside square-wrapped drawings:** before compatibility mode
  15, a picture that is wider than the gap beside the drawing stays in the gap,
  as in Word. It used to move below the drawing. In every mode, a drawing that
  is anchored in front of such a picture no longer takes a line of its own
  (#3141).
- **Pictures at the page end on a document grid:** the last line of a page may
  reach into the bottom margin with half of the spare room of its grid cells
  also when it holds an inline picture or shape, and so may a paragraph that
  holds only anchored drawings. They used to move to the next page (#3143).
- **Height of lines with pictures on a document grid:** a line whose height
  comes from an inline picture takes whole cells of the grid, as in Word, also
  where the picture is raised or the line spacing is "at least". What follows
  such a line can move, and page breaks with it (#3165).
- **Lines with low pictures:** a line that holds only an inline picture lower
  than the text is at least as high as one line of text. Some of these lines
  used to be too low or too high, which moved what follows (#3161).
- **Lines of an exact height beside a drawing:** the text stands at the same
  height in the line as without the drawing. It used to be centred in the line,
  far too high in very tall lines (#3163).
- **Space below floating objects:** in compatibility modes 11 and 12 and in
  documents that state no mode, the space before a paragraph is kept below a
  floating object, as in modes 14 and 15 (#3068).
- **Drawings in headers:** text in a header stands beside or below a drawing
  with text wrapping as in Word, and the body starts below a drawing that
  leaves no room beside it. The place depends on the compatibility mode. Header
  or body text used to stand in the wrong place in such documents (#3134).
- **Outlines of pictures:** the line of a picture is drawn, around the picture
  as in Word. It used to be missing (#3148).
- **Shapes of pictures:** a picture that Word cut to a shape, such as an
  ellipse or a rounded rectangle, is cut to it, and its line follows that
  shape. The whole rectangle used to be drawn. Pictures with soft edges still
  have hard ones (#3159).
- **Old Word shapes (VML):** VML shapes, as older Word files hold them, are
  stacked with all other shapes and pictures of the page by their `z-index`.
  Many of them used to lie below every picture, so that labels over a picture
  were hidden (#3149). Shapes that are turned by a fraction of a degree are
  turned, curved arrows, braces, smileys and scrolls have their outline, and
  colours such as `#rgb`, `rgb(r,g,b)` and `buttonFace` are read (#3151).
  Shapes behind the text stand at their paragraph, where some used to stand too
  high on the page (#3149).
- **Arcs, shadows and WordArt in old Word shapes (VML):** arcs with their own
  end angle no longer disappear, and a shadow is drawn only where the shape
  turns it on, as in Word. In Node, WordArt has its outline (#3160).
- **Upright text in turned shapes:** text that stays upright in a shape turned
  by 90 or 270 degrees is laid out in the box that the turned shape covers on
  the page. It used to be set in the box before the turn, in a narrow column
  that could run off the page (#3152).
- **Footnotes:** footnotes in rows and lines below tall headers paginate
  without failing (#2651, #2652, #2723), and a `w:keepLines` paragraph with
  several footnotes in columns lays out (#2654). Columns above a continuous
  section are balanced by their own text on pages with footnotes, so they no
  longer come out uneven (#2968). A footnote paragraph that continues on the
  next page leaves at least two lines on each page unless its widow control is
  off (#3013). The rest of a footnote is printed before any section that starts
  on a new page, in all compatibility modes and column layouts, except in
  vertical text (#3029). A footnote that continues on the next page ends the
  text of its page, and a page break alone in its paragraph, or a new-page
  section after a continuous one, starts after the rest of the footnote.
  Several footnotes of one line or table row that do not fit on the page
  continue on the next pages instead of running past the page end. They are
  printed in the order of their references, and a later one waits until the one
  before it ends. Long footnotes with a page number field no longer keep a
  document from opening. Pages with long footnotes that hold pictures or
  equations no longer exceed the work limit, which kept some documents from
  opening (#3032). A footnote or endnote separator is used only when
  `settings.xml` lists it, as in Word; otherwise one single-spaced line of the
  Normal font holds the default separator (#3043). Footnotes that no page can
  hold together keep all their text: the table row is divided, the note
  continues on the next page, or a page is added. Such text used to be lost, or
  the document did not open (#3013, #3051). A note is not printed twice when
  its reference moves to the next page, and the notes of a repeated header row
  are printed once. A note that is set in several columns is balanced between
  them, so lines of the text can stay on a page that they used to leave
  (#3058). A page number in a footnote or endnote is that of the page with its
  reference (#3051).
- **Footnotes in table rows:** when the footnote of a table row does not fit on
  the page, the line with the reference and the start of the note stay there,
  and what stands below that line continues on the next page, as in Word. The
  whole row used to move. Before compatibility mode 15, the line also stays
  where only its note has no room; the note then starts on the next page. Rows
  that may not be divided and rows of an exact height stay whole. In
  compatibility mode 15, pages with several columns are laid out as before
  (#3059).
- **Footnotes beside positioned tables:** many documents that combine footnotes
  with positioned tables, several columns or rows taller than a page used to
  fail to open and now open. A row taller than a page is no longer printed
  twice. On pages with several columns, text keeps clear of a table positioned
  from the page or the margins in another column, so page counts can change
  (#3061).
- **Footnotes of positioned tables in columns:** on pages with several columns,
  the footnotes of positioned tables are printed once, and the rows leave room
  for them. The notes could be printed twice, text could be lost, and some of
  these documents did not open (#3162). Before compatibility mode 15, such a
  footnote, and that of a floating table placed at its paragraph, is not divided
  between pages where the page has room for it, as in Word. The lines of the row
  that do not fit above it continue on the next page (#3162, #3165).
- **Upright text in tables of footnotes:** upright text in a row that continues
  in the footnotes of the next page is laid out for the part of the row on each
  page. It used to be cut off at the edge of the cell (#3139).
- **Vertical sections:** upright tables no longer push the following text away,
  and footnotes and endnotes are placed around them (#2361, #2409, #2465,
  #2510, #2515). List labels are drawn like the text of their line: East Asian
  labels stand upright, other labels and symbol-font text are turned and
  centred, and a larger label widens its line (#2965, #2970). Embedded fonts
  use their vertical glyphs in Firefox (#2517). Punctuation in vertical text is
  compressed only where the line needs the room (#3024). Inline pictures are
  centred on their line, as in Word, also in table cells and text boxes with
  upright vertical text. They used to stand beside its middle (#3165, #3168).
- **Text boxes and ruby:** text boxes with `wrap="none"` are not wrapped at the
  box (#2599), and insets start inside an outline that is not painted (#2856).
  `rightVertical` ruby is set as a column to the right of the base, with Word's
  width (#2452, #2508, #2514, #2745). The total number of pages in a text box
  of a header or footer is shown; it used to be 1 (#3015). Rectangular text
  boxes with `wrap="none"` are as wide as their text. Text in other shapes uses
  the text rectangle of the shape, and a vertical flip of the shape turns its
  text (#3024).
- **Line height with ruby:** only the line that holds the ruby text is raised.
  All lines of the paragraph used to be as high as the tallest one (#3104).
- **Lowered drop caps:** the text beside a drop cap that is lowered or raised
  starts where it would without the drop cap. The lowering used to push the
  paragraph and everything after it down, so page breaks after such a drop cap
  can move (#3090).
- **Drop caps in the margin and at page ends:** a drop cap in the margin stands
  beside the text. In files saved by Word, which place it relative to the page,
  it used to be drawn off the page (#3108). In compatibility mode 15, a drop
  cap moves to the next column or page together with its paragraph and no
  longer stays behind alone (#3130). In sections with several columns, a drop
  cap anchored to the margin stands in its own column and no longer over the
  first one (#3119). Before compatibility mode 15, a paragraph whose lines are
  kept together and that is longer than its drop cap starts below it (#3118).
- **Right-to-left text:** the digits and symbols of `w:rtl` runs are ordered as
  in Word (#2866), a space at the end of a line stands where Word puts it
  (#2939), and `w:rtl` and `w:cs` runs take their size from `w:szCs` (#2860).
  Arabic, Syriac and N'Ko text with character spacing is painted at the
  positions it was laid out with (#1981, #2698).
- **Styles, lists and frames:** the style named Normal applies when no style is
  marked as default (#2567). List levels are found by their declared level
  (#2633, #2638), a level's frame applies (#2637) and a hidden list number is
  not drawn (#2647, #2648). A style that resets a frame removes it (#2618,
  #2626). The space of a paragraph border set to `none` is kept (#2655). A list
  level without indents no longer gets an invented one (#3015). Lists that
  refer to a numbering style (`w:numStyleLink`) show their numbers. Where both
  a style and its list level state indents, the indents of the style that
  selects the list, and of styles based on it, apply, but those of the styles
  it is based on do not (#3020). A style that switches numbering off keeps its
  own indents (#3021). A frame without a vertical anchor is placed from the top
  margin, and before compatibility mode 15 a frame without a vertical offset
  stands at its paragraph (#3024).
- **List numbers and custom tab stops:** the text after a list number that ends
  inside its hanging indent starts at a custom tab stop that lies before the
  indent. With `w:doNotUseIndentAsNumberingTabStop`, before compatibility mode
  15, it goes to the next custom stop also past the indent, or else to the next
  automatic stop before it (#3068).
- **Page numbers and headings in fields:** PAGEREF fields, as in tables of
  contents, show the page on which the library places the bookmark, and
  STYLEREF fields in headers and footers show the heading that applies to each
  page. Both used to show the text stored in the file. That text stays where
  the result cannot be computed, as for an unknown bookmark, for a bookmark in
  a paragraph that continues on the next page and for STYLEREF in the body, in
  locked fields (`w:fldLock`), and in Markdown and DOC files (#3082, #3169).
- **Restarted page numbers:** when a continuous section restarts the page
  numbers and begins with a page break, the restart counts from the page of the
  break. It used to come one page late, and an odd-page or even-page section
  after it could get an empty page (#3092).
- **Paragraph ids:** `paragraphId` is present again for documents saved by
  Word; it was missing since 0.75.0. Thanks to @jamestkelly (#2697, #2699).
- **Comments and search:** `goToComment` with a `pageIndex` waits for the
  layout while a document is still loading, also when the page is there but the
  comment is not yet; it used to return `false` (#2700). A comment in a
  paragraph with a page or column break, or after a page-break hint that Word
  saved, is placed at its own text; it used to have no place or a wrong one
  (#3000). Search finds letters inside a glyph that is partly cut off (#2360,
  #2700).
- **Progressive loading in a worker:** `load()` rejects instead of waiting
  forever when the fallback to the main thread fails. Thanks to @azarenkovg
  for the contribution (#2673).

### Fixed: Excel

- **Excel numbers:** General sections with literal text are shortened to the
  column, and numbers under the text format show as General (#2604), aligned to
  the left (#2742). The space that a number format reserves with `_`, as
  accounting formats do, is as wide as the character it names, also for text
  (#3012). `#` marks are centred in the cell and no longer disappear when the
  page is zoomed out (#2613, #2639, #2742). A number format such as `0.` or
  `0.##` keeps its decimal point where no decimals follow; in ODS files, a
  point before optional decimals is left out. Cells with the built-in
  accounting formats 41 and 43 are formatted also where the file does not
  contain the format code. In a column too narrow for one `#`, only a number in
  General format keeps a character; a number in another format is left out
  (#3028).
- **Excel built-in currency, accounting and fraction formats:** cells, linked
  chart axes and the data labels of bar and pie charts show the built-in
  formats 5 to 8, 12, 13 and 41 to 44 also where the file does not contain the
  format code. The currency formats then use `$`, whatever the regional format,
  which changes only the separators. Zero under a fraction format shows as 0
  instead of a blank cell (#3071).
- **Excel wrapped text:** a wrapped line no longer starts with the space at
  which the text was divided. Some texts need fewer lines, so rows without a
  stated height can be lower (#3074).
- **Excel cells:** indents take three spaces of the default font and also apply
  to right-aligned cells, "Shrink to fit" is corrected, percentile thresholds
  interpolate, and data bars take Excel's gradient (#2742). A merged cell keeps
  its icon when its first cell is scrolled out of view (#2604). Double borders
  are sharp, underlines and strikes are at least one device pixel wide, and
  superscripts and subscripts stand at the height Excel gives them (#3012). A
  row without a stated height is fitted to its content also where the sheet
  sets a default row height (#3028).
- **Excel conditional formats:** each icon set is drawn with its own shapes,
  such as flags, symbols, ratings and quarters; most sets used to be discs or
  triangles. Data bars and icon sets that hide the value of the cell do so,
  also in XLS and ODS files. A conditional format can remove a border of the
  cell (#3012). Icons take the size, place and colours of Excel, and a number
  beside an icon uses all the width that the icon leaves. Data bars run
  between the shortest and the longest length of their rule, which are 10% and
  90% where the file does not state them. A border that a rule sets or removes
  replaces the borders of both cells at that edge; in ODS files, a border that
  a rule sets is drawn only where it is the thicker one (#3028).
- **Excel character escapes:** `_xHHHH_` escapes such as `_x000D_`, which some
  programs write into cell texts, are read as the characters they stand for
  instead of being shown. This also applies to comments, names, number formats
  and the texts of charts (#2985, #2992).
- **Excel stacked text:** in a cell with stacked text and Wrap Text, a line
  feed starts a new column, from right to left. It used to take a place in the
  single column, so that the first and last characters were cut off. Automatic
  row heights follow the columns (#2984, #2993, #2998).
- **Excel files:** workbooks without a styles part open (#2931), and styles and
  shared strings are found under any part name (#2934).
- **Workbooks of Apache POI's streaming writer:** files written with
  `SXSSFWorkbook` of Apache POI 5.0.0 or later open, also those with the ZIP64
  mode `AlwaysWithCompatibility`. They used to be rejected as not being an
  Office Open XML document (#3073).
- **Excel objects in absolute anchors and text of shapes:** shapes, groups and
  pictures in an `xdr:absoluteAnchor` are drawn; only charts were. Text in
  shapes and text boxes follows the overflow settings of the file, which can cut
  it at whole lines or end it with an ellipsis. Hanging indents, right-to-left
  and justified lines, fields and empty paragraphs are laid out as in Excel
  (#3066). The charset of a font chooses the fallback font where the font is
  not installed (#3181).
- **Excel shapes and slicers:** text in flipped shapes is no longer mirrored
  (#2646), and symbol characters in a slicer header use the header's size and
  weight (#2522). Text stands in the text rectangle of a preset shape, also
  when the shape is flipped (#3027). Text that names no font takes the font of
  the workbook theme that its shape refers to, as in Excel. It used to be drawn
  in Calibri, whatever the theme (#3167).

### Fixed: PowerPoint

- **PowerPoint text:** a shape filled with a picture keeps its text, also in
  the MCP server's slide structure and search (#2619, #2624). Text in custom
  and preset shapes is laid out in the text rectangle of the shape, which
  follows a flipped shape (#2634, #2645, #3010). Lines in web fonts that are
  split into Unicode ranges take their position from the font, and the
  character spacing of one run no longer spreads to the text after it (#2945).
  Text shrunk by autofit takes whole point sizes and the reduced line spacing
  of PowerPoint. Titles and subtitles of title slides inherit their anchor and
  insets from the master, the insets of vertical text stay on the sides of the
  shape, and a tab in a hanging paragraph first stops at the left margin
  (#3010). Letter spacing follows each character, also between runs and at the
  end of centred and right-aligned lines (#3027).
- **PowerPoint lists and alignment:** list markers stand at their indent and
  never outside the text box, and centred and right-aligned lines keep their
  marker. Right-to-left paragraphs measure margins and indents from the right.
  Spaces at the end of a wrapped line no longer shift centred and right-aligned
  text, also in Excel shapes. The left margin is a tab stop beside the stops of
  the file, and insets larger than the shape no longer make the text disappear
  or move it out of place (#3022).
- **PowerPoint list numbers:** a bullet or a paragraph without a marker on a
  deeper level no longer makes the numbers of the levels above start again. A
  list starts again after a change of its number scheme or start value, and when
  its level comes back after a number of a higher level. Lists with letters
  continue after Z with AA, BB and so on, and circled, East Asian, Arabic,
  Hebrew, Thai and Hindi numbers are written in their own characters. All of
  these used to be plain digits. PPT files count in the same way (#3157).
- **PowerPoint text wider than its box:** in a right-aligned paragraph, a
  character that is wider than its text box, where the box wraps its text,
  starts at the left edge of the box and no longer outside it (#3062).
- **PowerPoint text columns:** each column is filled to the foot of the text
  box before the next one starts. The lines used to be divided evenly over the
  columns. If the text does not fit, the columns grow by as little as holds it
  (#3091).
- **PowerPoint lines with symbols:** a character of a symbol font, such as the
  arrow that PowerPoint writes for `-->`, counts for the height of its line
  with the size of that font. In a box that grows with its text, such a
  character used to move all lines up (#3095).
- **PowerPoint shapes and text boxes without height:** a shape with text whose
  height is 0 keeps that height, and its text stands around that line as in
  PowerPoint. Its outline used to be a tall box, and centred text stood too low
  (#3129). Text at the bottom of such a box used to stand up to about 16 pt too
  high, depending on the insets (#3120).
- **SmartArt text:** a line of SmartArt text has the natural height of its
  font, as in PowerPoint, and no longer 1.2 times the font size. Text of
  several lines used to drift upward (#3080). Where neither the font nor a
  substitute that a font source declares for it is available, lines keep 1.2
  times the size (#3131).
- **PowerPoint table fills:** the fills of neighbouring table cells meet
  without a gap. What lies behind the table used to show through as thin lines
  between the columns (#3122).
- **PowerPoint vertical table text:** in cells with East Asian or Mongolian
  vertical text, digits stand upright, two side by side, and are no longer
  turned (#3138).
- **PowerPoint placeholders:** a property that the layout placeholder of a slide
  placeholder does not state, such as the vertical anchor, bold or the
  alignment, comes from the master. It used to come from the first layout
  placeholder of the same type, so text could be bold or in the middle instead
  of at the top (#3075).
- **List levels in PowerPoint:** alignment, text direction, bold, italic,
  capitals and reflection of deeper list levels come from the style of that
  level. They used to come from the first level, and a text direction in a list
  style was not read. Text boxes and shapes take these properties from the
  default text style of the presentation too (#3105).
- **PowerPoint slide backgrounds:** a background picture in SVG is drawn sharp
  also when the file states a small size for it (#3073).
- **PowerPoint fills, pictures and links:** tiled picture fills repeat instead
  of being stretched. Strongly saturated theme colours, such as those of the
  Office 2007 theme, are corrected. A picture in a placeholder keeps the shape,
  outline and effects of the layout. Links take the link colour of the theme
  unless the file asks for the colour of the text (#3010).
- **Pictures that reach beyond their PowerPoint shape:** a stretched picture
  fill with negative insets is cut off at the shape. It used to be squeezed
  into it (#3124).
- **Outlines of PowerPoint pictures:** the line of a picture without a bevel is
  drawn wholly outside the picture. Half of it used to cover the picture.
  Pictures in ODP and PPT files follow the same rule (#3135).
- **PowerPoint double and triple connectors:** the slide shows between the
  lines of such a connector. The connector used to erase what lies under it
  (#3068).

### Fixed: lines, effects and pictures in several formats

- **Dashed lines in all formats:** the preset dashes of shapes, connectors,
  PowerPoint table borders and charts have the lengths that Office uses. Most
  of them were too long. Dashes with round or square caps no longer run
  together. Update image baselines that contain dashed lines (#3128).
- **Corners of lines in all formats:** the outlines of shapes and the lines of
  classic charts have round corners where neither the line nor its theme states
  a corner, as in Office. They used to be sharp. Newer chart types such as
  waterfall, funnel and treemap keep sharp corners, also as in Office. The
  outlines of old Word shapes (VML) are round too, except for rectangles, and
  shapes in ODS files take the corner that the file states. The tip of a very
  sharp corner is cut off a little earlier where the file states no limit
  (#3147).
- **Gradients in all formats:** gradients of two colours blend as in Office, on
  slides, in Word, Excel and charts, and also along a path. OpenDocument files
  keep an even blend, as in LibreOffice. On slides, a gradient line spans the
  width of its stroke, and arrowheads continue the gradient. A saturation
  offset (`a:satOff`) can go past full saturation, as in Office (#3010, #3027).
- **Shadows, glows and soft edges:** the effects have the size that PowerPoint
  gives them. Outer shadows of shapes and pictures spread up to three times too
  far, inner shadows lay on the opposite edge, glows had no solid part, and
  objects with a soft edge came out too large (#3065).
- **Inner shadows:** an inner shadow in a shape, picture or chart falls on the
  fill only. The outline is painted over the shadow and is no longer shaded,
  and an outline without a fill has no inner shadow, as in PowerPoint (#3132).
- **Combining characters:** in PowerPoint and Excel shapes, a combining mark or
  emoji sequence split over several runs is no longer broken apart (#2534,
  #2598).
- **Images:** equation previews in WMF keep `=`, `+` and Greek letters when
  the font has the default character set (#2622, #2627), EMF text takes the
  width that the file gives (#2524), and symbol text in EMF and WMF pictures is
  drawn in Node (#2708). WMF pictures with very complex clip regions stop at
  the decoded-image limit (#2876), and pictures with very many objects load
  faster (#2884).
- **WMF pictures:** pictures that Office converted from an EMF are drawn; many
  of them, such as pasted worksheets, equations and diagrams, stayed empty or
  lost their text. Block transfers that fill an area or copy a bitmap are drawn
  too (#3063).

- **EMF and WMF text in a symbol font that is missing:** its characters are
  taken from the font that Windows puts in its place, Symbol for a roman font
  and Wingdings for most others. They used to be boxes in EMF pictures, and
  always came from Symbol in WMF pictures (#3177).

### Fixed: equations

- **Equations in Word, PowerPoint and Excel:** tall brackets, braces, long bars
  and arrows are drawn without gaps or excess length. The parts of an equation
  can differ in size and colour; the whole equation used to have one size and
  the colour of its first coloured part. Skewed and linear fractions,
  separators, accents, limits, matrices and equation arrays follow the
  properties in the file and the spacing of the math font, and text inside an
  equation keeps its spaces and hyphens (#3008). Fractions and sums keep their
  full size in the cells of a display equation and are smaller in running text,
  where the limits of integrals stand beside the sign. Normal text in an
  equation can be bold or italic. The overline of an accent stands at the
  height of the math font's own; it was too high. Thin lines of small
  equations, such as fraction bars and overlines, no longer vanish on screens
  with a pixel ratio of 1 (#3030). The numerator and denominator of a fraction
  in a line of text stand as far apart as the math font says; they were too
  close together (#3044).
- **Sizes and spaces in equations:** a fraction bar is as wide as its widest
  part, and thin spaces stand beside fractions, sums, functions and tall
  brackets, as in Office. A fraction beside an operator takes less room than
  before. Rows of an equation array without alignment points are centred, and
  the letter spacing of equation text applies in PowerPoint and Excel. In Word,
  the fraction bars, roots and brackets of an equation share the size of its
  first text or part (#3067).
- **Commas in numbers of equations:** a comma between two digits belongs to the
  number and has no space after it, as in PowerPoint. This applies to all
  formats (#3146).
- **Word equations:** an equation alone in its paragraph is a centred display
  equation, also when the file does not mark it as one. Equations behind a
  centred, right or decimal tab, as in numbered equations, are drawn; they used
  to be missing. A line break in an equation starts a new line. Manual breaks
  of an equation take effect only where the equation does not fit in its line,
  and a display equation wider than its line starts at the left edge (#3030).
- **Indents of Word equations:** a display equation stands between the left and
  the right indent of its paragraph; the first-line or hanging indent no longer
  moves it (#3072).
- **Equations in PowerPoint and Excel shapes:** an equation is a display
  equation only when it stands alone on its line, also when the file does not
  mark it as one; beside text it stays in the line of the text. A display
  equation is no longer preceded or followed by an empty line, a tall equation
  no longer crosses the next line, and the line of an equation has the height
  that Office gives it (#3008, #3038, #3046). Fraction bars, roots and brackets
  share one size, the first that the equation states. Their colour is the one
  that the file gives them, or else that of the text before them in the
  equation (#3030, #3044, #3056).
- **PowerPoint equations:** rendering one slide with different `math` options
  no longer mixes their results (#2882). An equation breaks at its manual
  breaks (#3008). Display equations follow their own alignment and are centred
  without one, whatever the alignment of the paragraph (#3030); an equation
  beside a list marker is aligned like text (#3042). Several equations in one
  `m:oMathPara` start at the same place unless `m:jc` says otherwise, and the
  Markdown export puts them on separate lines. Table rows grow for their
  equations, which used to run into the next row (#3038). An equation no longer
  changes the height of the other lines of its text box (#3030). The letter
  spacing of a text before an equation stands between the two (#3042).
- **Excel equations:** an equation without a size has the default size, not
  that of the text before it (#3046).

### Fixed: charts

- **Value axes:** automatic ranges, steps and units follow Office, also for log
  axes, percent axes, one authored bound, low charts and deleted axes (#2694,
  #2757, #2801, #2806, #2840, #2849, #2862). Axes cross at the authored value
  or at the other axis' maximum (#2616, #2625, #2692, #2730), and series, lines
  and labels are cut or kept at the axis bounds (#2760, #2764, #2879). Labels
  that are wider than the chart no longer keep it from being drawn (#2635,
  #2642). A deleted value axis keeps the gridlines that the file states
  (#3028).
- **Category labels:** each label takes the number format of its own cell;
  those of a date axis share the format of the source (#2826, #2855). Dense
  labels are thinned out, turned or shortened as in Office, and several levels
  are drawn also for horizontal bars (#2748, #2839, #2854, #2893, #2897).
- **Legends:** legends at the top or bottom keep all their rows, and the keys
  of small legends no longer overlap (#2631, #2632, #2643). In a chart with a
  second pair of axes, areas come first, then columns, then lines (#2759).
  Trendlines are listed after all series, and a deleted legend entry removes
  the right one (#2996). The legend shows the marker symbol that the chart
  gives a series automatically (#3012).
- **Legends moved by hand:** a legend with a stored place no longer pushes the
  automatic plot area of a bar or column chart down. As in Office, the plot
  keeps its place, and a legend that was dragged onto it overlaps it (#3089).
- **Titles:** a title over a filled frame keeps its text colour, and frames
  stay clear of their text (#2691, #2711). The value axis title of horizontal
  bars is placed on the right axis (#2790). Titles of surface charts, 3-D
  charts and chart extensions stand where Office puts them, and long titles of
  chart extensions wrap. A title of a chart without a chart style shows its
  frame (#3012). A title whose text states no size or weight takes the defaults
  of its paragraph, and regular 18 pt without any (#3028).
- **Automatic titles:** a title that the file leaves without a text used to be
  blank in charts with several series and in chart extensions, and now shows
  "Chart Title". A chart without a title element shows the name of its only
  series if the file sets `c:autoTitleDeleted` to 0. A pie chart shows the name
  of its first series in both cases. The words "Chart Title" are always
  English, because the file does not record a language (#3018).
- **Places of titles:** a chart title or axis title that was moved by hand
  stands where Office puts it. It used to be 3 pt too far left and slightly too
  high. The lines of a wrapped title are centred without the space at the line
  break (#3114).
- **Data labels:** the order and separators of their parts, moved labels,
  percentage formats and scaling commas follow Office (#2758, #2765, #2837,
  #2890). Optional digits of a number format are no longer filled with zeros in
  charts: `#` shows nothing and `?` a space. As in Excel, the decimal point
  stays, so `0.##` shows 1 as "1." and not as "1.00". In OpenDocument files the
  point is left out too (#3012, #3018, #3028).
- **Pies, doughnuts and radar charts:** circles, rings, pie-of-pie and
  bar-of-pie plots and radar rings take Office's sizes, and radar charts with
  one or two categories are drawn (#2722, #2798, #2815, #2878).
- **Vertical category labels:** labels below or above the plot whose text
  direction is set to vertical are turned by 90 degrees. They used to stay
  horizontal. Stacked upright characters are drawn turned as well (#3179).
- **Charts with more than 10,000 points:** such a chart shows a note in its
  frame, and no longer keeps its page, sheet or slide from being drawn (#3094).
- **Bubble sizes:** the largest bubble of a chart follows the size of the chart
  without its title and legend, as in Office, and no longer that of the plot
  area. Most bubbles get larger, above all beside long axis labels (#3077).
- **Chart extensions (`@silurus/ooxml/chart-ex`):** the boxes of a box plot
  take Office's width, and boxes without categories share one category labelled
  1. Sunburst rings start with the largest part and have Office's size and
  hole, and treemap banners have room for their text. Waterfall and funnel
  points without a category are numbered (#3012). The category labels of a
  funnel keep their own font (#3008).
- **Waterfall labels:** data labels outside the bars of a waterfall chart stand
  closer to their bars, at the text inset that the file gives, as in Excel
  (#3078). A label without enough room beyond its bar stays inside the plot. It
  used to be drawn across the axis and over the category names (#3110).
- **Text boxes in charts:** italic text is drawn in italics, and lines wrap as
  in shapes (#3012).
- **Lines, ticks and error bars:** gradient and pattern lines on axes and
  gridlines, which were missing, are drawn in one colour, and ticks, error
  bars, up/down bars, the chart outline and data-table columns are corrected
  (#2693, #2712, #2713, #2714, #2716, #2717, #2718, #2721). Axis lines and
  gridlines without a stated colour are grey in charts of Office 2007 and in
  charts that name a chart style in the form of Office 2010 (`c14:style`).
  Automatic line markers use nine shapes in the order of Excel and grow with
  the line (#3028).
- **Markers and up/down bars:** in line charts with up/down bars, the markers
  of a series whose line is hidden are drawn above the bars. The bars used to
  cover them, also in stock charts of XLS files (#3086).
- **3-D charts (`threeD` option):** the box, its angle and depth, the walls,
  pies and the legend stand where Excel draws them. Line and area charts draw
  their series axis. Axis labels are placed and turned by the slope of their
  axis, long series names are shortened, and names that would overlap are left
  out. A picture on a wall or floor that is seen nearly edge-on, such as a
  stacked picture in a chart seen from almost above, no longer keeps the page,
  sheet or slide from being drawn (#3025).
- **Stacked areas:** where values are negative, each area starts at the sum of
  all areas before it, as in Office. Positive and negative values used to be
  stacked separately (#2996).

### Fixed: DOC, XLS and PPT (experimental)

- **DOC, XLS and PPT files that used to be rejected:** many more files open
  (#2263). The readers skip or approximate a structure they do not support in
  more cases, and accept more files written by other programs (#2538, #2547,
  #2553, #2558, #2560, #2561, #2568, #2571, #2573, #2574, #2584, #2585, #2628,
  #2715, #2740, #2751). Thanks to @azarenkovg (#2519, #2520, #2521) and @wadimk
  (#2628) for contributions.
- **Files saved by LibreOffice as DOC, XLS or PPT:** many of them used to be
  rejected and now open. Shape properties and drawings that the readers cannot
  map, and conditional formats, data validations and defined names whose
  formula cannot be read, are left out. Charts and equations stored as inline
  objects in DOC files show as pictures, and shapes without a type in PPT files
  keep their text (#3049, #3052).
- **DOC, XLS and PPT block arrows:** arrows keep the shape that the file gives
  them; some were drawn as the default arrow (#3052).
- **DOC:** run effects, floating tables in headers, contour wrapping around
  pictures and groups, inline drawing groups, text boxes without wrapping and
  paragraph frames without an anchor are drawn (#2549, #2575, #2577, #2578,
  #2580, #2581, #2588, #2565, #2628). Even pages use mirrored margins where the
  file asks for them. List paragraphs and numbered headings keep their own
  spacing, a style that selects a list keeps its indents, and note marks take
  the size and position that the file gives them (#3009). List paragraphs take
  nothing from the style that their list level is linked to, and text keeps
  clear of the outline of a shape (#3023). Text boxes and drawings are measured
  from the page, margin or text that the file names; some stood away from their
  shapes or off the page (#3049). The raised or lowered position of an inline
  picture applies, and a turned one takes the room of its turned outline and is
  no longer cut off (#3052).
- **DOC tracked deletions:** files with tracked deletions open. The default
  view leaves deleted content out and joins the paragraphs around a deleted
  mark; `showTrackedChanges` shows it (#2735, #2877, #2905).
- **DOC notes, lists and frames:** footnotes that are numbered anew on each
  page restart there, and the continuation notice of footnotes is printed. The
  text after a list number starts at the tab stop that Word takes. Frames
  without a vertical position stand at their paragraph, and line breaks that
  clear one side do so (#3068).
- **DOC tables:** paragraphs of one style keep their spacing in table cells
  when the file asks for it (#2948). Left-aligned tables start where Word puts
  them; many stood up to a cell margin beside that place (#3009). Centred and
  right-aligned tables in the text no longer stand too far left (#3036).
- **DOC and PPT fonts:** the family, pitch and character set that the file
  gives for a font, and in DOC also its PANOSE data and alternate name, select
  the fallback of a missing font, as in DOCX and PPTX files (#2946, #2954).
- **DOC and ODT fonts:** in main mode, served fonts keep their own line height,
  as they do for DOCX files (#2503).
- **XLS:** vertical shape text, text linked to a cell and the stored pictures
  of embedded objects are drawn. Workbooks with formulas that refer to several
  sheets, other workbooks or missing sheets open (#2530, #2531, #2541, #2542,
  #2552, #2555, #2582). In cells, the font colour of the cell wins over that of
  its table style; white header text used to be black (#3070).
- **XLS charts:** stock charts draw their lines and boxes (#2870), date axes
  are read (#2871), and bubbles are painted (#2928). Number formats, the date
  system, axis direction, category levels, gridlines, series colours, the
  second pair of axes and the stored places of the plot area, legend, title and
  data labels come from the file, except that labels moved by hand take the
  automatic place (#2737, #2752, #2842, #2865, #2868, #2883, #2891, #2899,
  #2900, #2911). Titles, labels and the legend show their frames, titles take
  the font of their text, text boxes are drawn, and an area without a fill
  stays empty (#3012). Horizontal 3-D bar charts take their perspective view
  from the file (#3025).
- **XLS charts, lines and bars:** the lines of the primary axes keep the
  colour, width, dash or absence that the file states, so nearly every chart of
  an XLS file changes. Gap width and overlap of bars, the angle of the first
  pie slice, the hole of a doughnut, and the place and rotation of axis titles
  come from the file. Inverted negative columns with an automatic line have a
  black outline (#3070).
- **PPT files:** background pictures, gradients and solid colours with their own
  rectangle, one-bit patterns, and connectors and freeforms written by
  LibreOffice are drawn (#2548, #2554, #2583, #2586, #2587, #2589, #2650,
  #3169). Text in shapes
  linked to the master takes its paragraph levels, subtitles are centred where
  the master says so, and links take the link colour of the colour scheme
  (#3010).
- **PPT files with parts that cannot be read:** a part that the reader cannot
  read, such as a shape, a fill or a picture, is left out, and the rest of the
  file is shown. The whole file used to be rejected; damaged files still are.
  More shape types, such as hearts, rings and action buttons, are drawn with
  their outline, also in DOC and XLS files (#3154). A picture frame that is
  filled with the default colour, white, no longer keeps a file from opening
  (#3142).
- **PPT shadows, shades and lines:** shadows of shapes are drawn also where the
  file has them only in its binary properties. A linear shade with two colours
  at one position blends on as in PowerPoint, double and triple connector lines
  are drawn as such, and text in newer preset shapes stands in the text
  rectangle of the shape. Compact shape paths, numbered paragraphs that state
  no numbering scheme, and links in every text shape are read (#3068).
- **Corners of lines in DOC, XLS and PPT files:** where a shape states no
  corner, the type of the shape decides, as in Office. Rectangles, triangles,
  text boxes, pictures and elbow connectors get sharp corners instead of round
  ones (#3137).
- **PPT freeform text:** text in a freeform that PowerPoint saved from a preset
  shape stands in the text rectangle of that preset. The `geometry` of such a
  shape names the preset and is no longer `custGeom` (#3099).

### Fixed: OpenDocument (experimental)

- **OpenDocument charts:** charts that mix columns, lines and areas draw every
  series (#2936, #2937). Pies and rings take LibreOffice's direction, hole size
  and pulled-out slices (#2921, #2930, #2935). Smooth lines set for the whole
  chart are curves, and stepped lines are drawn straight (#2810, #2817). Data
  labels wrap at LibreOffice's width (#2898). Error bars and category labels of
  several levels are drawn, trend lines have their own line, equation and
  length, and the stored places of the plot area and the axis labels are used.
  Default fills, outlines and title weight are those of LibreOffice, and
  literal series names appear in the legend (#3011).
- **OpenDocument chart lines and labels:** grid lines keep the dash, colour and
  width that the file states, also those of minor grids and of the second value
  axis, and that axis keeps its own line and minor tick marks. An axis whose
  style names no colour is black, as in LibreOffice, and no longer light grey.
  Data labels show their legend key where the file asks for it, and in charts
  of bars only, a bar that is cut off by the end of the axis keeps its label
  (#3087).
- **OpenDocument chart parts:** scatter and bubble series on the secondary
  value axis, 3-D line charts, the range lines and bars of stock charts and the
  lines between stacked bars are drawn. The legend of a bubble chart with one
  series names the series (#3111).
- **OpenDocument shapes and second axes:** in ODT files, shapes that
  LibreOffice wrote for a Word file have their full size, and their text stands
  in the text area of the shape. In ODS files, ellipses and arcs from Excel are
  drawn. In charts of ODP and ODS files, horizontal bars on two value axes have
  a scale for each, and a line over columns has its own category axis (#3106).
- **OpenDocument groups, mirrored shapes and holes:** in ODT files, a group
  that stands in the line like a character is one object, and the lighter and
  darker shades of a shape are drawn. Mirrored shapes that are turned have the
  direction of LibreOffice, and arcs of some shapes run the right way round. In
  ODT and ODS files, an outline inside another one is a hole (#3123).
- **ODT line grids and borders:** on pages with a line grid, lines, empty
  paragraphs and tables take as many grid lines as in LibreOffice, and text
  boxes and notes do not follow the grid. Page counts can change. Neighbouring
  paragraphs with equal borders share one box, without a line between them
  (#3153). Text frames that may break between pages do not follow the grid
  either (#3165).
- **ODT dashed lines:** the lines of shapes have the dashes that the document
  defines. Only two patterns used to be drawn, so long dots stood too close
  together (#3155).
- **ODT:** whether adjoining paragraph margins add up or the larger one
  applies, and whether the last margin in a cell, header or footer counts,
  follows the settings of the file. The gutter is no longer added to the page
  margin, which already contains it, a page break before a first table leaves
  no empty page, and embedded bold and italic fonts are used (#3011). In text
  with Hebrew or Arabic, commas, full stops, brackets and digits stand on the
  correct side of their words, and all characters of right-to-left text take
  the complex font, size and weight, as in LibreOffice. Fields, note numbers
  and list labels follow the same rules (#3045).
- **ODT text frames that break between pages:** frames in the body text that
  may break, such as the floating tables that LibreOffice writes for a DOCX or
  DOC file, continue on the next page. Their lower part used to be lost. Such a
  file can have one page more than in LibreOffice (#3054).
- **ODT table rows that keep together:** a row that may not break but is longer
  than a page is cut between its lines, as in LibreOffice. Its last lines used
  to be lost (#3101).
- **ODS cells:** text runs over the empty cells beside it unless the style of
  the cell asks for wrapping. LibreOffice writes wrapping into the default cell
  style of every file and does not apply it. Fills, borders and alignments of
  that default style no longer apply either. Times and dates whose format has a
  text section, such as `h:mm;@`, show in that format (#3087). Short Japanese
  eras in cell dates show their letter, such as M32 (#3111).
- **ODP and ODS:** objects that are hidden, or visible on the printer only, are
  left out. Table rows on slides are as high as their content and fill the
  frame of the table. Straight lines stored as paths keep their length.
  Conditional formats whose style has a display name apply, and the members of
  a group on a sheet are stacked in their order (#3011).
- **Automatic text colour in ODP and ODS shapes:** the text is white on a dark
  background and black on a light one, as in LibreOffice, also over gradients,
  hatches and transparent fills, and in the table cells of ODP files. In ODS
  shapes it used to be always black (#3145).
- **ODP hatch fills:** the lines of a hatch are thin, as in LibreOffice; dense
  hatches used to look much too dark (#3133). In Node, a slide with a hatch
  fill renders; it used to fail with an image dimension error (#3073).

### Fixed: bundlers, viewers and Node

- **Equations in webpack and Next.js:** `@silurus/ooxml/math` loads in
  applications built with webpack 5 or Next.js; it used to fail there. A Next.js
  server route that is built with webpack needs
  `serverExternalPackages: ['@silurus/ooxml']` for it. In Node, `getImage()` and
  `getMedia()` of a PPTX session reject with an `Error` when the part is
  missing, and no longer with a string (#3064).
- **Memory of `PptxScrollViewer`:** a closed viewer releases its slides and
  their canvases. The loading animation used to keep them in memory (#3073).
- **Comments beside the page:** in `DocxScrollViewer` and `PptxScrollViewer`,
  comment cards on the right were cut off when page and cards fit in the viewport
  only together. The page now moves left by the width that is missing, and it
  can do so once when the comments arrive late. Thanks to @azarenkovg (#3175).
- **Letter spacing in Node:** slides rendered with skia-canvas measure text
  with letter spacing as a browser does. The text used to be laid out too wide,
  so centred, right-aligned and justified text moved and lines could break
  early (#3112).
- **Safari and Firefox:** in Safari and other WebKit browsers, shadows, glows
  and soft edges are blurred; they were painted sharp. A reflection stays sharp
  there. Strikes in Word documents were a thick bar down to the baseline in
  WebKit and are thin lines now. In Firefox, empty paragraphs on a document
  grid keep their height with web fonts that are loaded in parts, so page
  counts can change. Text of EMF pictures whose font is missing is drawn in the
  serif, sans-serif or monospaced class of that font, and no longer in the
  default font of the browser (#3079).

### Dependencies

- `serde_json` is updated past RUSTSEC-2026-0649 and RUSTSEC-2026-0650 (#2518).

[All versions](https://github.com/yukiyokotani/office-open-xml-viewer/blob/v0.92.0/CHANGELOG.md)
