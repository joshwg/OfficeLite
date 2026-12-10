package text

import "testing"

func TestCodeLine(t *testing.T) {
	code := []string{
		"vdd = 1.8;", "ib = ib_start:ib_step:ib_stop;", "for ibias = ib", "        comp.m1.id = ibias / 2;",
		"            fac = NaN;", "CLoad = comp.m2.cdd + comp.m2.cgg +", "+ comp.m1.cdd + comp.m1.cgg + Cincenc;",
		"            %fac = fs;", "surf(m1w, ib, Factor_tb_optimized);", "x += 1", "def tokenize(text):", "for x in xs:", "if n > 0:", "else:",
		"if (n > 0) {", "return x;", "// cnt = 0;", "Vout = Vin * gain", "int main() {",
	}
	prose := []string{
		"", "The comparator is fast.", "Let x = 5 in what follows.", "apples, pears and plums;",
		"the first item;", "If the bias is low, the gain falls.", "for the record, it works", "end of story",
		"Note: x = 3 here.", "for me:", "if she suspects the nature of my feelings for him she means (most", "while (as it happened) we waited", "See Figure 3 (left).", "# Introduction", "% of the total", "Total = sum of parts.",
	}
	for _, s := range code {
		if !CodeLine(s) {
			t.Errorf("%q not taken as code", s)
		}
	}
	for _, s := range prose {
		if CodeLine(s) {
			t.Errorf("%q taken as code", s)
		}
	}
}
