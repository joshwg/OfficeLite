package llm

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// edit is an edit with the words it changes.
type edit struct {
	Edit
	src, dst []string // the words taken out and put in
}

// align returns the edits that turn src into dst: the stretches where
// their words (Words, straight quotes) differ, by a longest common
// subsequence of the words. Positions are characters of src; the text
// put in is dst's own.
func align(src, dst string) []edit {
	sw, dw := Words(src), Words(dst)
	srcR, dstR := []rune(src), []rune(dst)
	n, m := len(sw), len(dw)
	// lcs[i][j]: the longest common subsequence of sw[i:] and dw[j:].
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if sw[i].Text == dw[j].Text {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []edit
	i, j := 0, 0
	for i < n || j < m {
		if i < n && j < m && sw[i].Text == dw[j].Text {
			i++
			j++
			continue
		}
		i1, j1 := i, j
		for i < n || j < m {
			if i < n && j < m && sw[i].Text == dw[j].Text {
				break
			}
			if j < m && (i == n || lcs[i][j+1] >= lcs[i+1][j]) {
				j++
			} else {
				i++
			}
		}
		out = append(out, makeEdit(srcR, dstR, sw, dw, i1, i, j1, j))
	}
	return out
}

// makeEdit is the edit for words sw[i1:i2] becoming dw[j1:j2].
func makeEdit(src, dst []rune, sw, dw []Word, i1, i2, j1, j2 int) edit {
	e := edit{}
	for _, w := range sw[i1:i2] {
		e.src = append(e.src, w.Text)
	}
	for _, w := range dw[j1:j2] {
		e.dst = append(e.dst, w.Text)
	}
	put := ""
	if j1 < j2 {
		put = string(dst[dw[j1].Start:dw[j2-1].End])
	}
	switch {
	case i1 < i2:
		s, t := sw[i1].Start, sw[i2-1].End
		if put == "" { // a deletion takes a space with it
			if s > 0 && src[s-1] == ' ' {
				s--
			} else if t < len(src) && src[t] == ' ' {
				t++
			}
		}
		e.Start, e.End, e.Suggestion = s, t, put
	case i1 > 0: // put in after a word
		e.Start, e.End = sw[i1-1].End, sw[i1-1].End
		if r, _ := utf8.DecodeRuneInString(put); unicode.IsLetter(r) || unicode.IsNumber(r) {
			put = " " + put
		}
		e.Suggestion = put
	case len(sw) > 0: // put in at the start
		e.Start, e.End, e.Suggestion = sw[0].Start, sw[0].Start, put+" "
	}
	return e
}

// similarity is difflib's ratio in spirit: twice the characters in common
// (a longest common subsequence) over the two lengths.
func similarity(a, b string) float64 {
	ar, br := []rune(a), []rune(b)
	if len(ar)+len(br) == 0 {
		return 1
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for i := 1; i <= len(ar); i++ {
		for j := 1; j <= len(br); j++ {
			if ar[i-1] == br[j-1] {
				cur[j] = prev[j-1] + 1
			} else {
				cur[j] = max(prev[j], cur[j-1])
			}
		}
		prev, cur = cur, prev
	}
	return 2 * float64(prev[len(br)]) / float64(len(ar)+len(br))
}

// functionWords are the small closed-class words a grammar correction may
// put in or take out: articles, prepositions, pronouns, auxiliaries and
// modals, conjunctions, determiners and a few particles.
var functionWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the this that these those some any each every no all both either neither
		of in on at to for with by from about into onto upon over under between among through during before after
		above below against without within along across around behind beyond toward towards than as like per via
		and or but nor so yet if because although though while whereas whether since unless until when where why how
		i me my mine we us our ours you your yours he him his she her hers it its they them their theirs
		who whom whose which what one ones there here
		be is am are was were been being have has had having do does did done doing
		will would shall should can could may might must ought
		not also too very only just even still then already
		's 're 've 'd 'll n't`) {
		m[w] = true
	}
	return m
}()

func isFunction(w string) bool { return functionWords[strings.ToLower(w)] || !isWord(w) }

// related reports whether b is a near spelling of a: the same word
// typed or inflected differently (thus this, relieve relief, positive
// positively, boarder border).
func related(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	ar, br := []rune(a), []rune(b)
	p := 0
	for p < len(ar) && p < len(br) && ar[p] == br[p] {
		p++
	}
	short := min(len(ar), len(br))
	if p >= 3 && 2*p >= short {
		return true
	}
	return editDistance(ar, br) <= 2 && short >= 2
}

func editDistance(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := prev[j-1]
			if a[i-1] != b[j-1] {
				c++
			}
			cur[j] = min(c, prev[j]+1, cur[j-1]+1)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// guard reports whether a grammar edit (words src become dst) is one a
// grammar checker may offer: small, and changing no content.
func guard(src, dst []string) bool {
	if len(src)+len(dst) > 6 {
		return false
	}
	if len(dst) == 0 { // take out: at most two words, small ones or a repeat
		if len(src) > 2 {
			return false
		}
		for _, w := range src {
			if !isFunction(w) {
				return false
			}
		}
		return true
	}
	if len(src) == 0 { // put in: at most two small words
		if len(dst) > 2 {
			return false
		}
		for _, w := range dst {
			if !isFunction(w) {
				return false
			}
		}
		return true
	}
	// replace: every content word put in must be a near spelling of one
	// taken out
	for _, d := range dst {
		if isFunction(d) {
			continue
		}
		ok := false
		for _, s := range src {
			if isWord(s) && related(s, d) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
