# Changelog

What changes for someone who uses the library. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0 a
minor version may change the API.

## Unreleased

- **Fixes from the review of 2026-12-11 (R1 to R9, approved by Andrew).**
  - **Word 6/95 files with extended characters (fExtChar) are read as the characters of their code pages (R1).** Such a file holds its text in units of two bytes; they were read as UTF-16, and only in a file saved fast (with a piece table): one saved in full was read a byte at a time, giving half its text, garbled. A unit past 0xFF is a character of two bytes of the run's code page (949, 936, 950 or 932 by its font's character set), its high byte first, or of the document's code page where the run's has no characters of two bytes; a unit below 0x100 is its byte in the run's code page; a run with no font of its own takes the style sheet's standard font. A unit whose high byte is 0x10 is its low byte in code page 1252 (Andrew's decision of 2026-12-11; a rule seen in files, which no public specification states): the Chinese and Traditional Chinese files of the corpus hold their curly quotes and apostrophes so, in runs of code page 936 and 950, and LibreOffice reads them so (0x1092 is the apostrophe). Field codes are read the same way. Against the LibreOffice text of the corpus, word for word (F1): `ooo17498-2.doc`, `ooo17498-3.doc`, `ooo17498-4.doc` and `ooo8726-1.doc` go from 0.000 to 1.000, `poi/Bug51944.doc` from 0.994 to 0.997 (the unit 0x350D gives "5" and a line break where LibreOffice gives "5"). `TestWord6WideText` assumed UTF-16; it is rebuilt from what the corpus files hold, with and without a piece table (`TestWord6WideSymbolsAndFields` too).
  - **Word 6/95 runs in a symbol font (Symbol, Wingdings and the others) are translated by go-fast-core's `symbol` tables (R5)**, as in Word 97 to 2003 documents; a code with no character in Unicode gives U+FFFD and is counted in `text.unmapped_glyphs`. They were read in the code page (`TestWord6SymbolFonts`).
  - **Word 6/95: the marks of a hyphen that does not break (0x1E) and of an optional hyphen (0x1F) are U+2011 and U+00AD (R8)**, as in Word 97 to 2003 documents; they were left as control characters (`TestWord6Hyphens`).
  - **Word 6/95: text after the story's last paragraph mark has its location (R7)**, as removed text's note does (`TestWord6TextAfterLastMark`, `TestWord6RemovedTextLoc`).
  - **Word 97 to 2003: removed text (tracked deletions) is read as live text is (R2).** A character in a symbol font given by sprmCSymbol goes to the note of removed text, not to the live text; a run in a symbol font is translated there too; a pair of surrogates is kept, not given as two U+FFFD; the marks of hyphens are U+2011 and U+00AD (`TestDeletedTextReadAsText`).
  - **Word 97 to 2003: a field's code keeps every character (R6)**: characters from U+D800 up, pairs of surrogates and U+E000 to U+FFFF were left out, so a `HYPERLINK` address or a field's note lost them (`TestFieldCodeKeepsAllCharacters`).
  - **Word 97 to 2003: a text box of the headers' story that no shape of a header or footer holds is counted (R4)** in `input.unread_content` ("text box of the headers and footers that no header or footer holds") when it has text; it was left out with nothing said. It is still not given: nothing in the file says which header or footer it belongs to (README, `TestUnanchoredHeaderTextBox`).
  - **Workbooks, with `Options.Cells`: a cell that shows nothing keeps its formula, type and stored value (R3)**: a number its format shows as nothing, and a formula whose result is the empty string (stated in the `FORMULA` record, or by a `STRING` record of no text). Their entries were left out. The cell's text stays empty; in a table, its entry is among the others; outside every table, such cells make tables of their own, of empty cells with their entries: regions among themselves by the rule the other cells do, apart from those cells, in reading order (Andrew's decision of 2026-12-12, taken for go-fast-ooxml too), declared hidden in a hidden row or column and taking from the text budget as any table does. Such a table's text is empty: go-fast-core is to write nothing for a table whose cells are all empty in `Text` and Markdown (Andrew's decision of 2026-12-12), so that text and Markdown are the same with the option or without; until this library pins that release, they write its empty rows. The other tables, and everything without the option, are as they were (`TestCellDetailsOfCellsThatShowNothing`, `TestLoneCellThatShowsNothing`, `TestCellsThatShowNothingMakeTables`; `TestFormulaOfItsOwnCell` now expects the formula of a cell whose result is the empty string; the generated workbook `nombres` expects the entry of its formula `B6*2`).
  - **Workbooks: a cell that more than one record of its sheet writes is flagged, and its entry is its record's (Andrew's rule of 2026-12-12: malformed input is read as written and flagged).** Such a cell is read, as before, from its first record that shows text, or from its first where none does; the records left out are now counted in `input.repaired` ("N records of cells are left out, as other records of their sheets write the same cells: ..."), with or without `Options.Cells`; they were left out with nothing said. With `Options.Cells`, the cell's entry is now that record's: where a record of text came first and a number after it, the text was given with the number's entry. The records of empty cells (`BLANK`, `MULBLANK`), which hold only a format, are not looked at. Fuzzing found the case of a record of text and one that shows nothing at one place, which gave the cell's entry twice (`TestCellWrittenTwice`, `TestCellThatShowsNothingAndTextAtOnePlace`, and the inputs kept under `testdata/fuzz`). Over the corpus (2,035 dev files, 515 held-out run and counted), one file raises the warning, `libreoffice/sc/qa/unit/data/xls/pass/CVE-2015-2520-1.xls` (180 records), and its output changes in nothing else; no held-out file raises it; no entry of the corpus changes.
  - **A reader that streams the parts (`File.Parts`, then `File.Warnings`), the command among them, is told what a reader of the whole document is.** A part's findings were kept only where it had something else to say; the count of a Word document's character locations cut at the last position a file can state was lost so (a bug before this change), and so was the count of a sheet's cells written twice. `TestCharsPastLastPosition` now checks both ways of reading, and `TestCellWrittenTwiceStreamed` the cells; found by `TestStreamedJSONOverTheCorpus`.
  - **The error for a range of parts that selects none counts the sheets, slides or parts, not the stored part, and says "1 sheet", not "1 sheets" (R9)**; `File.Part`'s error names the stored part with its number (`TestPartsErrorCounts`).
  - Fixed in the CHANGELOG: the 0.5.2 note on Word 95 files with extended characters said their text was UTF-16.
  - Over the corpus with the command, against the main branch, 0 files missing (2,035 dev files; 515 held-out files run, hashed and counted, not looked at); exit statuses and messages the same throughout. JSON: 18 dev files change, 17 `.doc` and `CVE-2015-2520-1.xls` (the warning for a cell written twice): R1 in `ooo17498-2.doc`, `ooo17498-3.doc`, `ooo17498-4.doc`, `ooo8726-1.doc` and `Bug51944.doc`; R8 in four Word 6/95 files of `govdocs` and `mslib` (51 hyphens that do not break, which were U+002D); R8 and R7 in five LibreOffice Word 6/95 test files (20 optional hyphens, which were left out, and 6 hyphens that do not break; text after the last paragraph mark located, and in one a field's note after it given); R5 in `forcepoint-44.doc`, a Word 6 file (a Wingdings 0x28, which was "(", is U+1F57F); R6 in `tdf90408B.doc` (five `MACROBUTTON` codes keep their U+F06F); R4 in one `govdocs` file (4 text boxes counted). 8 held-out files change, all `.doc`. Markdown: 15 dev and 4 held-out files; with `Options.Spans`: 18 and 8. With `Options.Cells`: 51 dev files (the 17 `.doc` files and 34 `.xls`) and 17 held-out (8 `.doc`, 9 `.xls`). In the dev workbooks 2,143 entries are added inside tables (20 files), and 113 tables of cells that show nothing are added (20 files; 19,544 entries, nearly all formulas whose result is the empty string; `govuk/e545c02b60f9dbbe.xls` has 13,706 of them in one table, and its JSON with `Options.Cells` goes from 520 KB to 3.7 MB, the entries' formulas); 30 such tables in 4 held-out files. Without `Options.Cells` no workbook changes.

