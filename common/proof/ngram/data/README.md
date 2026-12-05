# Prediction model data

`en.ngram.gz` is the English model that `common/proof/ngram` embeds for
text prediction. It is generated, not edited: `go run ./cmd/proofdata
-ngram` downloads the texts below, checks each against a recorded SHA-256,
and writes the file. The same texts always give the same bytes.

The file holds no text. It holds a list of words, all of them from the
spelling dictionary, and counts: how often each word, and each run of two
to four words that was common enough to keep, turned up in the texts.
`Header` in `ngram.go` describes the layout.

## Sources and licences

### Wikinews

News articles from the English [Wikinews](https://en.wikinews.org/), from
the dump of 1 December 2026 (`enwikinews-20261201-pages-articles.xml.bz2`
at <https://dumps.wikimedia.org/enwikinews/>): the published articles,
without their source lists. Wikinews articles are written by its
contributors. Those published before 25 September 2005 are in the public
domain; later ones are under the
[Creative Commons Attribution 2.5](https://creativecommons.org/licenses/by/2.5/)
licence and, from 16 December 2024, the
[Attribution 4.0](https://creativecommons.org/licenses/by/4.0/) licence,
which allow any use with credit, to be given as "Wikinews". This file is
that credit. Wikimedia keeps a
dump for some months; to build from a later one, change the address and
checksum in `cmd/proofdata/ngram.go` and measure the result (below).

### Project Gutenberg

Books from [Project Gutenberg](https://www.gutenberg.org/), listed with
their checksums in `cmd/proofdata/ngram-books.txt`: fiction and
non-fiction in English by authors born between 1850 and 1905, chosen from
the catalogue by subject so that business, science, history and travel
stand beside the novels, with no more than two books by one author. All
are in the public domain in the United States; the builder reads only the
book itself, between the lines that mark its start and end.

### Words

Only words that the spelling dictionary has are kept (see
`common/proof/spell/data/README.md` for its sources), so a prediction
never offers a misspelling or a name the dictionary lacks.

## Not used

Two collections that looked suitable were left out after reading their
terms. The Open American National Corpus is described on its site as
unrestricted, but the licence it ships with has indemnity and termination
clauses. The OpenStax textbooks are widely described as CC BY, but the
repositories of most of them carry a non-commercial, share-alike licence.

## Measuring

One text in twenty is kept out of the model. `go run ./cmd/proofdata
-ngram -heldout FILE` writes those texts to a file, and `go run
./cmd/proofeval -predict -clean FILE` types them with prediction on and
reports the keys saved and how many predictions were right.
`Documentation/PROOFING.md` has the figures.
