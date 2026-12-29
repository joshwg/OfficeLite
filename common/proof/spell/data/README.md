# Dictionary data

`en.dict.gz` is the English dictionary that `common/proof/spell` embeds.
It is generated, not edited: `go run ./cmd/proofdata` downloads the sources
below, checks each against a recorded SHA-256, and writes the file. The
same sources always give the same bytes.

The file is gzip-compressed text. After a header line, each line is a
word, a tab, a flag character, a frequency-rank character and two
hexadecimal digits saying what forms the word can be (`Forms` in
`dict.go`), sorted by byte order (see `DictHeader` there).

## Sources and licences

### SCOWL word lists

The words come from the Hunspell dictionaries of
[SCOWL](http://wordlist.aspell.net/) release 2026.02.25 (`en_US`,
`en_GB-ise` and `en_GB-ize`, SCOWL size 60), expanded to plain words with
their affix rules. Their notice, from the release's README:

```
COPYRIGHT, SOURCES, and CREDITS:

The English dictionaries come directly from SCOWL and is thus under
the same copyright terms as SCOWL.  The affix file is a heavily
modified version of the original english.aff file, which was
released as part of Geoff Kuenning's Ispell and as such is covered by
his BSD license.

Copyright 2000-2026 by Kevin Atkinson

Permission to use, copy, modify, distribute, and sell any part of SCOWLv2, or
word lists created from it, is hereby granted without fee, provided that the
above copyright notice appears in all copies and that both the above
copyright notice and this notice appear in supporting documentation.  Kevin
Atkinson makes no representations about the suitability of this database for
any purpose.  It is provided "as is" without express or implied warranty.

SCOWL is derived from many sources, most of which are in the Public Domain.
Data from the Corpus of Contemporary American English (COCA) was also used.

All data from COCA comes from 3-gram data that is not freely available;
however, the usage is within the rights given by the NDA that was signed when
purchasing the data.  More information on COCA is available at
https://www.english-corpora.org/coca/.

The primary source of words for SCOWL comes from 12dicts and ENABLE2K.  Both
are in the Public Domain, but Alan Beale <biljir@pobox.com> deserves special
credit as he is the author of 12dicts and a major contributor to ENABLE2K.  In
addition, he gave me an incredible amount of feedback and created a number of
special lists in order to help improve the overall quality of SCOWL.

The initial information for Australian English comes from Benjamin Titze:

  Copyright 2016 by Benjamin Titze

  Permission to use, copy, modify, distribute and sell this array, the
  associated software, and its documentation for any purpose is hereby
  granted without fee, provided that the above copyright notice appears
  in all copies and that both that copyright notice and this permission
  notice appear in supporting documentation. Benjamin Titze makes no
  representations about the suitability of this array for any
  purpose. It is provided "as is" without express or implied warranty.

Affix file Copyright:

  Copyright 1993, Geoff Kuenning, Granada Hills, CA
  All rights reserved.

  Redistribution and use in source and binary forms, with or without
  modification, are permitted provided that the following conditions
  are met:

  1. Redistributions of source code must retain the above copyright
     notice, this list of conditions and the following disclaimer.
  2. Redistributions in binary form must reproduce the above copyright
     notice, this list of conditions and the following disclaimer in the
     documentation and/or other materials provided with the distribution.
  3. All modifications to the source code must be clearly marked as
     such.  Binary redistributions based on modified source code
     must be clearly marked as modified versions in the documentation
     and/or other materials provided with the distribution.
  (clause 4 removed with permission from Geoff Kuenning)
  5. The name of Geoff Kuenning may not be used to endorse or promote
     products derived from this software without specific prior
     written permission.

  THIS SOFTWARE IS PROVIDED BY GEOFF KUENNING AND CONTRIBUTORS ``AS IS'' AND
  ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
  IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
  ARE DISCLAIMED.  IN NO EVENT SHALL GEOFF KUENNING OR CONTRIBUTORS BE LIABLE
  FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
  DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS
  OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
  HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT
  LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY
  OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF
  SUCH DAMAGE.
```

### Our own additions

`cmd/proofdata/words-extra.txt` adds a few dozen recent words (dropdown,
tooltip, Wi-Fi) and `cmd/proofdata/words-technical.txt` about 9,600
technical words (comparator, tokenizer, contango) that SCOWL size 60
lacks. Both lists were written for OfficeLite and are under its licence.

### Word frequencies

