// Printing on Windows: the system's Print dialog (comdlg32's PrintDlgExW)
// and the print job (GDI's StartDoc … EndDoc).

package gui

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"officelite/common/limits"
	"officelite/common/pdf"
)

var (
	comdlg32  = syscall.NewLazyDLL("comdlg32.dll")
	kernelDLL = syscall.NewLazyDLL("kernel32.dll")
	winspool  = syscall.NewLazyDLL("winspool.drv")
	ole32     = syscall.NewLazyDLL("ole32.dll")

	printDlgEx         = comdlg32.NewProc("PrintDlgExW")
	globalLock         = kernelDLL.NewProc("GlobalLock")
	globalUnlock       = kernelDLL.NewProc("GlobalUnlock")
	globalSize         = kernelDLL.NewProc("GlobalSize")
	globalFree         = kernelDLL.NewProc("GlobalFree")
	openPrinter        = winspool.NewProc("OpenPrinterW")
	closePrinter       = winspool.NewProc("ClosePrinter")
	documentProperties = winspool.NewProc("DocumentPropertiesW")
	coInitializeEx     = ole32.NewProc("CoInitializeEx")
	coUninitialize     = ole32.NewProc("CoUninitialize")

	startDoc  = gdi32.NewProc("StartDocW")
	endDoc    = gdi32.NewProc("EndDoc")
	abortDoc  = gdi32.NewProc("AbortDoc")
	startPage = gdi32.NewProc("StartPage")
	endPage   = gdi32.NewProc("EndPage")
	resetDC   = gdi32.NewProc("ResetDCW")
	deleteDC  = gdi32.NewProc("DeleteDC")
)

// printDlg is PRINTDLGEXW.
type printDlg struct {
	StructSize      uint32
	Owner           uintptr
	DevMode         uintptr
	DevNames        uintptr
	DC              uintptr
	Flags           uint32
	Flags2          uint32
	ExclusionFlags  uint32
	PageRanges      uint32
	MaxPageRanges   uint32
	Ranges          *printPageRange
	MinPage         uint32
	MaxPage         uint32
	Copies          uint32
	Instance        uintptr
	Template        *uint16
	Callback        uintptr
	PropertyPages   uint32
	PropertyHandles uintptr
	StartPage       uint32
	ResultAction    uint32
}

// printPageRange is PRINTPAGERANGE.
type printPageRange struct{ From, To uint32 }

// docInfo is DOCINFOW.
type docInfo struct {
	Size     int32
	DocName  *uint16
	Output   *uint16
	Datatype *uint16
	Type     uint32
}

const (
	pdPageNums        = 0x00000002
	pdNoSelection     = 0x00000004
	pdCollate         = 0x00000010
	pdReturnDC        = 0x00000100
	pdHidePrintToFile = 0x00100000
	pdCurrentPage     = 0x00400000
	pdNoCurrentPage   = 0x00800000

	pdResultPrint = 1
	startGeneral  = 0xFFFFFFFF // START_PAGE_GENERAL

	errorCancelled = syscall.Errno(1223) // ERROR_CANCELLED

	physicalWidth, physicalHeight   = 110, 111 // GetDeviceCaps
	physicalOffsetX, physicalOffset = 112, 113
	logPixelsX, logPixelsY          = 88, 90
)

// printSetup is the printer and settings chosen last, which the next
// dialog starts with: the DEVMODE and DEVNAMES memory of PrintDlgEx. A
// dialog takes them while it is open.
var printSetup struct {
	sync.Mutex
	devMode, devNames uintptr
}

// takeSetup returns the last settings for a dialog, 0 for the defaults.
func takeSetup() (devMode, devNames uintptr) {
	printSetup.Lock()
	defer printSetup.Unlock()
	devMode, devNames = printSetup.devMode, printSetup.devNames
	printSetup.devMode, printSetup.devNames = 0, 0
	return devMode, devNames
}

// keepSetup keeps a dialog's settings for the next one.
func keepSetup(devMode, devNames uintptr) {
	printSetup.Lock()
	defer printSetup.Unlock()
	for _, h := range []uintptr{printSetup.devMode, printSetup.devNames} {
		if h != 0 {
			globalFree.Call(h) //nolint:errcheck // nothing to do about it
		}
	}
	printSetup.devMode, printSetup.devNames = devMode, devNames
}

