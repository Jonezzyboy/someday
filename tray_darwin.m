#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#import <objc/runtime.h>
#include "tray_darwin.h"
#include "capture_darwin.h"

extern void goTrayAction(int action, char *ideaID);

@interface SomedayTray : NSObject
@property(strong) NSStatusItem *item;
@end

@implementation SomedayTray
- (void)capture:(id)sender { captureShow(); }
- (void)show:(id)sender { goTrayAction(TrayShow, ""); }
- (void)quit:(id)sender { goTrayAction(TrayQuit, ""); }
- (void)openIdea:(NSMenuItem *)sender { goTrayAction(TrayOpenIdea, (char *)[sender.representedObject UTF8String]); }
@end

static SomedayTray *tray;

static OSStatus onHotKey(EventHandlerCallRef next, EventRef event, void *data) {
  captureToggle();
  return noErr;
}

static BOOL onReopen(id self, SEL _cmd, NSApplication *app, BOOL hasVisibleWindows) {
  if (!hasVisibleWindows) goTrayAction(TrayShow, "");
  return YES;
}

// Wails' hide-on-close hides the whole app, and showing the capture panel in a hidden app
// unhides it, dragging the main window forward. Close just the window instead.
static BOOL closeWindowOnly(id self, SEL _cmd, NSWindow *sender) {
  [sender orderOut:nil];
  [NSApp deactivate];
  return NO;
}

static NSMenuItem *menuItem(NSString *title, SEL action, NSString *key, NSEventModifierFlags mods) {
  NSMenuItem *m = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:key];
  m.keyEquivalentModifierMask = mods;
  m.target = tray;
  return m;
}

void trayInit(void *png, int len) {
  NSData *data = [NSData dataWithBytes:png length:len];
  free(png);
  dispatch_async(dispatch_get_main_queue(), ^{
    tray = [SomedayTray new];
    captureInit();
    tray.item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
    NSImage *img = [[NSImage alloc] initWithData:data];
    img.size = NSMakeSize(18, 18);
    img.template = YES;
    tray.item.button.image = img;
    tray.item.button.toolTip = @"Someday";

    // Wails v2 doesn't reshow a hidden window on Dock click; graft the delegate method on.
    Class cls = [[NSApp delegate] class];
    if (cls) class_addMethod(cls, @selector(applicationShouldHandleReopen:hasVisibleWindows:), (IMP)onReopen, "B@:@B");
    Class wailsDelegate = NSClassFromString(@"WindowDelegate");
    if (wailsDelegate) class_replaceMethod(wailsDelegate, @selector(windowShouldClose:), (IMP)closeWindowOnly, "B@:@");

    // Reopen only fires for Dock clicks, so ⌘Tab to an app whose window was closed would show nothing.
    [NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidBecomeActiveNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
      Class wailsWindow = NSClassFromString(@"WailsWindow");
      for (NSWindow *w in NSApp.windows) {
        if (wailsWindow && [w isKindOfClass:wailsWindow] && w.isVisible) return;
      }
      goTrayAction(TrayShow, "");
    }];

    EventTypeSpec spec = {kEventClassKeyboard, kEventHotKeyPressed};
    InstallApplicationEventHandler(&onHotKey, 1, &spec, NULL, NULL);
    EventHotKeyID hid = {'smdy', 1};
    EventHotKeyRef ref;
    OSStatus err = RegisterEventHotKey(kVK_Space, optionKey, hid, GetApplicationEventTarget(), 0, &ref);
    if (err != noErr) NSLog(@"Someday: ⌥Space hotkey unavailable (%d)", (int)err);
  });
  traySetIdeas(strdup(""));
}

// lines: "id\ttitle\n" for each recent idea.
void traySetIdeas(char *lines) {
  NSString *s = [NSString stringWithUTF8String:lines];
  free(lines);
  dispatch_async(dispatch_get_main_queue(), ^{
    if (!tray) return;
    NSMenu *menu = [NSMenu new];
    [menu addItem:menuItem(@"New Idea…", @selector(capture:), @" ", NSEventModifierFlagOption)];
    [menu addItem:menuItem(@"Show Someday", @selector(show:), @"", 0)];
    NSArray *rows = [s componentsSeparatedByString:@"\n"];
    BOOL header = NO;
    for (NSString *row in rows) {
      NSArray *parts = [row componentsSeparatedByString:@"\t"];
      if (parts.count != 2) continue;
      if (!header) {
        [menu addItem:[NSMenuItem separatorItem]];
        NSMenuItem *h = [[NSMenuItem alloc] initWithTitle:@"Recent" action:nil keyEquivalent:@""];
        h.enabled = NO;
        [menu addItem:h];
        header = YES;
      }
      NSMenuItem *m = menuItem(parts[1], @selector(openIdea:), @"", 0);
      m.representedObject = parts[0];
      [menu addItem:m];
    }
    [menu addItem:[NSMenuItem separatorItem]];
    [menu addItem:menuItem(@"Quit Someday", @selector(quit:), @"q", NSEventModifierFlagCommand)];
    tray.item.menu = menu;
  });
}
