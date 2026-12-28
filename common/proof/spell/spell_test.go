package spell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"officelite/common/limits"
)

func speller(t *testing.T, v Variant, user *UserDict) *Speller {
	t.Helper()
	s, err := New(v, user)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDictionary(t *testing.T) {
	d, err := English()
	if err != nil {
		t.Fatal(err)
	}
	if d.Len() < 100_000 || d.Len() > 200_000 {
		t.Errorf("dictionary has %d words", d.Len())
	}
	for i := 0; i < d.Len(); i++ {
		if d.flags[i]&byte(US|GBIse|GBIze) == 0 {
			t.Fatalf("%q is in no variant", d.word(i))
		}
		if d.rank[i] > MaxRank {
			t.Fatalf("%q has rank %d", d.word(i), d.rank[i])
		}
		if n := len(d.word(i)); n == 0 || n > limits.ProofMaxWordLen {
			t.Fatalf("word %q has length %d", d.word(i), n)
		}
	}
	// What the affix rules say of a word's forms (Forms).
	for w, want := range map[string]Forms{
		"walks": FormVerbS | FormS, "apples": FormS, "walked": FormEd, "walking": FormIng,
		"quickly": FormLy, "quicker": FormDegree, "children": 0, "went": 0,
	} {
		if got, ok := d.Forms(w); !ok || got != want {
			t.Errorf("Forms(%q) = %08b, %v; want %08b", w, got, ok, want)
		}
	}
	for w, want := range map[string]Forms{
		"walk": FormVerb, "walker": 0, "teacher": 0, "quick": FormAdj, "stop": FormVerb, "stopped": FormEd,
		"stopping": FormIng, "stops": FormS | FormVerbS, "bigger": FormDegree, "running": FormIng,
		"his": 0, "is": 0, "has": 0, "us": 0, "only": 0, "king": 0,
	} {
		if got, ok := d.Forms(w); !ok || got&^FormAdj != want&^FormAdj || want&FormAdj != 0 && got&FormAdj == 0 {
			t.Errorf("Forms(%q) = %08b, %v; want %08b", w, got, ok, want)
		}
	}
	if got, ok := d.Forms("Walks"); !ok || got&FormVerbS == 0 {
		t.Errorf("Forms(Walks) = %08b, %v", got, ok)
	}
	if _, ok := d.Forms("zorblax"); ok {
		t.Error("an unknown word has forms")
	}

	// Common words rank above rare ones.
	if the, zebra := d.rank[d.find("the")], d.rank[d.find("zebra")]; the <= zebra {
		t.Errorf("rank of the is %d, of zebra %d", the, zebra)
	}
}

func TestCorrect(t *testing.T) {
	s := speller(t, US, nil)
	for _, w := range []string{
		"the", "The", "THE", "a", "I", "x",
		"London", "LONDON", "London's", "LONDON'S",
		"don't", "don’t", "Don't", "o'clock",
		"dog's", "dogs'", "James's", "walked", "undoing", "unhappiest",
		"color", "organize", "café", "naïve", "Café", "CAFÉ", "résumé", "café's",
		"cafe\u0301", "voilà", // a combining accent; an accent the list of letters has
		"DOGS'", "iPhone", "IPHONE", "PhD", "PHD", "McDonald's", "MCDONALD'S",
	} {
		if !s.Correct(w) {
			t.Errorf("Correct(%q) = false", w)
		}
	}
	for _, w := range []string{
		"teh", "Teh", "TEH", "london", "lonDon", "tHe",
		"colour", "organise", "dont", "recieve", "teh's", "tehs'", "téh", "wörrd",
		"Iphone", "iphone", "TEHS'",
	} {
		if s.Correct(w) {
			t.Errorf("Correct(%q) = true", w)
		}
	}
}

func TestVariants(t *testing.T) {
	tests := []struct {
		word            string
		us, ise, oxford bool
	}{
		{"color", true, false, false},
		{"colour", false, true, true},
		{"organize", true, false, true},
		{"organise", false, true, false},
		{"center", true, false, false},
		{"centre", false, true, true},
		{"the", true, true, true},
	}
	us, ise, ize := speller(t, US, nil), speller(t, GBIse, nil), speller(t, GBIze, nil)
	for _, tc := range tests {
		if got := [3]bool{us.Correct(tc.word), ise.Correct(tc.word), ize.Correct(tc.word)}; got != [3]bool{tc.us, tc.ise, tc.oxford} {
			t.Errorf("%s: US, -ise, -ize = %v, want %v", tc.word, got, [3]bool{tc.us, tc.ise, tc.oxford})
		}
	}
}

func TestSuggest(t *testing.T) {
	s := speller(t, US, nil)
	// The correction must come first.
	for typed, want := range map[string]string{
		"teh":        "the",
		"Teh":        "The",
		"TEH":        "THE",
		"recieve":    "receive",
		"definately": "definitely",
		"occurence":  "occurrence",
		"seperate":   "separate",
		"accomodate": "accommodate",
		"freind":     "friend",
		"untill":     "until",
		"london":     "London",
		"colour":     "color",
		"was'nt":     "wasn't",
		"dont":       "don't",
		"freinds'":   "friends'",
		"IPHNOE":     "IPHONE",
		"teh's":      "the's",
	} {
		if got := s.Suggest(typed, 8); len(got) == 0 || got[0] != want {
			t.Errorf("Suggest(%q) = %v, want %q first", typed, got, want)
		}
	}
	// The correction must be offered.
	for typed, want := range map[string]string{
		"thankyou":    "thank you",
		"alot":        "a lot",
		"fisiks":      "physics",
		"beaurocracy": "bureaucracy",
		"jumpd":       "jumped",
	} {
		if got := s.Suggest(typed, 8); !slices.Contains(got, want) {
			t.Errorf("Suggest(%q) = %v, want %q among them", typed, got, want)
		}
	}
	// Nonsense gets nothing, not a word that happens to share its
	// consonant sounds.
	if got := s.Suggest("qqxzvkj", 8); len(got) != 0 {
		t.Errorf("Suggest(qqxzvkj) = %v", got)
	}
	if got := s.Suggest("teh", 3); len(got) != 3 {
		t.Errorf("Suggest with max 3 gave %v", got)
	}
	for _, w := range []string{"x", "", strings.Repeat("a", limits.ProofMaxWordLen+1)} {
		if got := s.Suggest(w, 8); got != nil {
			t.Errorf("Suggest(%q) = %v", w, got)
		}
	}
	// A suggestion is never the word itself, never repeated, and always
	// a correct word or words.
	for _, typed := range []string{"teh", "Recieve", "LONDN", "alot", "wierd", "colour", "IPHNOE", "MCDONLD", "dont", "émigre"} {
		seen := map[string]bool{}
		for _, sug := range s.Suggest(typed, 8) {
			if sug == typed || seen[sug] {
				t.Errorf("Suggest(%q) has %q twice or unchanged", typed, sug)
			}
			seen[sug] = true
			for _, part := range strings.Fields(sug) {
				if !s.Correct(part) {
					t.Errorf("Suggest(%q) offers %q, which is not correct", typed, sug)
				}
			}
		}
	}
}

// British spelling gets British suggestions.
func TestSuggestVariant(t *testing.T) {
	if got := speller(t, GBIse, nil).Suggest("color", 8); len(got) == 0 || got[0] != "colour" {
		t.Errorf("British Suggest(color) = %v", got)
	}
	if got := speller(t, GBIse, nil).Suggest("organizr", 8); slices.Contains(got, "organize") || !slices.Contains(got, "organise") {
		t.Errorf("British Suggest(organizr) = %v", got)
	}
}

func TestPhoneticKey(t *testing.T) {
	same := [][]string{
		{"physics", "fisiks", "fizzix"},
		{"night", "nite", "knight"},
		{"wrong", "rong"},
		{"school", "skool"},
		{"nation", "nashun"},
		{"cough", "coff"},
		{"lamb", "lam"},
		{"science", "sience"},
		{"which", "wich"},
		{"catch", "cach"},
		{"London", "LONDON", "lundun"},
	}
	for _, group := range same {
		for _, w := range group[1:] {
			if a, b := phoneticKey(group[0]), phoneticKey(w); a != b {
				t.Errorf("key(%q) = %q, key(%q) = %q", group[0], a, w, b)
			}
		}
	}
	for _, pair := range [][2]string{{"cat", "dog"}, {"night", "might"}, {"sip", "ship"}} {
		if phoneticKey(pair[0]) == phoneticKey(pair[1]) {
			t.Errorf("%q and %q have the same key %q", pair[0], pair[1], phoneticKey(pair[0]))
		}
	}
	if k := phoneticKey("123 !"); k != "" {
		t.Errorf("key of no letters = %q", k)
	}
}

func TestWithin(t *testing.T) {
	tests := []struct {
		a, b string
		max  int
		want bool
	}{
		{"the", "the", 0, true},
		{"teh", "the", 1, true}, // a swap is one edit
		{"teh", "the", 0, false},
		{"recieve", "receive", 1, true},
		{"kitten", "sitting", 2, false},
		{"kitten", "sitting", 3, true},
		{"a", "abcd", 2, false},
		{"", "ab", 2, true},
	}
	for _, tc := range tests {
		if got := within(tc.a, []byte(tc.b), tc.max); got != tc.want {
			t.Errorf("within(%q, %q, %d) = %v", tc.a, tc.b, tc.max, got)
		}
	}
}

func TestUserDict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "user.dic")
	u, err := LoadUserDict(path)
	if err != nil {
		t.Fatal(err)
	}
	s := speller(t, US, u)
	if s.Correct("frobnicate") || s.Correct("Zorblax") {
		t.Fatal("test words are in the dictionary")
	}
	for _, w := range []string{"frobnicate", "Zorblax", " frobnicate "} {
		if err := u.Add(w); err != nil {
			t.Fatal(err)
		}
	}
	// A lower-case word is correct with any capitals; a name only with its own.
	for w, want := range map[string]bool{
		"frobnicate": true, "Frobnicate": true, "FROBNICATE": true, "frobnicate's": true,
		"Zorblax": true, "ZORBLAX": true, "zorblax": false,
	} {
		if got := s.Correct(w); got != want {
			t.Errorf("Correct(%q) = %v with the user dictionary", w, got)
		}
	}
	for _, bad := range []string{"", "two words", "tab\tbed", strings.Repeat("x", limits.ProofMaxWordLen+1), "bad\xffutf8"} {
		if err := u.Add(bad); err == nil {
			t.Errorf("Add(%q) succeeded", bad)
		}
	}

	// It is saved, sorted, and read back.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Zorblax\nfrobnicate\n" {
		t.Errorf("file is %q", data)
	}
	u2, err := LoadUserDict(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := u2.Words(); !slices.Equal(got, []string{"Zorblax", "frobnicate"}) {
		t.Errorf("reloaded words = %v", got)
	}
	if err := u2.Remove("Zorblax"); err != nil {
		t.Fatal(err)
	}
	if u2.Has("Zorblax") || !u2.Has("frobnicate") {
		t.Error("Remove removed the wrong word")
	}

	// The user's words are suggested too.
	if got := s.Suggest("frobnicat", 8); len(got) == 0 || got[0] != "frobnicate" {
		t.Errorf("Suggest(frobnicat) = %v", got)
	}
	// Either apostrophe names the same word; a file may start with a BOM.
	if err := u2.Add("O’Zorb"); err != nil || !u2.Has("O'Zorb") || !u2.Has("O’Zorb") {
		t.Errorf("Add with a typographic apostrophe: %v, words %v", err, u2.Words())
	}
	if err := u2.Remove("O’Zorb"); err != nil || u2.Has("O'Zorb") {
		t.Errorf("Remove with a typographic apostrophe: %v, words %v", err, u2.Words())
	}
	bom := filepath.Join(t.TempDir(), "bom.dic")
	os.WriteFile(bom, []byte("\ufeffzorb\r\nO’Zorb\r\n"), 0o600)
	if u, err := LoadUserDict(bom); err != nil || !slices.Equal(u.Words(), []string{"O'Zorb", "zorb"}) {
		t.Errorf("file with a BOM and CR LF: %v, words %v", err, u.Words())
	}

	// No path: memory only. A missing file: empty.
	mem, err := LoadUserDict("")
	if err != nil || mem.Add("frobnicate") != nil || !mem.Has("frobnicate") {
		t.Errorf("memory-only dictionary: %v", err)
	}
	// An oversized file is refused, and the dictionary stays usable.
	big := filepath.Join(t.TempDir(), "big.dic")
	if err := os.WriteFile(big, make([]byte, limits.ProofUserDictMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if u, err := LoadUserDict(big); err == nil || u == nil || u.Has("x") {
		t.Errorf("oversized dictionary: %v", err)
	}
}

func TestReadDictErrors(t *testing.T) {
	for _, bad := range []string{
		"",
		"not a dictionary\n",
		DictHeader + "\nword\n",
		DictHeader + "\nb\tbA00\na\tbA00\n", // not sorted
		DictHeader + "\na\tbA00\na\tbA00\n", // repeated
		DictHeader + "\na\tbA\n",            // no forms
		DictHeader + "\na\tbAzz\n",          // forms not hexadecimal
		"#officelite-dict 1\na\tbA\n",       // an older format
	} {
		if _, err := ReadDict(strings.NewReader(bad)); err == nil {
			t.Errorf("ReadDict(%q) succeeded", bad)
		}
	}
}

func BenchmarkCorrect(b *testing.B) {
	s, _ := New(US, nil)
	words := strings.Fields("the quick brown fox jumps over the lazy dog and definately recieves a seperate occurence")
	for b.Loop() {
		for _, w := range words {
			s.Correct(w)
		}
	}
}

func BenchmarkSuggest(b *testing.B) {
	s, _ := New(US, nil)
	s.Suggest("warmup", 8)
	for b.Loop() {
		s.Suggest("definately", 8)
	}
}

func TestCountPrefix(t *testing.T) {
	d, err := English()
	if err != nil {
		t.Fatal(err)
	}
	// Against a plain count over every word.
	for _, p := range []string{"", "a", "z", "the", "organi", "Lon", "zzzz", "\xff", "caf\u00e9", "'"} {
		want := 0
		for i := 0; i < d.Len(); i++ {
			if strings.HasPrefix(string(d.word(i)), p) {
				want++
			}
		}
		if got := d.CountPrefix(p); got != want {
			t.Errorf("CountPrefix(%q) = %d, want %d", p, got, want)
		}
	}
	if d.CountPrefix("organi") < 10 || d.CountPrefix("zzzz") != 0 {
		t.Error("unlikely counts")
	}
}

// TestNames: the names list's names are correct only with their capital,
// a lower-case one is offered with it first, and the census surnames that
// are everyday words mistyped (Teh, Thier) stay marked.
func TestNames(t *testing.T) {
	s, err := New(US, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Damron", "DAMRON", "Peeples", "Trantham", "Neill", "O'Neill", "O’Neill", "Damron's", "Damrons", "Kris"} {
		if !s.Correct(w) {
			t.Errorf("%s is marked", w)
		}
	}
	for _, w := range []string{"damron", "peeples", "Teh", "Thier", "Wehn", "Konklin"} {
		if s.Correct(w) {
			t.Errorf("%s is not marked", w)
		}
	}
	if got := s.Suggest("damron", 5); !slices.Contains(got, "Damron") {
		t.Errorf("suggestions for damron: %v", got)
	}
	if !GivenName("Kris") || GivenName("Damron") || GivenName("kris") {
		t.Error("GivenName")
	}
}