// HasPrintDialog reports whether Print can print.
func HasPrintDialog() bool { return true }

// printDocument shows the Print dialog over the window that files belongs
// to and prints doc as chosen there. It returns the printer's name and the
// number of pages sent, or ErrCancelled.
func printDocument(files *FileDialog, name string, doc *pdf.Document, page int) (string, int, error) {
	// The dialog and the device context belong to a thread, and printer
	// drivers' settings pages use COM.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const apartmentThreaded = 2
	if hr, _, _ := coInitializeEx.Call(0, apartmentThreaded); int32(hr) >= 0 {
		defer coUninitialize.Call() //nolint:errcheck // returns nothing
	}

	ranges := make([]printPageRange, limits.PrintMaxRanges)
	ranges[0] = printPageRange{1, uint32(doc.Pages())}
	dlg := printDlg{
		Owner:         files.owner.Load(),
		Flags:         pdReturnDC | pdNoSelection | pdHidePrintToFile | pdCollate,
		PageRanges:    1,
		MaxPageRanges: uint32(len(ranges)),
		Ranges:        &ranges[0],
		MinPage:       1,
		MaxPage:       uint32(doc.Pages()),
		Copies:        1,
		StartPage:     startGeneral,
	}
	if page == 0 {
		dlg.Flags |= pdNoCurrentPage
	}
	dlg.StructSize = uint32(unsafe.Sizeof(dlg))
	dlg.DevMode, dlg.DevNames = takeSetup()
	hr, _, _ := printDlgEx.Call(uintptr(unsafe.Pointer(&dlg)))
	defer keepSetup(dlg.DevMode, dlg.DevNames)
	if dlg.DC != 0 {
		defer deleteDC.Call(dlg.DC) //nolint:errcheck // nothing to do about it
	}
	if int32(hr) < 0 {
		return "", 0, fmt.Errorf("can't show the Print dialog (error %#x)", uint32(hr))
	}
	if dlg.ResultAction != pdResultPrint {
		return "", 0, ErrCancelled
	}
	if dlg.DC == 0 {
		return "", 0, errors.New("the printer isn't available")
	}

	var chosen []pageRange
	switch {
	case dlg.Flags&pdPageNums != 0:
		for _, r := range ranges[:min(int(dlg.PageRanges), len(ranges))] {
			chosen = append(chosen, pageRange{int(r.From), int(r.To)})
		}
	case dlg.Flags&pdCurrentPage != 0:
		chosen = []pageRange{{page, page}}
	}
	job := printerJob{dc: dlg.DC, printer: deviceName(globalBytes(dlg.DevNames)), devMode: globalBytes(dlg.DevMode)}
	order := printOrder(doc.Pages(), chosen, int(dlg.Copies), dlg.Flags&pdCollate != 0)
	if err := job.print(name, "", doc, order); err != nil {
		return "", 0, err
	}
	return job.printer, len(order), nil
}

// globalBytes copies a global memory block, nil for none.
func globalBytes(h uintptr) []byte {
	if h == 0 {
		return nil
	}
	n, _, _ := globalSize.Call(h)
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		return nil
	}
	defer globalUnlock.Call(h) //nolint:errcheck // returns the lock count
	// Through a pointer to p: the block isn't Go memory.
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n)...)
}

// deviceName is the printer's name in a DEVNAMES block.
func deviceName(b []byte) string {
	if len(b) < 8 {
		return "the printer"
	}
	var s []uint16
	for i := 2 * (int(b[2]) | int(b[3])<<8); i+1 < len(b); i += 2 {
		c := uint16(b[i]) | uint16(b[i+1])<<8
		if c == 0 {
			break
		}
		s = append(s, c)
	}
	return syscall.UTF16ToString(s)
}

// printerJob is a printer to print on.
type printerJob struct {
	dc      uintptr
	printer string
	devMode []byte // its settings (DEVMODEW)
}

// Offsets of DEVMODEW's fields.
const (
	dmFields      = 72
	dmOrientation = 76
	dmMinSize     = 78 // up to the orientation

	orientationField = 1 // DM_ORIENTATION, in dmFields
	portrait         = 1
	landscape        = 2
)

