# OfficeLite on the web

WordLite and ExcelLite also run in the browser: the desktop app built for
WebAssembly, served by OfficeLite's own web server (`cmd/officeweb`). One
site (for example `https://office.joshco.com`) serves everything;
`word.` and `excel.` hostnames can redirect to its `/word` and `/excel`
pages.

- [Accounts](#accounts)
- [Documents on the server](#documents-on-the-server)
- [File name rules](#file-name-rules)
- [Size limits](#size-limits)
- [Logging out](#logging-out)
- [Running the server](#running-the-server)
- [Limitations](#limitations)

## Accounts

Only administrators add users (Users page, or `officeweb -create-admin` on
the server); there is no sign-up.

Usernames:

- 1 to 64 characters from `a`–`z`, `A`–`Z`, `0`–`9`, `.`, `_` and `-`,
  starting with a letter or digit.
- Case is kept but ignored: `Josh` is shown as typed, and logs in as
  `josh` or `JOSH`; no second account can be `josh`.

Passwords have at least 12 characters and at most 72 bytes.

Deleting a user (after a Yes/No question) deletes all of their documents
too. If their folder can't be removed, the page says so, and no new account
of that name can be made until an administrator removes the folder by hand,
so nobody inherits someone else's files.

## Documents on the server

Each user has their own documents on the server — **cloud files** — 1 GiB
by default, which they can sort into **folders** (up to 4 deep). In the
apps they look like a folder named `/server`:

- **File → Open → Browse** opens the browser's file picker straight away,
  for a file on your computer.
- **File → Open → Cloud files** shows your folders and the files in them
  that the app can open. It starts in the folder you last used, and
  **New folder** makes a folder where you are. **From this computer…**
  goes to the browser's picker too; Ctrl+F12 opens the same dialog.
  - **With a mouse** (and a window at least 700 pixels wide) it is a file
    explorer: a folder tree on the left, the folder's contents on the
    right with their size and when they changed. Click to select,
    double-click (or Enter) to open. **Drag** a file or folder onto a
    folder — in the tree, in the list, or in the path at the top — to move
    it there.
  - **On a phone or tablet** it is a compact list: tap a folder to go into
    it, and the path at the top (*Cloud files › Reports › 2026*) or **Up
    to …** to go back. No tree and no dragging.
- **File → Save As** shows the same folders, starting in the document's
  own folder. Type a name for the folder you are in; a name typed without
  an extension gets the format's. Saving over an existing file asks first.
  **Download to this computer** saves by downloading instead.
- **Save** (Ctrl+S) writes a server document back in place.
- Opening another server document, or **New**, opens it in a **new
  browser tab** (the first file opens in the empty window you start
  with). If the browser blocks the tab, a message at the bottom offers a
  link to open it.
- **File → Recent** is kept on the server for your account, so it is the
  same in every tab and on every computer or phone you log in from (a
  tab that was in the background catches up when you come back to it).
- The **spelling settings** (Proofing in Settings, or in File → Options
  when the browser runs on Windows) and the words you
  **add to the dictionary** are kept on the server for your account too,
  so they follow you to every computer or phone. Each tab merges its
  changes into what the server has, so two open tabs do not undo each
  other's; a tab shows another one's changes after its own next change,
  or when it is reloaded. If the server can't be reached, a change stays
  in effect for that tab and is sent with the next one that gets through.
- The **grammar model** can run inside the browser, if you turn it on in
  Settings ▸ Proofing. The page there says whether your browser supports
  it; it may be very slow. See [PROOFING.md](./PROOFING.md#in-the-browser).
- **AutoSave is on by default** in the browser, so server documents save
  themselves a few seconds after each change. (On the desktop it stays off
  until you turn it on.)

## Appearance

The site and both apps have a light and a dark mode: **Automatic** (dark
at night, 7 p.m. to 7 a.m. by the browser's clock, light during the day),
**Light** or **Dark**. Until you choose, the first page after logging in
asks (or WordLite or ExcelLite does, if you go straight to one). The
**Account** page changes it, and so does Appearance in the
apps' [settings](./README.md#settings). Both also set the page and text colors that documents get in dark
mode (only on screen; files keep their colors).

The choice belongs to your **account**, so it follows you to every
computer and browser you log in from. The server keeps it in your folder
as `.settings.json` (`{"appearance": "dark", "darkPage": "#1E1C2A",
"darkText": ""}`, an empty color being the default; outside your documents
and your quota) behind `GET`/`PUT /api/appearance`, and puts it in every
page it serves you. `static/theme.js` sets `<html data-theme>` from it before
the page is drawn, so a dark page never flashes light, and keeps a copy in
`localStorage` (keys `officelite-appearance`, `officelite-dark-page` and
`officelite-dark-text`) that the apps read and that
the other open tabs follow. A tab coming back into view asks the server
again, to catch a change made on another computer. The login page shows
whatever this browser last had. `style.css` holds the colors; the dark
ones are the desktop app's.

The **Files** page lists one folder at a time, its folders first, with
the path to it at the top. It lets you make folders, upload into the
folder shown (several files at once; tick *Replace* to overwrite files of
the same name), download, rename, move (type or pick the folder; blank is
the top) and delete. Delete asks Yes/No; deleting a folder deletes
everything in it. Clicking a folder goes into it; clicking a document's
name opens it in WordLite or ExcelLite. With a mouse you can also drag a
file or folder by its name onto a folder (or onto the path at the top) to
move it.

If something changed in another tab meanwhile, the page says so plainly:
deleting a file or folder that is already gone just reports *Already
deleted — maybe in another tab*; renaming or moving one that is gone, or
putting something into a folder that is gone, shows a dialog box saying
it is no longer there. Anything else that fails unexpectedly — on the
Files page or while an app saves, deletes, renames or makes a folder —
also shows a dialog box with the reason, with an OK button.

Documents from your computer still work as before: open them from your
disk and save by downloading. One opened while the window already holds a
file goes to a new tab too; because picking a file takes longer than the
browser allows a page to open a tab on its own, a small dialog asks you
to click **Open in a new tab**. Such a document has no file name of its
own, so **Save** asks where to save it.

You can also **drag files from your computer onto a WordLite or ExcelLite
tab** (an outline says *Drop to open*). The first opens in that tab while
it holds an untouched new file, otherwise in a new tab of the right app —
a workbook dropped on WordLite opens in ExcelLite; any further files each
get a new tab (the browser may ask you to click **Open in a new tab** for
each). Files that are neither a document nor a workbook, and folders, are
named in the status line. A dropped file is a document from your computer
like any other: it is not uploaded to the server.

## File and folder name rules

Every document stored on the server follows these rules, and so does every
folder, except for the extension. The Files page, the dialogs and the
server all check them.

| Rule | Detail |
|------|--------|
| Length | 1 to **64 characters**, extension included. |
| Spaces | Leading and trailing spaces are **trimmed** from what you type; spaces inside a name are fine (`Budget 2026.xlsx`). |
| Characters | **Printable ASCII only**: codes 040–0176 octal (letters, digits, space and punctuation). |
| No control characters | Nothing below 040 octal (tab, newline, NUL, …) and no DEL (0177). |
| No invisible or non-ASCII characters | Nothing above 0177 octal: no accented letters, no zero-width or other invisible characters, no look-alikes. |
| Forbidden characters | `/`, `\` and `*`. |
| Forbidden starts | A name may not start with `.` (hidden and temporary files) or `~$` (Office lock files). |
| Extension | A file name must end in one of `.docx .docm .dotx .dotm .doc .dot .pages .xlsx .xlsm .xls .csv .tsv .numbers .txt .pdf` (any case). A folder name may **not** end in any of them (`Reports.docx` can't be a folder), so a file and a folder never share a name. |
| Case | Ignored when comparing: `Budget.xlsx` and `budget.xlsx` are the same file, which keeps the case it was first saved with; the same goes for folders. |
| Depth | Folders nest at most **4 deep** (`A/B/C/D/Budget.xlsx`). |

## Size limits

| Limit | Value |
|-------|-------|
| Storage per user | 1 GiB (all of the user's documents together) |
| One document | 256 MiB |
| Folders per user | 1,000 |
| Time to upload one document | 10 minutes |

A save or upload over a limit is refused whole; the document already on
the server is left as it was. The apps show the server's reason.

## Logging out

After **1 hour without a key press, click or touch** in any of your tabs,
the site warns you for 2 minutes and then logs you out, coming back to the
same page when you log in again. While you are working (even only typing in
a document), the page keeps your session alive. Unsaved changes to
documents from your computer are lost at an idle logout; server documents
with AutoSave on are already saved.

## Running the server

```sh
./web.sh run           # build and serve on http://localhost:7100 (data in bin/webdata/)
./web.sh admin NAME    # add an administrator
./web.sh package       # build bin/officeweb-<version>.tar.gz for a Linux server
```

The optional grammar model adds no work to the server: it runs in the
user's browser and is downloaded from Hugging Face. The app pages carry the
headers it needs (`Cross-Origin-Opener-Policy`,
`Cross-Origin-Embedder-Policy` and a `Content-Security-Policy` that allows
`huggingface.co` and `hf.co`), so a proxy in front must pass them on
unchanged, and the site must be on https.

The data directory (`-data`) holds the database `officeweb.db` and the
documents, one folder per user, named after the username in lowercase:

```
data/
  officeweb.db        users, sessions, login attempts
  users/
    josh/
      .recent.json    josh's File → Recent list
      .proofing.json  josh's spelling settings and dictionary words
      Budget.xlsx
      Memo.docx
      Reports/
        2026/
          Q1.xlsx
```

The documents are ordinary files under their own names, and the users'
folders are real folders: back up the whole data directory (the database
and `users/`) and restore it the same way. A save writes a hidden
temporary file (`.upload-…`) in the document's folder and renames it over
the document, so a document is never left half written.

The data directory must be outside any web space. Apache only forwards
requests to officeweb (it serves no files itself), and officeweb sends
documents only to their logged-in owner. It refuses to start when the
data directory is, holds or sits inside the client directory (`-client`),
the one folder it serves as it is. The sample unit keeps the data in
`/var/lib/officeweb`, readable only by the `officeweb` user.

`web/deploy/` has a sample Apache configuration and systemd unit. All the
server's limits are named constants in `web/limits.go`; the username,
file-name and folder-name rules are in `web/names`.

## Limitations

- Two tabs (or two people with the same account) editing the same server
  document: the last save wins. There is no lock across tabs.
- Server storage is a single folder per user: no subfolders.
- Only documents are stored (the extensions above), not pictures or other
  files. Inserting a picture still uses the browser's file picker.
- Phone and tablet keyboards: suggestions and autocorrect work, but the
  keyboard does not capitalize the start of sentences by itself (use
  Shift). It isn't shown the text around the caret, which kept it from
  rewriting earlier words wrongly.
