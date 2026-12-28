//go:build darwin && !ios

// Ctrl+Tab and Option+Tab type a tab character on a Mac too (Cmd+Tab is
// the system's application switcher). Gio never delivers them: it leaves
// Tab to AppKit's text commands, and AppKit has none for Tab with Control
// or Option, so the key is lost. A local event monitor sees the key first
// and asks the focused window for the tab instead (gui.RequestLiteralTab).

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

void officeliteLiteralTab(void);

static void installLiteralTab(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *e) {
			NSEventModifierFlags f = [e modifierFlags] & NSEventModifierFlagDeviceIndependentFlagsMask;
			if ([e keyCode] == 48 && (f & (NSEventModifierFlagControl | NSEventModifierFlagOption)) &&
				!(f & (NSEventModifierFlagCommand | NSEventModifierFlagShift))) {
				officeliteLiteralTab();
				return nil;
			}
			return e;
		}];
	});
}
*/
import "C"

import "officelite/common/gui"

// officeliteLiteralTab runs on AppKit's main thread, inside the event
// monitor: it hands the request to a goroutine and returns, because
// waking the windows waits for that same thread (calling it here froze
// the program at the first Ctrl+Tab, 2026-12-28).
//
//export officeliteLiteralTab
func officeliteLiteralTab() { go gui.RequestLiteralTab() }

// handleLiteralTab installs the monitor once the run loop is going.
func handleLiteralTab() { C.installLiteralTab() }
