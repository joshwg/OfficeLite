// Package lmpredict predicts text with a language model run as a plain
// next-word model (engine.Stream): the rest of the word being typed, and
// the words after it, each with the model's confidence. OfficeLite runs
// the grammar model (Qwen3.5-0.8B) this way for text prediction when it
// is installed (common/proof/predictlm.go); proofeval -predict-lm
// measures it (spike results 2026-12-27: about 18% of keys saved at a
// gate of 0.8, against 5.5% for the n-gram, package ngram).
//
// How a guess is made, for the text before the caret:
//
//   - The text is cut where the word being typed starts. What is before
//     it, without the spaces at its end, is fed to the model (only what
//     was added since the last call is decoded). The cut-off spaces and
//     the letters typed are what the guess must start with: the model's
//     tokens carry their leading space (" relies"), so feeding "It" and
//     requiring " rel" keeps the tokens as the model knows them.
//   - The first tokens are the likeliest of those whose text agrees with
//     what must come (it starts with it, or is the start of it); their
//     probability is taken among those tokens only, which makes it the
//     probability of the word given the letters typed.
//   - Then it goes on greedily, word by word, multiplying the tokens'
//     probabilities; it stops when the confidence falls below Floor, at
//     MaxWords words, or at a word the spelling dictionary does not have.
//     A guess that would end in a mark ("Tuesday,") is not offered.
package lmpredict

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Model is what a Predictor runs: engine.Stream, or a stand-in in tests.
// Feed makes toks the text and returns the logits after it; Try decodes
// tokens after the fed text (each Try goes on from the last) without
// keeping them; Done throws away what Try decoded.
type Model interface {
	Tokenize(text string) []int32
	Feed(toks []int32) ([]float32, error)
	Try(toks []int32) ([]float32, error)
	Done()
	Pieces() []string // each token's text by id, "" for one never offered
	MaxTokens() int
}

// Guess is one length of guess: Text is what would be shown after the
// caret (the rest of the word, and then words after it), Conf the model's
// probability for it given the text and the letters typed.
type Guess struct {
	Text string  `json:"t"`
	Conf float64 `json:"c"`
}

// Predictor makes guesses with one model. Not safe for concurrent use.
type Predictor struct {
	S        Model
	MaxWords int                    // words in the longest guess (default 1)
	MaxTok   int                    // tokens decoded for one guess (default 8)
	Floor    float64                // stop below this confidence (default 0.8)
	Correct  func(word string) bool // the spelling dictionary, nil for any word

	index *pieceIndex
}