The frequency ranks come from `frequency_dictionary_en_82_765.txt` in
[SymSpell](https://github.com/wolfgarbe/SymSpell) (MIT License, Copyright
(c) 2018 Wolf Garbe), which combines the
[Google Books Ngram data](http://storage.googleapis.com/books/ngrams/books/datasetsv2.html)
([Creative Commons Attribution 3.0](https://creativecommons.org/licenses/by/3.0/))
with SCOWL. Only a rank from 0 to 31 per word is kept, on a logarithmic
scale.

## Names (`en.names.gz`)

`en.names.gz` holds people's names that the dictionary lacks, so that a
document's Damron, Peeples or Trantham is not marked. `go run
./cmd/proofdata -names` builds it (`cmd/proofdata/names.go`). After a
header line, each line is a name in lower case, a tab, its kind (`g` given
name, `s` surname, `b` both) and a band for how many people have the
surname. A name is correct only with its capital (`Damron`, `DAMRON`, not
`damron`).

### Sources and licence

- The surnames that 100 or more people had in the 2010 census:
  [`names.zip`](https://www2.census.gov/topics/genealogy/2010surnames/names.zip),
  from the US Census Bureau's
  [2010 surnames](https://www.census.gov/topics/population/genealogy/data/2010_surnames.html)
  page.
- The given names of the 1990 census:
  [`dist.male.first`](https://www2.census.gov/topics/genealogy/1990surnames/dist.male.first)
  and
  [`dist.female.first`](https://www2.census.gov/topics/genealogy/1990surnames/dist.female.first),
  from the
  [1990 names](https://www.census.gov/topics/population/genealogy/data/1990_census.html)
  page.

These are works of the US government, which are not subject to copyright
in the United States (17 U.S.C. 105). The Census Bureau's policy on public
access ([ds027](https://www2.census.gov/foia/ds_policies/ds027.pdf)) says
the same of works its employees make, and notes that they may be subject
to copyright in other countries. The files are pinned by SHA-256 in
`names.go`. (The Social Security Administration's given-name files refuse
automated downloads, so they are not used.)

### What is kept

Of the 162,253 surnames, 11,793 are already dictionary words (Smith, Brown,
Shaw) and are left out. Two filters drop surnames that in a document are
nearly always a word mistyped:

- one typing mistake (a letter left out, added, changed, or two swapped)
  from a dictionary word of frequency rank 14 or more, the few thousand
  commonest words: Teh (611 people), Thier (629), Wehn (224). 9,605 go.
- two letters swapped from a given name, or from a surname 50 times as
  common: Jospeh. 747 go.

That leaves 140,108 surnames and 5,163 given names (given names are kept
even when they are dictionary words, since the checker also uses them to
recognise a surname after one: Kris Konklin). 498 KB compressed.

### Measured (`cmd/proofeval`, 2026-12-28)

Words marked on correct text, without the names list and with it (the
context rules of `common/proof/names.go` included):

| Text | Words | Marked before | Marked after |
|---|---|---|---|
| English Web Treebank dev | 22,232 | 641 | 481 |
| *The Great Gatsby* | 51,874 | 454 | 318 |
| *Pride and Prejudice* | 131,164 | 2,233 | 1,029 |
| An IEEE paper | 2,988 | 45 | 30 |

In *Pride and Prejudice* the names Bennet, Bingley, Wickham and Gardiner
are no longer marked; what is left is mostly places (Longbourn, Meryton)
and British spellings checked as American.

The cost is in misspellings with a capital. A lower-case misspelling is
never taken for a name, so the lists as typed lose almost nothing; with
every misspelling given a capital (`-capitalize`), as at the start of a
sentence, the share marked falls:

| List | As typed, before | As typed, after | Capitalised, before | Capitalised, after |
|---|---|---|---|---|
| aspell | 97.7% | 97.5% | 96.9% | 94.3% |
| Wikipedia | 99.0% | 98.7% | 99.0% | 97.9% |
| Birkbeck | 89.1% | 89.1% | 88.3% | 86.4% |
| Holbrook | 64.5% | 64.0% | 63.3% | 59.4% |

The few lists' misspellings now accepted as typed are mostly names
misspelled as rarer real names (Malcom, Jaques, Ceasar). The choice of the
whole list with the strict filter came from trying every surname count
from 100 to 1,600 people and filter ranks 14 to 18 (`-name-band`,
`-typo-rank`): a smaller list marked a few more capitalised mistakes but
left more names marked, and a wrong underline on a correct name is the
mistake users notice.
