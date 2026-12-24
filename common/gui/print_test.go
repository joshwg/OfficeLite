// Tests for printing's platform-independent parts: which pages go to the
// printer, and where a page goes on the paper.

package gui

import (
	"math"
	"slices"
	"testing"
)

// TestPrintOrder checks page ranges, copies and collating.
func TestPrintOrder(t *testing.T) {
	for _, c := range []struct {
		name    string
		n       int
		ranges  []pageRange
		copies  int
		collate bool
		want    []int
	}{
		{"all", 3, nil, 1, true, []int{0, 1, 2}},
		{"ranges in the order given", 9, []pageRange{{8, 9}, {2, 2}}, 1, true, []int{7, 8, 1}},
		{"collated", 2, nil, 2, true, []int{0, 1, 0, 1}},
		{"not collated", 2, nil, 2, false, []int{0, 0, 1, 1}},
		{"past the end", 3, []pageRange{{3, 7}}, 1, true, []int{2}},
		{"backwards", 5, []pageRange{{4, 2}}, 1, true, []int{1, 2, 3}},
		{"none there", 3, []pageRange{{5, 6}}, 2, false, []int{}},
	} {
		if got := printOrder(c.n, c.ranges, c.copies, c.collate); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestPlacement checks that a page keeps its size on paper that holds it
// and is scaled down, centered, on smaller paper.
func TestPlacement(t *testing.T) {
	if s, x, y := placement(612, 792, 612, 792); s != 1 || x != 0 || y != 0 {
		t.Errorf("Letter on Letter: %v at %v, %v", s, x, y)
	}
	if s, _, _ := placement(612, 792, 611.9, 791.8); s != 1 {
		t.Errorf("rounded paper size: scale %v", s)
	}
	s, x, y := placement(612, 792, 595.28, 841.89) // on A4
	if math.Abs(s-595.28/612) > 1e-9 || math.Abs(x) > 1e-9 || y <= 0 || math.Abs(2*y+792*s-841.89) > 1e-9 {
		t.Errorf("Letter on A4: %v at %v, %v", s, x, y)
	}
}
