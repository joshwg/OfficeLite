//go:build darwin && !ios

// On a Mac, Quit (Cmd-Q, the application menu, logout and shutdown) asks
// the application delegate whether the program may end. Gio's delegate
// gives no answer, so AppKit ended the process at once and no window was
// asked about unsaved changes (2026-12-22). handleQuit adds the answer:
// not yet. It asks every window to close instead, which shows each
// window's own Save / Don't Save / Cancel prompt for unsaved changes; the
// program then ends as it always does when its last window has closed
// (main.go). Cancel in a prompt leaves that window open, so the quit stops
// there, as in Word.

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#import <objc/runtime.h>

void officeliteQuitRequested(void);

static NSApplicationTerminateReply officeliteShouldTerminate(id self, SEL cmd, NSApplication *sender) {
	officeliteQuitRequested();
	return NSTerminateCancel;
}

// installQuitHandler gives the application delegate an
// applicationShouldTerminate: once the run loop is going: Gio sets its
// delegate just before it starts the loop. The delegate is then set
// again, so that AppKit, which may note what a delegate answers when it
// is set, sees the new method.
static void installQuitHandler(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		id del = [NSApp delegate];
		if (del == nil) {
			return;
		}
		class_replaceMethod([del class], @selector(applicationShouldTerminate:), (IMP)officeliteShouldTerminate, "Q@:@");
		[NSApp setDelegate:nil];
		[NSApp setDelegate:del];
	});
}
// wakeApp posts AppKit an event that does nothing. Gio reports a window
// closed (DestroyEvent) when its view is freed, which AppKit does as its
// event loop turns; a close asked for from outside an event (the quit
// handler's) is otherwise left pending until the user next moves the
// mouse or presses a key, and the program waits for it.
static void wakeApp(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
			modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
		[NSApp postEvent:e atStart:NO];
	});
}
*/
import "C"

// onQuit is what Quit does, set by handleQuit before any window starts.
var onQuit func()

// officeliteQuitRequested is called by AppKit, on its main thread, when
// the user quits. Closing a window waits for that thread, so the windows
// are asked from a goroutine of their own.
//
//export officeliteQuitRequested
func officeliteQuitRequested() {
	if q := onQuit; q != nil {
		go func() {
			q()
			C.wakeApp()
		}()
	}
}

// handleQuit makes Quit call quit instead of ending the program.
func handleQuit(quit func()) {
	onQuit = quit
	C.installQuitHandler()
}