- **A workbook cell's text keeps the white space at its ends (D21, Andrew's decisions of 2026-12-11)** (README, "Workbooks"). Every text cell was trimmed: `  au bord  ` gave `"au bord"`, and a cell of white space alone was no cell, though Excel counts it as not blank. A `.xls` has no mark of which white space is the cell's: the text is kept as written, from the shared strings, a `LABEL` record and a formula's string result alike, and a cell of white space alone is a cell. What a number format adds at the ends of the text (the accounting formats' `_(@_)`) is not written, with go-fast-core's new `numfmt.Format.TextKept`; the cell's own white space is kept through any format. A chart's labels read from cells stay trimmed, as go-fast-ooxml trims those a chart keeps. `Markdown()` writes the cell as it is: a Markdown table does not show the spaces at a cell's ends, and a line break there is a `<br>` (core's renderer, unchanged). go-fast-ooxml keeps the same white space in an `.xlsx` where `xml:space="preserve"` marks it, which the twin of the generated `classeur.xls` has.
  - Tests: new `TestCellTextEnds` (shared strings, a `LABEL`, a formula's string, white space alone, a no-break space, the accounting format, with and without `Options.Cells`). `TestCellKinds` expects `"  padded  "`. The generated workbook `classeur` expects `"  au bord  "` (`testdata/gen/fixtures.py`, its expected JSON and the manifest regenerated); `TestGeneratedTwins` needs go-fast-ooxml with the same change.
  - Over the development set (2,035 files), against the main branch, JSON, JSON with `Options.Cells` and Markdown, 0 files missing: 337 files change, the same in each form (315 `.xls`, and the workbooks in 19 `.ppt` and 3 `.doc` files). 72,979 cells gain white space at their ends, and 6,334 cells of white space alone are given where they were left out; in 60 files the ranges, number or rows of tables change with them, as a cell of white space alone now belongs to a region. Exit statuses and messages are the same. In Markdown 69,499 lines change, 64,666 of them only by white space. The 515 held-out files, by hash: 100 change (94 `.xls`, 5 `.ppt`, 1 `.doc`), in each form.
  - Cost: over the 890 development workbooks, one worker, the least of three readings in each of two rounds, user-space instructions: 14.764 billion against 14.799 billion on the main branch, 0.24% fewer (the trimming goes).
  - Fixed in the README: with `Options.Cells` a cell's detail is given for a cell that holds a number, a date, a truth value or an error, or the result of a formula, with its formula; it said "the type of each value".
  - Needs go-fast-core v0.7.2 (`numfmt.Format.TextKept`).

- **With `Options.Cells`, a cell's stored value is written as ECMAScript writes a number, and is given only where the text does not show it in full.** It was written with Go's `strconv` `'g'` format, which puts an exponent from the seventh digit before the point on: 1234567 in General showed `1234567` and still had the value `1.234567e+06`, and under `#,##0` (`1,234,567`) its value was `1.234567e+06` where go-fast-ooxml gives `1234567` for the same cell of a `.xlsx` file. The value is now the fewest digits that read back as the same float64, in decimal from 1e-6 up to 1e21 and with an exponent outside (`1e+21`, `1e-7`), as `encoding/json` and go-fast-core's JSON writer write a float64; it is given, as before, only where it differs from the text. The output without `Options.Cells` is unchanged. A floating-point or currency number of a property set (a custom property, in the stored part) is written the same way: it was `1.234567e+06` for 1234567. One helper does both (`internal/numtext`). `TestGeneratedFixtures` (below; its `.cells.json` documents fail on the main branch), `TestAppend` in `internal/numtext`, `TestValueTypes` in `internal/oleps` (four numbers added, three of which fail on the main branch).
  - Over the corpus with the command, JSON, against the main branch, 0 files missing. With default options: all 2,035 dev files and all 515 held-out files (run and hashed, not looked at) give the same output, exit statuses and messages too; no corpus file has a property-set number the old format wrote with an exponent. With `-cells`: 158 dev files change, and 45 held-out. In the dev files 49,014 values are dropped, as the text shows them in full (`4638918` had the value `4.638918e+06`), and 37,040 are written in decimal (`1,321,045`: `1.321045e+06` becomes `1321045`); nothing else changes. The dev files' JSON with `-cells` is 0.14% smaller.
- **Workbooks of known content, with the documents this library must make of them** (`testdata/gen/fixtures.py`, approved by Andrew 2026-12-11). Three workbooks are written by xlwt: `classeur` (a table with a merged heading, a hidden row and a hidden column; number formats of money, percent, accounting, scientific notation, fractions, a currency sign and text; dates and times in several formats, 1900-02-28 among them; truth values and the seven error values; tables side by side and a cell alone; page headers and footers with fields and formatting codes; text in French, Japanese, Greek and emoji, and with spaces at its ends; a hidden, a very hidden and an empty sheet), `dates1904` (the 1904 date system) and `nombres` (General's fifteen digits, 0.1 + 0.2, 1e20, a number rounded by its format, a zero section, a formula xlwt writes with the empty string as its result). The expected JSON, with default options and with `Options.Cells`, is written from the content, not from the library's output: `TestGeneratedFixtures` compares the whole document. `classeur` and `dates1904` also have an `.xlsx` twin of the same content, written by openpyxl; `TestGeneratedTwins` compares the sheets this library reads from each `.xls` with those go-fast-ooxml's command reads from its twin, block by block and cell by cell (go-fast-ooxml beside this module, or `GOFASTOOXML_SRC`), and they are the same. The workbooks are not committed: the script writes the same bytes on every run into `testdata/corpus/fixtures/`, and its manifest gives each file's size and SHA-256. CI installs the versions of xlwt and openpyxl pinned with their hashes (`testdata/gen/requirements.txt`), runs the script, checks that the committed expected documents and manifest are what it writes, and runs the tests with the fixtures required (`GOFASTMSBIN_FIXTURES=require`). With default options every document was already as expected; the stored values with `Options.Cells` were not (above).
- **Pins go-fast-core v0.7.1 (from v0.7.0); the output is unchanged.** v0.7.1 adds the XML scanner's option `xmlscan.Options.DeepNames`. This library does not use the scanner; the command links it through go-fast-ooxml (v0.15.0, unchanged), for the Office Open XML files embedded in the files it reads, which reads them as before with what go-fast-core measured as 0.10 to 0.15% more instructions (its CHANGELOG).
  - Over the corpus (2,035 dev files, 515 held-out), the command's JSON against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash).
- **A master no slide follows is read only when asked, by go-fast-core v0.7.0's `Options.UnusedMasters` (flag `-unused-masters`), and is then in the stored part by the stored kind `master` (A15 and A16, Andrew's decisions of 2026-12-11).** go-fast-ooxml and go-fast-odf read a `.pptx`'s layouts and masters and an `.odp`'s master pages under the same option, so that the three give the same. Without the option, the default, such a master's shapes are not read, and nothing of them is given or counted: **the actions of its shapes and of its placeholders are no longer given in the stored part nor counted in `input.active_content`, as #126 (below) gave and counted them**, nor are its pictures linked to outside files (`input.external_reference`), its actions whose targets are not text (`input.unread_content`) or what a bound left out of it (`limit.exceeded`) counted. Its text styles are still read, as before, and give nothing. With the option: its own text, pictures and tables, as a slide that followed it would be given them (header or footer by the half of the slide, with the box and the place of the shape's record in the `PowerPoint Document` stream), each block stored as `master` with the master's name in `name` where its record gives one (its SlideNameAtom, or the name of its design, which PowerPoint shows as the master's name), then what the actions of its shapes and of its date, footer and number placeholders would run, as `macro`; those of its other placeholders are with the other masters' placeholders', and each is counted once, as #126 counted them. A master listed under an id another master is listed under later is one no slide follows. Its placeholders, the date, footer and slide-number ones among them, are filled only by a slide and are not given, as everywhere; a field in its own text keeps the character the file writes for it ("Page *"), as no slide gives it a number. A stored part of pictures alone says `part.image_only`, as a slide of pictures does (it said nothing; only such a master's pictures make one). The code of a VBA project is in the stored part with the option or without it, as before. New flag `-unused-masters` in `gofastmsbin`, from go-fast-core's `AddUnusedMastersFlag`. `TestUnusedMasterStored` (fails on the main branch; without the option, the master's actions neither given nor counted, which replaces #126's `TestUnusedMasterActions`), `TestUnusedMastersFlag`, `TestFinishSaysWhatThePartHolds`.
  - Over the corpus (2,035 dev files, 515 held-out), JSON, against the main branch (with #126), 0 files missing: without the option, every file byte for byte the same, exit statuses and messages too (the held-out files by hash): no corpus file has an action on a master no slide follows, as #126 found. With `-unused-masters`: 10 dev files change and 6 held-out (run and counted, not looked at); no slide changes. The 10 dev files gain 51 stored `master` blocks (44 pictures, 7 texts), 7 of them a stored part they did not have, 3 of those pictures alone (`part.image_only`). JSON +0.007% over all 2,550. Instructions over the 409 dev presentations, the whole command, the collector off, one thread, each file the least of five runs: without the option 0.04% fewer than the main branch (the go-fast-core pin with it), with it 0.06% more.
- **Pins go-fast-core v0.7.0 (from v0.6.4).** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes, as in v0.6.4 (v0.6.5 made it 264 and v0.6.6 256, where every array of a `[]Block` grown by append from 3 blocks up took the next size class of the allocator); a character position of a Word file is 32 bits in the file, as the two fields now are. The Word reader keeps its positions as `int64` and converts them where it gives a location (13 places in `internal/doc`), through one function that cuts a location that runs past 2^32-1 (the next entry). The JSON and schema 0.4 are unchanged. Since v0.6.6, `encoding/json` writes the keys of a part, a block and a span in the order of their fields, not of the schema (core's `AppendJSON` and `JSONWriter`, which the command writes with, keep the schema's): the command's `TestStreamedJSONOverTheCorpus` now writes the document read whole with `AppendJSON`, as go-fast-ooxml's does, where it used a `json.Encoder`. As v0.6.4's `Block` is 248 bytes too, reading allocates about what it did: measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3), in MB of 10^6 bytes, the 2,035 development files and the three generated files allocate 3,378.41 MB where they allocated 3,378.32 (+0.003%), in 3,355,263 allocations where they took 3,355,283; with `TestAllocationBudgets`' reading (`GOGC=off`, `GOMAXPROCS=1`, the least of 5), `large.doc` 74.37 MB where it was 74.36, `large.ppt` 48.39 MB where it was 48.41, the allocations the same (42,496 and 237,999). Over the corpus with the command, JSON with default options, against the main branch: all 2,035 development files and the three generated files, and all 515 held-out files (run and hashed, not looked at), give the same output, exit statuses and messages too.
- **A Word document whose counts of characters add up to 2^32-1 or more no longer gives locations that run past the last position a file can state; it says so with `input.repaired`.** Where a story begins is the sum of the counts of characters that the file information block gives for the stories before it (`ccpText`, `ccpFtn`, `ccpHdd` and so on, each up to 2^31-1), and a malformed file can make a story, and the location of a block in it (a comment, a note, a paragraph, a table and its rows, a field's code), run past 2^32-1, where no piece of the text can be. Such a location now ends at 2^32-1, and one that would begin past it is not given (none is given in practice: a block needs text, and a piece's positions are 32 bits); with `uint32` fields the end would otherwise wrap. The document has one `input.repaired` warning (severity `warning`) that counts the locations given that end there: "the counts of characters the file information block gives for the stories add up to 4294967295 or more, the last character position a Word file can state: 1 character location that runs past it ends there". Before, a comment of 41 characters whose story began 20 characters before the end had `chars` 4294967275 and `chars_length` 41, with nothing said. Word 97-2003 and Word 6/95 alike. A code block joined from several paragraphs takes its length from its last paragraph's end only where that comes after its first's. `TestCharsPastLastPosition` (Word 97 and Word 6, each with a synthetic file information block and piece table; both fail on the main branch), `TestCharsLoc` in `internal/doc`. No file of the corpus has such counts: the output over it is unchanged (the entry above). README (the Word locations, and `input.repaired`).
- **A slide's blocks are given in one array made for them**, and those of its notes page in one more, sized from what will be given: a block for each paragraph and table of the slide's shapes and of what its master puts on it, one for each picture, chart or equation, its comments, and what actions would run; then the notes page's, the notes master's and those that follow. They were added to arrays each twice the last; with go-fast-core v0.6.5 and v0.6.6, whose `Block` is 264 and 256 bytes (248 in v0.6.4, and again in v0.7.0), the allocator's 8-byte header on each array took most of them into its next size class. The room asked for is never more than what the document's text limit can still pay for. A Word document's body (Word 97-2003 and Word 6/95) takes its headers into the array its text was read into, where that has room, rather than copying all of the text into a new array; a sheet's headers, cells and footers go into one array of their number; and each building block of a template is added at once. Output is unchanged: over the corpus with the command, JSON, with default options and again with `-images none -spans -max-text-bytes 20000`, all 2,035 dev files and all 515 held-out files (run and hashed, not looked at) give the same output as the main branch, and the three generated files too. `TestSlideBlocksInOneArray` (fails on the main branch). Measured with one worker, `GOGC=off`, `GOMAXPROCS=1`, the least of five runs, in MB of 10^6 bytes: `large.ppt` allocates 48.41 MB in 237,999 allocations where it allocated 53.53 MB in 242,649, and with go-fast-core v0.6.6 48.80 MB where it allocated 55.24 MB, over `TestAllocationBudgets`' 52 MiB; `large.doc` 74.36 MB where it was 82.00 (with v0.6.6, 68.19 where it was 76.08). Over the 2,035 dev files: 3,083.5 MB where it was 3,139.2 (1.8% less) and 0.8% fewer allocations; the presentations 3.0% less and 1.7% fewer allocations, the Word documents 6.6% less, the workbooks 0.6% less. Instructions: 0.5% fewer over the presentations, 0.06% fewer over all the dev files. No budget of `TestAllocationBudgets` is changed.
- **What a PowerPoint master puts on a slide follows go-fast-core's rule for a master's content, the same in `.ppt`, `.pptx` and `.odp` (A15, Andrew's decisions of 2026-12-11).**
  - A table a master has of its own is given on every slide that follows it, as its text and pictures are. It was left out, with nothing said.
  - A slide that does not show its master's shapes (`fMasterObjects` off), or a title master that does not show its master's, is given them all the same, declared `hidden`; they were left out. What a title master repeats of its master in the same place is then given twice, its own copy shown and the master's hidden.
  - A date, footer or slide number the master puts on the slide that the presentation or the slide says is not shown (its headers and footers, or none on title slides) is given all the same, declared `hidden`, the slide's number too, in the master's words with what the slide puts in its fields; they were left out.
  - The date, the footer and the slide's number are read in their place among the slide's shapes, as a `.pptx` slide's own are, before what the master has of its own; they came last.
  - Each block from a master, the notes master or the handout master records the place of its shape's record (a table's group's) in the `PowerPoint Document` stream (`Loc.Path`, `Loc.Offset`, `Loc.Length`), as well as its box.
  - What the actions of a master's shapes would run is given on every slide that shows them, after the slide's own, those of its date, footer and number with them, and those of the notes master's header, footer and text on every notes page's slide, each declared `hidden` where its shape is; the handout master's after what it puts with the first slide. They were in the stored part. Those of a placeholder no slide or page shows (a master's title or body, the notes master's body) stay there. Those of a master no slide follows were also given there, by #126; they now are only with `Options.UnusedMasters` (above). Each is counted once, as before; the control characters taken out of an action's name are counted on each slide that gives it.
  - Each hidden copy of a master's text has spans of its own (and a table its own regions), so that marking it hidden writes nothing the master's other copies share.
  - `TestMasterTable`, `TestTitleMasterHidesItsMaster`, `TestPaperMasterActions`, `TestMasterSpansOnSlidesThatHideIt` (each fails on the main branch); `TestMasterActionTargets`, `TestMasterTextAndFooters` and `TestActionsCountedPerLink` now hold the new behaviour.
- Over the corpus's presentations (409 dev, 101 held-out), JSON with default options, against the main branch: 340 of the 409 dev files change, and 87 of the 101 held-out files. In the dev files, 3,113 dates, footers and slide numbers are added declared `hidden` (265 files), and 125 pictures and 9 headers of masters on slides that do not show them (42 and 7 files); every block from a master gains the place of its record; the date, footer and number move before the master's own text; 30 files lose `part.image_only` from 73 slides and 13 files `part.no_text` from 17, as those slides now hold text, declared hidden. No dev file has a table or an action on a master. The JSON of the dev files is 6.1% larger (median 10.3% a file; 315% at most, a one-slide file that gains a hidden footer and five hidden pictures). Instructions over the 409 dev files, one worker, the whole command, six runs each: from 0.7% fewer to 3.1% more, with the machine's load. `large.ppt` (1,500 slides, each gaining a hidden slide number) allocates 51 MiB where it allocated 43, in 242,646 allocations where it was 217,404, within `TestAllocationBudgets`' 52 MiB.
- **The corpus files are in one tree per set**: `testdata/corpus/dev/<source>/` and `testdata/corpus/heldout/<source>/` in place of `testdata/corpus/<source>/`, so that listing the development files never shows a held-out file's name. Each manifest entry's `path` names the file in its set's tree (`corpus/dev/...` or `corpus/heldout/...`); nothing else in an entry changes, and the tests and scripts, which open a file by its `path`, read the same files. `testdata/fetch.py` stores each file in its set's tree, and moves a file it finds where it was before into its tree (counted as `moved`).

## [0.13.0] - 2026-12-10

- **Pins go-fast-core v0.6.4 and go-fast-ooxml v0.15.0.** This library reads no XML itself; the command reads an Office Open XML file embedded in a document with go-fast-ooxml, which now reads a part past a document type declaration and says so. One that declares anything (an internal subset), before the root element, is passed over with `input.repaired` in go-fast-core's words (`xmlscan.InternalSubsetMessage`), and nothing it declares is read; one out of place, inside the root element or after another, is passed over where it is and counted as XML that breaks a rule, also `input.repaired`. With go-fast-ooxml v0.14.0 the part stopped at the declaration, with no warning: an embedded Word document lost its body from there. `TestCommandReadsEmbeddedFilesPastADoctype`. Over the corpus with the command, JSON and default options, against the main branch: no output changes, of the 2,035 dev files and of the 515 held-out files (run and counted, not looked at).
- go-fast-core v0.6.1 gave the `fieldcode` kinds that the next entries read (`MACROBUTTON`, `PRINT`, `DATABASE` and `RD` fields, and links that run a script); this release pins v0.6.4 (above).
- **A Word `MACROBUTTON` field, and a `HYPERLINK` field whose address is `javascript:` or `vbscript:`, are active content.** The first runs a macro when clicked, the second a script when followed; neither was counted. Both are now counted in `input.active_content` (info) with go-fast-core's `fieldcode`, in Word 97-2003 and Word 6/95 documents: a `MACROBUTTON` field by its type number (0x33) where the file has one, else its first word, as a "field that runs a macro" (go-fast-odf's kind for a `text:execute-macro` field); a `HYPERLINK` field by `fieldcode.ScriptLink` (where the file stores a type number, only if it is HYPERLINK's, 0x58), as an "address that runs a script (javascript:, vbscript:)" (go-fast-html's kind for such a link): "1 field that runs a macro, 1 address that runs a script (javascript:, vbscript:); none of it is run". The macro's name was already the field's note, and the address the link's. A field nested past the bound on field depth, whose code is not kept, is counted as a `MACROBUTTON` field by its type, but its address is not read. `TestWordMacroButtonAndScriptLink`.
- **An ActiveX control is active content in every format**, an "ActiveX control" in `input.active_content`, as go-fast-rtf counts `\objocx` and go-fast-ooxml a part of an `activeX` folder; nothing was said. Its code is not in the file. Over the dev corpus the counts are those of the controls' storages, records and streams, and the same as go-fast-ooxml gives for the .xlsx twins of POI's `45538_form_*.xls` (40).
  - A Word document: each object (a storage of `ObjectPool`) whose `ObjInfo` stream has `fOCX` (bit 12 of its flags), whether a `CONTROL` or `HTMLCONTROL` field shows it or not; the field is not counted again. Its storage was already handed on as an embedded file. `TestWordActiveXControls`.
  - A workbook: each `Obj` record whose `FtPioGrbit` has `fCtl` (bit 4), counted with the sheet that holds it. One with `fPrstm` (bit 5) keeps its state in the `Ctls` stream, which is now handed on whole, named `Ctls`, as an embedded file (it was left out); one without, in its storage `MBD` and eight hex digits, handed on as before. `TestWorkbookActiveXControls`.
  - A presentation: each `ExControlContainer` (record type 0x0FEE) of its list of objects. The storage of its state, which its `ExOleObjAtom` names, was already handed on. No dev presentation has one; `TestPresentationActiveXControls`.
- **A Word `PRINT` field is active content**, a "field that sends code to the printer" in `input.active_content`: it sends its code (printer escape codes, or PostScript with `\p`, which the printer runs) to the printer when the document is printed; nothing was said. By its type number (0x30) or else its first word, with go-fast-core's `fieldcode.Print`; its code was already the field's note. Andrew's decision (2026-12-09). `TestWordMacroButtonAndScriptLink`.
- **A Word `DATABASE` or `RD` field refers outside the document**, counted in `input.external_reference` with the `INCLUDETEXT` and other such fields, by go-fast-core's `fieldcode`: a `DATABASE` field shows the result of a query of a database or another data source, an `RD` field names a file a table of contents or an index takes in. Neither has a known type number, so the first word decides. `TestWordDatabaseAndRDFields`.
- Over the corpus with JSON and default options, the five entries above, against the main branch built on go-fast-core v0.6.1: 33 of the 2,035 dev files change, and only in `input.active_content` and in what is handed on. 23 workbooks count their ActiveX controls (1 to 40), and each hands on its `Ctls` stream, which the command does not read (`child.unsupported`); 5 Word documents count theirs (1 to 58); 6 Word documents, one of them among those 5, count fields that run a macro: 3 where nothing was counted, and 3 whose form fields were counted by their macros as actions (1, 4 and 2 actions, now 1, 2 and 2 fields). No dev file has a `PRINT`, `DATABASE` or `RD` field or a script link. 10 of the 515 held-out files change (7 hand on a `Ctls` stream), only in those (compared by hash, not looked at).
- **Every form field of a Word 97-2003 document names its field, and a ticked check box says it is ticked**, as go-fast-ooxml gives a .docx's legacy form fields: the note of a `FORMTEXT`, `FORMCHECKBOX` or `FORMDROPDOWN` field's code carries the field's name (FFData's `xstzName`) in `field`, where only a drop-down list's `choices` note had it; a ticked check box gives a block `checked` after its code, with `control` `checkbox` and its name in `field`, as go-fast-ooxml and go-fast-odf give theirs. A box left at its default state (`iRes` 25, which [MS-DOC] 2.9.79 calls undefined) has the state its default (`wDef`) gives, as LibreOffice reads it and as a .docx box with no `w:checked` has its `w:default`: LibreOffice's `checkbox-radiobutton.doc` has such a box whose text says it is checked. A drop-down list's `choices` note now follows its own field's code note, where it followed the codes of all the paragraph's fields, and records the field's characters, as the code note does, where it had the paragraph's. A check box whose data cannot be read is counted in `input.unread_content` ("check box of a form field (its state)"), as a drop-down list is. Word 6/95 form fields are as before: their data is not read, which the README now says. `TestWordFormFields`, `TestWordFormCheckBoxUnread`.
- **A Word document's sections past 1,048,576, and names of its comments' authors past 1,048,576, are `limit.exceeded`** with how many; they were left out with nothing said (crafted files only). Past the bound on sections, what a section says of its first-page headers and footers and of the numbering of its notes is not applied. The names of authors are those of Word 6/95 documents too; a comment names its author by a two-byte number, so no comment can refer to a name past the bound. The bound on bookmark names is gone: their table counts them in two bytes ([MS-DOC] 2.9.279), so it never cut any. SECURITY.md lists the two bounds. `TestWordSectionsAndAuthorsBound`.
- `Open` and `OpenReaderAt` have tests of their own (`TestOpen`, `TestOpenReaderAt`).
- README: the status line names this release and the go-fast-core it pins, and the Layout lists every go-fast-core package imported (`blocktext`, `envelope`, `fieldcode`, `inflate`, `oleobject` and `order` were missing).
- Over the corpus's `.doc` files, JSON with default options: 21 of the 714 dev files change, and only as above (247 code notes gain a name, 3 check boxes give `checked`, drop-down `choices` notes move after their own code and to their field's characters); 7 of the 193 held-out files change, in the same ways only (run and counted, not looked at). No warning changes.
- **The command writes Markdown and text a part at a time**, as it already wrote JSON: a sheet, a slide or a Word document's body as soon as it is read, so that it holds about one part and not the whole document; the bytes are those of the document read whole. With `-children=separate` a document is still read whole. The command's own JSON part writer is gone: JSON, Markdown and text are written by go-fast-core's `PartWriter` (`JSONWriter`, `Renderer`), the same bytes as before; go-fast-ooxml's command does the same. Over the corpus files of its formats, its output is byte for byte that of the command before: JSON, Markdown and text with the default render options, Markdown and text with `-furniture -stored -part-markers -loc-markers`, JSON and Markdown with `-children=separate`. `PartWriter` came with go-fast-core v0.6.0.
- **A Word 6/95 paragraph that the file says is numbered and that is given without its number is counted in `input.unread_content`** ("numbered paragraph (its number)", at warning), where nothing was said: an outline level's (`sprmPNLvlAnm` 1 to 9), a heading style's numbers (the kind of list and the descriptor the paragraph's style gives, or the style it is based on, where the paragraph's own properties do not say), and a numbered list's where Word was not seen to count it (an empty paragraph, one after an empty paragraph or a table, one in a table, one whose descriptor is not the run's, one numbered with the higher levels, `fNumber1`, `fNumberAcross` or `fRestartHdn`), and a numbered paragraph of a footnote, endnote, comment, header or footer. A paragraph given its number is not counted, nor one whose descriptor gives no number (a bullet's format, 255). What is read is unchanged: the numbers are still given only where Word was seen to count them (#58). `TestWord6UnnumberedParagraphs`.
- **A Word 6/95 template's AutoText is counted in `input.unread_content`** ("AutoText glossary (Word 6/95)", at warning), where nothing was said: a template (`fDot`) whose glossary document (a file information block at `pnNext` x 512 that says it holds only AutoText, `fGlsy`) has text. It is not read. Its entries are counted one by one ("AutoText entry (Word 6/95)"), as the glossary's `SttbfGlsy` and `PlcfGlsy` (at 0xA0 and 0xA8 of its file information block, where Word 97 has its own) tell them apart, read as the Word 6 templates added to the corpus (below) write them: the names a length byte, the name and a zero each, after the table's length; where each entry begins, then where the last ends and where the text ends. Where the two cannot be read or do not agree on the number of entries, the glossary is counted as one ("AutoText glossary (Word 6/95)"); a glossary that names no entry is not counted. The README says so. `TestWord6AutoText`, `TestWord6AutoTextEntries`.
- Of the corpus's `.doc` files, 3 dev files gain the numbered-paragraph count (49, 30 and 5; the PDFs Word made of the first two show such paragraphs with their numbers). No file of the corpus was a Word 6/95 template before those below were added: of their 15 templates with a glossary document, 8 have 1 to 5 entries, and 7 name none (their glossary is the text's last mark alone, which was counted as one glossary).
- **Active content whose instruction is not given as text is counted in `input.unread_content` as well** (at warning), as go-fast-core's README now says of code that is not read (go-fast-core #112):
  - A presentation's action whose target is not text: "action whose target is not text" (see "What an action of a presentation would run is read as text" below, which gives the rest as text). An action that runs a verb of an embedded object (an OLE action, `II_OLEAction`) is now `input.active_content` too, as go-fast-ooxml counts `ppaction://ole`; it was not counted at all.
  - A workbook that lists modules of a VBA project among its sheets (`BoundSheet8` type 6, Excel 5/95 module sheets) where the file has no VBA project that can be found: "VBA module sheet (macros)" in `input.active_content` and "VBA module sheet (its code)" in `input.unread_content`; nothing was said. With the project found, its code is read into the stored part as before. `TestModuleSheets`; `TestSheetsAndWhatTheyDeclare` now expects both for its module sheet.
