# Samples

Samples are grouped by application and feature:

- `excel/` contains basic spreadsheets and general Excel-compatible examples.
- `excel-functions/` contains function examples and per-category function tests.
- `excel-data/` contains data tools, validation, filtering and outline examples.
- `excel-charts/` contains chart examples.
- `excel-pivots/` contains PivotTable and PivotChart examples.
- `excel-tests/` contains Numbers files used by spreadsheet import tests.
- `word/` contains Word-compatible documents and related reference images;
  `Layout-Tables-Notes.docx` and `.doc` (page setup, table commands,
  notes, text wrapping and tracked changes) are written by
  `go run ./word/cmd/wordsample [-doc]`.
- `word-tests/` contains Pages files and documents used by Word import tests.
  `Flash-ADC-IEEE-Paper.docx` is a 2010 paper written in Word for Mac on
  the IEEE two-column template: Equation Editor equations stored with
  PICT and PNG pictures, Symbol-font Greek, frames, a custom footnote mark
  and tracked changes. Word lays it out on 17 pages. The authors' phone
  numbers and e-mail addresses are replaced with placeholders.
- `word-templates/` contains `.dotx` and `.dot` templates made from
  `word/Headers-Footers-and-Styles.docx`, used by the template tests.

The Go test suites use these sample files for integration and file-format
coverage. Some tests skip the sample-specific checks if their input files are
not present.
