# Proofing: spelling, grammar and text prediction

OfficeLite has a spelling checker, a grammar checker and text prediction
of its own. They work offline: the dictionary, the rules and the
prediction model are inside the program, nothing is sent anywhere, and
there is no service behind them.

WordLite checks spelling and grammar as you type, and so do ExcelLite's
cell entry and the boxes where prose is typed (comments, notes,
alternative text). WordLite also offers the words likely to come next, and
ExcelLite completes an entry from the others in its column.

- [In WordLite](#in-wordlite)
- [In ExcelLite and in text boxes](#in-excellite-and-in-text-boxes)
- [Settings](#settings)
- [What is checked](#what-is-checked)
- [Suggestions](#suggestions)
- [The dictionary](#the-dictionary)
- [Using it from code](#using-it-from-code)
- [How good it is](#how-good-it-is)
- [Rebuilding the dictionary](#rebuilding-the-dictionary)
- [Grammar rules](#grammar-rules)
- [Grammar model (preview)](#grammar-model-preview)
- [Text prediction](#text-prediction)
- [Limitations](#limitations)

## In WordLite

A misspelled word gets a red wavy underline and a grammar mistake a blue
double one. The word you are typing or correcting is not marked until the
caret leaves it, and neither is a grammar mistake just before it that may
depend on it (`an ho`, on the way to `an hour`).

Right-click a marked word and the menu starts with:

- up to five **suggestions**: choosing one replaces the word, as one step
  that Undo takes back ("Spelling"), and as a tracked change while Track
  Changes is on;
- **Ignore All**: the word is no longer marked, in any window, until
  OfficeLite is closed;
- **Add to Dictionary**: the word is correct from now on, in every
  document.

Right-click a grammar mistake and the menu starts with what kind of
mistake it is (hold the pointer over it for the explanation), the
**correction** to put in its place (one step for Undo, "Grammar"), and
**Don't Check This Rule**, which stops that kind of mistake being marked,
in every window, until it is turned on again in
[Settings](#settings).

**Review ▸ Check Spelling as You Type** and **Check Grammar as You Type**
turn the two kinds of underline off and on.

The text being edited is checked: the body, or a header, footer, note or
text box while you are in it (the body's underlines are not drawn
meanwhile). Text that Track Changes shows as deleted is not checked, and a
word with such a deletion inside it is left alone until the change is
accepted or rejected. A grammar mistake is not marked where its
correction would take a picture, a field or hidden text with it. Hidden
text is not checked, nor text the file marks
as not to be proofed (as Word does for code and addresses it formats
itself).

## In ExcelLite and in text boxes

The same underlines and the same right-click commands (for a word:
suggestions, Ignore All, Add to Dictionary; for a grammar mistake: its
kind, the correction, Don't Check This Rule; no other commands) are in:

- ExcelLite's **cell entry**, in the cell and in the formula bar, while
  the entry is being typed. A formula (an entry starting with `=`, or
  with `+` or `-` before a formula) is not checked. Cells that are not being edited are not marked, as
  in Excel;
- ExcelLite's **notes and comments** and a chart's **title** while it is
  typed over;
- WordLite's **comments** and a picture's **alternative text**.

The word the caret is at the end of is not underlined, since it may still
be being typed. Esc closes the menu and leaves the entry or the dialog as
it was. An entry is a formula, and so not checked, by the rule ExcelLite
stores it by: `- recieved item` is text and is checked. Boxes that take something other than prose (find and
replace, names, cell references, numbers) are not checked.

## Settings

In **Settings** (Cmd+, on a Mac, Ctrl+, on Linux; **File ▸ Options** on
Windows; see [Settings](./README.md#settings)), under Proofing. They apply to every open window (another
window shows the change when it is next drawn) and are kept in
`settings.json` in the user's config directory (keys
`proofSpelling`, `proofLanguage`, `proofIgnoreUpper`, `proofIgnoreDigits`,
`proofIgnoreAddresses`, `proofGrammar`, `proofRulesOff`, `proofPredict`):

- **Check spelling as you type**: On or Off
- **Dictionary language**: one of the three kinds of English below
- **Ignore words in UPPERCASE**, **Ignore words that contain numbers**,
  **Ignore internet and file addresses**: On or Off, see below
- **Check grammar as you type**: On or Off. It is on unless you turned
  spelling off before grammar checking existed: then it stays off until
  you turn it on
- **Grammar rules turned off**: the rules turned off with Don't Check
  This Rule; choose one to turn it on again
- **Show text predictions**: On or Off, for WordLite's grey predictions
  and ExcelLite's AutoComplete (see [Text prediction](#text-prediction))

The words you add are in `dictionary.txt` in the same directory, one per
line; it can be edited by hand while OfficeLite is closed.

In the browser there are no such files: the settings and the added words
are kept on the web server for your account (`GET` and `PUT
/api/proofing`, one JSON object in `.proofing.json` in your folder there),
so they are the same wherever you log in. They are fetched when the page
starts, a moment after the first words are checked with the defaults.
A page never writes its copy over the server's: it reads the server's,
merges in what was changed on the page (the settings changed, the words
added or removed) and writes that back, so pages open at once keep each
other's changes, and a page that could not reach the server writes
nothing until it can. The settings page says so when the last save did not get
through.

## What is checked

A word is a run of letters. An apostrophe inside it belongs to it (`don't`,
`o'clock`, with `'` or `’`), and a hyphen ends it, so `well-known` is checked
as two words. A word is correct when:

- it is in the dictionary as written, with a capital first letter (`The`),
  or in capitals (`THE`);
- it is a name with its capital: `London` and `LONDON`, but not `london`;
- it is a person's name with its capital: about 140,000 surnames and 5,000
  given names from the US census that the dictionary lacks (`Damron`,
  `Peeples`, `Trantham`, `Neill`), and a family's plural (`the Bennets`).
  Census surnames that are nearly always a common word mistyped (`Teh`,
  `Thier`) are left out ([the list and its measurements](../common/proof/spell/data/README.md#names-ennamesgz));
- it is a capitalised word where a surname stands: after a given name
  (`Kris Konklin`), a title (`Mr. Konklin`, `Professor Konklin`) or an
  initial (`B. Murmann`), before `et al.` (`Pelgrom et al.`), before a comma
  and an initial (`Murmann, B.`), or with the small words of a surname
  (`Jan van der Tuijl`, `de la Cruz`). Alone, or at the start of a
  sentence, an unknown word is still marked;
- it is a possessive of a correct word: `the dog's`, `the dogs'`, `James's`;
- it has capitals of its own and is written with them or in capitals:
  `iPhone` and `IPHONE`;
- it is correct without its accents (`café`, `naïve`, `résumé`), because the
  word lists spell these without them;
- it is in the dictionary together with the word it is hyphenated to
  (`Wi-Fi`), or is a prefix joined to a word by a hyphen (`pre-existing`,
  `non-smoker`);
- it is a single letter.

Three kinds of word are left alone unless the option is turned off:

| Option | Leaves alone | Default |
|---|---|---|
| Ignore words in UPPERCASE | `NASA`, `HTML` | on |
| Ignore words with numbers | `B2B`, `mp3` | on |
| Ignore internet and file addresses | `https://example.com`, `jo@example.com`, `report.docx`, `C:\Users`, `max_len` | on |

These are never marked: numbers, correct ordinals (`21st`, `113th`),
decades (`1990s`), a unit symbol after a number (`10 ns`, `5 mV`, `3 dB`),
Latin phrases of English prose (`et al`, `de facto`, `per se`, `mens rea`,
`prima facie`: each word only within its phrase, so `rea` typed for `are`
is still marked), and words in other scripts than the Latin one (Привет,
你好).

Notation is never marked, whatever the options: a word with a maths,
currency or code symbol against it (`y=mx+b`, `Vgs≈Vth`, `R&D`, `x^2`), a
bracket opened straight after it (`f(x)`, `H(s)`, `a[i]`), a slash with a
digit on its other side (`fs/2`, `1/f`), or a letter of another script
(`µA`, `Δt`). In WordLite the same goes for a word with part of it in
subscript or in a symbol font (C<sub>Hold</sub>), or with a picture,
equation or field inside it. A mark after a word does not hide it: a
footnote star, `®`, `™`, a plural `(s)`, a footnote reference or other
superscript at its end ("result¹") leave the word checked.

A paragraph that reads as a line of program code is not checked at all:
an assignment (`vdd = 1.8;`), a keyword that goes on as code
(`for ibias = ib`, `if (x) {`, `def f(x):`), or a line ending in `;` `{` or
`}` with an `=` or a call in it. A list item that ends in a semicolon is
still prose. Over 21,000 lines of novels, web text and learners' essays,
none is taken for code.

There are three kinds of English:

| Setting | Spelling |
|---|---|
| English (United States) | color, organize |
| English (United Kingdom) | colour, organise |
| English (United Kingdom, -ize spelling) | colour, organize |

## Suggestions

Suggestions are worked out when they are asked for (a right-click), not
for every marked word, and take about 10 ms. Up to eight are offered, best
first. A candidate is any dictionary word that is:

- within two edits of the word (a letter added, dropped or changed, or two
  neighbours swapped), three for words of eight letters or more, one for
  words of three or fewer; or
- pronounced like it, by a simplified Metaphone key, and not too far
  from it in letters: `physics` for `fisiks`; or
- two words that were run together: `a lot` for `alot`; or
- one of the user's own words, within the same number of edits.

A person's name from the names list typed without its capital (`damron`) is
offered with it (`Damron`) in fourth place, after the three best dictionary
words: far more lower-case typing mistakes happen to be surnames (`cort`
for `court` is the name `Cort`) than names are typed in lower case.
Names are never offered as corrections of other words.

They are ordered by how likely the slip is and how common the word is.
Swapped neighbours (`teh`), a doubled or undoubled letter (`occured`) and
one vowel for another (`seperate`) count as small slips. A wrong first
letter counts as a large one, and so does a name when the word was typed
without a capital. Suggestions take the capitals of the word they replace:
`Teh` gives `The`.

## The dictionary

About 123,000 words, from the [SCOWL](http://wordlist.aspell.net/) word
lists (size 60, the size of the standard Hunspell English dictionaries),
plus two lists of our own: a few dozen recent words
([`cmd/proofdata/words-extra.txt`](../cmd/proofdata/words-extra.txt):
dropdown, tooltip, Wi-Fi) and about 9,600 technical words
([`cmd/proofdata/words-technical.txt`](../cmd/proofdata/words-technical.txt))
from electrical engineering, software, machine learning, mathematics,
physics, business and finance (comparator, capacitances, tokenizer,
backpropagation, eigenstate, contango). The list holds words of prose
only, never the tokens of a notation: variable and signal names (Vdd),
keywords (const, posedge), function names (tanh, argmax), commands
(kubectl) and unit symbols (mV) are left out, and are left alone by the
checker where their context shows them (code lines, formulas, a unit
after a number). Each word is
marked with the kinds of English it belongs to. Frequencies for ordering
suggestions come from the Google Books Ngram counts, by way of the SymSpell
frequency list. The sources and their licences are in
[common/proof/spell/data/README.md](../common/proof/spell/data/README.md).

The technical list was chosen over SCOWL's larger size 70, which adds
58,000 mostly rare words (cockeye, yawper), lacks many technical ones
(capacitances, metastability, testbench) and accepts common misspellings
as rare words (calender, accidently). Words one letter away from a common
word (a likely typo of it) were left out of the list unless their field
writes them all the time. With the list, the scores below moved by at most
half a point and suggestions take about 1 ms longer.

The dictionary is embedded in the program: 478 KB compressed, about 4 MB
of memory once loaded and used for suggestions, 30 ms to load on first use.
The browser build uses the same file. Spelling and grammar together add
about 630 KB to its compressed download (11.1 MB without them).

The user's own words ("Add to Dictionary") are kept in a text file, one
word per line. A word added in lower case is then correct with any
capitals; a word added with capitals is correct only as written or in all
capitals, like a name.

## Using it from code

```go
user, _ := spell.LoadUserDict(path)        // "" keeps it in memory
c, err := proof.NewChecker(proof.DefaultOptions(), user)

for _, issue := range c.Check(paragraphText) {
	// underline characters [issue.Start, issue.End)
}
suggestions := c.Suggest(issue.Word)       // on right-click
c.IgnoreAll(issue.Word)                    // "Ignore All"
user.Add(issue.Word)                       // "Add to Dictionary"
```

A window does not make a `Checker` itself: `proof.Shared()` returns the one
for the current settings, with a number that changes whenever earlier
answers may be out of date (`common/proof/shared.go`). WordLite's side is
`word/ui/proof.go`. A box made of a Gio editor gets its spelling from a
`gui.SpellField` kept beside it: draw the box with `gui.SpellTextField`,
or call the field's `Layout` after the editor's own
(`common/gui/spellfield.go`).

`Check` takes the plain text of one paragraph, cell or text box and counts
positions in characters, as WordLite's document model does. A 50-word
paragraph takes about 12 microseconds, so a whole document can be
rechecked without being noticed. A `Checker` may be used from several
goroutines. Sizes and caps are in `common/limits` (`Proof…`).

## How good it is

`cmd/proofeval` scores the engine on four public lists of real
misspellings, each with the word that was meant. For every misspelling
whose correction is in our dictionary it reports whether the correction is
the first suggestion, among the first five, or offered at all:

```sh
go run ./cmd/proofeval -fetch          # download the lists (once)
go run ./cmd/proofeval                 # print the scores
go run ./cmd/proofeval -aspell         # the same lists through aspell
go run ./cmd/proofeval -clean book.txt # words marked in correct text
```

The lists may be used for research but not redistributed, so they are
downloaded to the user's cache directory and are not in the repository.

Scores for English (United States), with GNU Aspell 0.60.8 on the same
pairs for comparison:

| List | Pairs scored | First suggestion | In first five | Aspell: first | Aspell: first five |
|---|---|---|---|---|---|
| Aspell's own test list (typing errors) | 523 | 66.9% | 84.9% | 59.1% | 81.3% |
| Wikipedia common misspellings | 2,386 | 84.7% | 95.6% | 82.1% | 94.4% |
| Birkbeck (mostly handwriting, many far from the word) | 34,899 | 44.1% | 60.3% | 39.2% | 55.6% |
| Holbrook (schoolchildren's writing) | 1,636 | 27.0% | 43.7% | 22.7% | 40.1% |

Holbrook scores are low for every checker that looks at one word at a
time: a third of its misspellings are other real words (`there` for
`their`), which only a check of the surrounding words can catch. That is
planned with the grammar checker.

On correct text the only words marked are ones no dictionary has. In *The
Great Gatsby* (51,874 words) it marks 8.9 per thousand: the characters'
names, British spellings checked as American, and dialect.

The suggestion weights in `common/proof/spell/suggest.go` were set on
these same lists, so the scores flatter them a little. Run `proofeval`
before and after any change to the engine or the dictionary.

## Rebuilding the dictionary

```sh
go run ./cmd/proofdata
```

downloads the SCOWL dictionaries and the frequency list, checks each
against a SHA-256 recorded in the command, and writes
`common/proof/spell/data/en.dict.gz`. The same sources give the same file,
byte for byte. To move to a newer SCOWL release, change the addresses and
checksums in `cmd/proofdata/main.go`, run it, run `proofeval`, and commit
the new file. To add words of our own, edit
`cmd/proofdata/words-extra.txt` or `cmd/proofdata/words-technical.txt`
(a tab between an American and a British -ise spelling) and do the same.

## Grammar rules

`common/proof/grammar` has the grammar rules. With `proof.Options.Grammar`
(on by default) a `Checker` returns their issues among the spelling ones,
each with the rule's name and title, a message and the corrected text;
`Options.RulesOff` names the rules left out.

The rules, by group (`go run ./cmd/proofeval -grammar` lists them):

| Group | Rule | Finds |
|---|---|---|
| Confused words | `should-of` | should of gone |
| | `their-there` | their is, on there own |
| | `its-its` | its a nice day, of it's own |
| | `your-youre` | your the best, on you're own |
| | `then-than` | taller then me |
| | `than-that` | the fact than there are |
| | `to-too` | it is to much |
| | `lose-loose` | to loose the game |
| | `affect-effect` | an affect on, side affects |
| Agreement | `noun-agreement` | the dogs is, this list are |
| | `pronoun-agreement` | he don't, they was, she have |
| Verb forms | `verb-after-helper` | didn't went, can goes |
| | `past-participle` | have went, I seen |
| | `double-comparative` | more better, the most fastest |
| Articles | `a-an` | a apple, an teacher, a hour, an unique |
| Typing slips | `repeated-word` | went to the the shop |
| Punctuation | `space-before-mark` | Hello there , world |
| | `space-after-comma` | red,green and blue |
| Capitals | `sentence-capital` | It rained. we stayed in. |
| | `lowercase-i` | then i went |

A rule is a Go function over a sentence, registered with sentences it
must mark (and what they become) and near misses it must leave alone;
`go test ./common/proof/grammar` runs every rule against every example.
To add a rule, write it with its examples in one of the `rules_*.go`
files.

### Right when they speak

A wrong underline costs the reader more than a missed one, so a rule
fires only on a pattern that is a mistake nearly every time: `its a`, but
not `its going rate`; `He don't` at the start of a clause, but not
`everything he did went wrong`. The rules go by the words themselves and
by what the dictionary says they can be, far more than by parts of
speech. Sentences that read as code or formulas are left alone by the
rules about spacing and single letters.

Three measures check that, each a `proofeval` command:

| Measure | Result |
|---|---|
| 1,382 correct sentences written to tempt the rules (`testdata/correct.txt`: business and technical prose, acronyms, variables, list items, headings, names, relative clauses, subjunctives) | 30 marked (2.2%): about half use a wrong form to talk about it or are mistakes after all, the rest are false alarms still to cure |
| *The Great Gatsby* and *Pride and Prejudice* (181,678 words) | 3 marks, all period forms (`an union`, `an uniform`) |
| 1,501 sentences of learners' writing with four human corrections each (JFLEG): each correction applied alone, compared with the human ones | 137 corrections: 116 bring the sentence nearer a human correction (85%), 7 take it further (5%), 14 neither |

```sh
go run ./cmd/proofeval -grammar -good common/proof/grammar/testdata/correct.txt
go run ./cmd/proofeval -grammar -clean book.txt
go run ./cmd/proofeval -grammar -src learners.txt -ref corrected1.txt -ref corrected2.txt
```

The first of them is also a test. Each line of the file is
`rule@@sentence` for a sentence no rule may mark, or `rule!!sentence` for
one of the 29 that are marked today, and `TestCorrectSentences` checks
both, so a new false alarm cannot hide behind a cured one. The sentences
were written in two reviews of the rules, with the rules to hand, to
find what they get wrong, so the share marked says
which kinds of false alarm exist, not how often they turn up in a
document: the novels are the measure of that.

In the third, a human correction that leaves the sentence as it was
written is not counted when another person did correct it: against it
every correction counts as taking the sentence further.

Some choices follow from wanting to be right:

- `sentence-capital` marks the first word of a paragraph only when the
  paragraph reads as a sentence (six words or more, a full stop, a verb
  such as is, has or will, or a subject pronoun) and starts with a word
  that seldom carries on from the line above. List items, captions and
  lines that continue after a formula are left alone, and so are some
  real sentences.
- `noun-agreement` speaks about a singular noun only after this, a or
  an. After the or my, a noun for a body of people takes either verb
  (the club are, the cast are).
- `lowercase-i` takes a small i for the pronoun after a verb that only a
  person does (i think, i went). After was, will, can and the like it
  does so only in a sentence with no figure, no other single letter and
  no word such as loop, vowel or suffix.
- When two rules mark the same word, one is shown, and its correction
  carries the other's capital (their is, at the start, becomes There
  is).

They catch a small part of what a writer gets wrong: the learners'
sentences have two or three mistakes each, and the rules speak up in one
sentence in twelve. Mistakes that need the sense of the sentence, such as
a wrong tense or a missing word, are for the
[grammar model](#grammar-model-preview), not for rules.

Checking costs about 40 microseconds for a paragraph of 50 words.

### Sentences, tokens and parts of speech

The rules work on text that `common/proof/tag` has cut into sentences and
tokens (contractions come apart, as in the Penn Treebank: `do` `n't`,
`it` `'s`) and given parts of speech. The tagger has no trained model. It
goes by lists of the words whose part of speech never changes (the, of,
he, can, is), by what the spelling dictionary says a word can be, and by
the tag before. The dictionary records that from the word lists' affix
rules: whether a word takes -ed or -ing (so is a verb), and whether it is
an -s, -ed, -ing, -ly, -er or -est form (`spell.Forms`). The affix rules
mislead about some words (they make `thing` an -ing form and `number` a
comparative, and give `easily` no form), so the tagger has a short list
of those.

On a treebank of web text (`go run ./cmd/proofeval -tagger`, after
`-fetch`; the treebank is only measured against, and nothing made from it
is in the repository) it gives 80% of tokens the right tag, and cuts
tokens as the treebank does 98% of the time. A tagger trained on that
treebank reached 95% and was tried in its place: it changed none of the
rules' results on the three measures above, would have put a file under
another licence (CC BY-SA) into the repository, and was taken out again.
Rules that lean on parts of speech more than these do would want it back.

## Grammar model (preview)

The rules catch about one sentence in twelve that a writer gets wrong.
The grammar model finds much of the rest: a missing or extra word, the
wrong preposition, a noun or verb that does not agree, a word confused
with another. It is a small open language model (Qwen3.5-0.8B, Apache-2.0)
that reads each sentence and writes it back corrected; the differences
are its marks. It is a preview, and it is optional: it runs only after
you agree to download it.

### What it does

With the model in use, its marks join the rules': the same blue double
underline, and the same right-click menu, whose title says **Grammar
(model)**. Pointing at it says how sure the model is. A correction that
puts in or takes out a word covers the word before it, so the underline
sits on a word and the correction is what the words become: `want buy`
offers `want to`. Don't Check This Rule turns the model's marks off, and
Settings lists them with the rules to turn back on. Settings also
says whether the model is in use and how long it takes a sentence.

Where a rule and the model mark the same words, the rule's mark is shown.
The model never marks a misspelled word (that is the speller's), only
capitals (the rules'), or punctuation alone.

A language model will also "improve" a sentence that is right, or change
what it says. So a mark is shown only when the change is small and is
not a change of content: what it puts in must be a small word (the, to,
of), it takes out at most two small words, and a word it puts in place of
another must be a spelling of that word (relies for reliant, their for
there), never a different word (it may not turn the hippocampus into the
pituitary gland). And the model must want the change: its confidence is
how much more likely it finds the sentence with the change than without
it, judged alone and with its other changes made, and a mark needs 0.80.

The model takes about a third of a second a sentence, too long to wait
for while a page is drawn. So a page is drawn at once with the rules'
marks and the model's follow: a sentence you have just written in a second
or two, a new screenful of text in ten or twenty seconds. It reads only
what is on screen, newest first, and keeps what it found for each sentence,
so an edit costs one sentence.

### How good it is

Scored the way the rules are, through the program's own path (the 4-bit
model the app runs):

| Measure | Rules alone | Rules and model |
|---|---|---|
| Learners' essays (JFLEG test): fixes that agree with a person's / that make the sentence worse | 57 / 3 | 101 / 4 |
| Correct sentences written to tempt a checker, marked (by the rules alone; by the model alone) | 2.0% | 3.6% |
| Published papers, 109,000 words never trained on: real mistakes marked / poor fixes / false alarms (the model's marks) | | 19 / 1 / 2 |

The model was chosen from several openly licensed ones, against our own
grammar tagger as well: at the same number of false alarms on clean prose
it finds as many or more real mistakes than any of them, and a larger one
(Phi-4-mini, MIT) did no better in 4-bit. The pack is 535 MB; with it in
use the program takes about 1.2 GB of memory.

### Getting it

The first time OfficeLite starts (after the light or dark question) it
asks whether to download the model: 556 MB, once. **Download** fetches it
in the background, and the model starts checking as soon as it arrives,
with no restart. **No thanks** is remembered; the settings page's Proofing
section has the same Download button for later, shows how far a download
has got (with Stop: the next download goes on from there), and has
Remove once the model is in.

What is downloaded, each file checked against its SHA-256 before it is
used, and from where its makers publish it:

- the model, Qwen3.5-0.8B in 4-bit as converted by Unsloth (533 MB), from
  Hugging Face, at one fixed revision;
- the llama.cpp libraries for the computer (13 to 26 MB), from llama.cpp's
  release b12977 on GitHub: the CPU build for Windows and Linux, the Metal
  build for a Mac.

It goes in `grammar-model` in OfficeLite's data folder: on Linux
`~/.local/share/OfficeLite`, on a Mac `~/Library/Application Support/OfficeLite`,
on Windows `%LocalAppData%\OfficeLite`. Downloading is the only time
proofing uses the network, and nothing you write is sent anywhere: the
model runs on the computer. `OFFICELITE_GRAMMAR_MODEL` set to a folder uses
the pack there instead, and no question is asked.

On Windows the llama.cpp libraries need Microsoft's Visual C++ runtime,
version 14.40 or newer. An older one does not fail cleanly: the program
dies inside llama.cpp on its first call. So OfficeLite reads the version
of `msvcp140.dll` in the system folder before loading anything, and if
it is missing or too old the settings page says the model could not be
loaded and why (install the latest Visual C++ Redistributable from
Microsoft and restart). A Windows 11 machine with runtime 14.30 (2021)
was seen to need this. On Linux they need `libffi.so.8`, which current
distributions have; without it the same.

The library that calls into llama.cpp (`github.com/jupiterrider/ffi`,
through `github.com/hybridgroup/yzma`) loads libffi when a program starts
and stops it if there is none, whether the model is used or not.
OfficeLite carries a copy changed to load it on first use instead
(`third_party/ffi`, see `OFFICELITE.md` there), so a computer without it
starts as before.

### In the browser

The web version can run the same model inside the browser. It is off until
you turn it on: Settings ▸ Proofing ▸ **Run the grammar model in this
browser**. Above the switch the page says whether the browser supports it
(and if not, why), and warns that it may be very slow. A computer that
reports few processor threads or little memory gets a stronger warning.

- **Browsers:** a current Chrome, Edge or Firefox. Safari, so every
  browser on an iPad, lacks the relaxed SIMD instructions it needs; the
  settings page tests for those rather than going by the browser's name.
- **Speed:** about 1.2 seconds a sentence in Chrome on a 16-thread
  desktop, where the desktop app takes a third of a second. It uses half
  the computer's threads, up to eight, and over 1 GB of memory.
- **Download:** 533 MB from Hugging Face into the browser's storage, in 32
  pieces, each checked against its SHA-256. Turning the switch off stops
  the download and keeps the finished pieces; turning it on goes on from
  there. **Delete the download** frees the space.
- **Whose choice:** the choice and the download belong to the browser, not
  the account, since another computer may be too slow. Anyone who logs in
  with that browser gets the same choice.
- **Tabs:** every document is a tab, so one tab runs the model for all.
  When it is closed, another loads it.
- What you write stays in the browser. Text predictions still come from
  the word counts there: the model would be too slow for them.

It runs on [wllama](https://github.com/ngxson/wllama) 4.1.0 (llama.cpp
built for WebAssembly, MIT), which `web.sh` downloads at a pinned
checksum and OfficeLite's server sends (2.3 MB compressed) only to those
who turn the model on. It cannot score a given sentence, only what the
model writes, so `grammar.js` has it write exactly the sentence to score,
under a grammar of its tokens, and adds up the model's own probabilities.

`./webtest.sh grammar` tests all this in Chrome.

### In the code

- `web/server/static/grammar.js`: the browser's download, storage, sharing
  between tabs and engine; `common/proof/model_js.go` and
  `common/proof/engine/lm_js.go` are the Go side.
- `common/proof/llm`: the prompt, the rewrite, the word alignment, the
  kinds, the guard and the confidence.
- `common/proof/modelpack`: what the pack is made of, pinned by size and
  SHA-256, and its small files (prompt, threshold, licences), written from
  the program at every start, so a new threshold needs no download.
- `common/proof/download.go`: the download, resumed where it stopped,
  checked, unpacked and renamed into place, with a record of the versions
  in; a program that names other versions downloads only those.
- `common/proof/engine`: llama.cpp through yzma: generation with the
  prompt's start cached (a recurrent model's state is
  saved and put back instead), and log-probabilities of a given answer.
  `lm_test.go` checks that a cached prompt gives the same answer every time
  when `LLM_PACK` names a pack.
- `common/proof/model.go`: the pack, the queue, the cache and the merge
  with the rules; `proof.OnModelResults` is how the windows learn there is
  more to draw.
- `OFFICELITE_LIVE=1 go test ./common/proof -run Live -v` downloads the
  model into a temporary folder and runs it: the first-run check for a new
  computer.
- `go run ./cmd/proofeval -grammar -llm PACK -with-rules ...`
  scores the model the way the table above was made; `-model-edits-out`
  writes every edit with its confidence, and `-llm-lib` with `-gpu-layers`
  runs it on a GPU build of llama.cpp to score faster.

## Text prediction

### In WordLite

While you type at the end of a paragraph, WordLite shows in grey, after
the cursor, what you are likely to type next: the rest of the word, and
sometimes a word or two more (`as soon as pos` shows `sible`, `in accor`
shows `ding to`). **Tab** or **Right Arrow** puts it in, as one step for
Undo. Anything else you type goes on as if it were not there, and it goes
away when the text or the cursor changes in any other way. When nothing
shows, Right Arrow moves the cursor as always. Tab, after text on the
line, does nothing while predictions are on: once Tab is a habit it gets
pressed without looking, or a moment before a guess appears, and a tab
character in the middle of a sentence is worse than a key that did
nothing. Before any text on the line (an indent, or tabs to line things
up) Tab types a tab as usual, in a table it moves to the next cell, at
the start of a list item it changes the level, and **Ctrl+Tab** types a
tab anywhere (on a Mac, Ctrl+Tab or Option+Tab). With predictions off, Tab types a tab wherever it is, as in
Word.

With the grammar model installed (see [Grammar model](#grammar-model-preview)),
the model makes the predictions: it reads the paragraph before the cursor
and the one before that, and offers its likeliest guess at the rest of the
word, or after a space the next word, whenever it gives that guess at least
one chance in ten. That is after nearly every key, and about two guesses
in five are right: a wrong one costs nothing, since typing on ignores it.
At the very start, with fewer than four words before the cursor (the
paragraph before counted), it asks for three chances in ten: in a blank
document `Thank ` still gets `you` and `It ` gets `is`, but `The ` no
longer gets `following`.
**Backspace** at the end of the paragraph asks again for the shorter text,
so the prediction changes with it (the one shown before comes back at
once: guesses are kept). **Tab**
puts the word in with a space after it, so the next word can show at once;
a closing mark typed next (`.` `,` `;` `:` `!` `?` `)` and the like) takes
the space's place. **Right Arrow** puts the word in without the space.
Typing what it shows keeps the rest showing. A guess takes a few
hundredths of a second, so it can appear a moment after the key, and
typing never waits for it. Without the
model, the word counts described below make the predictions; they speak
seldom, on purpose: about ten times in a hundred words, and only when at
least three more characters can be offered. **Review ▸ Show Text
Predictions** turns it off and on, as does the one in Settings.
Words are offered in the spelling of the dictionary language chosen there
(`organization` or `organisation`).

A prediction shows only where there is room for it on the line, in a
paragraph's last line, and not in the middle of a paragraph. A
right-aligned paragraph has no room after its last word, so none shows
there. In a table cell, Tab takes a prediction that is showing and moves
to the next cell when none is. A prediction that is not on screen (the
window was scrolled) cannot be taken.

### In ExcelLite

ExcelLite has Excel's AutoComplete instead. While an entry is typed, if
what is typed starts exactly one of the other text entries in the same
column (in the block of filled cells around the cell, capitals aside), the
rest of that entry appears, selected. Typing on replaces it, Backspace or
Delete removes it, and Enter, Tab or an arrow key takes it, written as the
entry it came from. Numbers and formulas are not completed, and nothing is
offered from them. The same setting turns it off.

It differs from Excel in two ways: the block of cells is the column's own
(an empty cell ends it even when the columns beside it are filled), and
an entry that starts with a figure (`1st quarter`) is not completed.

The grey predictions of WordLite are not offered in a cell: an entry is
taken whole by Enter, and a guess at the next word should not go into a
cell unasked.

### With the grammar model

`common/proof/lmpredict` runs the grammar model as a plain next-word
model, through a second llama.cpp context on the same loaded model
(`engine.Stream`; the engine loads a model file once however many
contexts use it). For the text before the cursor it feeds the model what
comes before the word being typed (only what was added since the last
guess is read again), then takes the likeliest token whose text agrees
with the letters typed, with its probability counted among those tokens
alone, and goes on until the word ends. The confidence is the product of
the tokens' probabilities. A word not in the spelling dictionary (the
user's own words count) is not offered, nor one ending in a mark.

`proof.PredictAsync` answers a window at once: a guess it already has,
or "pending". A goroutine makes the guess for the latest text asked about
(the ones typed past in between are dropped), keeps it, and calls
`OnModelResults`, and the window asks again when it draws. The model is
shared with the grammar checker, and a guess goes first: the grammar
checker's decoding waits while a guess wants the model
(`engine.Foreground`), so it reads its sentences in the gaps between keys.
Until the model has loaded, or if it fails, the word counts answer.

Measured with `proofeval -predict-lm` and `-predict-sim` on 12,000
characters of each of six texts (letters, government reports, web text,
*The Great Gatsby*, academic books, and a technical paper), typed with the
same rules as below, Tab's space included (`tab yes`):

| | Keys saved | Shown per 100 words | Right |
|---|---|---|---|
| Grammar model, gate 0.05 | 44.4% | 180 | 37% |
| Grammar model, gate 0.1 (what WordLite uses) | 44.1% | 169 | 40% |
| Grammar model, gate 0.2 | 42.9% | 141 | 47% |
| Grammar model, gate 0.3 | 41.0% | 116 | 55% |
| Grammar model, gate 0.5 | 35.3% | 81 | 70% |
| Grammar model, gate 0.8 | 23.2% | 44 | 89% |
| Grammar model, gate 0.8, no space after Tab | 18.1% | 44 | 89% |
| Word counts, gate 0.8 | 5.5% | 49 | 82% |
| Word counts, gate 0.8, three characters (what WordLite uses without the model) | 3.7% | 10 | 72% |

The gate is low because a wrong guess costs the user nothing; the gain
is small below 0.3 and nearly gone below 0.1.
Offering two or three words at once saved less (38.3% at gate 0.2), so a
guess is one word. As WordLite asks, a guess takes, at the median (90%
within):

| | Grammar checker idle | Busy, typing at 7 keys a second |
|---|---|---|
| Desktop Ryzen (Zen 5), 8 threads | 22 ms (41 ms) | 32 ms (52 ms) |
| Laptop Ryzen 3 7330U, 4 threads | 33 ms (60 ms) | 60 ms (123 ms) |

While typing at that pace the grammar checker read 72 sentences (desktop)
and 51 (laptop) in the gaps. `go test ./common/proof -run LivePredict`
with `OFFICELITE_PREDICT_PACK` set to a pack measures this.

### How it works

`common/proof/ngram` counts; it does not understand. Its model
(`data/en.ngram.gz`, 0.9 MB, embedded) holds 30,000 words, all of them in
the spelling dictionary, and how often each run of two to four of them
that was common enough to keep turned up in 25 million words of prose:
news articles from Wikinews and 240 books from Project Gutenberg
(`common/proof/ngram/data/README.md` has the sources and their licences).
For each run of one to three words it keeps the few words that most often
came next.

`Predict` takes the text of the paragraph before the cursor. It looks up
the longest run of words it knows that ends there, and works out each
candidate word's share of what followed: its share after that run, as far
as the model kept it, with the part the model did not keep shared out as
the next shorter run says, down to how common each word is by itself. With
part of a word typed, the share is taken among the words that start so,
with the dictionary's other words that start so counted in as rare ones.
A word is offered when its share is at least `DefaultGate` (0.8); further
words follow while the share of the whole stays above it.

The share is worked out from the model's own texts and is too hopeful
about anyone else's: of the predictions it puts at 0.8 to 0.9, about 0.7
are right on other text. The gate is set by what is measured below, not
by taking the number at its word.

A word with a capital letter is offered only if both kinds of text the
model was built from have it, which keeps the names of one time or one
story out: see `common/proof/ngram/data/README.md`.

```go
text := proof.Predict(paragraphTextBeforeCaret) // "" most of the time
```

`proof.Predict` follows the setting and the dictionary language. WordLite's
side is `word/ui/predict.go`, ExcelLite's `excel/ui/autocomplete.go`.

### How good it is

`go run ./cmd/proofeval -predict -clean FILE` types a text one key at a
time with prediction on, takes every prediction that is what the text goes
on to say, and types past the others. None of these texts was used to
build the model:

| Text | Keys saved | Shown per 100 words | Right |
|---|---|---|---|
| News and books kept out of the model (one text in twenty, 1.2 million words) | 4.5% | 10.8 | 79% |
| Fund-raising and business letters | 4.1% | 10.6 | 74% |
| Magazine journalism | 3.9% | 10.8 | 73% |
| Government reports | 4.5% | 11.6 | 75% |
| Web text: blogs, reviews, e-mail | 3.5% | 9.5 | 74% |
| *The Great Gatsby* | 4.1% | 10.7 | 80% |
| Learners' essays, corrected | 4.7% | 11.1 | 82% |

Each text is typed whole (`-limit 0`). So about three predictions in four
are right, and taking them saves one key in twenty-five. That is what
counting can do in a megabyte: a model four times the size saves about
half as much again, with a share right some points lower, and one that
understood the sentence would do better than either. Nearly all of it is
finishing words: a whole next word after a space is offered five to ten
times in ten thousand words. A prediction takes 3 to 6 microseconds, and
the model 40 milliseconds to read when the first one is asked for. It adds
0.9 MB to the program and to the browser's download (12.7 MB compressed,
from 11.8).

The letters, journalism and government reports are samples of the Open
American National Corpus, the web text is the treebank the tagger is
measured on, and the essays are JFLEG's first set of corrections: all are
only measured against.

### Rebuilding the model

```sh
go run ./cmd/proofdata -ngram                 # writes common/proof/ngram/data/en.ngram.gz
go run ./cmd/proofdata -ngram -heldout FILE   # also writes the texts kept out, to measure on
go run ./cmd/proofeval -predict -clean FILE
```

The builder downloads the Wikinews dump and the books (about 150 MB, kept
in the user cache directory), checks each against a SHA-256 recorded in
`cmd/proofdata`, and writes the model. The same texts give the same file,
byte for byte. What is kept (`defaultShape` in `cmd/proofdata/ngram.go`)
was chosen by building models from 0.5 to 4 MB and measuring each;
`-shape` builds another size to compare. Building takes about 20 seconds
and 2 GB of memory.

## Limitations

- Predictions are English only, are not offered in text boxes, and know
  nothing of the document: a name or a phrase used ten times in it is not
  offered the eleventh time.
- English only. The dictionary format and the `Lang` setting allow other
  languages, but there is no word list for them yet.
- In WordLite, headers, footers, notes and text boxes are checked only
  while they are being edited. The document's own language and
  "do not check spelling" marks on styles are not read yet: everything is
  checked in the language set in Settings.
- There is no Spelling dialog that steps through the document or the
  workbook (F7) yet, so text already in cells is not checked.
- One word at a time: a wrong word that is itself a word (`form` for
  `from`) is not marked.
- A word with accents is accepted whenever it is a word without them, so
  a wrong accent is not caught.
- Hyphenated words are checked part by part, so a wrong combination of
  correct parts is not marked.
- Suggestions are found by spelling and sound only, not by the words
  around them.