- **A VBA module whose source text is empty is counted in `input.unread_content`** ("VBA module with no source text (its compiled code not read)", at warning), as go-fast-ooxml counts it: its source removed, so that only its compiled code (p-code) runs, or nothing at all; it was left out with nothing said. Any module of a Word document's, workbook's or presentation's project whose source is empty counts; the project is still `input.active_content`. `TestMacros` (Word document, workbook) and `TestPresentationObjects` now have such a module. Over the corpus (JSON, default options), 1 of the 2,013 dev files changes, POI's `60279.doc`, only by this warning; none of the 515 held-out files changes.
- **The macros a Word 97-2003 form field runs when it is entered and when it is left are given**, on the note of its code, in `entry_macro` and `exit_macro` (FFData's `xstzEntryMcr`, `xstzExitMcr`), and the field is counted in `input.active_content` as a "field that runs a macro", once however many it names, as a `MACROBUTTON` field is and as go-fast-odf counts a `text:execute-macro` field; they were skipped. go-fast-ooxml and go-fast-rtf are to give theirs under the same keys. `TestWordFormFieldMacros`.
- A document's warnings read a part at a time (`File.Parts` and `File.Warnings`, as the command reads it) lost active content that a part's reading found and nothing else in that part's tally did; it is kept now. Nothing raised such content before the form-field macros.
- Over the corpus with JSON and default options, these and the Word 6/95 entries above together: 13 of the 2,013 dev files change, each only in `input.unread_content`, `input.active_content` and the new `entry_macro` and `exit_macro`: 7 presentations (44 OLE actions, newly active and counted as unread, and one program action, already active, counted as unread), 3 Word documents with form-field macros (1, 4 and 2 macros), and the 3 Word 6/95 documents with numbered paragraphs; no dev workbook changes. 5 of the 515 held-out files change (3 .doc, 1 .ppt, 1 .xls), and only in those warnings and keys (compared by hash, not looked at).
- **What an action of a presentation would run is read as text**, as go-fast-pdf reads what a Launch action would start: a `code` block without a language, stored `macro`, of one line: "Action run macro: " and the macro's name, "Action start program: " and the program (the action's `MacroNameAtom`), "Action OLE verb: " and the number of the embedded object's verb (`oleVerb`), "Action open file: " and the address of a link to a file or another presentation (with or without `Options.Spans`). It records its location: the action's record, as bytes of the `PowerPoint Document` stream (`Loc.Path`, `Loc.Offset`, `Loc.Length`); a link written in several runs is one action, from the first run's record to the last's. There is a block for each action, however many run the same, so that each block traces to its source. The actions of a slide and of its notes page are given on the slide, after what it shows, as go-fast-pdf gives a page's scripts on the page; those of a master, the notes master and the handout master in the stored part, which a presentation with no macros now has for them, once however many slides show them. `input.active_content` says of these actions "(read as text into the stored part)", and they are no longer counted in `input.unread_content`. An action whose target is not text (no `MacroNameAtom`, or a link to a file whose address the presentation does not keep) is its own kind of active content, "action that starts a program, opens a file or runs a macro named by other than text", and is counted in `input.unread_content` as "action whose target is not text", as go-fast-pdf counts a Launch action's. `TestActionTargets`, `TestMasterActionTargets`; `TestOpenFileAction` and `TestActionsCountedPerLink` now expect the new wording, and the latter that each of a master's actions is given once, in the stored part. Over the corpus (JSON, default options), 8 of the 2,013 dev files change, all presentations, only by these blocks (44 OLE verbs, 1 program, 1 file: one for each action counted, each at a place of its own) and the two warnings: the actions that were counted as unread are all given as text now; no exit code changes. 3 of the 515 held-out files change, only in the same way, with 13 blocks for their 13 actions (compared by hash with these blocks and warnings taken out, not looked at).
- **A Word 6/95 document with no comments is no longer counted as holding one comment not read.** Word writes such a document's comments' story as its last mark alone (`ccpAtn` 1, a `PlcfandRef` of one position and no comment), and that story was counted in `input.unread_content` as "1 comment (Word 6/95)", as comment text whose references cannot be read; it is counted now only where the story has text, as the README says. The five Word 6/95 documents of the Microsoft Software Library's application notes that #117 adds to the corpus (WD1015, WD1114, WD1215, WD1216, WD1253) each had it, and lose it. Of the corpus's 37 Word 6/95 dev files, 2 change, LibreOffice's fuzzed `crash-3.doc` and `hang-1.doc`, whose `ccpAtn` is a number past the text: only that warning goes. None of the 10 held-out Word 6/95 files changes (compared by hash). `TestWord6CommentStoryMarkOnly`.
- A sheet's page headers and footers are read by go-fast-core's `headercode`, which go-fast-ooxml uses for `.xlsx` sheets too, in place of this library's copy of the same code. One fix comes with it: a character beyond ASCII written right after `&`, or within a colour's code (`&K` and six characters), was cut, and the bytes left of it were read as U+FFFD; it is kept whole now. Every other header and footer reads as before: JSON and Markdown (with headers and footers) over the 1,111 .xls workbooks of the corpus (890 development, 221 held out) are byte for byte the same.
- **The WordBasic macros of a Word 6/95 template are found, counted and named**, where nothing was said of them: the command table at `fcCmds` in the WordDocument stream (the records of Word 97's `Tcg` in [MS-DOC], coded as these versions write them, which the README describes). Each macro is `input.active_content` ("WordBasic macro"); its name and the description the file gives it are a paragraph of the stored part (`stored` `macro`, its name in `name`: "AutoOpen: Runs when the document opens."); its code, tokenized WordBasic, is not read and is counted in `input.unread_content` ("WordBasic macro (its code not read)", or "execute-only WordBasic macro (its code not read)" where it is XORed with a key). The table's menus and toolbars are stepped over. Every offset and length is checked against the table and the stream: a table that cannot be read to its end is `input.stream_damaged` ("the macro table"), the macros read before that kept; a macro whose code lies outside the stream is not counted. Any Word 6/95 file with a table is read, template or not (a `.doc` may be a template). `TestWord6Macros`, `TestWord6NoMacros`, `TestWord6MacrosUnnamed`, `TestWord6MacrosDamaged`, `FuzzMacros6`.
- **A Word 6/95 paragraph of an outline level or a numbered list whose descriptor gives text and no number (format 255) is given that text as its label**, as a bullet is given: a list item's marker, a numbered heading's, a table cell's text in front of its own; in a symbol font each character as the font's symbol. It was given no label, and nothing counted it. `TestWord6TextLabels`.
- **The corpus has 22 Word 6/95 files more**: 21 from seven application notes of the Microsoft Software Library (WD0264, WD1015, WD1025, WD1114, WD1215, WD1216, WD1253, each a self-extracting zip on a mirror of ftp.microsoft.com) and Wolfram's `MATHMACR.DOT` (MathSource 264): 17 templates with WordBasic macros (1 to 22 each), and 5 documents with none. They are listed in `testdata/corpus-dev.json` with their sources' terms (the notes may be copied unmodified, with all their components, not for profit; Wolfram's states no licence) and are not in the repository. All are development files, whatever their hash says. `testdata/fetch.py` downloads them (`mslib`, `wolfram`), and now undoes PKZIP's implode (method 6), which three of the notes use.
- Over the corpus's `.doc` files, JSON with default options, the three entries above: every one of the 17 templates gives its macros, each named (none execute-only, no table damaged), and the 8 with AutoText entries count them; the 5 documents without macros are unchanged. Of the 714 dev files from before, 4 change, each only by `input.stream_damaged` ("the macro table"): LibreOffice's fuzzed Word 6 files `crash-3.doc`, `hang-1.doc`, `ofz21168-1.doc` and `forcepoint92.doc`, whose command tables lie at offset 0, outside the stream, or do not begin with 0xFF. 1 of the 193 held-out files changes (run and compared by hash, not looked at).
- **The corpus manifest is one file per set**: `testdata/corpus.json` is now `testdata/corpus-dev.json` (2,035 files) and `testdata/corpus-heldout.json` (515), each entry unchanged, so that reading the development files' entries never shows a held-out file's name. The tests and scripts that read it (`internal/msbintest`, `testdata/fetch.py`, the oracle scripts, `bench/baseline.py`) read both and see the same files in the same order; `testdata/fetch.py` writes both, checks the hash of every file of both, and names only a development file it cannot fetch (a held-out one is counted).

## [0.12.0] - 2026-12-08

- **The module moved to `github.com/go-fast-docs/go-fast-msbin`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path. Earlier versions stay available under the old path, `github.com/AOShei/go-fast-msbin`, from the Go module proxy.
- Pins go-fast-core v0.5.0, the same move for core: its types now come from `github.com/go-fast-docs/go-fast-core`, which is why the minor version goes up. The documents the library returns are unchanged.
- The command gofastmsbin reads what it hands to go-fast-ooxml with v0.14.0 of it (from v0.10.1), at its new path; what changed between them is in go-fast-ooxml's changelog.

## [0.11.1] - 2026-12-07

- **With `Options.Cells`, the formulas of a workbook's cells count against the limit on text as they are read**, where only the cells' text did: a formula's text was taken from the budget only when the sheet's tables were made, after every cell of the sheet had been read and its formula kept. A formula that 52,959 cells share, written once in under a kilobyte and reading back as 32 KB for each cell, held 2,862 MiB under a `MaxTextBytes` of 4 MiB and 3,247 MiB under 16 MiB (with `MaxDecodedBytes` the same), and allocated 17,855 MiB; reading now stops once the formulas and stored values kept could not fit, and it holds 23 and 54 MiB and allocates 23 and 78 MiB. As before, the table keeps the rows that fit and `limit.exceeded` says the sheet is cut off. Within the limit nothing changes; a workbook cut off by it may be cut a few rows earlier, as a sheet already was for its text, and keep tables of fewer columns.
- **A formula's references to other sheets cost less**: each sheet's name, as a reference writes it (in quotes where it needs them), is written once for the workbook, not again for each reference of each cell, and a function's call is written once from its arguments. Reading the corpus's workbooks with `Options.Cells` makes 22% fewer allocations (9,937,530 to 7,756,600) and took 6.8% less time (median of 6, 2.69 s to 2.51 s, one worker on a shared machine); without `Options.Cells` 1.5% fewer allocations. The text of every formula is the same, which `FuzzFormula` now checks.
- **A presentation's compressed VBA project that expands past `MaxDecodedBytes` is `limit.exceeded`**, in the stored part, as an embedded object is; it was `input.stream_damaged`, and a project that expanded within what was left of the budget but that the budget could then not take was left out with no warning at all. A project that cannot be expanded is still `input.stream_damaged`. The project now costs 9.6 and 33.6 MiB at the most under limits of 4 and 16 MiB (5.6 and 17.6 before): a document that meets a limit is read a second time, in order, as any is. A workbook's or Word document's project is in the file itself, not compressed in a record, and was already read within the limits.
- **With `Options.Cells`, a cell has only its own formula**: a formula cell that is not given (its result is the empty string) left its formula to the next cell read that was not a formula, a number, a truth value or an error; the formula is now dropped with its cell. Over the corpus's 2,013 dev files with `Options.Cells`, 12 workbooks change, each only by losing such formulas (521 in all, 504 in one file); with default options none. `TestFormulaOfItsOwnCell`.
- **A presentation's compressed object that does not expand is `input.stream_damaged`, not `limit.exceeded`**: a chart or an equation read with its slide, and an embedded object listed or handed on, whose bytes kept compressed could not be expanded were said to be over the limit on what is decoded (and the embedded files after it "listed and not read") whenever there was such a limit, as there is by default. Only one that expands past the limit is `limit.exceeded` now; a damaged one is named among the streams not read to their end, and handed on as a child that says its storage is damaged, as a workbook's or a Word document's damaged object is. Over the corpus's 2,013 dev files one presentation changes, a damaged file from LibreOffice's fuzzing tests, whose two limit warnings become one more damaged stream. `TestPresentationDamagedCompressedObject`.
- **What a limit on decoded bytes leaves of a document is the same for any number of workers**: when a limit is met while several workers read the parts, the parts are read again in order, and that reading had only what the workers had left of the decode budget, which depended on how far each had got. Each reading now counts what it decodes on a budget of its own, taken from the document's only for the reading that is kept, so the reading in order has the whole budget, as a reading with one worker does. With one worker nothing changes. Over the corpus's 2,013 dev files, read with one worker and three times with all of them, under `MaxDecodedBytes` of 64 KiB (with and without `Options.Cells` and a text limit of 64 KiB) the readings now agree; before, 14 files (13 presentations and a workbook) gave the output of one worker only by chance. `TestPresentationDecodeLimitWorkers`.
- `TestAmplification` holds the first three, with every case about text read under both limits.
- Over the corpus's 2,528 files (dev and held-out, held-out run and counted only), JSON with default options and with `Options.Cells`, the first three changes together: no file changes. With `Options.Cells` and both limits at 64 KiB, 21 workbooks change, each cut off by the limit. The 5 presentations that differ there or under a `MaxDecodedBytes` of 64 KiB alone read the same before and after with one worker (see the workers, above).
- Pins go-fast-core v0.4.9, for `limittest` (tests only).

## [0.11.0] - 2026-12-06

- **A numbered paragraph of a Word 6/95 document has its number** (#58): it is a list item (`Ordered`, `Marker` such as "1.", "1)" or "(C)"), where it was a paragraph with no number. Word counts these numbers as it lays the page out; the file stores only each paragraph's kind of list and how its label is made (its format, the text around the number and its first number). They are counted as Microsoft Word showed them in PDFs it made of the dev Word 6/95 documents (Word for the web; Word 95 was not at hand):
  - The paragraphs of lists of numbers, bullets and no labels that follow one another make a run. Its numbered paragraphs count from the first number of their descriptor, across the paragraphs of bullets and with no label between them (Word was seen counting across bullets with text and across empty paragraphs with no label). A paragraph with text that is in none of these lists, an outline level's among them, ends the run, and the next numbered paragraph counts from its first number again.
  - Where Word was not seen, no number is given rather than one that may be wrong, up to the next paragraph that ends the run: a numbered paragraph that is empty or in a table, a run that goes on after an empty paragraph or a table, a paragraph whose descriptor is not the run's, and descriptors that number in tables, restart after headings or put the higher levels' numbers first. The formats are those Word 6 numbers with: 1, I, i, A and a.
  - A numbered heading keeps its number as its `Marker`. A page break inside a numbered paragraph does not count it twice; a section's mark ends its paragraph (where the run of the paragraph's properties ends).
  - Still not read: the numbers of outline levels and of heading styles. Word for the web's PDFs disagree with what the files themselves say for them (a document's own text, and a table of contents Word 6 wrote), so their counting is not known here.
  - `TestWord6Numbers`; `TestWord6Bullets` now expects its numbered paragraph's number.
- Over the corpus's 907 `.doc` files (714 dev, 193 held-out; held-out run and counted only), JSON with and without `-spans`, against 0.10.1: 6 files change, all Word 6/95 documents, and only by paragraphs that become numbered list items: 5 of the 38 dev ones (25 paragraphs, each number as in Word's PDF) and 1 of the 10 held-out ones (8 paragraphs). No Word 97 to 2003 document changes.

