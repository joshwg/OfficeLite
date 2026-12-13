// Expanding a Hunspell dictionary to plain words: the part of the affix
// file format that the SCOWL English dictionaries use. A .dic line is a
// stem and its flags (walk/DGS); each flag names a group of prefix or
// suffix rules in the .aff file, and a rule strips some letters, adds
// others, and applies only to stems matching its condition:
//
//	SFX D Y 4            group D, combinable with prefixes, 4 rules
//	SFX D   0   d    e   bake → baked
//	SFX D   y   ied  [^aeiou]y   carry → carried
//
// Not handled, because English does not need them: compounding (the SCOWL
// files use it only for ordinals like 21st, which the checker recognises
// itself), affixes that carry flags of their own, and flag aliases.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	"officelite/common/proof/spell"
)

// word is one expanded dictionary word.
type word struct {
	text      string
	noSuggest bool        // a taboo word: accepted, never suggested
	forms     spell.Forms // what the affix rules say it can be
}

// suffixForm is the Forms bit of the word a suffix group makes.
var suffixForm = map[byte]spell.Forms{
	'S': spell.FormS, 'D': spell.FormEd, 'G': spell.FormIng, 'Y': spell.FormLy,
	'R': spell.FormDegree, 'T': spell.FormDegree,
}

// affix is one prefix or suffix rule.
type affix struct {
	strip, add string
	cond       *regexp.Regexp
}

// group is the rules of one flag.
type group struct {
	prefix bool
	cross  bool // may combine with a rule of the other kind
	rules  []affix
}

// expandHunspellZip expands the dictionary in a SCOWL release archive,
// which holds one .aff and one .dic file.
func expandHunspellZip(data []byte) ([]word, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var aff, dic []byte
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, err
		}
		switch {
		case strings.HasSuffix(f.Name, ".aff"):
			aff = b
		case strings.HasSuffix(f.Name, ".dic"):
			dic = b
		}
	}
	if aff == nil || dic == nil {
		return nil, fmt.Errorf("no .aff and .dic file in the archive")
	}
	return expand(aff, dic)
}

