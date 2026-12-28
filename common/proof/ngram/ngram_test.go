package ngram

import (
	"bytes"
	"math/rand/v2"
	"reflect"
	"sort"
	"strings"
	"testing"

	"officelite/common/proof/spell"
)

// toy builds a model from a small text, keeping every run: what
// cmd/proofdata does for the real one, without the pruning.
func toy(t testing.TB, text string) *Model {
	t.Helper()
	var data bytes.Buffer
	if err := Write(&data, toyWords(text), toyGrams(text)); err != nil {
		t.Fatal(err)
	}
	m, err := Read(&data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// toyStream returns the text's words, most frequent first, and its
// tokens as ids.
func toyStream(text string) (words []string, stream []uint16) {
	count := map[string]int{}
	var all [][]Token
	for _, para := range strings.Split(text, "\n") {
		toks, _ := Tokens(para)
		all = append(all, toks)
		for i, tok := range toks {
			if tok.Kind == Word {
				w := tok.Text
				if l, changed := Lower(w); changed && (i == 0 || toks[i-1].Kind == Stop) {
					w = l
					toks[i].Text = l
				}
				count[w]++
			}
		}
	}
	for w := range count {
		words = append(words, w)
	}
	sort.Slice(words, func(i, j int) bool {
		if count[words[i]] != count[words[j]] {
			return count[words[i]] > count[words[j]]
		}
		return words[i] < words[j]
	})
	id := map[string]uint16{}
	for i, w := range words {
		id[w] = uint16(firstWord + i)
	}
	for _, toks := range all {
		stream = append(stream, Start)
		for _, tok := range toks {
			switch tok.Kind {
			case Word:
				stream = append(stream, id[tok.Text])
			case Num:
				stream = append(stream, Number)
			case Break:
				stream = append(stream, Comma)
			case Stop:
				if stream[len(stream)-1] != Start {
					stream = append(stream, Start)
				}
			default:
				stream = append(stream, Unknown)
			}
		}
	}
	return words, stream
}

func toyWords(text string) []string {
	words, _ := toyStream(text)
	return words
}

func toyGrams(text string) (grams [MaxOrder][]Gram) {
	words, stream := toyStream(text)
	for order := 1; order <= MaxOrder; order++ {
		count := map[[MaxOrder]uint16]uint32{}
		if order == 1 {
			for i := range firstWord + len(words) {
				count[[MaxOrder]uint16{uint16(i)}] = 0
			}
		}
	window:
		for i := 0; i+order <= len(stream); i++ {
			var ids [MaxOrder]uint16
			for k := range order {
				if stream[i+k] == Unknown || stream[i+k] == Start && k > 0 {
					continue window
				}
				ids[k] = stream[i+k]
			}
			count[ids]++
		}
		for ids, n := range count {
			grams[order-1] = append(grams[order-1], Gram{IDs: ids, Count: n})
		}
		list := grams[order-1]
		sort.Slice(list, func(a, b int) bool {
			for k := range order {
				if list[a].IDs[k] != list[b].IDs[k] {
					return list[a].IDs[k] < list[b].IDs[k]
				}
			}
			return false
		})
	}
	return grams
}

const toyText = `Thank you for your letter. Thank you for your time. Thank you for the report.
Please let me know if you have any questions. Please let me know what you think.
The meeting is on Monday. The meeting was long, and the report is late.
I look forward to hearing from you. I look forward to the meeting.
We went to London in 1999. We went to London again in 2004.
The report is on the table. The reporter is here. The reports are late.`

func TestTokens(t *testing.T) {
	show := func(s string) string {
		toks, open := Tokens(s)
		var out []string
		for _, tok := range toks {
			switch tok.Kind {
			case Word:
				out = append(out, tok.Text)
			case Num:
				out = append(out, "<num>")
			case Break:
				out = append(out, ",")
			case Stop:
				out = append(out, "<s>")
			default:
				out = append(out, "<other>")
			}
		}
		if open {
			out = append(out, "+")
		}
		return strings.Join(out, " ")
	}
	for in, want := range map[string]string{
		"":                               "",
		"   ":                            "",
		"Hello, world. It is 3.5 metres": "Hello , world <s> It is <num> metres +",
		"It’s a well-known fact!":        "It's a well-known fact <s>",
		"Mr. Smith met Dr. J. Jones in the U.S. yesterday.": "Mr Smith met Dr J Jones in the U S yesterday <s>",
		"Wait... what? (Yes; no) \u2013 ok -- so":           "Wait , what <s> , Yes , no , ok , so +",
		"B2B and x_y cost $5 at 10:30, or 1,000.":           "<other> and x y cost <other> <num> at <num> , or <num> <s>",
		"the end ":            "the end",
		"don'":                "don +",
		"well-":               "well +",
		"a \"quoted\" word":   "a quoted word +",
		"line one\nline two":  "line one <s> line two +",
		"naïve café Ωmega 你好": "naïve café Ωmega 你好 +",
		"\x00\xff":            "<other> <other>",
	} {
		if got := show(in); got != want {
			t.Errorf("Tokens(%q)\n got %s\nwant %s", in, got, want)
		}
	}
	for in, want := range map[string]string{"The": "the", "I": "I", "NASA": "NASA", "McCoy": "McCoy", "the": "the", "Élan": "élan", "": ""} {
		if got, _ := Lower(in); got != want {
			t.Errorf("Lower(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReadWrite(t *testing.T) {
	m := toy(t, toyText)
	if m.Words() < 40 || m.Runs()[3] < 40 {
		t.Fatalf("words %d, runs %v", m.Words(), m.Runs())
	}
	id := func(w string) uint16 {
		t.Helper()
		i := m.ID(w)
		if i == Unknown || m.Word(i) != w {
			t.Fatalf("ID(%q) = %d, Word back %q", w, i, m.Word(i))
		}
		return i
	}
	for _, tc := range []struct {
		words string
		want  uint32
	}{
		{"you", 6}, {"thank you", 3}, {"thank you for", 3}, {"thank you for your", 2}, {"you for the", 1},
		{"report is", 2}, {"is report", 0}, {"<s> thank", 3}, {"<s> the meeting", 2}, {", and the", 1}, {"in <num>", 2},
	} {
		var ids []uint16
		for _, w := range strings.Fields(tc.words) {
			switch w {
			case "<s>":
				ids = append(ids, Start)
			case "<num>":
				ids = append(ids, Number)
			case ",":
				ids = append(ids, Comma)
			default:
				ids = append(ids, id(w))
			}
		}
		if got := m.Count(ids...); got != tc.want {
			t.Errorf("Count(%s) = %d, want %d", tc.words, got, tc.want)
		}
	}
	if m.ID("zebra") != Unknown || m.Word(Start) != "" || m.Word(60000) != "" || m.Count() != 0 || m.Count(1, 2, 3, 4, 5) != 0 {
		t.Error("something for an unknown word, id or run")
	}

	// The same model gives the same bytes, and they read back the same.
	var a, b bytes.Buffer
	Write(&a, toyWords(toyText), toyGrams(toyText))
	Write(&b, toyWords(toyText), toyGrams(toyText))
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("two writes differ")
	}
	again, err := Read(bytes.NewReader(a.Bytes()))
	if err != nil || !reflect.DeepEqual(again.levels, m.levels) || !reflect.DeepEqual(again.words, m.words) {
		t.Errorf("read back differs: %v", err)
	}

	// Count codes: exact when small, never above the count, within 7%.
	for _, n := range []uint32{0, 1, 2, 16, 17, 100, 999, 123456, 1 << 22} {
		c := Counts[Code(n)]
		if c > max(n, 1) || n <= 16 && n > 0 && c != n || float64(c) < 0.93*float64(n) && n < 1<<21 {
			t.Errorf("Code(%d) stands for %d", n, c)
		}
	}

	// Write refuses what Read could not make sense of.
	words, grams := toyWords(toyText), toyGrams(toyText)
	swapped := grams
	swapped[1] = append([]Gram(nil), grams[1]...)
	swapped[1][0], swapped[1][1] = swapped[1][1], swapped[1][0]
	orphan := grams
	orphan[2] = append([]Gram{{IDs: [MaxOrder]uint16{Start, Start, firstWord}, Count: 1}}, grams[2]...)
	for name, g := range map[string][MaxOrder][]Gram{"unsorted": swapped, "orphan": orphan} {
		if err := Write(&bytes.Buffer{}, words, g); err == nil {
			t.Errorf("Write took %s runs", name)
		}
	}
	if err := Write(&bytes.Buffer{}, append([]string{"a\nb"}, words[1:]...), grams); err == nil {
		t.Error("Write took a word with a line feed")
	}
}

// TestReadBad feeds Read every truncation of a model file and the file
// with each byte changed: it must return a model or an error, never
// panic or read past its limits.
func TestReadBad(t *testing.T) {
	var buf bytes.Buffer
	Write(&buf, toyWords(toyText), toyGrams(toyText))
	data := buf.Bytes()
	for n := 0; n < len(data); n += 7 {
		if _, err := Read(bytes.NewReader(data[:n])); err == nil {
			t.Fatalf("a file cut to %d of %d bytes was read", n, len(data))
		}
	}
	for i := 0; i < len(data); i += 3 {
		for _, v := range []byte{0, 1, 0x7f, 0xff} {
			bad := append([]byte(nil), data...)
			bad[i] ^= v + 1
			if m, err := Read(bytes.NewReader(bad)); err == nil {
				// Still well formed: it must be safe to use.
				m.Predict("Thank you for your ", Options{Gate: 0.3})
				m.Predict("The rep", Options{Gate: 0.01})
			}
		}
	}
	if _, err := Read(strings.NewReader("")); err == nil {
		t.Error("an empty file was read")
	}
}

func TestPredict(t *testing.T) {
	m := toy(t, toyText)
	for _, tc := range []struct {
		before, want string
		opt          Options
	}{
		// The next words, while they are likely enough.
		{"Thank you ", "for your", Options{Gate: 0.4, MaxWords: 2}},
		{"Thank you", " for your", Options{Gate: 0.4, MaxWords: 2}},
		{"I look ", "forward to", Options{Gate: 0.4, MaxWords: 2}},
		{"Please let me ", "know", Options{Gate: 0.4, MaxWords: 1}},
		// The rest of a word, and on from it.
		{"I look for", "ward to", Options{Gate: 0.4, MaxWords: 2}},
		{"Please l", "et me know", Options{Gate: 0.4}},
		{"We went to Lon", "don", Options{Gate: 0.4, MaxWords: 1}},
		// A sentence's first word: looked up small, offered as typed.
		{"It is late. Th", "e meeting", Options{Gate: 0.2}},
		{"It is late. ", "The", Options{Gate: 0.2, MaxWords: 1}},
		{"", "The", Options{Gate: 0.2, MaxWords: 1}},
		// Nothing likely enough: three words follow "the report".
		{"The report ", "", Options{Gate: 0.9}},
		{"The rep", "ort", Options{Gate: 0.3, MaxWords: 1}},
		{"The rep", "", Options{Gate: 0.95}},
		// Not inside capitals, numbers or mixed tokens, nor for one letter more.
		{"NAS", "", Options{Gate: 0.01}},
		{"We went to London in 19", "", Options{Gate: 0.01}},
		{"B2", "", Options{Gate: 0.01}},
		{"Thank yo", "", Options{Gate: 0.4, MaxWords: 1}},
		// Unknown words cut the context; what is after them still counts.
		{"Zebras xylophone thank you ", "for your", Options{Gate: 0.4, MaxWords: 2}},
		// A typographic apostrophe and odd input do no harm.
		{"It’s late. Thank you ", "for", Options{Gate: 0.4, MaxWords: 1}},
		{"\xff\x00 ", "", Options{Gate: 0.4}},
	} {
		if got := m.Predict(tc.before, tc.opt); got != tc.want {
			t.Errorf("Predict(%q, %+v) = %q, want %q", tc.before, tc.opt, got, tc.want)
		}
	}
	// A long paragraph: only its end is read, and the cut may fall inside
	// a word or a character.
	long := strings.Repeat("é zebra ", 200) + "It is late. Thank you "
	if got := m.Predict(long, Options{Gate: 0.4, MaxWords: 1}); got != "for" {
		t.Errorf("after a long paragraph: %q", got)
	}
	// A capital whose small letter is shorter in bytes (İ, i): the rest
	// of the word is cut by what matched.
	if got := m.Predict("It is late. İ", Options{Gate: 0.01, MinChars: 1}); got != "" && !strings.HasPrefix("is", "i") {
		t.Errorf("after İ: %q", got)
	}
	for _, s := range []string{"İs", "İ", "It was. İs", "İt", "ǅe"} {
		m.Predict(s, Options{Gate: 0.01, MinChars: 1}) // must not panic
	}
	// The other words that start so, which the model lacks, count
	// against the one it has.
	// (Where nothing before it says more: after an unknown word.)
	crowded := Options{Gate: 0.3, MaxWords: 1, Others: func(string) int { return 1000 }}
	if got, alone := m.Predict("zebra rep", crowded), m.Predict("zebra rep", Options{Gate: 0.3, MaxWords: 1}); got != "" || alone != "ort" {
		t.Errorf("\"rep\" among a thousand other words: %q, alone: %q", got, alone)
	}
	// A space goes before a next word, but not after an opening bracket
	// or quotation mark.
	for before, want := range map[string]bool{
		"": false, "you ": false, "you": true, "you,": true, "you.": true, "(": false, "you (": false, "said, \"": false,
		"said, “": false, "\"": false, "said \"no\"": true, "the '": false, "dogs'": true, "you)": true, "[": false,
	} {
		if got := needsSpace(before); got != want {
			t.Errorf("needsSpace(%q) = %v", before, got)
		}
	}
	// The word just written is not offered again.
	twice := toy(t, "It was very, very good. It was very, very late. It was very, very long.")
	if got := twice.Predict("It was very, ", Options{Gate: 0.3, MinChars: 1}); strings.HasPrefix(got, "very") {
		t.Errorf("after \"very, \": %q", got)
	}
	// A "word" longer than what is read of the paragraph.
	if got := m.Predict(strings.Repeat("hyphenated-", 60)+"word", Options{Gate: 0.01}); got != "" {
		t.Errorf("after one very long word: %q", got)
	}
	// A word that is not allowed is not offered, and does not stand in
	// the way of one that is: with "report" out, "The rep" is no longer
	// "report".
	no := Options{Gate: 0.4, MaxWords: 1, Allowed: m.Allowed(func(w string) bool { return w != "for" && w != "report" })}
	if got := m.Predict("Thank you ", no); got != "" {
		t.Errorf("with \"for\" not allowed: %q", got)
	}
	if got, with := m.Predict("It is late. The rep", no), m.Predict("It is late. The rep", Options{Gate: 0.3, MaxWords: 1}); got == "ort" || with != "ort" {
		t.Errorf("\"The rep\" with report not allowed: %q, allowed: %q", got, with)
	}
	// Every place in a text is safe to ask at, and what comes back is
	// either nothing or text without a line feed that does not end in a
	// space.
	for i := 0; i <= len(toyText); i++ {
		got := m.Predict(toyText[:i], Options{Gate: 0.05})
		if strings.ContainsAny(got, "\n<>") || strings.HasSuffix(got, " ") || strings.HasPrefix(got, "  ") {
			t.Fatalf("Predict(%q) = %q", toyText[:i], got)
		}
	}
}

func BenchmarkPredict(b *testing.B) {
	m, err := English()
	if err != nil {
		b.Skip(err)
	}
	const text = "Thank you for your letter of last week. I look forward to hearing from you about the meeting on Monday"
	for i := 0; b.Loop(); i++ {
		m.Predict(text[:1+i%len(text)], Options{})
	}
}

// TestEnglish checks the embedded model: that it reads, that its words
// are the dictionary's, and a few predictions that any model built from
// ordinary prose should make.
func TestEnglish(t *testing.T) {
	m, err := English()
	if err != nil {
		t.Fatal(err)
	}
	if m.Words() < 20000 || m.Runs()[1] < 100000 {
		t.Fatalf("%d words, runs %v", m.Words(), m.Runs())
	}
	dict, err := spell.English()
	if err != nil {
		t.Fatal(err)
	}
	for i := firstWord; i < len(m.words); i++ {
		w := m.words[i]
		l, _ := Lower(w)
		if !dict.Has(w) && !dict.Has(l) {
			t.Errorf("%q is not in the spelling dictionary", w)
		}
	}
	for before, want := range map[string]string{
		"We will reply as soon as pos": "sible",
		"He lives in the United St":    "ates",
		"On the other h":               "and",
		"He saw it for the first t":    "ime",
		"The meeting is on Wed":        "nesday",
		"This is done in accor":        "ding to",
		// Nothing for a word that could go several ways, or for no word.
		"We would like to ": "",
		"The c":             "",
		"":                  "",
	} {
		if got := m.Predict(before, Options{}); got != want {
			t.Errorf("Predict(%q) = %q, want %q", before, got, want)
		}
	}
}

// TestPredictAnything asks for predictions after text of every kind:
// long words, no spaces, odd characters, broken encoding. Whatever comes
// back, nothing may panic.
func TestPredictAnything(t *testing.T) {
	models := []*Model{toy(t, toyText)}
	if m, err := English(); err == nil {
		models = append(models, m)
	}
	pieces := []string{"the", "The", "Thank you", "a", "I", "İ", "İs", "K", "é", "你", "\xff", "\x00", " ", "  ", "\n", ".", ". ", ",", "'", "’", "-", "--", "(", "$", "9", "3.5",
		"B2B", "NASA", "x", "well-", "don'", "report", "U.S.", "!", "?", "\t", " ", "￼", "Mr. ", "e.g. "}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 30000 {
		var b strings.Builder
		for n := rng.IntN(120); n > 0; n-- {
			b.WriteString(pieces[rng.IntN(len(pieces))])
			if rng.IntN(3) == 0 {
				b.WriteByte(' ')
			}
		}
		s := b.String()
		for _, m := range models {
			if got := m.Predict(s, Options{Gate: 0.05, MinChars: 1}); strings.ContainsAny(got, "\n<>") {
				t.Fatalf("Predict(%q) = %q", s, got)
			}
		}
	}
}
