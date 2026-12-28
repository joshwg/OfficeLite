// The names list (common/proof/spell/data/en.names.gz): people's names the
// dictionary lacks, so that a document's Damron, Peeples or Trantham is
// not marked. It is made from the US Census Bureau's tables of names: the
// surnames that 100 or more people had in the 2010 census, and the given
// names of the 1990 census. They are works of the US government, not
// subject to copyright in the United States (17 U.S.C. 105; licences in
// common/proof/spell/data/README.md).
//
//	go run ./cmd/proofdata -names
//
// Only surnames at least minSurnameCount people had are kept: a rare
// surname is as likely to be someone's typing mistake (Teh, Thier) as a
// name, and the measurement in the README chose the count. Surnames the
// dictionary already has (Smith, Brown, Shaw) are left out. Given names
// are all kept, dictionary words or not: the spelling checker uses them
// to recognise a surname it has never seen after one (Kris Konklin).

package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"officelite/common/proof/spell"
)

// minSurnameCount is the fewest people a surname must have to be kept
// (see the README's measurement).
const minSurnameCount = 100

// typoRank is the frequency rank of the words a kept surname may not be
// one typing mistake from (nearCommon; chosen by the README's measurement).
const typoRank = 14

var (
	censusSurnames = source{"Names_2010Census.zip", "https://www2.census.gov/topics/genealogy/2010surnames/names.zip",
		"117c41cb4668727b7627b2845b6df3f83eb2a22a1813f42c0ff4bdcab86de135"}
	censusMale = source{"dist.male.first", "https://www2.census.gov/topics/genealogy/1990surnames/dist.male.first",
		"0a5078ef6effe3b483d15b0f7f95047662126c9bfb624ecd5e5b978fc0f2470b"}
	censusFemale = source{"dist.female.first", "https://www2.census.gov/topics/genealogy/1990surnames/dist.female.first",
		"bd2f310fc4e5d5e5ea122c9d4342c9821145823118eb20db1647f305ec77b358"}
)

// buildNames writes the names list to out, keeping the surnames at least
// minCount people had and none a typing mistake away from a word of at
// least typoRank (nearCommon).
func buildNames(cache, out string, minCount, typoRank int) {
	dict, err := spell.English()
	if err != nil {
		log.Fatal(err)
	}
	kinds := map[string]byte{} // name -> 'g' given, 's' surname, 'b' both
	counts := map[string]int{}
	for _, src := range []source{censusMale, censusFemale} {
		data, err := fetch(cache, src)
		if err != nil {
			log.Fatal(err)
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		n := 0
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			if len(f) == 4 && plainName(f[0]) {
				kinds[strings.ToLower(f[0])] = 'g'
				n++
			}
		}
		log.Printf("%s: %d given names", src.name, n)
	}
	zdata, err := fetch(cache, censusSurnames)
	if err != nil {
		log.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zdata), int64(len(zdata)))
	if err != nil {
		log.Fatal(err)
	}
	var csvFile io.ReadCloser
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".csv") {
			if csvFile, err = f.Open(); err != nil {
				log.Fatal(err)
			}
		}
	}
	if csvFile == nil {
		log.Fatal("no .csv in " + censusSurnames.name)
	}
	rows, err := csv.NewReader(csvFile).ReadAll()
	if err != nil {
		log.Fatal(err)
	}
	// Every surname's count first, for swappedName.
	all := map[string]int{}
	for _, r := range rows[1:] {
		if c, err := strconv.Atoi(r[2]); err == nil && plainName(r[0]) {
			all[strings.ToLower(r[0])] = c
		}
	}
	kept, inDict, rare, near, swapped := 0, 0, 0, 0, 0
	for _, r := range rows[1:] {
		name, count := r[0], 0
		if count, err = strconv.Atoi(r[2]); err != nil || !plainName(name) {
			continue
		}
		w := strings.ToLower(name)
		switch {
		case count < minCount:
			rare++
			continue
		case dict.Has(w) || dict.Has(strings.ToUpper(w[:1])+w[1:]):
			inDict++
			continue
		case nearCommon(dict, w, typoRank):
			near++
			continue
		case swappedName(w, count, all, kinds):
			swapped++
			continue
		}
		counts[w] = count
		if kinds[w] == 'g' {
			kinds[w] = 'b'
		} else {
			kinds[w] = 's'
		}
		kept++
	}
	log.Printf("%s: %d surnames kept, %d already in the dictionary, %d had by fewer than %d people, %d a typing mistake from a word ranked %d or more, %d two letters swapped from a far commoner name",
		censusSurnames.name, kept, inDict, rare, minCount, near, typoRank, swapped)

	names := make([]string, 0, len(kinds))
	for w := range kinds {
		names = append(names, w)
	}
	sort.Strings(names)
	var text bytes.Buffer
	fmt.Fprintf(&text, "%s\n", spell.NamesHeader)
	for _, w := range names {
		// The band of how many people have the surname, one step per
		// doubling from 100 ('0' for a given name only), so that a
		// measurement can try a higher minimum without a rebuild.
		band := byte('0')
		if c := counts[w]; c > 0 {
			band = 'A' + byte(min(int(math.Log2(float64(c)/100)), 25))
		}
		fmt.Fprintf(&text, "%s\t%c%c\n", w, kinds[w], band)
	}
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	zw.ModTime = time.Time{}
	zw.Write(text.Bytes())
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(out, gz.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s: %d names, %d bytes, %d compressed", out, len(names), text.Len(), gz.Len())
}

// plainName reports whether a census name is plain letters, as nearly
// all are (the tables drop apostrophes, spaces and hyphens: ONEILL).
func plainName(s string) bool {
	if len(s) < 2 {
		return false
	}
	for _, c := range s {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}

// nearCommon reports whether surname w is one typing mistake (a letter
// left out, added, changed, or two swapped) from a dictionary word of
// frequency rank typoRank or more. Teh, Thier and Wehn are surnames in the
// census, but in a document they are nearly always the, their and when
// mistyped, so they stay marked; Peeples (peoples, rank 12) stays a name.
func nearCommon(dict *spell.Dict, w string, typoRank int) bool {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	common := func(e string) bool { return dict.Rank(e) >= typoRank }
	for i := 0; i <= len(w); i++ {
		if i < len(w) && common(w[:i]+w[i+1:]) {
			return true
		}
		if i+1 < len(w) && common(w[:i]+string(w[i+1])+string(w[i])+w[i+2:]) {
			return true
		}
		for _, c := range letters {
			if i < len(w) && common(w[:i]+string(c)+w[i+1:]) || common(w[:i]+string(c)+w[i:]) {
				return true
			}
		}
	}
	return false
}

// swappedName reports whether surname w, had by count people, is two
// letters swapped (the commonest typing mistake) from a given name or
// from a surname swapFactor times as common: Jospeh for Joseph. Such a
// census entry is as likely a clerk's slip as a family's spelling, and in
// a document it is nearly always the commoner name mistyped.
func swappedName(w string, count int, surnames map[string]int, kinds map[string]byte) bool {
	const swapFactor = 50
	for i := 0; i+1 < len(w); i++ {
		if w[i] == w[i+1] {
			continue
		}
		s := w[:i] + string(w[i+1]) + string(w[i]) + w[i+2:]
		if k := kinds[s]; k == 'g' || k == 'b' || surnames[s] >= swapFactor*count {
			return true
		}
	}
	return false
}