// expand applies the affix file's rules to every stem of the word file.
func expand(aff, dic []byte) ([]word, error) {
	groups := map[byte]*group{}
	var noSuggest, onlyCompound byte
	sc := bufio.NewScanner(bytes.NewReader(aff))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "NOSUGGEST":
			noSuggest = f[1][0]
		case "ONLYINCOMPOUND":
			onlyCompound = f[1][0]
		case "PFX", "SFX":
			if len(f) < 4 {
				return nil, fmt.Errorf("short affix line %q", sc.Text())
			}
			g := groups[f[1][0]]
			if g == nil {
				// The group's header: flag, Y or N, rule count.
				groups[f[1][0]] = &group{prefix: f[0] == "PFX", cross: f[2] == "Y"}
				continue
			}
			a := affix{strip: f[2], add: f[3]}
			if a.strip == "0" {
				a.strip = ""
			}
			if a.add == "0" {
				a.add = ""
			}
			if strings.Contains(a.add, "/") {
				return nil, fmt.Errorf("affix with flags is not supported: %q", sc.Text())
			}
			if len(f) > 4 && f[4] != "." {
				pat := f[4] + "$"
				if g.prefix {
					pat = "^" + f[4]
				}
				re, err := regexp.Compile(pat)
				if err != nil {
					return nil, fmt.Errorf("affix condition %q: %v", f[4], err)
				}
				a.cond = re
			}
			g.rules = append(g.rules, a)
		}
	}

	apply := func(stem string, g *group, a affix) (string, bool) {
		if a.cond != nil && !a.cond.MatchString(stem) {
			return "", false
		}
		if g.prefix {
			if !strings.HasPrefix(stem, a.strip) {
				return "", false
			}
			return a.add + stem[len(a.strip):], true
		}
		if !strings.HasSuffix(stem, a.strip) {
			return "", false
		}
		return stem[:len(stem)-len(a.strip)] + a.add, true
	}

	var out []word
	// The stems, read first: what a word can be depends on which other
	// words are stems too.
	type entry struct{ stem, flags string }
	var entries []entry
	stems := map[string]bool{}
	sc = bufio.NewScanner(bytes.NewReader(dic))
	sc.Scan() // the first line is the stem count
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "\t") // drop morphological fields
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		stem, flags, _ := strings.Cut(line, "/")
		stem = strings.ReplaceAll(stem, "’", "'")
		if strings.IndexByte(flags, onlyCompound) >= 0 && onlyCompound != 0 {
			continue
		}
		if stem[0] >= '0' && stem[0] <= '9' {
			continue // digits and ordinals, which only feed the compound rules
		}
		entries = append(entries, entry{stem, flags})
		stems[stem] = true
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	// Forms that double a final consonant are stems of their own, since
	// no affix rule makes them: stopped, running, bigger. They are found
	// by their base: stop + p + ed.
	doubledBase := map[string]spell.Forms{} // stop → FormVerb, big → FormAdj
	doubledForm := map[string]spell.Forms{} // stopped → FormEd
	for stem := range stems {
		for suffix, kind := range map[string][2]spell.Forms{
			"ed": {spell.FormVerb, spell.FormEd}, "ing": {spell.FormVerb, spell.FormIng},
			"er": {spell.FormAdj, spell.FormDegree}, "est": {spell.FormAdj, spell.FormDegree},
		} {
			b, ok := strings.CutSuffix(stem, suffix)
			n := len(b)
			if !ok || n < 3 || b[n-1] != b[n-2] || !stems[b[:n-1]] || strings.IndexByte("aeiou", b[n-1]) >= 0 {
				continue
			}
			// -er is the comparative only where -est exists too
			// (bigger, biggest); else it names a doer (runner).
			if suffix == "er" && !stems[b+"est"] {
				continue
			}
			doubledBase[b[:n-1]] |= kind[0]
			doubledForm[stem] |= kind[1]
		}
	}

	for _, e := range entries {
		stem, flags := e.stem, e.flags
		taboo := noSuggest != 0 && strings.IndexByte(flags, noSuggest) >= 0
		// What the stem can be, from the groups it takes. Group R is
		// the comparative where the stem also takes T (quicker,
		// quickest), and names a doer where it does not (walker).
		comparative := strings.Contains(flags, "R") && strings.Contains(flags, "T")
		base := doubledBase[stem]
		if strings.ContainsAny(flags, "DG") {
			base |= spell.FormVerb
		}
		if comparative || strings.ContainsAny(flags, "TPY") {
			base |= spell.FormAdj
		}
		formOf := func(flag byte) spell.Forms {
			f := suffixForm[flag]
			if flag == 'R' && !comparative {
				f = 0
			}
			if f == spell.FormS && base&spell.FormVerb != 0 {
				f |= spell.FormVerbS
			}
			return f
		}
		form := base | doubledForm[stem] // of the word being added
		derived := false
		add := func(s string) {
			// What a stem of one or two letters makes is taken for
			// nothing, do, go and be apart: "is" is not i + s, nor
			// "his" hi + s, "red" re + d, "only" on + ly.
			if derived && len(stem) <= 2 && stem != "do" && stem != "go" && stem != "be" {
				out = append(out, word{s, taboo, 0})
				return
			}
			out = append(out, word{s, taboo, form})
		}
		add(stem)
		derived = true
		for i := 0; i < len(flags); i++ {
			g := groups[flags[i]]
			if g == nil {
				continue
			}
			// A suffixed word is the form its group makes; a prefixed
			// one is what the stem is (undo is a verb as do is).
			form = base
			if !g.prefix {
				form = formOf(flags[i])
			}
			for _, a := range g.rules {
				w, ok := apply(stem, g, a)
				if !ok {
					continue
				}
				add(w)
				if !g.cross || !g.prefix {
					continue
				}
				// A prefix that may combine: add it to each
				// combinable suffix form too (un+do+ing).
				for j := 0; j < len(flags); j++ {
					sg := groups[flags[j]]
					if sg == nil || sg.prefix || !sg.cross {
						continue
					}
					form = formOf(flags[j])
					for _, sa := range sg.rules {
						if sw, ok := apply(stem, sg, sa); ok {
							if pw, ok := apply(sw, g, a); ok {
								add(pw)
							}
						}
					}
					form = base
				}
			}
		}
	}
	return out, nil
}