// Predict returns guesses for the text before the caret, the shortest
// (the rest of the current word) first; nil if there is none.
func (p *Predictor) Predict(before string) ([]Guess, error) {
	maxWords, maxTok, floor := p.MaxWords, p.MaxTok, p.Floor
	if maxWords == 0 {
		maxWords = 1
	}
	if maxTok == 0 {
		maxTok = 8
	}
	if floor == 0 {
		floor = 0.8
	}
	if p.index == nil {
		p.index = newPieceIndex(p.S.Pieces())
	}
	// Where the word being typed starts.
	i := len(before)
	for i > 0 {
		r, size := utf8.DecodeLastRuneInString(before[:i])
		if !wordRune(r) {
			break
		}
		i -= size
	}
	feed := strings.TrimRight(before[:i], " ")
	if strings.TrimSpace(feed) == "" {
		return nil, nil // nothing to go on
	}
	must := before[len(feed):] // " rel", " ", "rel" (after a bracket) or ""
	typedWord := before[i:]
	if must == "" {
		// The caret is right after a word or a mark with no space: a
		// guess would have to start with one; leave it to the next key.
		return nil, nil
	}
	toks := p.S.Tokenize(feed)
	if n := p.S.MaxTokens(); len(toks) > n {
		toks = toks[len(toks)-n:]
	}
	logits, err := p.S.Feed(toks)
	if err != nil {
		return nil, err
	}
	defer p.S.Done()
	pieces := p.S.Pieces()

	var text strings.Builder // what follows the fed text: must, then more
	conf := 1.0
	rest := must
	var out []Guess
	for n := 0; n < maxTok; n++ {
		var best int
		var bestP float64
		if rest != "" {
			best, bestP = p.index.bestAgreeing(rest, logits)
		} else {
			best, bestP = bestFree(logits, pieces)
		}
		if best < 0 {
			break
		}
		pc := pieces[best]
		sofar := text.String()
		// The words finished by this token are the guesses: a word ends
		// where a token begins with something that is not a word's.
		if rest == "" && sofar != must {
			if r, _ := utf8.DecodeRuneInString(pc); !wordRune(r) {
				g, ok := p.guess(sofar, must, typedWord)
				if !ok {
					break
				}
				if r, _ := utf8.DecodeLastRuneInString(g); wordRune(r) {
					out = append(out, Guess{g, conf})
					if len(out) == maxWords {
						break
					}
				}
			}
		}
		conf *= bestP
		if conf < floor {
			break
		}
		text.WriteString(pc)
		if rest != "" {
			if strings.HasPrefix(rest, pc) {
				rest = rest[len(pc):]
			} else {
				rest = ""
			}
		}
		if logits, err = p.S.Try([]int32{int32(best)}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// guess turns what was generated (must and more) into the text shown
// after the caret, checking each word against the dictionary.
func (p *Predictor) guess(gen, must, typedWord string) (string, bool) {
	shown := gen[len(must):]
	if strings.TrimSpace(shown) == "" || strings.ContainsAny(shown, "\n\t") {
		return "", false
	}
	if p.Correct != nil {
		for _, w := range strings.FieldsFunc(typedWord+shown, func(r rune) bool { return !wordRune(r) }) {
			if !p.Correct(w) {
				return "", false
			}
		}
	}
	return strings.TrimRight(shown, " "), true
}

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' || r == '’'
}

// negligible is how far below the largest a logit may be and still count
// in a sum of probabilities: e^-20 is 2e-9, and even the whole vocabulary
// (248k tokens) that far down adds less than 0.001 to the sum.
const negligible = 20

// bestFree returns the likeliest token that may be offered and its
// probability among all tokens.
func bestFree(logits []float32, pieces []string) (int, float64) {
	mx := logits[0]
	best := -1
	for t, v := range logits {
		if v > mx {
			mx = v
		}
		if pieces[t] != "" && (best < 0 || v > logits[best]) {
			best = t
		}
	}
	if best < 0 {
		return -1, 0
	}
	cut := mx - negligible
	var z float64
	for _, v := range logits {
		if v > cut {
			z += math.Exp(float64(v - mx))
		}
	}
	return best, math.Exp(float64(logits[best]-mx)) / z
}

// pieceIndex finds the tokens whose text agrees with what must come
// next: those that are its start ("re" for "rel") and those that start
// with it ("relies" for "rel").
type pieceIndex struct {
	byText map[string][]int32
	sorted []indexed // every token offered, by text
}

type indexed struct {
	text string
	id   int32
}

func newPieceIndex(pieces []string) *pieceIndex {
	x := &pieceIndex{byText: map[string][]int32{}}
	for id, pc := range pieces {
		if pc == "" {
			continue
		}
		x.byText[pc] = append(x.byText[pc], int32(id))
		x.sorted = append(x.sorted, indexed{pc, int32(id)})
	}
	sort.Slice(x.sorted, func(i, j int) bool { return x.sorted[i].text < x.sorted[j].text })
	return x
}

// bestAgreeing returns the likeliest token agreeing with rest and its
// probability among those tokens (-1 if none).
func (x *pieceIndex) bestAgreeing(rest string, logits []float32) (int, float64) {
	var ids []int32
	for k := 1; k <= len(rest); k++ { // tokens that are rest's start (or all of it)
		ids = append(ids, x.byText[rest[:k]]...)
	}
	i := sort.Search(len(x.sorted), func(i int) bool { return x.sorted[i].text >= rest })
	for ; i < len(x.sorted) && strings.HasPrefix(x.sorted[i].text, rest); i++ {
		if x.sorted[i].text != rest { // counted above
			ids = append(ids, x.sorted[i].id)
		}
	}
	if len(ids) == 0 {
		return -1, 0
	}
	best := ids[0]
	for _, t := range ids {
		if logits[t] > logits[best] {
			best = t
		}
	}
	mx := logits[best]
	var z float64
	for _, t := range ids {
		if v := logits[t]; v > mx-negligible {
			z += math.Exp(float64(v - mx))
		}
	}
	return int(best), 1 / z
}
