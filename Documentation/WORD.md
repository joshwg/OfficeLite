# WordLite

See [the documentation overview](./README.md) for the architecture and
build guides.

WordLite opens and saves `.docx`, `.doc` (Word 97-2003) and `.txt` documents,
and `.dotx` / `.dot` templates (see [Templates](#templates)).
It can also open `.docm` files, but macros are never run; use Save As to
keep changes, and macros are removed from the saved copy (see
[Macros](./README.md#macros)). Apple Pages
(`.pages`) files are imported read-only; use Save As to keep changes.
Documents open in a paginated page view with Word's styles: style gallery,
Modify Style, New Style, Update Style to Match Selection, deletion of custom
styles and a Styles pane;
fonts, sizes, bold/italic/underline/strike, sub/superscript, highlight,
change case, color, alignment, spacing, shading, indents, tabs, bullets and
numbering; undo; clipboard (Paste Special / Keep Text Only); Format Painter;
Find & Replace and Go To; and Show/Hide ¶ (Ctrl+Shift+8: paragraph, cell and
row marks, spaces, tabs, line and page breaks, and hidden text with a dotted
underline; never exported or printed; a section break shows as "Section
Break (Next Page)" etc.).

Sections have their own page size and orientation (portrait and landscape
pages mix in the page view), margins, text columns, break kind (next page,
continuous, even/odd page, next column), page numbering (restart, format)
and headers and footers (default, first page, odd/even; a section without
one shows the previous section's, as Word's Link to Previous), all read and
saved in `.docx` and `.doc`. Headers and footers are shown and edited
(double-click the top or bottom margin), with PAGE, NUMPAGES and
SECTIONPAGES fields for page, document-page and section-page numbers.
Deleting a section break's paragraph mark
merges the sections (the following section's settings win). Footnotes (at
the bottom of their page, under the separator line) and endnotes (after the
text) are shown, numbered in the document's formats, and saved in both
formats.

Nested tables, text boxes, shapes (rectangles, rounded rectangles,
ellipses, lines, arrows) and floating pictures are drawn where Word puts
them (positioned from the page, margin, column or paragraph; text stays
clear of objects that wrap top-and-bottom or square). A table of contents
stays a field (shaded while the caret is in it); F9 rebuilds it from the
headings with their page numbers. The Insert menu supports tables (grid
picker or Insert Table…, insert/delete rows and columns, Tab between cells),
pictures (shown, selectable, resizable by their handles, saved in `.docx`;
see Pictures below), hyperlinks (Ctrl+K; Ctrl+click opens), symbols, date & time, and page/line
breaks. File > Export > PDF writes the pages as laid out; File > Print goes
through a PDF. Comments are kept on a `.docx` re-save but not shown or
edited. Tracked changes are not shown as markup: insertions appear as normal
text and deletions are hidden. Other fields show their last result; EMF/WMF
pictures, charts and SmartArt show as placeholders.

## Pictures

Click a picture to select it; its eight handles show resize arrows under
the pointer, and dragging one resizes the picture (corners keep its
shape). A floating picture (one text wraps around, placed on the page)
shows the four-way move arrow: drag it to move it. Delete, Cut and Copy
work on the selected picture, and every change is one Undo step.

Right-click a picture for Word's picture commands:

- **Edit Alt Text…** — the description read out in place of the picture,
  or **Mark as decorative** for one that needs none.
- **Size and Position…** (Word's Layout dialog):
  - *Position* — horizontal and vertical, either aligned (left, centered,
    right; top, centered, bottom) or at a distance, relative to the
    column, margin, page, character, paragraph or line.
  - *Text Wrapping* — In line with text, Square, Tight, Top and bottom,
    Behind text, In front of text, and the distance kept from the text.
    Choosing a style other than In line with text makes the picture
    float where it is; In line with text puts it back in its line.
  - *Size* — height and width in inches (or cm, mm, pt), the scale in
    percent of the original or the current size, Lock aspect ratio, and
    the original size with Reset.
- **Format Picture…** — *Fill & Line*: no line or a solid border of any
  color and width; *Layout & Properties*: the alternative text; *Picture*:
  how much to crop off each edge (cropping keeps the scale, so the picture
  gets smaller).

All of this is saved in `.docx` (Word's alt text, decorative mark, crop and
border) and drawn the same way in the PDF export.

## Menus and ribbon

The screenshots show WordLite's menus and Home ribbon over the built-in
sample document.

### Home ribbon

![WordLite title bar, menu bar and Home ribbon](./images/word-home-ribbon.png)

The Home ribbon has six groups:

- **Undo**: Undo and Redo, with dropdown histories of recent editing actions.
- **Clipboard**: Paste (including Keep Text Only and Paste Special), Cut,
  Copy and Format Painter.
- **Font**: font family and size, grow/shrink, change case, clear formatting,
  bold, italic, underline, strikethrough, subscript, superscript, text
  highlight and font color.
- **Paragraph**: bullets and numbering, decrease/increase indent, Show/Hide
  formatting marks, left/center/right/justified alignment, line and paragraph
  spacing, and shading.
- **Styles**: apply a paragraph style, modify or create a style, and open the
  Styles pane.
- **Editing**: Find, Replace and Select (including Select All and Go To).

The controls reflect the current insertion point or selection. The ribbon's
**Shading** color control applies character shading to selected text,
paragraph shading to selected paragraphs (or the current paragraph at a
caret), and cell shading when whole table cells are selected. Its dropdown
offers No Color and a color palette; the button repeats the last color.
Shading is saved in `.docx` and `.doc`.

### Home menu

![WordLite Home menu](./images/word-home-menu.png)

The **Home** menu exposes editing commands as menu items: Undo/Redo,
Cut/Copy/Paste, Select All, character emphasis, Normal and Heading styles,
Clear Formatting, Modify/New/Update Style, Styles pane, Show/Hide marks,
Find/Replace/Go To, Paste Special and plain-text paste, copy/paste
formatting, and header/footer editing and page-number commands. Some items
are disabled when they do not apply to the current selection.

### Insert menu

![WordLite Insert menu](./images/word-insert-menu.png)

The **Insert** menu inserts a table (using a grid picker or Insert Table
dialog), picture, link, symbol, date/time, field, page break, line break or
tab. See [Fields](#fields) for Date & Time's *Update automatically* and the
Field dialog.
When the caret is in a table, the lower commands insert or delete rows and
columns, delete the table, or select it; they are disabled outside a table.

### Layout tab

The **Layout** tab's ribbon has a **Margins** gallery (Page Setup group),
also listed under the Layout menu: Word's preset margins (Normal 1" all
sides, Narrow 0.5", Moderate 0.75" left/right, Wide 2" left/right, Office
2003 Default 1.25" left/right) and **Custom Margins…**, a dialog for the top,
bottom, left and right margins (inches, or typed with cm, mm or pt). They
apply to the sections the selection touches (the edited page's section
while in a header or footer); with several sections the dialog can also
apply them to the whole document. Margins that leave less than 0.5" of text
across or down the page are refused. The change is one undo step and is
saved in `.docx` and `.doc`. There is no Mirrored margins or gutter.

### View menu

![WordLite View menu](./images/word-view-menu.png)

The **View** menu changes page zoom: Zoom In and Zoom Out adjust it in
steps, and **100%** restores actual size. **Field Codes** (Alt+F9) shows
each field's code in place of its result.

### File page

![WordLite File page](./images/word-file-page.png)

**File** opens a full-window page rather than a dropdown. **Home** shows
blank-document and blank-workbook tiles and recent files; **New** creates a
document or workbook, or a document from one of your templates; **Open**
browses for a file or opens a recent one.
**Info** shows document details, the AutoRecover interval, and the default
for AutoSave. AutoRecover periodically keeps a recovery copy of unsaved
changes. The title-bar AutoSave switch saves `.docx` files a few seconds
after edits; it is off by default and has no version history. **Save**
writes in the current format when possible, while **Save As** chooses
`.docx`, `.doc`, `.dotx`, `.dot` or `.txt`. **Print** opens a PDF for printing, and **Export**
writes text, legacy Word format or PDF. **Close** closes the window.

### Templates

A template (`.dotx`, `.dot`, or a `.dotm` with its macros left out) is a
starting point for new documents: its text, styles, headers and footers,
and page setup. WordLite uses them the way Word does:

- **New from a template.** The **New** page lists the templates in your
  *Documents/Custom Office Templates* folder (on Windows, the Documents
  folder wherever it has been moved, OneDrive included) after the blank
  tiles. Choosing one opens an untitled *DocumentN* with the template's
  content; the template file itself is left alone. **Save** goes to Save As
  in the format the template is built on (`.docx` for `.dotx`, `.doc` for
  `.dot`). Opening a template from the command line or from Explorer
  (`officelite Letter.dotx`) does the same.
- **Saving a template.** In **Save As**, pick *Word Template (\*.dotx)* or
  *Word 97-2003 Template (\*.dot)*. The dialog starts in the templates
  folder (it is created if need be), so the template shows up on the
  **New** page.
- **Editing a template.** Opening a template from **Open** or the recent
  files edits the template itself, and **Save** writes it back as a template.
  From the command line, `officelite --edit Letter.dotx` does the same.

### Headers and footers

Double-click the top or bottom margin of a page (or use Home ▸ Edit Header
/ Edit Footer) to edit its header or footer; Esc, **Close Header and
Footer** or a double-click in the body goes back. The Header & Footer bar
inserts **# Page Number**, **Number of Pages** and **Page X of Y**, opens
**Format Page Numbers…** (1, 2, 3 / i, ii, iii / I, II, III / a, b, c /
A, B, C, and continue from the previous section or start at a number), and
switches **Different First Page**, **Different Odd & Even Pages** and, in
sections after the first, **Link to Previous** (unlinking gives the
section a copy of the header to change on its own). Adding, removing,
linking and these switches are undoable from the body.

### Fields

A field is a value Word computes: a page number, a date, the file name.
WordLite computes these and shows their current results:

| Field | Shows |
|---|---|
| `PAGE`, `NUMPAGES` | the page number, the number of pages |
| `SECTIONPAGES`, `SECTION` | the pages in the section, the section number |
| `DATE`, `TIME` | today's date, the time |
| `FILENAME` (`\p` for the path) | the document's file name |
| `NUMWORDS`, `NUMCHARS` | the document's word and character counts |

Page fields update as the pages change, in the body as well as in headers
and footers. The others update with **F9** (the fields in the selection;
Ctrl+A, F9 for all of them) and keep that result when saved. They take
Word's switches: `\* roman`, `Roman`, `alphabetic`, `ALPHABETIC`, `Arabic`,
`Ordinal`, `CardText`, `OrdText`, `Hex`, `Upper`, `Lower`, `Caps`,
`FirstCap` (`\* MERGEFORMAT` is accepted and ignored); `\# "0.00"` numeric
pictures; and `\@ "dddd, MMMM d, yyyy"` date-time pictures.

**Insert ▸ Date & Time** with **Update automatically** inserts a `DATE` or
`TIME` field in the chosen format rather than text. **Insert ▸ Field…**
(Ctrl+F9) lists the fields above, takes any field code with its switches,
and shows its result before inserting it. Other fields (`REF`, `SEQ`,
`AUTHOR`, `IF`...) are kept and shown with their last result; Word updates
them.

## Keyboard shortcuts and mouse

The full list, by context, is in the keyboard reference for
[Windows and Linux](./KEYBOARD-WINDOWS.md#wordlite) or
[macOS](./KEYBOARD-MAC.md#wordlite).

**Keyboard shortcuts:** Ctrl+F find, Ctrl+H replace, Ctrl+G go to page, F3 /
Shift+F3 next / previous match (Enter / Shift+Enter in the find box),
Ctrl+K link, Ctrl+Shift+C / Ctrl+Shift+V copy / paste formatting,
Ctrl+Alt+V Paste Special, Ctrl+Shift+> / < grow / shrink font,
Ctrl+Alt+Shift+S Styles pane, Ctrl+Shift+8 Show/Hide ¶, Tab / Shift+Tab between table cells, Esc
leaves header/footer editing, the find bar or the Format Painter, F9
updates the fields in the selection or at the caret (and the table of
contents), Alt+F9 shows or hides field codes, Ctrl+F9 opens the Field
dialog.

### Mouse behavior

- WordLite: in the left margin (arrow cursor) a click selects the line,
  a double-click the paragraph, a triple-click or Ctrl+click the document;
  drag to extend, and beside a table row a click selects the row. Drag
  selected text to move it, Ctrl+drag to copy (Esc cancels). Drag a table's
  column borders to resize the columns and a row's bottom border to set its
  height; the sizes are saved in `.docx` and `.doc`.
- Right-click menus provide Cut, Copy, Paste, Paste Special, Keep Text Only,
  styles, links, and commands for table rows, columns and the table itself.

## Importing Apple Pages documents

- **Pages**: the body text with its paragraph styles (Title, Subtitle,
  Heading N mapped to Word's, others as custom styles), character
  formatting (font, size, bold, italic, underline, strikethrough,
  super/subscript, caps, color, highlight), alignment, spacing, line
  spacing, indents and tabs, bulleted and numbered lists, hyperlinks, line
  and page breaks; tables (cell text as formatted in Numbers, fills,
  merges, column widths, header rows); pictures stored in the file, inline.
  Text boxes, pictures and tables anchored in the text follow their
  paragraph; those placed on the page (page layout documents) are added
  at the end in page order. Headers and footers (the first section's,
  with page numbers) come in too. Footnotes, shapes, charts and template
  pictures that aren't in the file are dropped.

## Limitations compared with Word

- Comments are not shown or edited, but are kept on a `.docx` re-save.
  Tracked changes are not shown as markup: insertions appear as normal text
  and deletions are hidden, so revisions are flattened when the document is
  saved.
- Footnotes, endnotes and text boxes are shown but their text can't be
  edited yet (no Insert ▸ Footnote/Endnote command in the UI; the model
  has one); a long footnote isn't split across pages; endnotes always go
  after the last section; custom separators are kept but drawn as Word's
  default line.
- Floating objects: text doesn't flow beside an object (square and tight
  wrapping keep the text above and below it, as top-and-bottom does);
  objects in headers, footers and table cells are positioned from their
  line; groups, charts and SmartArt show as grey boxes; text boxes,
  shapes and floating pictures are dropped when saving as `.doc` (a
  warning), and header text boxes of a `.doc` aren't read.
- Sections: columns are filled one after the other (Word balances them
  before a continuous break); a continuous break that changes the page
  size starts a new page. The `.doc` writer writes Word's default note
  separators.
- Fields: cross-references and numbering (`REF`, `PAGEREF`, `SEQ`,
  `NOTEREF`), document properties (`AUTHOR`, `TITLE`, `DOCPROPERTY`) and
  formulas (`=`, `IF`) show their last result; a field's code can't be
  edited in place (delete it and insert it again), and fields can't be
  locked. The table of contents is plain text (no links to the headings).
- Headers/footers: there is no Page Setup dialog for the header and footer
  distance (it is kept from the file). Find doesn't match across paragraph
  marks.
  Modify… in the Styles pane edits paragraph styles only.
- Show/Hide ¶ draws the marks in a mid grey; there are no floating-object
  anchor marks, and hidden text is revealed in the body only (not in
  headers and footers).
- Changing a picture from a `.docx` rewrites its description: its size,
  position, wrapping, crop, border and alternative text are kept; other
  effects (shadows, reflections, recoloring) are lost.
- Square and Tight wrapping keep text above and below a picture, as Top
  and bottom does: text never flows beside a floating object. Word's
  *Through* wrapping and picture rotation aren't offered.
- A picture's alternative text from a file WordLite saved before this
  version may be its file name (older versions wrote the name there).
- No right-to-left text or IME composition; table header rows don't repeat.
  A table row can continue across pages when its cell content does not fit.
- Borders: a `.docx` cell's own borders (width, color) and a paragraph's
  top and bottom borders are shown (not edited; kept on re-save), drawn as
  single lines; paragraph side borders and `.doc` border styles aren't
  shown.
- `.doc` save: pictures and fields from `.docx` become placeholder text,
  headers/footers are dropped,
  nested tables are flattened, table styles and cell borders beyond on/off
  are dropped (`docfile.Warnings` lists these before saving).
