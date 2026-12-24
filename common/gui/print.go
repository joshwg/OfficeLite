// Printing: the system's Print dialog and the pages drawn on the printer
// it returns (print_windows.go, printcanvas_windows.go). Where there is no
// such dialog the document opens as a PDF, to be printed from the viewer.

package gui

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"officelite/common/limits"
	"officelite/common/pdf"
)

// PrintJob is a document for Print.
type PrintJob struct {
	Name  string      // the document's name, shown in the print queue
	Files *FileDialog // knows the window that owns the dialog
	Calls *CallQueue
	Busy  *atomic.Bool // set until the job is with the printer
	Page  int          // the page the user is on, from 1; 0 for none
	// Build lays out the pages, recorded for Page.Replay; it runs on the
	// UI goroutine, so the document can't change meanwhile.
	Build func() (*pdf.Document, error)
	// Report gets the status notice or the error message on the UI
	// goroutine; it isn't called when the user cancels.
	Report func(notice, errMsg string)
}

// printing counts the jobs on their way to a printer, for FlushPrints.
var printing atomic.Int32

// Print asks which printer, pages and copies, and prints the document.
func Print(j PrintJob) {
	if !j.Busy.CompareAndSwap(false, true) {
		return
	}
	doc, err := j.Build()
	if err != nil {
		j.Busy.Store(false)
		j.Report("", "Print failed: "+err.Error())
		return
	}
	printing.Add(1)
	go func() {
		printer, sheets, err := printDocument(j.Files, j.Name, doc, j.Page)
		printing.Add(-1)
		j.Calls.Post(func() {
			j.Busy.Store(false)
			switch {
			case errors.Is(err, ErrCancelled):
			case err != nil:
				j.Report("", "Print failed: "+err.Error())
			default:
				j.Report(fmt.Sprintf("Sent %d page(s) to %s", sheets, printer), "")
			}
		})
	}()
}

// FlushPrints waits until every job is with its printer, at most timeout:
// the program calls it before it exits.
func FlushPrints(timeout time.Duration) {
	for end := time.Now().Add(timeout); printing.Load() > 0 && time.Now().Before(end); {
		time.Sleep(limits.PrintFlushPoll)
	}
}

// pageRange is pages from to to, both included, from 1.
type pageRange struct{ from, to int }

// printOrder lists the pages to print, from 0, in order: the ranges (all n
// pages when there are none), copies times, copy by copy when collated and
// otherwise page by page. Pages the document doesn't have are left out.
func printOrder(n int, ranges []pageRange, copies int, collate bool) []int {
	if len(ranges) == 0 {
		ranges = []pageRange{{1, n}}
	}
	var once []int
	for _, r := range ranges {
		for p := max(min(r.from, r.to), 1); p <= min(max(r.from, r.to), n); p++ {
			once = append(once, p-1)
		}
	}
	copies = max(copies, 1)
	if collate {
		return slices.Repeat(once, copies)
	}
	out := make([]int, 0, len(once)*copies)
	for _, p := range once {
		out = append(out, slices.Repeat([]int{p}, copies)...)
	}
	return out
}

// placement is where a w × h page goes on a paper of pw × ph (all in the
// same unit): at its own size from the top-left corner, or if the paper is
// smaller, scaled down to fit and centered.
func placement(w, h, pw, ph float64) (scale, x, y float64) {
	const slack = 1.002 // paper sizes are rounded
	if w <= pw*slack && h <= ph*slack {
		return 1, 0, 0
	}
	scale = min(pw/w, ph/h)
	return scale, (pw - w*scale) / 2, (ph - h*scale) / 2
}

// PrintHelp explains the Print page's buttons for a document of kind what
// ("sheet", "document").
func (t *Theme) PrintHelp(what string) layout.Widget {
	if HasPrintDialog() {
		return t.Paragraph("Print… lets you choose the printer, pages and copies.", MutedText)
	}
	return t.Paragraph("Print via PDF opens the "+what+" as a PDF in your default PDF viewer; print it from there.", MutedText)
}

// PrintButtons are the Print page's buttons: Print… where OfficeLite can
// print, and Print via PDF. busy disables Print… while a job is going on.
func (t *Theme) PrintButtons(direct, viaPDF *widget.Clickable, busy bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !HasPrintDialog() {
			return t.Button(gtx, viaPDF, "Print via PDF")
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if busy {
					gtx = gtx.Disabled()
				}
				return t.Button(gtx, direct, "Print…")
			}),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.SecondaryButton(gtx, viaPDF, "Print via PDF") }),
		)
	}
}
