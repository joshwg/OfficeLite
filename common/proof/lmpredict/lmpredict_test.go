package lmpredict

import (
	"math"
	"strings"
	"testing"
)

// fakeModel is a tiny language model: its vocabulary is pieces, and what
// follows a text is given by next, keyed by the text's end (the longest
// key that the text ends with wins), as log-odds per piece. Tokenize
// returns one token (0) standing for the text, which Feed then takes.
type fakeModel struct {
	pieces []string
	next   map[string]map[string]float32
	text   string // as tokenized last
	cur    string // fed, plus what Try added
	fed    string
	feeds  int
}

func (m *fakeModel) Tokenize(text string) []int32 { m.text = text; return []int32{0} }
func (m *fakeModel) MaxTokens() int               { return 1024 }
func (m *fakeModel) Pieces() []string             { return m.pieces }
func (m *fakeModel) Done()                        { m.cur = m.fed }

func (m *fakeModel) Feed([]int32) ([]float32, error) {
	m.feeds++
	m.fed, m.cur = m.text, m.text
	return m.logits(), nil
}

func (m *fakeModel) Try(toks []int32) ([]float32, error) {
	for _, t := range toks {
		m.cur += m.pieces[t]
	}
	return m.logits(), nil
}

func (m *fakeModel) logits() []float32 {
	l := make([]float32, len(m.pieces))
	for i := range l {
		l[i] = -30
	}
	key := ""
	for k := range m.next {
		if strings.HasSuffix(m.cur, k) && len(k) > len(key) {
			key = k
		}
	}
	for pc, v := range m.next[key] {
		for i, p := range m.pieces {
			if p == pc {
				l[i] = v
			}
		}
	}
	return l
}

func newFake() *fakeModel {
	return &fakeModel{
		pieces: []string{"", " rel", " relies", " reliant", "ies", " on", ",", " a", " the", " tool", " transformer", "ies,"},
		next: map[string]map[string]float32{
			"It":             {" relies": 5, " reliant": 2, " rel": 0, " the": 0},
			"It relies":      {" on": 6, ",": 0},
			"It relies on":   {" a": 4, " the": 3},
			"It relies on a": {" transformer": 6, " tool": 1},
			"Our":            {" tool": 6, " the": 0},
			"Our tool":       {",": 6},
		},
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// TestPredictWord: the letters typed limit the first token to those
// agreeing with them, its probability is taken among those, and the
// guess ends where the next word starts.
func TestPredictWord(t *testing.T) {
	m := newFake()
	p := &Predictor{S: m, Floor: 0.5}
	gs, err := p.Predict("It rel")
	if err != nil {
		t.Fatal(err)
	}
	// Among " relies" (5), " reliant" (2) and " rel" (0).
	want := math.Exp(5) / (math.Exp(5) + math.Exp(2) + math.Exp(0))
	if len(gs) != 1 || gs[0].Text != "ies" {
		t.Fatalf("got %+v, want ies at %.4f", gs, want)
	}
	if !near(gs[0].Conf, want) {
		t.Errorf("confidence %.6f, want %.6f (the word's, not the next token's)", gs[0].Conf, want)
	}
}

// TestPredictNextWords: after a space the next words, one at a time and
// up to MaxWords, each with the running confidence.
func TestPredictNextWords(t *testing.T) {
	m := newFake()
	p := &Predictor{S: m, MaxWords: 3, Floor: 0.01}
	gs, err := p.Predict("It relies ")
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 3 || gs[0].Text != "on" || gs[1].Text != "on a" || gs[2].Text != "on a transformer" {
		t.Fatalf("got %+v", gs)
	}
	if !(gs[0].Conf > gs[1].Conf && gs[1].Conf > gs[2].Conf) {
		t.Errorf("confidence does not fall: %+v", gs)
	}
	// One word by default.
	p = &Predictor{S: m, Floor: 0.01}
	if gs, _ := p.Predict("It relies "); len(gs) != 1 || gs[0].Text != "on" {
		t.Errorf("default: %+v", gs)
	}
}

// TestPredictFloor: a guess below the floor is not made.
func TestPredictFloor(t *testing.T) {
	m := newFake()
	p := &Predictor{S: m, Floor: 0.99}
	if gs, _ := p.Predict("It rel"); len(gs) != 0 {
		t.Errorf("got %+v under a floor of 0.99", gs)
	}
}

// TestPredictDictionary: a word the dictionary does not have is not
// offered, nor anything after it.
func TestPredictDictionary(t *testing.T) {
	m := newFake()
	p := &Predictor{S: m, MaxWords: 3, Floor: 0.01, Correct: func(w string) bool { return w != "transformer" }}
	gs, _ := p.Predict("It relies ")
	if len(gs) != 2 || gs[1].Text != "on a" {
		t.Errorf("got %+v", gs)
	}
	p.Correct = func(w string) bool { return w != "relies" } // the word typed into counts too
	if gs, _ := p.Predict("It rel"); len(gs) != 0 {
		t.Errorf("got %+v for a word not in the dictionary", gs)
	}
}

// TestPredictNoMark: a guess that would end in a mark is not offered.
func TestPredictNoMark(t *testing.T) {
	m := newFake()
	p := &Predictor{S: m, MaxWords: 2, Floor: 0.01}
	gs, _ := p.Predict("Our to")
	for _, g := range gs {
		if strings.HasSuffix(g.Text, ",") {
			t.Errorf("offered %q", g.Text)
		}
	}
	if len(gs) == 0 || gs[0].Text != "ol" {
		t.Errorf("got %+v, want ol first", gs)
	}
}

// TestPredictNothing: no guess with nothing to go on, or with the caret
// right after a mark (a guess would have to start with a space). Right
// after a word the next word may come, with its space (TestPredictAfterWord).
func TestPredictNothing(t *testing.T) {
	m := newFake()
	p := &Predictor{S: m, Floor: 0.01}
	for _, before := range []string{"", "   ", "rel", "It relies,"} {
		if gs, _ := p.Predict(before); len(gs) != 0 {
			t.Errorf("%q: %+v", before, gs)
		}
	}
}

// TestPieceIndex: the tokens agreeing with what must come are those
// that are its start and those that start with it, and no others.
func TestPieceIndex(t *testing.T) {
	x := newPieceIndex([]string{"", " r", " re", " rel", " rely", " relies", " ra", "rel", " rem"})
	logits := []float32{0, 1, 1, 1, 1, 9, 9, 9, 9}
	best, p := x.bestAgreeing(" rel", logits)
	if best != 5 { // " relies"; " ra", "rel" and " rem" do not agree
		t.Fatalf("best %d", best)
	}
	want := math.Exp(9) / (math.Exp(9) + 4*math.Exp(1))
	if !near(p, want) {
		t.Errorf("p %.6f, want %.6f", p, want)
	}
	if best, _ := x.bestAgreeing(" x", logits); best != -1 {
		t.Errorf("none agree, got %d", best)
	}
}

// TestPredictAfterWord: with the caret right after a word, the guess is
// a space and the next word, as the n-gram offers " letter" after "for
// your".
func TestPredictAfterWord(t *testing.T) {
	m := newFake()
	p := &Predictor{S: m, Floor: 0.01}
	if gs, _ := p.Predict("It relies"); len(gs) != 1 || gs[0].Text != " on" {
		t.Errorf("got %+v, want \" on\"", gs)
	}
}