// print prints pages order of doc as one job called name, to the file
// output rather than the printer's port unless that is "".
func (j *printerJob) print(name, output string, doc *pdf.Document, order []int) error {
	if len(order) == 0 {
		return errors.New("the document has none of these pages")
	}
	title, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	di := docInfo{DocName: title}
	if output != "" {
		if di.Output, err = syscall.UTF16PtrFromString(output); err != nil {
			return err
		}
	}
	di.Size = int32(unsafe.Sizeof(di))
	// The first page's orientation must be set before the job starts.
	j.orient(doc.Page(order[0]))
	if r, _, err := startDoc.Call(j.dc, uintptr(unsafe.Pointer(&di))); int32(r) <= 0 {
		if errors.Is(err, errorCancelled) {
			return ErrCancelled // the file name asked for by a printer like Microsoft Print to PDF
		}
		return fmt.Errorf("can't start the print job: %w", err)
	}
	for _, i := range order {
		if err := j.page(doc.Page(i)); err != nil {
			abortDoc.Call(j.dc) //nolint:errcheck // failing already
			return err
		}
	}
	if r, _, err := endDoc.Call(j.dc); int32(r) <= 0 {
		return fmt.Errorf("can't finish the print job: %w", err)
	}
	return nil
}

// page prints one page.
func (j *printerJob) page(p *pdf.Page) error {
	j.orient(p)
	if r, _, err := startPage.Call(j.dc); int32(r) <= 0 {
		return fmt.Errorf("can't start a page: %w", err)
	}
	dx, dy := float64(j.caps(logPixelsX))/72, float64(j.caps(logPixelsY))/72
	scale, x, y := placement(p.W, p.H, float64(j.caps(physicalWidth))/dx, float64(j.caps(physicalHeight))/dy)
	// The device context starts at the printable area, not at the paper's
	// corner.
	ox, oy := float64(j.caps(physicalOffsetX)), float64(j.caps(physicalOffset))
	drawErr := drawPage(j.dc, p, matrix{scale * dx, 0, 0, scale * dy, x*dx - ox, y*dy - oy})
	if r, _, err := endPage.Call(j.dc); int32(r) <= 0 {
		return fmt.Errorf("can't print a page: %w", err)
	}
	return drawErr
}

// caps is GetDeviceCaps.
func (j *printerJob) caps(index int) int {
	r, _, _ := getDeviceCaps.Call(j.dc, uintptr(index))
	return int(int32(r))
}

// orient turns the paper to page p's orientation, if it is the other way.
// If the printer can't, the page is scaled to fit the paper.
func (j *printerJob) orient(p *pdf.Page) {
	w := float64(j.caps(physicalWidth)) / math.Max(float64(j.caps(logPixelsX)), 1)
	h := float64(j.caps(physicalHeight)) / math.Max(float64(j.caps(logPixelsY)), 1)
	if (w > h) == (p.W > p.H) || p.W == p.H || w == h || len(j.devMode) < dmMinSize {
		return
	}
	dm := append([]byte(nil), j.devMode...)
	dm[dmFields] |= orientationField
	dm[dmOrientation], dm[dmOrientation+1] = portrait, 0
	if p.W > p.H {
		dm[dmOrientation] = landscape
	}
	dm = j.validated(dm)
	resetDC.Call(j.dc, uintptr(unsafe.Pointer(&dm[0]))) //nolint:errcheck // scaled to fit instead
}

// validated has the printer's driver bring its private settings in dm into
// line with the public ones changed; dm itself if it can't.
func (j *printerJob) validated(dm []byte) []byte {
	name, err := syscall.UTF16PtrFromString(j.printer)
	if err != nil {
		return dm
	}
	var h uintptr
	if r, _, _ := openPrinter.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&h)), 0); r == 0 {
		return dm
	}
	defer closePrinter.Call(h) //nolint:errcheck // nothing to do about it
	size, _, _ := documentProperties.Call(0, h, uintptr(unsafe.Pointer(name)), 0, 0, 0)
	if int32(size) <= 0 {
		return dm
	}
	out := make([]byte, max(int(int32(size)), len(dm)))
	const inBuffer, outBuffer = 8, 2 // DM_IN_BUFFER, DM_OUT_BUFFER
	const idOK = 1
	r, _, _ := documentProperties.Call(0, h, uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(&out[0])), uintptr(unsafe.Pointer(&dm[0])), inBuffer|outBuffer)
	if int32(r) != idOK {
		return dm
	}
	return out
}
