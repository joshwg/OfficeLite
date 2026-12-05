package tag

import (
	"reflect"
	"strings"
	"sync"
	"testing"
)

func texts(tokens []Token) []string {
	out := make([]string, len(tokens))
	for i, t := range tokens {
		out[i] = t.Text
	}
	return out
}

func TestTokens(t *testing.T) {
	tests := []struct {
		in   string
		want string // the tokens, separated by spaces
	}{
		{"", ""},
		{"  \t\n", ""},
		{"Hello, world!", "Hello , world !"},
		{"I don't think it's John's.", "I do n't think it 's John 's ."},
		{"We’re sure they’ll say I’m right; you’ve seen it, he’d know.", "We ’re sure they ’ll say I ’m right ; you ’ve seen it , he ’d know ."},
		{"I cannot and can't and won't.", "I can not and ca n't and wo n't ."},
		{"DON'T SHOUT", "DO N'T SHOUT"},
		{"a well-known, state-of-the-art thing", "a well - known , state - of - the - art thing"},
		{"Wait... what?! No -- really!!!", "Wait ... what ?! No -- really !!!"},
		{`He said "yes" (twice).`, `He said " yes " ( twice ) .`},
		{"It costs $3.50, or 1,000 yen, at 10:30 on 1/2.", "It costs $ 3.50 , or 1,000 yen , at 10:30 on 1/2 ."},
		{"The U.S. and the U.K. agreed, e.g. on trade.", "The U.S. and the U.K. agreed , e.g. on trade ."},
		{"Dr. Smith of Acme Inc. met Mr. Jones.", "Dr. Smith of Acme Inc. met Mr. Jones ."},
		{"See https://example.com/a?b=1, jo@example.org or www.example.com.", "See https://example.com/a?b=1 , jo@example.org or www.example.com ."},
		{"Open report.docx and notes_v2.txt, then example.com.", "Open report.docx and notes_v2.txt , then example.com ."},
		{"The end.Start again", "The end . Start again"},
		{"o'clock rock 'n' roll", "o'clock rock ' n ' roll"},
		{"café naïve \u2014 fin", "café naïve \u2014 fin"},
		{"a ￼ picture", "a picture"},
		{"\ufeffStart\u200bhere", "Start here"},
		{"Ph.D., e.g. this; at 5 p.m.", "Ph.D. , e.g. this ; at 5 p.m."},
		{"Gen. Lee saw the gen and a fig.", "Gen. Lee saw the gen and a fig ."},
	}
	for _, tc := range tests {
		tokens := Tokens(tc.in)
		if got := strings.Join(texts(tokens), " "); got != tc.want {
			t.Errorf("Tokens(%q)\n got %s\nwant %s", tc.in, got, tc.want)
		}
		// Every token's range gives back its text, in order.
		runes, last := []rune(tc.in), 0
		for _, tok := range tokens {
			if tok.Start < last || string(runes[tok.Start:tok.End]) != tok.Text {
				t.Errorf("Tokens(%q): token %q has range [%d,%d)", tc.in, tok.Text, tok.Start, tok.End)
			}
			last = tok.End
		}
	}
}

