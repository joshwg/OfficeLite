// The window icon on X11: Gio sets the window's class but not its icon, so
// XFCE's panel and the window switchers would show a generic one.
// GNOME on Wayland finds the icon through the installed .desktop file
// instead (officelite.sh --install), by the app ID.

//go:build linux && !android && !nox11

package gui

/*
#cgo LDFLAGS: -lX11
#include <stdlib.h>
#include <X11/Xlib.h>
#include <X11/Xatom.h>

// set_icon puts the _NET_WM_ICON property on the window, over a connection
// of its own: the property lives in the server, and Gio's connection is
// busy with its event loop. Returns 0 if the display can't be opened.
static int set_icon(unsigned long win, unsigned long *data, int n) {
	Display *dpy = XOpenDisplay(NULL);
	if (dpy == NULL) {
		return 0;
	}
	Atom icon = XInternAtom(dpy, "_NET_WM_ICON", False);
	XChangeProperty(dpy, (Window)win, icon, XA_CARDINAL, 32, PropModeReplace,
		(unsigned char *)data, n);
	XFlush(dpy);
	XCloseDisplay(dpy);
	return 1;
}
*/
import "C"

import (
	"bytes"
	"image"
	"image/png"
	"sync"
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"
	xdraw "golang.org/x/image/draw"
)

// iconSizes are the sizes in the property, so the panel and the switchers
// can each take the nearest one rather than shrink 256 pixels down poorly.
var iconSizes = []int{16, 24, 32, 48, 64, 128, 256}

// iconData is the _NET_WM_ICON value, made from AppIcon once: for each
// size its width and height, then its pixels as ARGB, a row at a time.
// Xlib takes format-32 data as C longs, whatever their width.
var iconData = sync.OnceValue(func() []C.ulong {
	src, err := png.Decode(bytes.NewReader(AppIcon))
	if err != nil {
		return nil
	}
	var data []C.ulong
	for _, n := range iconSizes {
		img := image.NewNRGBA(image.Rect(0, 0, n, n))
		xdraw.CatmullRom.Scale(img, img.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		data = append(data, C.ulong(n), C.ulong(n))
		for i := 0; i < len(img.Pix); i += 4 {
			p := img.Pix[i : i+4]
			data = append(data, C.ulong(uint32(p[3])<<24|uint32(p[0])<<16|uint32(p[1])<<8|uint32(p[2])))
		}
	}
	return data
})

// setWindowIcon sets the icon of an X11 window as Gio introduces it.
func setWindowIcon(e event.Event) {
	v, ok := e.(app.X11ViewEvent)
	if !ok || !v.Valid() || len(AppIcon) == 0 {
		return
	}
	data := iconData()
	if len(data) == 0 {
		return
	}
	p := C.malloc(C.size_t(len(data)) * C.size_t(unsafe.Sizeof(C.ulong(0))))
	defer C.free(p)
	copy(unsafe.Slice((*C.ulong)(p), len(data)), data)
	C.set_icon(C.ulong(v.Window), (*C.ulong)(p), C.int(len(data)))
}
