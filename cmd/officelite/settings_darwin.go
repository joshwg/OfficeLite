//go:build darwin && !ios

// "Settings…" (Cmd+,) in the Mac's application menu, where every Mac
// application has it. Gio builds that menu with only Hide and Quit, so
// the item is added above them. It opens the settings in the window last
// used (gui.RequestSettings) and is grayed while there is none, as when
// only the start window is up.

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

void officeliteSettings(void);
int officeliteCanShowSettings(void);

@interface OfficeLiteSettingsTarget : NSObject
@end

@implementation OfficeLiteSettingsTarget
- (void)showSettings:(id)sender {
	officeliteSettings();
}
- (BOOL)validateMenuItem:(NSMenuItem *)item {
	return officeliteCanShowSettings() ? YES : NO;
}
@end

// A menu item doesn't keep its target alive; this does.
static OfficeLiteSettingsTarget *settingsTarget;

static void installSettingsMenu(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMenu *menu = [[[NSApp mainMenu] itemAtIndex:0] submenu];
		if (menu == nil) {
			return;
		}
		settingsTarget = [[OfficeLiteSettingsTarget alloc] init];
		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:@"Settings…"
			action:@selector(showSettings:) keyEquivalent:@","];
		[item setTarget:settingsTarget];
		[menu insertItem:item atIndex:0];
		[menu insertItem:[NSMenuItem separatorItem] atIndex:1];
	});
}
*/
import "C"

import "officelite/common/gui"

// officeliteSettings runs on AppKit's main thread. Waking a window waits
// for that thread, so it is done from a goroutine (literaltab_darwin.go).
//
//export officeliteSettings
func officeliteSettings() { go gui.RequestSettings() }

// officeliteCanShowSettings is 1 when a window can show the settings.
//
//export officeliteCanShowSettings
func officeliteCanShowSettings() C.int {
	if gui.CanShowSettings() {
		return 1
	}
	return 0
}

// handleSettingsMenu adds the item once the run loop is going, when Gio
// has made the menu.
func handleSettingsMenu() { C.installSettingsMenu() }