func TestSentences(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"One sentence", []string{"One sentence"}},
		{"First one. Second one! Third? Yes.", []string{"First one .", "Second one !", "Third ?", "Yes ."}},
		{"Dr. Smith arrived. He sat.", []string{"Dr. Smith arrived .", "He sat ."}},
		{"The U.S. Army came. It left.", []string{"The U.S. Army came .", "It left ."}},
		{`She said "Go." Then left.`, []string{`She said " Go . "`, "Then left ."}},
		{"It cost 3.5 dollars. 20 people paid.", []string{"It cost 3.5 dollars .", "20 people paid ."}},
		{"wait... what is this. no capitals here", []string{"wait ... what is this . no capitals here"}},
		{"Really?! Yes.", []string{"Really ?!", "Yes ."}},
		// Initials and names with periods are not sentence ends.
		{"George W. Bush spoke.", []string{"George W . Bush spoke ."}},
		{"J. K. Rowling wrote it.", []string{"J . K . Rowling wrote it ."}},
		{"He has a Ph.D. in physics.", []string{"He has a Ph.D. in physics ."}},
		{"See p. 5 and No. 7 today.", []string{"See p . 5 and No . 7 today ."}},
		{"I... I don't know.", []string{"I ... I do n't know ."}},
		{"We chose plan B. Then we left.", []string{"We chose plan B .", "Then we left ."}},
		// Ordinary words that are also abbreviations, and abbreviations
		// that end sentences.
		{"I ate a fig. It was good.", []string{"I ate a fig .", "It was good ."}},
		{"Ask the rep. He knows.", []string{"Ask the rep .", "He knows ."}},
		{"Rep. Smith and Gen. Jones met on Mar. 3.", []string{"Rep. Smith and Gen. Jones met on Mar. 3 ."}},
		{"We sell nuts, etc. The shop is small.", []string{"We sell nuts , etc.", "The shop is small ."}},
		{"He lives in the U.S. She does not.", []string{"He lives in the U.S.", "She does not ."}},
		{"The U.S. Army and Acme Inc. Europe agreed.", []string{"The U.S. Army and Acme Inc. Europe agreed ."}},
	}
	for _, tc := range tests {
		var got []string
		for _, s := range Sentences(Tokens(tc.in)) {
			got = append(got, strings.Join(texts(s), " "))
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Sentences(%q)\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

// tagged returns "word/TAG ..." for a text.
func tagged(t *testing.T, s string) string {
	t.Helper()
	m, err := English()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, sent := range Sentences(Tokens(s)) {
		m.Tag(sent)
		for _, tok := range sent {
			out = append(out, tok.Text+"/"+m.Name(tok.Tag))
		}
	}
	return strings.Join(out, " ")
}

// TestTagger checks the tagger on plain sentences. It is not right
// everywhere: cmd/proofeval -tagger measures it on a treebank.
func TestTagger(t *testing.T) {
	for in, want := range map[string]string{
		"She writes long letters.":                  "She/PRP writes/VBZ long/JJ letters/NNS ./.",
		"This is a very good idea.":                 "This/DT is/VBZ a/DT very/RB good/JJ idea/NN ./.",
		"They have been waiting for an hour.":       "They/PRP have/VBP been/VBN waiting/VBG for/IN an/DT hour/NN ./.",
		"The report was written by the manager.":    "The/DT report/NN was/VBD written/VBN by/IN the/DT manager/NN ./.",
		"The results are better than we expected.":  "The/DT results/NNS are/VBP better/JJR than/IN we/PRP expected/VBD ./.",
		"I do n't want to go to London.":            "I/PRP do/VBP n't/RB want/VB to/TO go/VB to/TO London/NNP ./.",
		"Her teeth are white and the children ran.": "Her/PRP$ teeth/NNS are/VBP white/JJ and/CC the/DT children/NNS ran/VBD ./.",
		"He walked 3 miles quickly!":                "He/PRP walked/VBD 3/CD miles/NNS quickly/RB !/.",
	} {
		if got := tagged(t, in); got != want {
			t.Errorf("%q\n got %s\nwant %s", in, got, want)
		}
	}
	m, _ := English()
	for _, name := range []string{"NN", "NNS", "VB", "VBZ", "VBP", "VBD", "VBN", "VBG", "JJ", "RB", "DT", "IN", "PRP", "PRP$", "MD", "CC", "TO"} {
		if tg := m.TagOf(name); tg == 0 || m.Name(tg) != name {
			t.Errorf("TagOf(%q) = %d, Name back %q", name, tg, m.Name(tg))
		}
	}
	if m.TagOf("XYZ") != 0 || m.Name(250) != "" {
		t.Error("an unknown tag has a number, or an unknown number a name")
	}
	// Nothing to tag, and odd input, do no harm; every token gets a tag.
	m.Tag(nil)
	odd := Tokens("\x00 \xff ☃ 你好 ́ 😀 a 's n't")
	odd = append(odd, Token{Text: ""})
	m.Tag(odd)
	for _, tok := range odd {
		if tok.Tag == 0 {
			t.Errorf("token %q got no tag", tok.Text)
		}
	}
	// One tagger for many goroutines (go test -race).
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				for _, s := range Sentences(Tokens("The dogs bark. She has written two long books.")) {
					m.Tag(s)
				}
			}
		}()
	}
	wg.Wait()
}

func BenchmarkTag(b *testing.B) {
	m, _ := English()
	sents := Sentences(Tokens("The club met on Tuesday to review the budget for the coming year. After a long " +
		"discussion, the members agreed that the first priority should be to repair the roof of the main hall."))
	for b.Loop() {
		for _, s := range sents {
			m.Tag(s)
		}
	}
}
