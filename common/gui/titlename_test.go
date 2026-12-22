// Tests of the title bar's rename of a new document: the name rules and
// taking or refusing a name.

package gui

import (
	"strings"
	"testing"

	"officelite/common/limits"
)

// TestCheckDocName checks the names a new document may be given from the
// title bar: the web server's file-name rules.
func TestCheckDocName(t *testing.T) {
	for _, name := range []string{"MyFavoriteSheet", "Budget 2027", "Q4 (draft) - v2", strings.Repeat("x", limits.DocNameMaxLength)} {
		if err := CheckDocName(name); err != nil {
			t.Errorf("%q refused: %v", name, err)
		}
	}
	for _, name := range []string{"a/b", `a\b`, "a*b", "a:b", "a?b", `a"b`, "a<b", "a|b", ".hidden", "~$lock", "Café", "tab\there", strings.Repeat("x", limits.DocNameMaxLength+1)} {
		if CheckDocName(name) == nil {
			t.Errorf("%q taken", name)
		}
	}
}

// TestTitleNameFinish checks that Finish takes a good name, keeps the
// editor open with the reason for a bad one, and just closes it for an
// empty or unchanged one.
func TestTitleNameFinish(t *testing.T) {
	var tn TitleName
	tn.Start("Book1")
	tn.ed.SetText("  MyFavoriteSheet ")
	if name, ok := tn.Finish("Book1"); !ok || name != "MyFavoriteSheet" || tn.Active() {
		t.Errorf("good name: %q, %v, active %v", name, ok, tn.Active())
	}
	tn.Start("Book1")
	tn.ed.SetText("a/b")
	if _, ok := tn.Finish("Book1"); ok || !tn.Active() || tn.err == "" {
		t.Errorf("bad name: taken %v, active %v, reason %q", ok, tn.Active(), tn.err)
	}
	for _, s := range []string{"", "   ", "Book1"} {
		tn.Start("Book1")
		tn.ed.SetText(s)
		if _, ok := tn.Finish("Book1"); ok || tn.Active() {
			t.Errorf("%q: taken %v, active %v", s, ok, tn.Active())
		}
	}
}