## [0.10.1] - 2026-12-05

- **Fields nested more than 64 deep cost a bit each, in every Word document**: past the bound, what is kept of a field is whether its result has begun, not the field, and the text in such fields is no longer checked against every field around it. A Word 97 to 2003 document of 200,000 nested fields with 20,000 characters in them took 80 s and allocated 198 MB; it takes 0.04 s and 110 MB (`TestWordFieldsNestedDeep`). As before, a field past the bound gives its result as text, its code is not kept, and `limit.exceeded` says so; one that brings in another file or runs a program is still counted, by its type number or else the first word of its code, and a picture in the result of an INCLUDEPICTURE field is counted with it. One thing such a field no longer does in a Word 97 to 2003 document: a HYPERLINK field past the bound gives no link (its address is in its code, which is not kept). Fields within the bound are read as before.
- **A Word 6/95 document's DDE fields are said** in `input.active_content`, as a Word 97 document's are; since 0.10.0 they were counted and never said. `TestWord6FieldBounds`.
- **A footnote or endnote of a Word 6/95 document records its location** (`Loc.Chars`, `Loc.CharsLength`): its story's characters in the document's one count, as a Word 97 note's; it had none, though the README said every block of a Word document has one. `TestWord6NotePlaces`.
- **A field in a Word 6/95 footnote or endnote is counted** in `input.external_reference` or `input.active_content`, as one in the body, a header or a comment is; it was not. `TestWord6NotePlaces`.
- **The bounds of a Word 6/95 document are said** (`limit.exceeded`), as a Word 97 document's are: comments past 1,048,576 (`TestWord6CommentsBound`), fields nested more than 64 deep and field codes longer than 65,536 bytes (`TestWord6FieldBounds`). A field nested past the bound is read as in a Word 97 document (above), where its code was read as the code of the field around it (or as text) and its marks ended the fields around it.
- **The `text.unmapped_glyphs` warning of a Word 6/95 document names the code page its characters were in** (a run's is its font's, since 0.10.0), all of them where there are several; it named the document's. `TestWord6UnmappedCodePage`.
- Comments in the Word 6/95 reader and the README's Status line brought up to date with what is read.
- Over the corpus's 907 `.doc` files (714 dev, 193 held-out; held-out run and counted only), JSON with and without `-spans`, against 0.10.0: 4 files change, all Word 6/95 documents: 3 of the 38 dev ones, only by the places of their 5 footnotes, and 1 of the 10 held-out ones. No Word 97 to 2003 document changes (652 dev, 172 held-out), nor any of the other 35, whose version the comparison did not tell. No file of the corpus nests fields past the bound, has a field code past its bound or comments past theirs, or has a DDE field.

## [0.10.0] - 2026-12-04

- **Word 6/95 documents give their headers and footers, comments, field codes and links**, as Word 97 to 2003 documents do; they were counted in `input.unread_content` and not read. What is read is checked against the files of the corpus and their LibreOffice twins:
  - **Headers and footers**: which story is which header or footer by the document's and each section's flags (grpfIhdt). The flags are numbered from the low bit, 0x01 the header of even pages; a section's changes begin with a count of two bytes. In every dev file with headers the stories the flags account for are all the stories there are. Before the text and after it, each text once, declared hidden where the document's own settings switch off every story that has it (even pages where pages do not face, first pages where no section has its own), as in Word 97.
  - **Comments**: notes after the paragraph that refers to them, with their author's name (`author`): a comment's record (20 bytes) gives the author's number at byte 10 among the owners' names, as the one dev file with comments shows (its LibreOffice twin names the same authors).
  - **Field codes** are notes after their paragraph (`stored` `field_code`), from the field's begin mark to its end mark; a HYPERLINK field's result is a link span with `Options.Spans`. A field that brings in another file is counted in `input.external_reference`, one that runs something in `input.active_content`.
  - A story of the headers that no section's flags account for is still counted in `input.unread_content`, and so is comment text whose references cannot be read.
  - `TestWord6HeadersFootersComments`; `TestWord95` gains its field codes.
