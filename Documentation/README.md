# OfficeLite

Lightweight, macro-free office applications written in Go. OfficeLite is one
program with two editors: ExcelLite for spreadsheets and WordLite for
word-processing documents. It routes files by their content, not just their
extension, and opens each document in its own window. Version 0.8.5
(`common/version`; `officelite --version`).

Run the build and sample commands below from the repository root.

## Architecture

The application shares its launcher, file detection, UI components, PDF
export, recent-file handling and font support. ExcelLite has a workbook model
and formula/calculation engine; WordLite has a document model and page-layout
engine. See [ARCHITECTURE.md](./ARCHITECTURE.md) for the package map and
shared file handling, recovery, AutoSave and rendering behavior.

## Limitations

OfficeLite is not a full replacement for Microsoft Excel or Word. It does not
run VBA macros, open encrypted/password-protected documents, save to Apple's
file formats, or read legacy Excel 95/Word 95 and older binary formats.
Keynote files are unsupported. Printing uses the system's Print dialog on Windows; on a
Mac and Linux it opens a PDF in the system viewer. Spreadsheets are laid out
for Letter paper.
See [Macros](#macros), the
[ExcelLite limitations](./EXCEL.md#limitations-compared-with-excel) and
[WordLite limitations](./WORD.md#limitations-compared-with-word) for details.

## Macros

OfficeLite never runs macros: VBA projects in `.xlsm`, `.xls`, `.docm`,
`.doc`, `.dotm` and other files, and Excel 4 macro sheets. When a file
with macros opens, a message says that they won't run, so buttons, forms
and anything else that depends on them won't work. The file's other
content opens as usual.

OfficeLite can't save macros either. Saving a workbook or document that
has them (Save, or Save As to any format) first asks **Save without
macros?**: Save writes the file without them, and Cancel leaves the file
as it is. To keep the original with its macros, use Save As to save a
copy under a new name. Exports (PDF, CSV, text) leave the file alone and
don't ask. AutoSave stays off until the file has been saved once without
its macros. A new document made from a template with macros gets the
notice but no save warning, since the template keeps its macros.

## Settings

AutoRecover, AutoSave, appearance (light or dark) and proofing are on one
page, the same in ExcelLite and WordLite:

- **macOS**: OfficeLite ▸ Settings… (Cmd+,) in the system's menu bar
- **Linux**: OfficeLite ▸ Settings… (Ctrl+,) at the left of the window's
  menu bar
- **Windows**: File ▸ Options, at the foot of the column
- **In a browser**: as on Windows when it runs on Windows, otherwise as on
  Linux (Cmd+, on a Mac)

File ▸ Info is about the open file only.

## Running and building

```sh
./officelite.sh Samples/excel/Book1.xlsx a.xls   # build and open workbooks
./officelite.sh Samples/word/Word-Sample.docx   # open a document
./officelite.sh                            # choose WordLite or ExcelLite
./officelite.sh --excel                    # open a blank workbook
./officelite.sh --word                     # open a blank document
./officelite.sh --excel notes.txt          # force a spreadsheet
./officelite.sh --linux file.csv           # native Linux build (needs GUI headers)
./officelite.sh --apple                    # build only, for Apple Silicon
./officelite.sh --app --install            # on a Mac: build OfficeLite.app and put it in Applications
./officelite.sh --install                  # on Linux: install for this user, with a menu entry and icon
./officelite.sh --uninstall                # on Linux: take that install away
./officelite.sh --build                    # build only
```

Started without a file, OfficeLite shows a small window with a WordLite and
an ExcelLite icon: click one, or press W or E, to start a blank document or
workbook. Resting the pointer on an icon shows its key. Esc closes it.

Under WSL, the default is `bin/OfficeLite.exe`; the Linux build needs CGO and
X11/Wayland development headers. On macOS, the default is a native build for
the Mac's own CPU (`bin/OfficeLite-Apple-Silicon` or `bin/OfficeLite-Intel`),
which then opens like the Linux build does; `--build` builds without opening,
and `--apple` builds the Apple Silicon binary only. Mac binaries are separate
from the Windows and Linux ones. On a Mac, most keyboard shortcuts written as
Ctrl in these guides use Cmd instead (Ctrl+S is Cmd+S, Ctrl+F is Cmd+F).
When launching the native Linux build, the script defaults Mesa to software
rendering to avoid DRI3 warnings on displays without a DRI3 device. Set
`LIBGL_ALWAYS_SOFTWARE=0` to enable hardware rendering on a supported display:
`LIBGL_ALWAYS_SOFTWARE=0 ./officelite.sh --linux`.

On a Mac, `--app` builds `bin/OfficeLite.app`, an application like any
other: it can be kept in the Dock, started from Launchpad or Spotlight, and
the Finder offers it under Open With for documents and spreadsheets.
`--app --install` also copies it to Applications. To make it the
application that opens a kind of file, select such a file in the Finder,
choose File ▸ Get Info, pick OfficeLite under Open with, and click Change
All. Installing it takes no kind of file away from the application that
opens it now. The application is signed for the Mac that built it only;
giving it to someone else needs a Developer ID signature and Apple's
notarization.

On Linux, `--install` builds OfficeLite and installs it for the current
user, as desktop applications are installed: the program in
`~/.local/lib/officelite`, a command `~/.local/bin/officelite`, its icon in
the icon theme (`~/.local/share/icons/hicolor`) and an entry in the
applications menu (`~/.local/share/applications/officelite.desktop`). It
works under GNOME, XFCE, KDE and other desktops that follow the freedesktop
conventions. The entry's right-click menu has New Document and New
Spreadsheet. File managers (Files, Thunar, Dolphin) offer OfficeLite under
Open With for documents and spreadsheets, and each window shows its icon in
the panel and the window switcher. Installing it takes no kind of file away
from the application that opens it now. To make OfficeLite that
application, choose it under Open With in the file manager's Properties, or
install with `--install --default`: Word, Excel, OpenDocument text, RTF,
Pages and Numbers files then open in it on a double-click and with
`xdg-open`. Plain text, CSV and tab-separated files keep their own
application either way. Run `--install` again after pulling to update;
`--uninstall` removes every file it put in place and the defaults that name
it.

For macOS builds, install Apple's command-line developer tools if needed and
enable CGO:

```sh
xcode-select --install
export CGO_ENABLED=1
```

Build directly for either Mac architecture:

```sh
GOOS=darwin GOARCH=arm64 go build -o bin/OfficeLite-Apple-Silicon ./cmd/officelite  # Apple Silicon
GOOS=darwin GOARCH=amd64 go build -o bin/OfficeLite-Intel ./cmd/officelite        # Intel Mac
```

See [EXCEL.md](./EXCEL.md), [WORD.md](./WORD.md), and
[EXCEL-FUNCTIONS.md](./EXCEL-FUNCTIONS.md) for feature details, and
[KEYBOARD.md](./KEYBOARD.md) for every key binding (Windows and Linux, macOS), and
[WEB.md](./WEB.md) for the browser version (accounts, server storage and its
file name rules).
[PROOFING.md](./PROOFING.md) covers the spelling and grammar checkers and
text prediction: what they check and offer, the dictionary, the rules, the
prediction model and how their quality is measured. The
[`Samples/`](../Samples/) directory groups workbooks and documents by topic.
