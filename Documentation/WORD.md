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
formats. Click a note's text, or a text box's, to edit it in place (a click
in the body goes back); **Insert ▸ Footnote** (Ctrl+Alt+F) and **Endnote**
(Ctrl+Alt+D) add a note at the caret and move into its text.

Nested tables, text boxes, shapes (rectangles, rounded rectangles,
ellipses, lines, arrows) and floating pictures are drawn where Word puts
them (positioned from the page, margin, column or paragraph). Text flows
beside an object with square or tight wrapping, on the side with more room
(a line with less than 0.5" on both sides goes below it), and stays above
and below one that wraps top-and-bottom; an object anchored in a paragraph
affects that paragraph's own lines too. A table of contents
stays a field (shaded while the caret is in it); F9 rebuilds it from the
headings with their page numbers. The Insert menu supports tables (grid
picker or Insert Table…, insert/delete rows and columns, Tab between cells),
pictures (shown, selectable, resizable by their handles, saved in `.docx`;
see Pictures below), hyperlinks (Ctrl+K; Ctrl+click opens), symbols, date & time, and page/line
breaks. File > Export > PDF writes the pages as laid out; File > Print prints
them (on a Mac and Linux, through a PDF). Comments are shown and edited in the Comments pane, and
tracked changes are shown as markup and can be made, accepted and rejected
(see [Review menu](#review-menu)). Other fields show their last result. Windows
Metafile (WMF) pictures and Mac QuickDraw (PICT) pictures are drawn as their
text and lines, sharp at any zoom and in PDF; EMF pictures, charts and
SmartArt show as placeholders. An embedded object (an
equation from Equation Editor, a spreadsheet) shows the picture it carries of
itself, when that is a picture WordLite can draw, and is kept as it is when the
document is saved; it cannot be opened or changed. When Word for Mac stored a
PICT of an equation beside its bitmap, the PICT is what is shown (unless the
picture is cropped), and the bitmap is what is saved, so other programs see the
file as before. Characters put in with Word's
Insert Symbol in the Symbol font (Greek letters, mathematical signs) show as
those characters.

## Pictures

Click a picture to select it; its eight handles show resize arrows under
the pointer, and dragging one resizes the picture (corners keep its
shape). A floating picture (one text wraps around, placed on the page)
shows the four-way move arrow: drag it to move it. Delete, Cut and Copy
work on the selected picture, and every change is one Undo step.

Shapes and text boxes are selected, moved and resized the same way: click
a shape, or the edge of a text box (a click inside a text box edits its
text), and **Size and Position…** sets its size, wrapping and position
and **Format Picture…** its outline.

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
formatting, header/footer editing and page-number commands, and **Borders
and Shading…**. Some items are disabled when they do not apply to the
current selection.

**Borders and Shading…** (also at the end of the Table tab's Borders
gallery) sets the borders and background of the selected paragraphs, or
in a table of the selected cells or, with *The whole table*, every cell:
which edges have a line (Top, Bottom, Left, Right, and in a table Inside
horizontal and Inside vertical; the None, Box and All buttons set them
together), the line's width (¼ to 6 pt) and color, and the shading color.
Lines are single. A box around consecutive paragraphs with the same
borders is drawn as one box.

### Insert menu

![WordLite Insert menu](./images/word-insert-menu.png)

The **Insert** menu inserts a table (using a grid picker or Insert Table
dialog), picture, text box, shape, link, symbol, date/time, field,
comment, footnote, endnote, page break, line break or tab.

**Text Box** and the **Shape** items (Rectangle, Rounded Rectangle, Oval,
Line, Arrow) insert a floating object anchored to the caret's paragraph,
at the left of the text column and the top of the paragraph, the text
wrapping around it; each one already anchored there moves the new one
0.25" right and down. Shapes have Word's blue fill and outline; a text
box is white with a black outline, and its text is edited at once. Move
or resize them as floating pictures (see [Pictures](#pictures)). They go
in the body only, and are saved in `.docx`. See [Fields](#fields) for Date & Time's *Update automatically* and the
Field dialog.
When the caret is in a table, the lower commands insert or delete rows and
columns, delete the table, or select it; they are disabled outside a table.

### Layout tab

The **Layout** tab's ribbon has the Page Setup group's galleries, also
listed under the Layout menu (the current settings checked):

- **Margins**: Word's preset margins (Normal 1" all sides, Narrow 0.5",
  Moderate 0.75" left/right, Wide 2" left/right, Office 2003 Default 1.25"
  left/right) and **Custom Margins…**, a dialog for the top, bottom, left
  and right margins (inches, or typed with cm, mm or pt). Margins that
  leave less than 0.5" of text across or down the page are refused. There
  is no Mirrored margins or gutter.
- **Orientation**: Portrait or Landscape. As in Word, the margins turn
  with the page (the top and left margins trade places, as do the bottom
  and right).
- **Size**: Letter, Legal, Executive, Tabloid, A3, A4, A5 and B5 (JIS),
  keeping the orientation, and **More Paper Sizes…**, a dialog for the
  width and height (up to 22"; a width greater than the height makes the
  pages landscape). A size the margins don't fit is refused.
- **Columns**: One, Two, Three, Left and Right (two columns, one half as
  wide as the other), and **More Columns…**, a dialog for the number of
  equal columns, the space between them and a line between. Each column
  must be at least 0.5" wide.
- **Breaks**: Page, Column (the text after it starts in the next column,
  or on the next page after the last one) and Text Wrapping breaks, and
  Next Page, Continuous, Even Page and Odd Page section breaks. Only the
  Text Wrapping break is offered in a header or footer, and section
  breaks aren't offered in a table.
- **Page Setup…** (the group's launcher, and the last menu item): Word's
  Page Setup dialog in one page: the four margins, Portrait or Landscape
  (switching turns the margins with the page), the paper width and
  height, and the header's and footer's distance from the page edge
  (between 0 and half the page height).

The settings apply to the sections the selection touches (the edited
page's section while in a header or footer); with several sections the
dialogs can also apply them to the whole document. Each change is one
undo step and is saved in `.docx` and `.doc`; column breaks are kept in
both formats, and Show/Hide ¶ shows them as "Column Break". A line between
columns is drawn down the page between the filled columns.

### Table tab

With the caret in a table, a **Table** tab appears after View (Word's
Table Layout tab; it goes away outside a table). Its ribbon, also listed
under the Table menu:

- **Rows & Columns**: Insert Above / Below / Left / Right, Delete Rows,
  Delete Columns and Delete Table; the menu also has Select Table.
- **Merge**: **Merge Cells** joins the selected cells into one (their text
  kept, paragraph by paragraph); **Split Cells…** divides a cell into a
  number of columns and rows (a merged cell's rows must divide evenly).
- **Cell Size**: **Properties** (Table Properties… on the menu) sets an
  exact width for the selected columns, a height for the selected rows
  (at least; "Auto" fits the text) and the table's alignment (Left,
  Center, Right); **Distribute** makes the selected columns, or all of
  them with one column selected, the same width.
- **Alignment**: put the cells' text at the top, center or bottom.
- **Table Styles**: **Styles** gives the table a style: Table Grid, Plain
  Table 1 and 2, Grid Table 1 Light, Grid Table 4 (Accent 1, 2 and 6),
  Grid Table 5 Dark Accent 1, List Table 3 Accent 1, and the document's
  own table styles. As in Word, choosing a style clears the cells' own
  borders and shading. **Options** turns the style's parts on and off:
  Header Row, Total Row, Banded Rows, First Column, Last Column and
  Banded Columns (a new table has Header Row, First Column and Banded
  Rows). A table style's borders, shading and text formatting (such as a
  white bold header) are drawn for tables from `.docx` files too.
- **Borders**: Word's border choices for the selected cells (Bottom, Top,
  Left, Right, No Border, All, Outside, Inside, Inside Horizontal and
  Inside Vertical), as 0.5 pt lines, and **Borders and Shading…** for
  other widths, colors and the shading (see [Home menu](#home-menu)).
- **Data**: **Header Rows** (Repeat Header Rows on the menu) repeats the
  selected top rows at the top of each page the table continues on,
  unless they would take half the page.

Each command is one undo step and is saved in `.docx` and `.doc` (a
`.doc` keeps a table style's borders and shading as the cells' own; see
the limitations).

### Review menu

The **Review** menu has Word's Track Changes commands, the comment
commands and the spelling switch:

- **Track Changes** (Ctrl+Shift+E) turns tracking on or off; the setting is
  saved with the document. While it is on, typed, pasted and replaced text
  is marked as inserted, and deleted text stays, marked as deleted
  (Backspace and Delete step over it; deleting text that was itself a
  tracked insertion removes it).
- Changes show as Word's All Markup does: insertions underlined and
  deletions struck through in a color for each author, with a bar in the
  left margin beside each changed line. Authors are the computer's user
  name, as for comments.
- **Accept** and **Reject** resolve the selected changes (or the one at
  the caret) and select the next; **Accept All Changes** and **Reject All
  Changes** resolve every change, including those in notes and text boxes.
  Right-clicking a change offers Accept and Reject too.
- **Previous Change** and **Next Change** select the changes in turn,
  going round the document.
- **Show Markup**, when unchecked, shows the text as it will read once
  every change is accepted (Word's No Markup): inserted text like any
  other, deleted text not at all, no bars in the margin. The changes stay
  in the document, and can still be accepted and rejected. It is a way of
  looking at this window and is not saved. Exported and printed pages
  follow it.
- **New Comment** (Ctrl+Alt+M) and **Show Comments** open the Comments
  pane, as on the Insert menu.
- **Check Spelling as You Type** turns the red wavy underlines under
  misspelled words on or off, in every window. Right-click an underlined
  word for suggestions, Ignore All and Add to Dictionary. The language
  and the other settings are in [Settings](./README.md#settings); see
  [PROOFING.md](./PROOFING.md).
- **Check Grammar as You Type** does the same for the blue double
  underlines under grammar mistakes (a apple, their is, he don't).
  Right-click one for the correction, or Don't Check This Rule.
- **Show Text Predictions** turns the grey predictions on or off: while
  you type at the end of a paragraph, the words likely to come next show
  after the cursor, and Tab or Right Arrow puts them in. See
  [PROOFING.md](./PROOFING.md#text-prediction).

Tracked insertions and deletions, with their authors and dates, are read
and saved in `.docx` (`w:ins`, `w:del`) and `.doc` (revision marks).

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
**Info** shows document details, the AutoRecover interval, the default
for AutoSave, and the Appearance: Automatic (dark at night, light by day),
Light or Dark, with the page and text colors of documents in dark mode
(see [ARCHITECTURE.md](./ARCHITECTURE.md#appearance): in dark mode the
page goes dark with light text, on screen only). AutoRecover periodically keeps a recovery copy of unsaved
changes. The title-bar AutoSave switch saves `.docx` files a few seconds
after edits; it is off by default and has no version history. **Save**
writes in the current format when possible, while **Save As** chooses
`.docx`, `.doc`, `.dotx`, `.dot` or `.txt`. **Print** prints the document, and **Export**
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
Ctrl+Alt+Shift+S Styles pane, Ctrl+Shift+8 Show/Hide ¶, Ctrl+Alt+M new
comment, Ctrl+Alt+F / Ctrl+Alt+D footnote / endnote, Ctrl+Shift+E Track
Changes, Tab / Shift+Tab between table cells, Esc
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
  styles, links, comments, accepting or rejecting the tracked change under
  the pointer, and commands for table rows, columns and the table itself.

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

- Track Changes covers text only: paragraph marks (Enter, or deleting
  across paragraphs, which leaves them apart), formatting changes and table
  rows aren't tracked, and such changes in a file are kept but not shown.
  A move shows as a deletion and an insertion. There is only the All
  Markup view (no Simple Markup, No Markup or Original, and no balloons),
  and markup is exported and printed as shown. Find matches deleted text
  and the word count includes it.
- A long footnote isn't split across pages; endnotes always go after the
  last section; custom separators are kept but drawn as Word's default
  line.
- Floating objects: tight wrapping follows the object's box, not its
  outline, and text goes on one side of an object only (Word's *Both
  sides*, *Left only* and *Right only* aren't offered); text in table
  cells doesn't wrap around objects; objects in headers, footers and
  table cells are positioned from their line; groups, charts and SmartArt show as grey boxes; text boxes,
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
- Equations: Word's own equations (Office Math) show as their text run
  together, without fraction bars, radicals or raised and lowered parts;
  they are kept as they were when the document is saved. Equation Editor
  and MathType objects show the picture they carry and can't be edited.
  See [Possible future work](#possible-future-work).
- Find doesn't match across paragraph marks.
  Modify… in the Styles pane edits paragraph styles only.
- Show/Hide ¶ draws the marks in a mid grey; there are no floating-object
  anchor marks, and hidden text is revealed in the body only (not in
  headers and footers).
- Changing a picture from a `.docx` rewrites its description: its size,
  position, wrapping, crop, border and alternative text are kept; other
  effects (shadows, reflections, recoloring) are lost.
- Word's *Through* wrapping and picture rotation aren't offered.
- A picture's alternative text from a file WordLite saved before this
  version may be its file name (older versions wrote the name there).
- No right-to-left text. Input methods (desktop IMEs, phone keyboards)
  type into the page, but the word being composed isn't underlined. A
  table row can continue across pages when its cell content does not fit.
- Borders: every border is drawn and set as a single line (double,
  dotted and other line styles from a file show as single lines);
  Borders and Shading has no page borders, art borders or shading
  patterns. A table style's double lines show as single 1½ pt ones, and
  there are no table style corner regions (top-left cell and so on) or
  a Modify Table Style dialog; new table styles can't be made.
- Shapes: only the five Insert menu shapes and text boxes are inserted
  (no freeform drawing, no shape styles, text in shapes other than text
  boxes, rotation or effects), and they are placed at the caret's
  paragraph rather than drawn with the mouse.
- `.doc` save: pictures and fields from `.docx` become placeholder text,
  headers/footers are dropped,
  nested tables are flattened, table styles become the cells' own borders
  and shading (their character formatting is lost), and border colors
  are kept exactly for Word 2000 and later (Word 97 shows the nearest of
  its 16 colors) (`docfile.Warnings` lists these before saving).

## Possible future work

Ideas that are not scheduled, kept here so they aren't lost.

### Equations

WordLite could get one model for mathematics, a tree of boxes (fractions,
radicals, scripts, delimiters, matrices) like Word's Office Math, used for
every equation a document holds:

1. Office Math (OMML, `m:oMath`) read into the model, laid out and drawn
   properly, and written back. This alone fixes how modern documents'
   equations look.
2. Equation Editor 3.0 and MathType objects imported from their data
   (MTEF, inside the embedded object), so old documents' equations become
   editable. Microsoft removed Equation Editor 3.0 from Office in 2018,
   so Word itself can no longer edit these; old technical papers are full
   of them.
3. An editor using Word's linear input (`a/b`, `x^2`, `\alpha` and so on
   turning into the built-up form as you type).

Layout would follow TeX's rules, with the sizes and spacing from an
OpenType font's MATH table (the go-text shaper does not read that table
today). A math font has to be chosen first: the good free ones (STIX Two
Math, Libertinus Math) are under the SIL Open Font License, so shipping one
is a licensing decision for the project.
