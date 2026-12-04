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
)

// word is one expanded dictionary word.
type word struct {
	text      string
	noSuggest bool // a taboo word: accepted, never suggested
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
		taboo := noSuggest != 0 && strings.IndexByte(flags, noSuggest) >= 0
		add := func(s string) { out = append(out, word{s, taboo}) }
		add(stem)
		for i := 0; i < len(flags); i++ {
			g := groups[flags[i]]
			if g == nil {
				continue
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
					for _, sa := range sg.rules {
						if sw, ok := apply(stem, sg, sa); ok {
							if pw, ok := apply(sw, g, a); ok {
								add(pw)
							}
						}
					}
				}
			}
		}
	}
	return out, sc.Err()
}