- **A Word 6/95 run is decoded in the code page of its font's character set** (the run's font, sprmCFtc, over its character style's and its paragraph style's), where the whole document was decoded in one code page: a Japanese document's German text in a Western font is German ("zurück", "öffentlicher", "(§"), not Shift-JIS ("ﾖffentliche", "(ｧ", and U+FFFD for the "ü" of "zurück"). A font that names no character set (the default, symbols, the Macintosh's, the console's) is in the document's code page, as before. Only documents whose fonts name a code page other than the document's read their runs' properties for it. Of the 38 dev Word 6/95 documents one changes, and its non-ASCII words now all match its LibreOffice twin's (22 of 22, against none); decoding the Western character set in the document's code page instead changes nothing. One held-out document changes. `TestWord6MixedCodePages`.
- The README states two limits (#59, #63): row *i* of a workbook's table is the first row of its `Loc.Range` plus *i* (every one of 10,283 sheet tables of 300 dev workbooks has a row for each row of its range), so `Table.RowLocs` stays empty for workbooks; and a text box of a Word document's headers' story that no shape anchors is not given, since nothing says which header or footer it belongs to.
- An embedded object whose storage's name holds a C1 control character (U+0080 to U+009F) is given with no place (`Source.Origin`), as one with any other control character was: the place broke go-fast-core's `Validate` (found by FuzzExtract). Every name given as a path, an embedded workbook's stream for its chart's columns among them, is checked with go-fast-core's `PathOK`. `TestOriginPathControl`.
- Pins go-fast-core v0.4.6 (faster cleaning of non-ASCII text, and `PathOK`).
- List numbers of Word 6/95 numbered paragraphs stay unread (#58): Word counts them as it lays the page out, and how it counts them is not known well enough to give numbers that are right.
- Over the corpus (dev and held-out, held-out run and counted only): only Word 6/95 documents change, 17 dev and 5 held-out. Dev: 7 headers, 23 footers, 3 comments and 207 field codes gained, and 12 `input.unread_content` warnings replaced by what they counted; held-out: 10 headers, 15 footers and 440 field codes gained. No Word 97 to 2003 document changes.

## [0.9.0] - 2026-12-04

- **The picture an embedded object shows in a Word document names its document** (`Attrs["child"]`, go-fast-core's `AttrChild`, from 1): the picture in the result of the object's field. Its number is known when the body is read (the objects read in place, equations and Microsoft Graph charts, are no documents and take no number), so it is given in the parts streamed too. `TestWordObjectPictureNamesChild`.
- **An embedded object of a workbook says which sheet and cell it stands at** (`Source.Origin.Part` and `Loc.Range`, beside its storage in `Loc.Path`): from the Obj record that names its storage (`FtPictFmla`), at the cell its shape is anchored to. `TestWorkbookObjectSheet`.
- **An embedded object whose storage is so damaged that nothing of it could be read is listed** as a child with a `child.failed` warning, where it was left out: every object that is not a link or an equation now has a child, which is what lets its picture's number be known before the objects are handed on.
- Over the corpus (dev and held-out, held-out run and counted only): output the same but for these; 290 dev and 25 held-out pictures name their object's document; 33 of the 37 dev workbook objects name their sheet and cell; one dev file gains the child of a damaged object.

## [0.8.0] - 2026-12-04

- **Each column of an Excel 97-2003 chart's table says which cells it is taken from** (`Table.ColLocs`, go-fast-core v0.4.2; the source-traceability audit's fix 10): its series' reference (BRAI) written as a formula writes it, with its sheet (`Data!$B$2:$B$9`), the categories' range for each category column. A reference to the chart's own sheet is given its sheet's name; one that is not one range of this workbook (another workbook's cells, a defined name) gives none. A Microsoft Graph chart of a Word document whose series name cells of its data sheet names the object's workbook stream (`Loc.Path`, `ObjectPool/_2001/Workbook`); one of a presentation, a record of its stream with no path, gives none. `TestShapesPicturesAndCharts`, `TestWordGraphChartRanges`.
- **The command has `-loc-markers`** (go-fast-core v0.4.2): in Markdown and text, a line before each block with its place.
- Pins go-fast-core v0.4.2. Over the corpus (dev and held-out, held-out run and counted only): output the same but for the column places; 894 of 1,169 dev and 125 of 153 held-out `.xls` chart columns have one; the workbooks embedded in `.ppt` and `.doc` files name their own cells.

## [0.7.0] - 2026-12-03

- **Every embedded object says where it stands, as far as the file says** (`Source.Origin`, go-fast-core v0.4; the source-traceability audit's fix 9): a Word document's object its body and its storage in the compound file (`Loc.Path`, `ObjectPool/_989232967`); a workbook's its storage; a presentation's the first slide that shows it (`Part`), from the shapes that refer to it. Over the dev files: every `.doc` (368) and `.xls` (37) object, and 446 of the 471 `.ppt` objects (the others are shown on no slide: on notes pages or masters). Not yet: the picture an object shows in a Word document naming its document, and a workbook object's sheet. `TestObjectOrigins`. Pins go-fast-core v0.4.1.
- **The command writes embedded objects as documents of their own with `-children=separate`**, each after its file with its `source.origin`; JSON is then a document a line rather than a part at a time.

## [0.6.0] - 2026-12-03

- **Every block of a Word document records its location, as character positions** (`Loc.Chars`/`CharsLength`, go-fast-core v0.4.0; the source-traceability audit's fix 6: `.doc` blocks had no place but a bookmark, 2.6%). Word counts a document's text in character positions (UTF-16 code units), one count over all its stories; a `.doc` has no byte place a reader opens. A paragraph covers its characters, its mark included; a table and **each row** (`Table.RowLocs`, new) from its first paragraph to the mark that ends its last row; a footnote, endnote or comment its story's characters; a field's code note its field from begin to end mark (a table of contents' over all its paragraphs); a picture, text a tracked change removed, a drop-down field's entries, the characters of their paragraph; a run of code paragraphs joined into one block, all of them. Word 6 and 95 too.
- Over the dev `.doc` files: 99.98% of body blocks are placed (83,749 of 83,762). Read straight from the document's text at each place (`doc.TextAt`), 98.7% of placed Word 97-2003 blocks hold their words in order; the others hold text that is not stored there as characters (a drop-down field's entries, computed list labels, a symbol font's characters, WordArt placed at its paragraph, equations, merged cells' text in another order) — `TestDocCharsCorpus`, which requires 98%. Output otherwise the same over every `.doc`, `.xls` and `.ppt` of the corpus, dev and held-out (held-out run and counted only), with and without spans. `FuzzWord` 200 s.
- Cost on the dev `.doc` files: +0.85% instructions, +1.9% bytes (the rows' places).

## [0.5.2] - 2026-12-03

- **Word 95 files with extended characters are read in full.** A Word 6 or 95 file whose header sets the flag fExtChar, saved with a piece table, holds its text in pieces as Word 97 does, in units of two bytes but where a piece says it is of bytes. (Corrected under Unreleased, 2026-12-11: those units are not UTF-16 but characters of the run's code page, one or two bytes each; this release read them as UTF-16, which held for Bug51944's ASCII text and not for its two units past ASCII, nor for the Korean, Chinese and Traditional Chinese files of the corpus.) Every piece was read as bytes, so such a file gave half its text, garbled (`poi/test-data/document/Bug51944.doc` of the corpus: 1,661 characters, against 3,294 now, word for word those of its LibreOffice twin but three, where the file holds the code units U+350D and U+1092, which LibreOffice shows as "5" and "’"). Characters past ASCII and pairs of surrogates are read as they are; runs, paragraphs and notes, whose places count characters, fall where they should (`TestWord6WideText`). A file without that flag, or without a piece table, is read as before: no other `.doc` of the corpus changes (dev and held-out, held-out run and counted only).
- **Word 6 and 95 text is read faster**: the piece that holds a character is looked for only past the end of the last one, not for each character. 17% fewer instructions over the corpus's other 33 dev Word 6/95 files; output unchanged.

## [0.5.1] - 2026-12-03

- **Pins go-fast-core v0.3.1; embedded objects are handed over with `OwnedBytes`.** The file of an embedded object (of a Word file or an Excel workbook, read by core's `oleobject` into a buffer of its own) and an object of a presentation (expanded for the call, or a record of the presentation's stream, which is read into a buffer of its own and not written into after it is decrypted) are given to `Options.Child` as `gofastcore.OwnedBytes(data)` instead of `bytes.NewReader(data)`, so that go-fast-pdf reads an embedded PDF in place, without a second copy. The output is unchanged.

- **The command pins go-fast-ooxml v0.10.1**, which hands its embedded files over the same way.

## [0.5.0] - 2026-12-03

- **A macro's language is `Block.Language` (go-fast-core v0.3.0, schema 0.4)**, `"language"` on the block in JSON, where it was `Attrs["language"]`: VBA modules (`vba`) and Excel 4 macro sheets (`excel4`) in the stored part. Pins go-fast-ooxml v0.10.0 for the command.

## [0.4.0] - 2026-12-02

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **Pins go-fast-core v0.2.5; the command writes its JSON with core's
  `AppendJSON`** (`Document.AppendJSON` for the document's own fields
  and what follows its parts, `Part.AppendJSON` and `Block.AppendJSON`
  for each part and block, indented to the depth they stand at), in
  place of `encoding/json`, and the cells of a table with core's
  `AppendJSONString` (v0.2.5), straight into the output's buffer, so the
  whole document is in the form `AppendJSON` writes on every toolchain
  (built by Go 1.26, `encoding/json` would write a byte that is not
  UTF-8 in a cell as `\ufffd`, and U+FFFD everywhere else). The command
  no longer encodes with `encoding/json`, and the program is about 1 MB
  smaller. The go-fast-ooxml pin
  is unchanged. The command still writes a part at a time, a block at a
  time and a table a row at a time, never the whole document's encoding,
  and the output is the same bytes: the command at the previous main and
  this one, run over the 2,531 .doc, .xls and .ppt files of the corpus
  (the shared corpus has none) (one input indented; 40 inputs to a run,
  one line each; with `-spans`, `-cells` and `-workers 4`; Markdown),
  wrote the same standard output, standard error and exit status in all
  5,260 runs of each. The command keeps one buffer from one document to
  the next, dropped after a document that grew it past 64 MiB; it holds
  about one block's encoding. Whole-command instructions (every
  instruction of the process, one worker, each batch in runs of 100
  files, the fewest of 5 rounds), against the previous main: .doc (908
  files) −15.8%, .xls (1,112) −5.5%, .ppt (511) −15.6%. Of that, core
  v0.2.4 with the command as it was gives −0.8%, −1.4% and −0.7%; the
  JSON writing alone −15.1%, −4.2% and −15.0%. Peak resident memory, the
  least of 5 runs: `large.xls` 94.5 MiB before and after, `large.doc`
  69.6 to 67.6 MiB, the largest .ppt that reads (17 MB) 40.4 to 40.6
  MiB, all with one worker; over each batch's runs, the largest peak
  went from 75.8 to 78.0 MiB (.doc), 201.5 to 205.7 MiB (.xls) and 63.8
  to 66.0 MiB (.ppt). The cells written with `AppendJSONString` in place
  of `encoding/json` (measured last, against the main that already had
  the rest): writing the rows of every sheet of the .xls batch (22.1
  million cells) takes the same instructions (+0.1%), the whole command
  .doc −1.1%, .xls −0.2%, .ppt −0.9%; the same bytes in all 5,260 runs.

## [0.3.0] - 2026-12-02

- **Pins go-fast-core v0.2.3.** The command uses core's
  `Document.Remarks` (the line on standard error naming a document's
  warnings of severity error) and `PointToGofast` (the message of an
  embedded file it does not read names `gofast`) in place of its own
  copies; what it writes is the same.
- **The command's message for an embedded file it does not read names
  `gofast`**: such a file is listed with `child.unsupported`, and the
  message now ends "the command gofast of github.com/AOShei/go-fast reads
  embedded files of every go-fast format", as in every go-fast command.
### Added

- **Excel: page headers and footers** (M10), as go-fast-ooxml gives a
  .xlsx sheet's `headerFooter` (its O5): the Header and Footer records,
  and the HeaderFooter record's texts for the even pages and the first
  page (Excel 2007 on), are `header` and `footer` blocks of the sheet,
  the headers before its cells and the footers after them. The left,
  centre and right sections are a tab apart; the fields Excel fills in
  are written as its dialog names them (`&[Page]`, `&[Pages]`, `&[Date]`,
  `&[Time]`, `&[File]`, `&[Tab]`, `&[Path]`, `&[Picture]`); "&&" is an
  "&"; fonts, sizes, colours and the like are left out. An even page's
  where odd and even pages do not differ, and a first page's where the
  first does not, are declared `hidden`. A custom view's are not the
  sheet's. Excel 5/95 is read too. Before, they were lost with no
  warning.
  - **In the corpus:** 267 of 863 development workbooks gain 428 headers
    (6 hidden) and 544 footers (8 hidden); 58 of 213 held out gain 79
    headers and 83 footers (1 hidden each). 70 development and 9
    held-out sheets that had no text now have these.
  - **Against the .xlsx twins read by go-fast-ooxml:** 946 headers and
    footers agree (159 held out). Of those only here, 25 hold a picture
    (`&[Picture]`), which LibreOffice leaves out of the .xlsx, and 1 is a
    first page's, which it leaves out too. Of those only in the twin, 96
    are LibreOffice's own ("&[Tab]", "Page &[Page]") for sheets with none,
    and 18 are of chart sheets, which LibreOffice turns into worksheets:
    a chart sheet's are not read, as go-fast-ooxml reads none of a
    `chartsheet`.
- **Excel: the messages of data validations** (O6), as go-fast-ooxml
  gives a .xlsx file's: the title and text of the input message and of
  the error message, of any kind of validation, are `note` blocks of type
  `attribute` at the cells it is for, the attribute's name (`promptTitle`,
  `prompt`, `errorTitle`, `error`) in `attribute`, the ranges in
  `Loc.Range` as the file writes them, following the table those cells
  are in. Before, they were lost with no warning.
  - **In the corpus:** 27 development workbooks gain 810 notes (116
    prompt titles, 143 prompts, 215 error titles, 336 errors); 8 held out
    gain 88.
  - **Against the .xlsx twins:** 808 of the 810 development notes and
    all 88 held out have a note of the twin with the same attribute and
    text. Their ranges differ where LibreOffice cuts a whole column down
    to the rows in use and orders the ranges anew (B1:B65536 here,
    B1:B1030 in the twin).
- **Word: a template's AutoText** is read into the stored part, after
  the document variables, as go-fast-ooxml reads a .dotx file's building
  blocks: a template keeps it in a glossary document, a second document
  in the same streams whose file information block is at `pnNext` × 512
  ([MS-DOC] 2.5.2, `fGlsy`), its items named by `SttbfGlsy` and placed by
  `PlcfGlsy`. Each item is read as the body is, its blocks `stored`
  `building_block` with the item's name in `name`; a named AutoText item
  has `gallery` `autoTxt`, the gallery Word gives AutoText in a .dotx
  file, and a formatted AutoCorrect item none. An item with no text
  gives nothing. No file of the corpus has AutoText (two templates, one
  held out, have none); the reading is tested on a template written by
  the test harness.

- **Excel: pivot caches whose source is gone** (B3), as go-fast-ooxml
  reads a .xlsx file's: where a cache's source ([MS-XLS] SXVS and its
  DConRef, DConName or DConBin, or the ranges of a consolidation) is
  another workbook, a database, scenarios, or a sheet or name the
  workbook no longer has, its stream in the `_SX_DB_CUR` storage is read
  into the stored part, after the properties and the macros: a `table`
  with `stored` `pivot_cache`, its fields' names as the header row and a
  row for each record (values named by number in SXDBB, or given in
  place), or, for a cache that keeps no records, the values each field
  takes, a column each. Values are written as go-fast-ooxml writes a
  .xlsx cache's (numbers to fifteen digits, TRUE and FALSE, dates in ISO
  8601, a time alone on 1899-12-31). A cache fed from outside the file
  counts once in `input.external_reference`. Before, the records were
  not read, and not counted.
  - **In the corpus:** 3 development workbooks and 1 held out each gain
    one cache, all fed from another workbook (9,613, 1,197 and 768
    records, each as many as the cache says it holds), and one more
    reference outside the file; nothing else changes. The other 18
    development and 3 held-out caches are drawn from a sheet of their
    workbook. LibreOffice leaves out of the .xlsx twins the caches whose
    source is another workbook, so the twins cannot be compared.
  - **Not read:** the formulas of calculated fields (SxFmla, whose
    field names are PtgSxName tokens the formula reader does not know
    yet), which go-fast-ooxml gives for a .xlsx file as "Name:
    =formula"; one development and one held-out cache have one.

- The handout master of a presentation gives its header, footer and text
  of its own once, with the first slide, as `header` and `footer`
  (declared `hidden` where the record of what notes pages and handouts
  show says so), as go-fast-ooxml gives a .pptx handout master (O10). It
  was not read. In the corpus 40 development presentations gain 49
  headers and footers (most the author's name in the footer) and 11 held
  out 16.
- A drop-down form field of a Word document gives its entries as a
  `choices` note after its paragraph, one per line, with the field's name
  in `field`, from its form field data, as go-fast-rtf and go-fast-odf
  give theirs; what was chosen is the field's result, text, as before.
  They were counted in `input.unread_content`, as they still are where
  the data cannot be read. In the corpus 7 development documents gain 17
  lists.
- A Microsoft Graph chart embedded in a Word document (`EMBED
  MSGraph.Chart.8`) is read in place from its datasheet, as on a slide: a
  chart table after the paragraph where its picture stands, in place of
  the picture; it is no longer an embedded file nobody reads. In the
  corpus 2 development documents gain 10 charts.
- A comment of a Word document saved by Word 2002 or later says when it
  was made (`Attrs["date"]`, from the ATRDPost10 of the file's
  `AtrdExtra`), as go-fast-ooxml gives `w:date`. In the corpus 16
  development and 2 held-out documents gain dates.
- The text of a WordArt shape in a Word document (`gtextUNICODE`: a
  watermark is one, in a header) is the shape's text, a paragraph a line
  after the paragraph it is anchored in, a line of the header in a
  header, as the readers of workbooks and presentations give it and as
  go-fast-ooxml and go-fast-rtf give theirs. It was left out without a
  word. In the corpus 12 development documents gain it (11 header or
  footer lines, 3 paragraphs; a watermark repeated in each section's
  header is given once, as every header text is) and 2 held out.
- Word's horizontal line (Format, Borders and Shading, Horizontal Line: a
  shape in the line of the text its properties mark one, `fHorizRule`)
  is a `thematic_break` in the body, as go-fast-ooxml gives `o:hr` and
  go-fast-rtf `fHorizRule`; it gave nothing, or the picture of the line
  where it had one. In a table, a header, a note or a text box it stays
  as it was. In the corpus 5 development documents gain 9 breaks and 1
  held-out document 4.
- A Word 6/95 document says what it has that this library does not
  read: its comments ("3 comments (Word 6/95)", counted by their
  references) and its headers and footers (the stories of them with
  text, "2 headers or footers (Word 6/95)"), in `input.unread_content`.
  They were lost without a word; reading them waits for the Word 6
  specification. In the corpus 17 development and 5 held-out documents
  gain the warning.
- **`Image.Href`** (go-fast-core v0.1.33): a picture that is itself a link
  says where it leads, whether or not `Options.Spans` is set (it is a
  field of the image, not a span, as go-fast-rtf gives it), and is charged
  to the text budget with its description:
  - on a slide or a master, a picture whose click follows a link
    (InteractiveInfo, "Hyperlink to: URL" and the like), at the address
    its text would be given; not what the mouse passing over it does,
    nor a click that starts a program, runs a macro or opens a file
    (active content), nor a jump to a slide of the presentation;
  - in a Word document, a picture in the line of the text that stands in
    the result of a `HYPERLINK` field, at the field's address; and a
    picture (in the line or drawn over the page) with a hyperlink of its
    own (`pihlShape`);
  - on a sheet, a picture with a hyperlink of its own (`pihlShape`): an
    address, or `#Sheet!A1` for a place in the workbook.
  `Markdown()` writes the link around the picture. A hyperlink of the
  drawing layer is read as a cell's (`HLink`) is, by one reader. In the
  corpus 17 files of the development set gain 39 linked pictures (9
  presentations 30, 7 Word documents 7: 6 by a `HYPERLINK` field and 1 by
  `pihlShape` on a picture over the page, 1 workbook 2, to places in
  it), and 5 held out gain 36.
- `input.external_reference` counts pictures linked to a file or an
  address (the shape's `pibFlags` says the picture is linked), in the
  three formats (in a presentation, on its slides and masters and not on
  its notes pages: speaker's notes are text with their formatting, as
  current PowerPoint lets them be, in a .ppt file as in a .pptx one),
  and in Word documents the fields that bring in a file:
  `INCLUDEPICTURE`, `INCLUDETEXT`, `INCLUDE`, `LINK` and `IMPORT`, as
  go-fast-rtf counts them. A linked picture that is the result of an
  `INCLUDEPICTURE` field, and a `LINK` field whose object is a linked
  object, are counted once. A `DDE` or `DDEAUTO` field of a Word
  document is `input.active_content`. Nothing is fetched or run.
- In a Word document of Word 97 to 2003, a header or footer the
  document's own settings switch off is declared `hidden`, with the
  field codes that follow it: a first-page one where no section that
  uses it has a different first page, an even-page one where the
  document does not have different odd and even pages, as go-fast-ooxml
  declares them. A header or footer whose text is that of one that is
  shown is given once, as before, and is shown.

- A table on a slide has the name of its group in `Attrs["name"]`
  (`wzName`, "Table 3"), as go-fast-ooxml gives a table on a slide its
  frame's name and go-fast-odf its frame's: cleaned, held to the length
  of a name with a cut said by `limit.exceeded`, and not charged to the
  text budget. A group with no name gives the table none; PowerPoint 97
  to 2003 writes no names, so most tables of such files have none. In the
  corpus 9 tables of 7 presentations gain a name; 450 have none.

### Changed

- **go-fast-core v0.2.2 is required.** Its `oleobject` gives an embedded
  object's storage whose only stream that could hold the file is empty
  as the storage itself (`application/x-ole-storage`), and its `xmlscan`
  (used here by go-fast-ooxml, for the Office Open XML files embedded in
  a document) reads end tags and prefixes as strictly as XML requires.
  Over the test corpus (8,067 files, the held-out ones run and counted
  only), as JSON with spans and cells, the output is byte for byte the
  same. The command keeps go-fast-ooxml at
  `v0.7.7-0.20261201190836-bb27233ba9e7`.
- **Spans give only the formatting of the run and its character
  style** (Andrew's decision), as go-fast-ooxml gives a .docx file's:
  bold, italic, underline, strike-through, super- and subscript that a
  paragraph's style gives every run of the paragraph are no longer
  spans, in Word 97 to 2003 and in Word 6/95 documents. A run that sets
  one of them itself (on, or the opposite of its paragraph's style), or
  whose character style does, is a span as before. Hidden text is
  declared whatever sets it, its paragraph's style included, as before.
  - **In the corpus** (spans on): 234 of 714 development Word documents
    and 62 of 193 held out change. Styled spans: bold 23,685 to 18,163,
    italic 12,854 to 11,642, underline 6,549 to 6,195, superscript
    1,895 to 1,756; strike-through and subscript unchanged.
  - **Against the .docx twins** (857 documents, the 13.9 million
    characters of the blocks both libraries give with the same text):
    the characters whose styles agree with go-fast-ooxml's rise from
    98.22% to 99.60% (development 98.26% to 99.58%, held out 98.09% to
    99.63%). Bold that only this library gave falls from 163,311
    characters to 7,628, italic from 55,192 to 9,382, superscript from
    12,847 to 7. Bold that only go-fast-ooxml gives rises from 1,174 to
    1,488 characters, in two documents: there LibreOffice wrote a
    caption style's bold as the run's own and left the paragraph with
    no style.

- **Custom properties are stored data.** A property the author or a
  program defined is a block of the stored part, `stored`
  `custom_property`, its name as written in `name` and the text "name:
  value", as go-fast-core v0.2.0 asks of every library (T10); it was in
  `Metadata.Extra` as `custom.<name>`, the name in lower case. The
  stored part comes after the document variables of a Word document and
  before its VBA projects; a file with custom properties and nothing
  else stored now has a stored part. In the corpus 218 development and
  64 held-out files change (213 of them gain a stored part).
- The names of a Word document's paragraph styles are read by
  go-fast-core's `KindOfStyle`, the one table every library uses: as
  before for Title, Subtitle, Heading 1 to 9, the quotation and the code
  styles; new, LibreOffice's Heading 10 (a heading clamped to level 6,
  its level in `Attrs["level"]`), its escaped names
  (`Preformatted_20_Text`), and an empty paragraph of the Horizontal
  Line style in the body, a `thematic_break`. No file of the corpus
  changes. Word 6/95 documents keep knowing headings by their built-in
  style numbers.
- Embedded objects of Word documents and workbooks are read with
  go-fast-core's `oleobject` (the code moved there from this library's
  `internal/embed`, which keeps finding the storages and handing the
  files on). The same files are handed on with the same names, except
  that an object holding an equation of Equation Editor or MathType
  ("Equation Native") that is not read as text is no longer handed on as
  a compound file nobody reads: it is counted in `input.unread_content`
  ("1 equation"), as core's package says of it. A packaged file whose
  name is cut to a label's length says so (`limit.exceeded`). No file of
  the corpus changes.
- **One warning per shared code, worded by go-fast-core v0.2.0.** Active
  content is one `input.active_content` for the document, worded by
  `ActiveContentMessage` with the kinds go-fast-ooxml names ("1 VBA
  project (macros) (read as text into the stored part), 2 DDE fields,
  which ask another program for data; none of it is run"); a workbook
  with a VBA project and macro sheets gave two. The property streams that
  could not be read to their end are named in the one
  `input.stream_damaged` with the other streams ("2 streams could not be
  read to their end (the property stream SummaryInformation, ...)"),
  where each gave a warning of its own; `input.repaired` for a damaged
  compound file and for a presentation's edits found by search is one
  warning naming both. The text and decode budgets' `limit.exceeded` is
  worded by `TextLimitMessage` and `DecodeLimitMessage` ("the limit on
  text (Limits.MaxTextBytes) was reached; the sheet is cut off there").
  In the corpus 162 development and 45 held-out files change wording;
  16 development files lose a second `input.stream_damaged` and 3 a
  second `input.repaired`, 1 a second `input.active_content`.
- Requires `go-fast-core` v0.2.0 (schema 0.3). The command reads
  embedded Office Open XML files with go-fast-ooxml at the commit that
  moved it to core v0.2.0 (a pseudo-version,
  v0.7.7-0.20261201190836-bb27233ba9e7): v0.7.6 imports core's package
  `hidden`, which v0.2.0 removes. The release pins go-fast-ooxml v0.8.0
  in its place.
- **The command says where files of other formats are read.** An
  embedded file that is neither a binary Office file nor an Office Open
  XML file is still listed only (`child.unsupported`); the command's
  documentation and the README now name the umbrella command `gofast` of
  go-fast, which reads documents with files of other formats in them.
  Library commands hand embedded files only to the extractors they
  already import, one way (go-fast-core's README, Dependencies).
- **Word list numbering is go-fast-core's `numbering`** (core v0.2.1),
  the engine go-fast-ooxml and go-fast-rtf count lists with too. This
  library still reads the list table and its overrides (PlfLst, PlfLfo)
  into `numbering.Lists` (a level's paragraph style by its number, as
  text); its own copy of the engine is gone. Requires `go-fast-core`
  v0.2.1. Over the 907 Word documents of the corpus the output is byte
  for byte the same.

- **A shape with a large table of properties is read in time in
  proportion to it** (F3 of the second benchmark): each property of an
  OfficeArt table (an OPT record, up to 4,095 properties) was looked for
  among those read before it, so a large table took time in the square
  of its size. Past 32 properties on a shape, a mark of the numbers it
  has (a bitset, allocated once per reader) lets a new property be added
  without a search; a property given again still keeps the later value.
  Smaller tables are read as before. Measured in-process with one worker
  (user-space instructions, base and head in turns, best of six rounds):
  `001016.ppt` 16.00 to 3.66 million instructions (-77%), `003653.ppt`
  5.17 to 2.61 million (-49%), the 510 presentations of the corpus -1.5%,
  `large.ppt` unchanged (+0.08%, within the spread of the runs);
  allocations of the batch +0.01%. The output of every file of the
  corpus is byte for byte the same, with and without spans and images.
- Reading a presentation takes fewer instructions and allocations, with
  the same output: the reading order works in buffers the slide's reader
  keeps and sorts indices, not copies of the shapes; the fields of a text
  are a slice, not a map; a shape's properties are a slice reused from
  shape to shape, not two maps per shape (in Word and Excel drawings
  too); a character's symbol font is looked up only where its font is
  one. Measured in process against the release before, one worker, user
  instructions: `generated/large.ppt` -23.5% instructions, -27.7%
  allocations, -13.6% bytes allocated; the 510 presentations of the
  corpus -11.1%, -21.0%, -4.3%; Word documents -0.5% and -2.1%
  allocations; workbooks unchanged.
- **`input.unread_content` is worded by go-fast-core's
  `UnreadContentMessage`**, as in every library: each kind with how many,
  in the singular or the plural as the number asks, the most numerous
  first ("2 objects in speaker notes, 1 chart in speaker notes"; it was
  "1 chart in speaker notes, 2 object in speaker notes", the notes kinds
  in the singular whatever the number and "10" sorted before "2"). The
  kinds of speaker notes are go-fast-ooxml's, word for word, with their
  plurals ("pictures in speaker notes", "audio or video clips in speaker
  notes"), and the sounds and videos of a presentation are "audio or
  video clips", as go-fast-ooxml names a clip on a slide (they were
  "sounds" and "videos"). The numbers do not change. One action that is
  active content is "1 action that starts a program, opens a file or runs
  a macro; none was run" (it was "1 actions that start ..."), as in
  go-fast-ooxml. In the corpus the wording changes in 29 files of the
  development set and 6 held out (`input.unread_content`) and in 2 and 2
  (`input.active_content`); no count changes.
- **The shapes of a slide and of a notes page are read in go-fast-core's
  order** (package `order`, moved there from go-fast-ooxml), built as
  go-fast-ooxml builds it for a .pptx slide, so that a presentation reads
  in the same order in either format: the title first; then each
  top-level shape or group as one unit, at the box around what in it is
  read, from the top down and left to right among units that start above
  the middle of the first of them; what lies wholly outside the slide (or
  the notes page) after what is on it; what has no place last; and the
  shapes of a group in the same order among themselves. Before, every
  shape was sorted by its top, then its left, groups or not. In the
  corpus 972 of the 6,103 slides of 193 of the 409 presentations of the
  development set change order (and 45 slides of presentations embedded
  in other files), and 205 of 1,282 slides of 45 of 101 presentations
  held out (and 16 embedded); the text of no slide changes.
- **A region of a sheet is one table, however large.** go-fast is not a
  text splitter or chunker (go-fast-core's series convention): a region
  of more than 1,048,576 cells was written as several tables, each a run
  of its rows, the later ones continuing the one before; it is now one
  table, as go-fast-ooxml now gives it. The cells a workbook may hold
  (`Extractor.MaxCells`, 20 million) and the text budget bound it, as
  they did: past either, the table keeps the rows that fit and
  `limit.exceeded` says so. A sparse region is still written as tables of
  one row each (`table.region_split`). In the corpus two workbooks of the
  development set (govdocs 000034 and 000043, a region of 25 and 26
  columns by some 50,000 rows) and one held out give one table where they
  gave two; notes on its cells now follow the whole table. Peak memory
  and time do not change: a generated sheet of 65,536 rows by 64 columns
  (4.2 million cells, four tables before) peaks at 359 MB either way in
  0.23 s (JSON), under a 4 GB cap; `generated/large.xls` (1,966,080 cells
  on three sheets, never cut) at 160 MB in 0.10 s, before and after.
- Speaker notes of a presentation are text with its formatting, read as
  go-fast-ooxml reads them in a .pptx file (one definition for both
  libraries). The text of every shape of a notes page is a speaker's
  note, as before, with its links (not counted in
  `input.external_reference`, as before), now in the order the shapes of
  a slide are read in (from the top down, then from the left across;
  before, in the order of the file). New:
  - a table on a notes page is a `table` block, named as on a slide
    (before, it was left out);
  - the page's own header and footer follow its notes (before, they were
    among them), and the notes master is read: its header and footer,
    where the page has none of its own, and its own text follow as
    `header` and `footer`, a header or footer the presentation does not
    show declared `hidden`;
  - the date and page-number placeholders of a notes page are not given
    (before, they were footers); a page-number field in text shows the
    slide's number, as before;
  - pictures, Microsoft Graph charts, sounds and videos and other
    embedded objects (equations among them) on a notes page are counted
    in `input.unread_content` as "picture in speaker notes", "chart in
    speaker notes", "audio or video clip in speaker notes" and "object
    in speaker notes", word for word as go-fast-ooxml names them (in the
    singular whatever the number: "2 object in speaker notes"; before,
    nothing said they were there), and a chart
    or an equation only notes pages show is listed with the embedded
    files (before, it was in neither).

  In the corpus 19 presentations of the development set and 8 held out
  change. The notes master gives headers and footers in 15 of them (in
  5, the text box of its page number, "Page 3" or "3"); in 6 the notes
  of a page change order; one held-out presentation counts an object in
  its speaker notes, now an embedded file. No date or page-number
  placeholder of a notes page in the corpus has text.
- A click action of a presentation that opens a file ("Hyperlink to:
  Other File", the `ppaction://hlinkfile` of a .pptx file) is counted in
  `input.active_content` with the actions that start a program or run a
  macro, as go-fast-core's README lists an action that opens a file and
  as go-fast-ooxml counts `ppaction://hlinkfile`; on text its address is
  still given as a link's. The message is go-fast-ooxml's: "N actions
  that start a program, open a file or run a macro; none was run" (it
  said "actions on slides that start a program or run a macro"). In the
  corpus one presentation of the development set and one held out gain
  the warning, and one changes only its wording.
- The message of `input.external_reference` is worded by go-fast-core's
  `ExternalReferenceMessage`, as in every library: "3 references to
  files or addresses outside the document; nothing was fetched" (it was
  "3 links to files outside the document; nothing was fetched"). The
  number is the same. In the corpus 88 files of the development set and
  25 held out change wording only.
- A click action of a presentation that opens another presentation
  ("Hyperlink to: Other PowerPoint Presentation", the
  `ppaction://hlinkpres` of a .pptx file) is counted in
  `input.active_content` with the actions that open a file, with the same
  message, as go-fast-ooxml counts it: it opens a file, which may run
  what it holds. On text its address is still given as the link's; a
  picture it is on is not given it as `Image.Href`. In the corpus one
  held-out presentation gains the warning; none of the development set
  has such an action.
- Actions of a presentation that are active content (start a program,
  run a macro, open a file) are counted once per link, as go-fast-ooxml
  counts them and as go-fast-core counts places: a link the file writes
  in several runs, each with its action, the runs one after the other and
  the actions the same, is one (it was one per run); a shape whose click
  and mouse-over both are such actions is one (it was two); an action of
  a master or of the notes master is counted once for the presentation,
  as their linked pictures are (it was counted for each slide where the
  master's text has fields to fill in, and not at all otherwise). No file
  of the corpus changes: two presentations of the development set have
  such an action, one each.
- Requires `go-fast-core` v0.1.34 (was v0.1.32), which brings
  `Image.Href`, `ExternalReferenceMessage` (v0.1.33),
  `UnreadContentMessage` and the shared reading order of drawn pages,
  `order` (v0.1.34). v0.1.34 also decodes the DOS code pages 437 and 850
  and corrects 20 two-byte pairs of GB18030; no text of the corpus is in
  them (no file changes with the pin alone).

### Fixed

- **A list item in a table cell keeps its label as text of the cell,
  even where the label is all the cell holds** (Andrew's decision; as
  go-fast-rtf does): a numbered column, "1." to "84.", which Word shows.
  Such a cell was empty, and a table whose only text was such labels
  was not given. In the body an item with only its label still gives no
  block, and still counts in its list.
  - **Word 97 to 2003:** a list item in a cell merged into the one above
    it is neither numbered nor counted, as Word shows the column (the
    second merged cell of LibreOffice's tdf49102 test shows "2."); it
    counted, so numbers after it ran on (1., 4., 7.).
  - **Word 6/95:** a paragraph of a list of bullets in a cell keeps its
    bullet, in front of its text or alone; it had none in a cell. A
    numbered paragraph still has no number in this version.
  - **In the corpus** (907 Word documents): 3 development and 2
    held-out documents change, and nothing outside their tables. 11
    empty cells gain their label (1 development, a bullet; 10 held
    out); 3 development cells gain the number of an empty numbered
    heading on a line before their text (7.4.15 before 7.4.16); the
    table of LibreOffice's tdf49102 test is given, numbered 1. to 4.;
    47 held-out cells of one document are numbered without the items
    of merged cells; 3 held-out Word 6/95 cells gain their bullet in
    front of their text. Against the .docx twins read by go-fast-ooxml,
    all 60 changed held-out cells now match one of the twin's cells (18
    did before).

- In a Word document of Word 97 to 2003, footnotes and endnotes are
  numbered as the document says: in its format (Arabic, Roman, letters,
  Chicago's *, †, ‡, §), from its first number, restarting in each
  section where it says so, as go-fast-ooxml reads `numFmt`, `numStart`
  and `numRestart`: from the Dop for files of Word 97 and 2000, from the
  sections for later ones. They were always 1, 2, 3 and i, ii, iii, one
  count for the whole document. Against the .docx twins read by
  go-fast-ooxml, 113 more footnotes are the same (1,916 to 2,029); in the
  corpus 4 development documents and 1 held out change. Word 6/95
  documents keep 1, 2, 3.
- Fixed bounds that left content out without a word now say so
  (`limit.exceeded`), as the others do: in a Word document the store of
  pictures (65,536), the shapes of the drawings (65,536), the footnotes,
  endnotes and comments of each kind (1 million, Word 6/95 too), the
  document variables and the lists (16,384 each); groups of shapes
  nested more than 64 deep in the three formats; the places a slide
  master keeps for the date, the footer and the number (64). What the
  bounds leave out of a slide master or the notes master, read when the
  presentation is opened, is said with the presentation's warnings (it
  was said nowhere). Document variables past the bound no longer shift
  the values of those kept. No file of the corpus reaches these bounds.
- In a presentation, a slide whose title is empty (a text of the outline
  with no characters) gave its body twice: once as the title, a heading
  that also named the slide, and once as its body. A text of the outline
  now ends at the next one's header, as [MS-PPT] counts them
  (OutlineTextRefAtom, 2.9.78), so an empty title is empty. In the
  corpus 6 development and 2 held-out presentations change; against the
  .pptx twins read by go-fast-ooxml, headings only here fall from 103 to
  41 and the words' precision rises from 0.9911 to 0.9972.
- A symbol inserted in a Word document (Insert, Symbol: `sprmCSymbol`)
  that Word did not mark as a special character (`sprmCFSpec`) was read
  as the character it stands at, "(": "better (( 90%)", "21( C", "(2(
  nephropathy". It is now the symbol, whether or not marked, as Word and
  LibreOffice read it ("≥ 90%", "21° C", "α2µ"). Word 6 and 95 documents
  keep inserted symbols the same way, in their own coding (number 74:
  the font and the character in one byte), and now read them too, which
  they did not at all. In the corpus 60 development and 19 held-out
  documents change; against the .docx twins read by go-fast-ooxml, 796
  more blocks are the same (99,704 to 100,500) and the words' precision
  rises from 0.9878 to 0.9889, the recall from 0.9871 to 0.9877.
- In a Word document of Word 97 to 2003, a list item keeps its label
  where its paragraph becomes text of another block: in a table cell
  ("• Unspecified site", where it gave "Unspecified site"), and in the
  lines of a header, a footer, a note, a comment or a text box, as
  go-fast-ooxml keeps it. A footnote's number is not a label and is left
  out, as there. Against the .docx twins read by go-fast-ooxml, 137 more
  tables are the same (1,224 to 1,361 of 1,596), and the words' recall
  rises from 0.9855 to 0.9871; 35 development and 10 held-out files
  change.
- The target of a link in the text of a slide, a notes page or a Word
  document counts against the text a document may hold
  (`Options.Limits.MaxTextBytes`) each time it is written, once for each
  span, as go-fast-core asks of link targets and as go-fast-ooxml counts
  them; a cell's link and an image's `Href` already did. One long address
  linked from many places could make a document hold far more than its
  limit. No file of the corpus changes under the default limit.
- A presentation with no record of what its notes pages show at head and
  foot (`NotesHeadersFootersContainer`) gives the notes master's header
  and footer as shown, where they were declared `hidden`. [MS-PPT]
  (2.4.15.6, v10.1 of 2024-11-12) makes the record optional and says
  nothing of what holds without it; nothing then says they are not
  shown, and a .pptx notes master with no `p:hf` shows them (its
  attributes are true by default), as go-fast-ooxml gives them. With the
  record, its flags decide, as before. No file of the corpus changes.
- Pictures, Microsoft Graph charts, sounds and videos and other embedded
  objects on the notes master of a presentation are counted in
  `input.unread_content` by the kinds of a notes page ("picture in
  speaker notes" and the like), once for the notes master, as
  go-fast-ooxml counts them; before, nowhere. Its placeholders (the
  picture of the slide, the date, the page's number, the header and
  footer) are not. A clip only the notes master shows is not counted
  among the presentation's sounds and videos besides, and a chart or an
  equation only it shows is listed with the embedded files. A picture of
  the notes master linked to a file outside is still counted in
  `input.external_reference` as well, as before. No file of the corpus
  changes.
- A sound or a video of a presentation that a notes page shows and no
  slide or master does is counted once, as an "audio or video clip in
  speaker notes", where it was also counted among the presentation's
  sounds and videos, as go-fast-ooxml counts a clip once where it is
  shown. One a slide shows is counted with the presentation's, and as
  well on a notes page that shows it; one shown nowhere is counted with
  the presentation's, once. Sounds the presentation keeps in its
  collection of sounds (played by actions, transitions and embedded
  clips) are counted as before. No file of the corpus changes.
- In a presentation, a link to another slide of the same presentation
  (a slide by its number, the next, previous, first or last slide, a
  custom show) is no longer given an address: the entry of the links
  such a link names holds only the title of the slide it leads to ("Slide
  3"), which was given as the link's address. It has
  none, as go-fast-ooxml gives none for a jump within a .pptx file. In the
  corpus three presentations of the development set and one held out
  lose such links (41 to 1, 23 to 0, 11 to 1 in the development set).
- In a Word document of Word 97 to 2003, a field is known by the type
  number the file stores where it begins ([MS-DOC] `flt`, in the field
  tables of the main text, notes, comments, headers and text boxes),
  which does not depend on the language of its instruction: the fields
  of a localized Word now count in `input.external_reference` and
  `input.active_content` as English ones do (`INCLUREIMAGE` of a French
  Word is `INCLUDEPICTURE`). Where the file stores no known type, the
  first word of the instruction decides, read with go-fast-core's
  `fieldcode` package, as go-fast-ooxml and go-fast-rtf read it. In the
  corpus one document gains 13 links to files outside, its French
  `INCLUREIMAGE` fields; nothing else changes.
- In a Word document of Word 97 to 2003, text the special hidden switch
  marks (`sprmCFSpecVanish`, which Word sets on a line break that parts
  a paragraph's styles) is declared `hidden`, toggling what its style
  says as the hidden switch does, as go-fast-ooxml declares
  `w:specVanish`. Before, the switch was ignored. No file of the corpus
  has it.
- In a Word document of Word 97 to 2003 saved with "fast save", a piece
  of the text that changes the properties of all its text with a single
  change of its own (a `Prm0`, [MS-DOC] 2.9.215) has that change read,
  as the same change in the text's own properties is: text it hides is
  declared `hidden`, text it marks deleted is given as a deletion note,
  a paragraph it gives an outline level is a heading, and its bold,
  italic and the like are spans with `Options.Spans`. Before, such a
  change was ignored; a piece that names a list of changes (a `Prm1`)
  was already read.
- In a Word document of Word 97 to 2003, a picture in a header or
  footer is an `image` block among the header's or footer's blocks,
  after the paragraph it is in, with its description and what the file
  declares of it, as go-fast-ooxml, go-fast-odf and go-fast-rtf give a
  header's pictures. Before, a picture with no description was dropped,
  and one with a description became a line of `header` or `footer`
  text. What is anchored in a header or footer, on the drawing of the
  headers, is now read as what is anchored in the main text is: its
  pictures, and the text of its text boxes as lines of the header or
  footer. Before, none of it was read.
- A chart of a workbook whose categories are taken from several columns
  of cells, or several rows, gives each as a level of categories, a
  column of the table each, the outermost first, as go-fast-ooxml gives
  the levels of the same chart in an .xlsx file. Before, only the last
  column was given, which for categories along rows was not the
  categories at all. The points run as the series' values do; up to 16
  levels are read, the innermost, and the rest are counted in
  `limit.exceeded`.

## [0.2.10] - 2026-11-30

### Changed

- In a workbook, a comment or a drop-down list on a cell of a table
  comes directly after that table, the table's notes in the order of
  their cells (go-fast-core's rules 8 and 9, and as go-fast-ooxml
  orders them). Before, a note sat at its own cell, so a table beside
  it that begins on a row in between came between the two. A note on a
  cell outside every table stays at its cell, and what floats over the
  sheet stays at the cell it is anchored to. Only the order of blocks
  changes; a note's `Loc.Range` is still its own cell.
- The command reads embedded Office Open XML files with `go-fast-ooxml`
  v0.7.6 (was v0.7.5), which orders a workbook's notes the same way.

## [0.2.9] - 2026-11-30

### Changed

- The command reads embedded Office Open XML files with `go-fast-ooxml`
  v0.7.5 (was v0.7.0), which is on `go-fast-core` v0.1.31 as this
  library is. The library itself still requires only `go-fast-core`.

## [0.2.8] - 2026-11-30

### Fixed

- A hidden row of a table inside a cell of a Word table was not
  declared. The inner table's text is text of the outer cell, and a
  cell is text without parts: the cell is declared hidden as a whole
  (`Table.Display`), as it is for any hidden text in it.

## [0.2.7] - 2026-11-30

### Fixed

What a file declares hidden was not declared in several places where the
text is not a paragraph of its own. The text itself was there in each
case but one (the cells under a merge); what was missing is the
declaration.

- **Word footnotes, endnotes and comments** lost what their paragraphs
  said beside their text: hidden text in them was not declared, and with
  `Options.Spans` they had no spans, so their bold, their italics and
  their links were missing. Their paragraphs are joined with their spans
  now, and hidden text is declared, on the block and by a span. A
  paragraph hidden whole is hidden with its line break, so that the text
  without the hidden content has no empty line. The text of the block
  does not change.
- **Hidden text in a cell of a Word table** was not declared. A cell is
  text without parts, so the cell is declared hidden as a whole
  (`Table.Display`) when any of its text is, as go-fast-ooxml declares
  it, and the reason is on the block.
- **A cell under a vertical merge in a Word table** lost its text. Word
  does not show it, but the file holds it: it joins the text of the
  merge's first cell, on a line of its own, as go-fast-ooxml reads it.
- **A table in a Word header or footer** was read as a line of the
  header for each line of each cell, with nothing declared. It is one
  block of the header, its rows on lines and its cells parted by tabs,
  as it reads across the page and as go-fast-ooxml and go-fast-odf write
  it; a line break or a tab in a cell is a space. A cell that holds
  hidden text is hidden as a whole, by a span of the block's text.
- **Text that a tracked change removed** (Word) is still one note for
  each removal, and the note is now built as a paragraph's text is, as
  go-fast-ooxml and go-fast-odf build it. Where all of the removed text
  was hidden text the note is declared hidden; where part of it was, a
  span covers that part. With `Options.Spans` the note has the
  formatting and the links of the removed text.
- **A picture in hidden text and a shape anchored in hidden text**
  (Word) are declared hidden.
- **A hidden group of shapes** hides the shapes in it, in a Word
  document and on a slide. A text box of a hidden shape that no anchor
  in the text holds was given with no declaration; it is declared
  hidden.
- **A table made of a group's shapes on a slide**: the cell of a hidden
  shape is declared hidden, and the table as a whole where every text
  in it is a hidden shape's.

- **A footnote's, an endnote's or a comment's text is its own** (Word).
  The text a tracked change removed from it, and the codes of its
  fields, were lines of the note's text, as if they stood in it. They
  are notes that follow it, as they follow a paragraph. A picture in a
  note follows it too, where its description was a line of the note.
- **A table in a footnote, an endnote or a comment** (Word) was left
  out. It is text of the note, written as lines: its rows on lines and
  its cells parted by tabs.
- **A hidden group of shapes on a sheet** hides the shapes in it.
- **A hidden row of a Word table** was not declared. A file hides a row
  by hiding the mark that ends it; the row is then one region of the
  table (`Table.Display`), whatever its cells hold, and where every row
  is hidden the table is hidden as a whole. A row of which only the
  cells' text is hidden keeps its hidden cells.
- **Word 6/95 documents:** hidden text was given as text like any
  other, and text a tracked change removed was given as if it were
  still there. Both are read now:
  - hidden text is declared, by a span of its paragraph or footnote, on
    the block where all of it is hidden, and on the cell of a table;
    what the paragraph's style says of it is followed;
  - removed text is no longer in its paragraph: it is a note after it
    (`type: deletion`), with no author or date;
  - with `Options.Spans`, formatting is given: bold, italic, underline,
    strike-through, super- and subscript, by what a run says over its
    paragraph's style and its character style;
  - a row of a table is hidden as a whole where the mark that ends it
    is hidden text.

  - a paragraph of a list of bullets is a list item with its bullet,
    the character the file keeps for it.

  A numbered paragraph still has its text and not its number. The
  number is not in the file: that version keeps the number's format and
  where it starts, and Word counts. It is left out until it can be
  counted as Word counts it.

### Changed

- Requires `go-fast-core` v0.1.31 (was v0.1.27). Paragraphs made into
  one block (a note's or a comment's, a run of code paragraphs in a Word
  document, a presentation's title of several paragraphs) are joined by
  core's `blocktext.Lines`, and a table among them is written by its
  `AddTable`, as the other go-fast libraries do.

## [0.2.6] - 2026-11-29

### Changed

- Requires `go-fast-core` v0.1.27 (was v0.1.26), which makes the
  building of a block's text and spans faster. The output is the same.

## [0.2.5] - 2026-11-29

### Changed

- Requires `go-fast-core` v0.1.26 (was v0.1.25), which settles two rules
  for spans. The text of no block changes.
  - A span of hidden text covers what the file hides, white space
    included, so that the text without it is the text Word shows. Where
    Word hides " hidden" with its space in "Closing hidden.", the span
    covers the space too, which 0.2.4 left out of it, and the text
    without it is "Closing.". A Word paragraph whose only hidden text is a
    space or a tab is declared to have hidden text again, as before
    0.2.4, with a span over it.
  - A span of a style or a link covers no white space at its ends, as
    0.2.4 said, and that now includes the no-break space (U+00A0), the
    narrow no-break space (U+202F) and the other Unicode spaces: where
    "Java" and a no-break space after it are bold, the span is over
    "Java". Where hidden text is also bold or a link and has white space
    at its ends, the style or link is a span of its own.

## [0.2.4] - 2026-11-29

### Fixed

- A presentation's links were lost, all of a paragraph's and with no
  warning, when cleaning changed the paragraph's text: a ligature written
  as its letters, a control character removed. They are spans of the text
  again (`Options.Spans`).
- In a Word document, a block of a hidden shape's text box that also has
  hidden text in it is declared hidden as a whole. The reason stayed on
  the span of the hidden text as well, which said only that part was
  hidden.

### Changed

- Requires `go-fast-core` v0.1.25 (was v0.1.18). The text and the spans
  of a paragraph, in a Word document and in a presentation, are built by
  core's `blocktext`, as the other go-fast libraries build theirs. The
  text does not change, but for the line ends below. The spans follow
  the shared rules:
  - a span covers no white space at its ends;
  - a span over white space alone is dropped. A Word paragraph whose
    only hidden text is a space or a tab is no longer declared to have
    hidden text;
  - two spans that say the same (style, link, what is declared), with
    only white space between them, are one span.
- In a Word document, next line (U+0085) and the line and paragraph
  separators (U+2028, U+2029) are line feeds, as the other libraries
  read them. U+0085 was removed and the other two were kept as they
  were.
- Word documents are read about 2% slower, for the shared builder.

## [0.2.3] - 2026-11-28

### Changed

- A compound file that is the envelope of an encrypted package is refused
  in go-fast-core's words, which say what protects it: rights management,
  a password or certificates, or an encryption the file does not state.
  The refusal said "an encrypted Office Open XML package (.docx, .xlsx,
  .pptx)" for all three, though the package may be an XPS document. It
  is `ErrUnsupported` as before. Requires `go-fast-core` v0.1.18 (was
  v0.1.17).

## [0.2.2] - 2026-11-28

### Changed

- Requires `go-fast-core` v0.1.17 (was v0.1.14). The envelope of an
  encrypted package is known by core's test, the one go-fast-ooxml and
  go-fast-pdf use. A compound file that holds rights-managed content and
  nothing else of an envelope (a `\x09DRMContent` stream alone) is now
  refused as an encrypted package; it was refused as a compound file with
  no Word, Excel or PowerPoint document in it.

## [0.2.1] - 2026-11-27

### Fixed

- A VBA project that names UTF-16 (code page 1200 or 1201) as the code
  page of its source has the source read as bytes, the ASCII kept and the
  rest U+FFFD and counted, as before v0.2.0. In v0.2.0 such source was
  read in pairs of bytes. Requires `go-fast-core` v0.1.14 (was v0.1.13),
  which has the fix.

## [0.2.0] - 2026-11-27

### Changed

- Requires `go-fast-core` v0.1.13 (was v0.1.9). What the go-fast
  libraries share is read by core's packages, in place of this library's
  copies: compound files, code pages, the text conventions of the shared
  model, symbol fonts, list labels and VBA projects. A fix to one of them
  now reaches every library. Text kept as bytes in a code page (Excel 5/95
  workbooks, Word 6/95 documents, property sets, VBA source) is decoded as
  the other libraries decode it, which changes four things:
  - More code pages are decoded: 866, 10007 (Mac Cyrillic), 20866 and
    21866 (KOI8), 28591 to 28605 (ISO 8859), 50220 to 50222 (ISO-2022-JP),
    51932 (EUC-JP) and 54936 (GB18030). Their text above ASCII was U+FFFD
    before.
  - A byte from 0x80 to 0x9F that a Windows code page leaves undefined is
    the control character of that value, which is removed and counted
    under `text.control_characters_removed`. It was U+FFFD, counted under
    `text.unmapped_glyphs`.
  - In a double-byte code page, a lead byte followed by an ASCII byte that
    makes no character with it is U+FFFD and the ASCII character is kept.
    The ASCII character was lost before.
  - Code page 936's byte 0x80 is the euro sign, and code page 950 decodes
    the Hong Kong characters (HKSCS) it leaves undefined.
- A name (of a sheet, a custom property, a style) is kept whole up to
  4 KiB; the bound was 1 KiB. A name or label cut at its bound is cut
  between characters, never inside one.
- Not changed: a workbook of Excel 5/95 or a property set that names
  UTF-16 (code page 1200 or 1201) for strings it keeps as bytes is read
  as before, the ASCII kept and the rest U+FFFD and counted.
- The command requires `go-fast-ooxml` v0.7.0 (was v0.5.0), which reads
  the Office Open XML files embedded in a document with core's packages
  too. An embedded compound file that is damaged and holds no document
  is now listed as `child.unsupported`, with this library's reason; it
  was `child.failed`.

## [0.1.5] - 2026-11-25

### Changed

- Requires `go-fast-core` v0.1.9 (was v0.1.8), whose number formats
  write a whole number through a plain format (`#,##0`, `0.00`) directly.
  Workbooks are read about 2% faster. What is read from a file does not
  change.

## [0.1.4] - 2026-11-25

### Changed

- Requires `go-fast-core` v0.1.8 (was v0.1.6). A workbook's numbers are
  shown through their formats by core's package `numfmt`, the engine this
  library had a copy of. What is read from a file does not change.
- Workbooks are read faster: the corpus's 1,111 in 0.69 s (was 0.76 s).
  A sheet repeats its numbers, and one shown before through the same
  format is copied and not worked out again. Each sheet being read
  holds a cache for this, of 368 KB at most when a sheet has filled it.

## [0.1.3] - 2026-11-24

### Added

- `Detect(r, size)` says which of the three formats a compound file is,
  as `Extractor.Formats` names them (`doc`, `xls`, `ppt`), or `""` for
  anything else: an Outlook message, another program's object, input that
  is no compound file. It decides as `Extract` does and reads the file's
  header and directory only (6 MB of the corpus's 1 GB), so a program that
  reads several kinds of compound file can choose a library for one. It
  names the format of a file `Extract` then refuses for its generation or
  its encryption, so that the refusal is this library's.

## [0.1.2] - 2026-11-24

### Changed

- The command requires `go-fast-ooxml` v0.5.0 (was v0.3.0), and with it
  `go-fast-core` v0.1.6 (was v0.1.5). For a `.docx`, `.xlsx` or `.pptx`
  embedded in a document this fixes three readers of go-fast-ooxml that
  could lose headings of a Word document with a large style sheet, shared
  formulas of a workbook (with `-cells`) and the categories of a newer
  chart, and reads them with core's decompressor. No file of the corpus
  gives different output.

### Fixed

- A row of a Word table whose cells are merged along the row had the merged
  cell's text copied once for each cell merged into it. A row has at most
  255 cells, so the cost was bounded; it is now one copy. A row of 250
  merged cells of 64 KiB each takes 0.13 s (was 0.23 s) and allocates
  151 MB (was 2,030 MB). The output is the same.

## [0.1.1] - 2026-11-24

### Added

- `input.unread_content` now says of more that it is not read: the sounds
  and videos of a presentation, the text boxes of an Excel 5/95 workbook,
  and the drop-down lists of a Word form (their entries; what is chosen is
  text, as before). The message counts each kind, and names one of a kind
  in the singular ("1 formula not read back", which was "1 formulas ...").

### Fixed

- A long run of code paragraphs in a Word document, a presentation title of
  very many paragraphs, and thousands of shapes in one cell of a
  presentation's table were joined by copying the text once for each: the
  time grew with the square of their number (60,000 paragraphs took 4.4 s;
  they take 0.05 s).
- Characters of equations that Unicode has nothing for are counted in
  `text.unmapped_glyphs` when the equation is in a footnote, a comment, a
  header or a text box.
- The warning for the decode limit on a slide names equations among what is
  not read.

### Changed

- **The last of a number's fifteen digits is rounded as LibreOffice rounds
  it**: from the shortest decimal that is read back as the stored value,
  half up, and no longer from the binary value. 664.5600532184905 is
  `664.560053218491`, which was `664.56005321849`. In the corpus this
  changes 5,857 of 18 million cells, in 58 workbooks, and datasheets of
  charts in 5 presentations; go-fast-ooxml v0.3.0 has the same change, so
  the two still agree. Three of those cells hold numbers below 1e-300,
  which have fewer digits than fifteen and now show only those
  (`3.3E-321`, which was `3.30035851421953E-321`).
- A duration that rounds to nothing has no minus sign: `[h]:mm:ss` of
  -1e-12 is `0:00:00`, which was `-0:00:00`.
- Requires `go-fast-core` v0.1.5 (was v0.1.2). `Document.Text` and
  `Document.Markdown` allocate their result once. Compressed objects and
  pictures are expanded with core's `inflate` package, which the library
  now imports, in place of `compress/zlib`: the presentations of the corpus
  in 0.21 s (was 0.30 s). The output is the same.
- The command requires `go-fast-ooxml` v0.3.0 (was v0.2.0), which reads a
  long run of code paragraphs in an embedded `.docx` in linear time.

- Faster on batches of ordinary files: the workbooks of the corpus in 0.77 s
  (was 1.09 s), the Word documents in 0.18 s (was 0.20 s), the
  presentations in 0.28 s (was 0.45 s), before the change of decompressor
  above. A workbook of many small sheets allocates a quarter less.
- An embedded object of a presentation that is only listed (no
  `Options.Child`) is expanded only as far as it takes to say what it is.
  Its size is then what it says it expands to; for an object whose
  compressed data breaks off, that is more than what could be expanded.
- An embedded object of a presentation is named for what it is (`.doc`,
  `.xls`, `.ppt`) from its directory alone. One that is damaged outside its
  directory now gets that name too; it had none.

## [0.1.0] - 2026-11-23

The first release. Requires `go-fast-core` v0.1.2; the command also requires
`go-fast-ooxml` v0.2.0. `IMPLEMENTATION_PLAN.md` has what each
phase of the work found and measured.

### Added

- **Excel workbooks** (`.xls`: Excel 97-2003, and Excel 5 and 95). One
  `sheet` part per sheet; cells as shown, through their number formats;
  tables found as go-fast-ooxml finds them; merged cells, comments,
  hyperlinks; formulas as text, cell types and stored values with
  `Options.Cells`; drop-down lists, text boxes, pictures, charts, pivot
  tables; defined names and macro sheets in the stored part; links to other
  workbooks reported. Sheets are read in parallel.
- **Word documents** (`.doc`: Word 97-2003). One `body` part: headings, list
  items with their labels, tables with merged cells, footnotes, endnotes,
  comments, tracked deletions, fields, links, headers and footers,
  bookmarks, text boxes, pictures, document variables; spans with
  `Options.Spans`. Of Word 6 and 95 documents: text, headings, tables and
  footnotes.
- **PowerPoint presentations** (`.ppt`: PowerPoint 97-2003). One `slide`
  part per slide with its size and the place of every block: titles,
  bulleted and numbered text by the master's styles, text boxes, tables,
  pictures, notes, comments, links; what a master puts on every slide;
  Microsoft Graph charts from their datasheets. Slides are read in parallel.
- **Properties** as `Metadata`; **VBA modules** as code in the stored part,
  never run; **embedded files** as `Children`, through `Options.Child`.
- **Equations** of the Equation Editor and MathType in Word documents and
  presentations, in UnicodeMath as go-fast-ooxml writes those of the newer
  formats: text of their paragraph in Word, a `formula` block where a
  paragraph or a shape is an equation and nothing else.
- **Encrypted files**, with `Options.Password`: XOR obfuscation, RC4 and RC4
  CryptoAPI. `ErrPasswordRequired`, `ErrWrongPassword`; the password Excel
  uses when none is set is tried unasked. A decrypted document has
  `Metadata.Encrypted` set and the warning `input.decrypted`.
- **What a file declares of display**: `hidden` for a hidden sheet, row,
  column, slide or shape, hidden text, and a cell its format shows as
  nothing.
- **Damaged files** read as far as they are sound, with `input.repaired`: a
  wrong byte-order mark, a broken directory chain, a stream that breaks off,
  a presentation whose Current User stream leads nowhere.
- **`Open` and `File`**: the parts one at a time (`Parts`, `Part`),
  `Sheets`, `Children`, `Metadata`, `Warnings`.
- **The `gofastmsbin` command**: JSON, Markdown or text for files and
  directories; embedded files of the binary formats and of Office Open XML
  are read too.
- **Limits**: `Options.Limits` (input, decoded bytes, text, depth) and
  `Extractor.MaxCells`; fixed bounds reported with `limit.exceeded`.
  `SECURITY.md` lists them.

### Warnings

- Every warning has a code of go-fast-core's; the library has none of its
  own. Among them, from core v0.1.2: `input.stream_damaged`,
  `input.unread_content`, `input.decrypted`,
  `text.control_characters_removed` and `table.region_split`.

### Memory

- A workbook's stream is not held in memory: each sheet reads its own
  records. Read a part at a time (`File.Parts`), the parts are handed on as
  they are read, and large sheets are not read far ahead of the caller.
- The command writes JSON a block and a row at a time. On a workbook of two
  million cells it peaks at 160 MB (calamine: 215 MB), on a Word document
  of 1.5 million words at 70 MB.

### Not read

- Excel 2 to 4, Word 2 and older, and PowerPoint 95 and older: refused, with
  an error that says which.
- The text of earlier saves that the file as it stands no longer points to.
- Equations in workbooks and in Word 6/95 documents (listed as embedded
  files), sound and video, form-field drop-down entries in Word, the pivot caches of sources that are gone, the
  text boxes of Excel 5/95, and in Word 6/95 documents lists, hidden text
  and tracked changes.
- The properties of an encrypted workbook or Word document that keeps them
  encrypted in a stream of their own; those of an encrypted presentation
  are read.
