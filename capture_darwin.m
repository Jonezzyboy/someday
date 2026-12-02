#import <Cocoa/Cocoa.h>
#include "capture_darwin.h"

extern char *goCapture(char *title, char *notes, char *kind);

static const CGFloat W = 640, H = 136, FOOT = 44, PAD = 20;
static NSArray<NSString *> *kinds;

// Borderless panels refuse key status by default; the capture panel must take typing.
@interface CapturePanel : NSPanel
@end

@interface Capture : NSObject <NSWindowDelegate>
@property(strong) CapturePanel *panel;
@property(strong) NSTextField *title, *notes, *error;
@property(strong) NSView *footer, *keycap;
@property(strong) NSArray<NSButton *> *pills;
@property NSInteger kind;
- (void)close;
- (void)selectKind:(NSInteger)kind;
@end

static Capture *capture;

@implementation CapturePanel
- (BOOL)canBecomeKeyWindow { return YES; }
- (void)cancelOperation:(id)sender { [capture close]; }

// The panel never activates the app, so the main menu's Edit shortcuts can't be relied on here.
- (BOOL)performKeyEquivalent:(NSEvent *)e {
  NSEventModifierFlags mods = e.modifierFlags & NSEventModifierFlagDeviceIndependentFlagsMask;
  if (mods == (NSEventModifierFlagCommand | NSEventModifierFlagShift) && [e.charactersIgnoringModifiers.lowercaseString isEqualToString:@"z"]) {
    return [NSApp sendAction:@selector(redo:) to:nil from:self];
  }
  if (mods != NSEventModifierFlagCommand) {
    return [super performKeyEquivalent:e];
  }
  NSString *k = e.charactersIgnoringModifiers;
  NSInteger n = [@[@"1", @"2", @"3"] indexOfObject:k];
  if (n != NSNotFound) {
    [capture selectKind:n];
    return YES;
  }
  NSDictionary<NSString *, NSString *> *edit = @{@"x": @"cut:", @"c": @"copy:", @"v": @"paste:", @"a": @"selectAll:", @"z": @"undo:"};
  if (edit[k]) return [NSApp sendAction:NSSelectorFromString(edit[k]) to:nil from:self];
  return [super performKeyEquivalent:e];
}
@end

static NSTextField *field(NSRect frame, CGFloat size, NSString *placeholder) {
  NSTextField *f = [[NSTextField alloc] initWithFrame:frame];
  f.bezeled = NO;
  f.drawsBackground = NO;
  f.focusRingType = NSFocusRingTypeNone;
  f.font = [NSFont systemFontOfSize:size];
  f.placeholderString = placeholder;
  f.usesSingleLineMode = YES;
  f.cell.scrollable = YES;
  return f;
}

static NSTextField *label(NSString *text, CGFloat size, NSFontWeight weight, NSColor *color) {
  NSTextField *l = [NSTextField labelWithString:text];
  l.font = [NSFont systemFontOfSize:size weight:weight];
  l.textColor = color;
  return l;
}

// The blur behind the window follows the window's shape, not the layer's corner radius;
// only a mask image rounds it (and the shadow derived from it).
static NSImage *roundedMask(CGFloat r) {
  NSImage *img = [NSImage imageWithSize:NSMakeSize(r * 2 + 1, r * 2 + 1) flipped:NO drawingHandler:^BOOL(NSRect rect) {
    [NSColor.blackColor setFill];
    [[NSBezierPath bezierPathWithRoundedRect:rect xRadius:r yRadius:r] fill];
    return YES;
  }];
  img.capInsets = NSEdgeInsetsMake(r, r, r, r);
  img.resizingMode = NSImageResizingModeStretch;
  return img;
}

// Same hues as the main window's kind tags.
static NSColor *kindColor(NSInteger i) {
  return @[NSColor.systemBlueColor, NSColor.systemGreenColor, NSColor.systemPinkColor][i];
}

@implementation Capture
- (instancetype)init {
  self = [super init];
  kinds = @[@"app", @"code", @"bug"];

  self.panel = [[CapturePanel alloc] initWithContentRect:NSMakeRect(0, 0, W, H)
                                               styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
                                                 backing:NSBackingStoreBuffered
                                                   defer:YES];
  self.panel.opaque = NO;
  self.panel.backgroundColor = NSColor.clearColor;
  self.panel.hasShadow = YES;
  self.panel.level = NSStatusWindowLevel;
  self.panel.hidesOnDeactivate = NO;
  self.panel.releasedWhenClosed = NO;
  self.panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorTransient;
  self.panel.delegate = self;

  NSVisualEffectView *bg = [[NSVisualEffectView alloc] initWithFrame:NSMakeRect(0, 0, W, H)];
  bg.material = NSVisualEffectMaterialPopover;
  bg.blendingMode = NSVisualEffectBlendingModeBehindWindow;
  bg.state = NSVisualEffectStateActive;
  bg.maskImage = roundedMask(16);
  bg.wantsLayer = YES;
  bg.layer.cornerRadius = 16;
  bg.layer.masksToBounds = YES;
  self.panel.contentView = bg;

  self.title = field(NSMakeRect(PAD, H - 18 - 30, W - 2 * PAD, 30), 22, @"Idea, snippet or bug…");
  self.notes = field(NSMakeRect(PAD, FOOT + 12, W - 2 * PAD, 20), 14, @"Add notes");
  self.notes.textColor = NSColor.secondaryLabelColor;
  for (NSTextField *f in @[self.title, self.notes]) {
    f.target = self;
    f.action = @selector(submit:);
    [bg addSubview:f];
  }
  self.title.nextKeyView = self.notes;
  self.notes.nextKeyView = self.title;

  self.footer = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, W, FOOT)];
  self.footer.wantsLayer = YES;
  [bg addSubview:self.footer];
  NSBox *rule = [[NSBox alloc] initWithFrame:NSMakeRect(0, FOOT, W, 1)];
  rule.boxType = NSBoxSeparator;
  [bg addSubview:rule];

  NSMutableArray *pills = [NSMutableArray array];
  CGFloat x = 12;
  for (NSInteger i = 0; i < 3; i++) {
    NSButton *b = [NSButton buttonWithTitle:kinds[i] target:self action:@selector(pick:)];
    b.bordered = NO;
    b.tag = i;
    b.refusesFirstResponder = YES;
    b.toolTip = [NSString stringWithFormat:@"⌘%ld", (long)i + 1];
    b.wantsLayer = YES;
    b.layer.cornerRadius = 6;
    b.font = [NSFont systemFontOfSize:12.5 weight:NSFontWeightMedium];
    [b sizeToFit];
    b.frame = NSMakeRect(x, 10, NSWidth(b.frame) + 20, 24);
    x += NSWidth(b.frame) + 4;
    [self.footer addSubview:b];
    [pills addObject:b];
  }
  self.pills = pills;

  // A label's own layer can't centre its glyph vertically, so the cap is a plain view with the glyph centred in it.
  self.keycap = [[NSView alloc] initWithFrame:NSMakeRect(W - 16 - 24, 12, 24, 20)];
  self.keycap.wantsLayer = YES;
  self.keycap.layer.cornerRadius = 5;
  NSTextField *glyph = label(@"↩", 12, NSFontWeightSemibold, NSColor.secondaryLabelColor);
  [glyph sizeToFit];
  [glyph setFrameOrigin:NSMakePoint(round((24 - NSWidth(glyph.frame)) / 2), round((20 - NSHeight(glyph.frame)) / 2))];
  [self.keycap addSubview:glyph];
  [self.footer addSubview:self.keycap];

  NSTextField *save = label(@"Save", 12.5, NSFontWeightMedium, NSColor.secondaryLabelColor);
  [save sizeToFit];
  save.frame = NSMakeRect(NSMinX(self.keycap.frame) - 8 - NSWidth(save.frame), 14, NSWidth(save.frame), 17);
  [self.footer addSubview:save];

  self.error = label(@"", 12.5, NSFontWeightRegular, NSColor.systemRedColor);
  self.error.alignment = NSTextAlignmentRight;
  self.error.frame = NSMakeRect(x + 12, 14, NSMinX(save.frame) - 16 - (x + 12), 17);
  [self.footer addSubview:self.error];

  [self selectKind:0];
  return self;
}

// CGColors don't follow appearance changes, so resolve them against the panel's current one.
- (void)restyle {
  if (@available(macOS 11, *)) {
    [self.panel.effectiveAppearance performAsCurrentDrawingAppearance:^{ [self applyStyle]; }];
  } else {
    [self applyStyle];
  }
}

- (void)applyStyle {
  self.footer.layer.backgroundColor = [NSColor.labelColor colorWithAlphaComponent:0.04].CGColor;
  self.keycap.layer.backgroundColor = [NSColor.labelColor colorWithAlphaComponent:0.1].CGColor;
  for (NSButton *b in self.pills) {
    BOOL on = b.tag == self.kind;
    NSColor *tint = kindColor(b.tag);
    // Solid fill: a translucent tint washes out against the vibrancy over light backdrops.
    b.layer.backgroundColor = on ? tint.CGColor : NSColor.clearColor.CGColor;
    b.attributedTitle = [[NSAttributedString alloc] initWithString:kinds[b.tag] attributes:@{
      NSFontAttributeName: b.font,
      NSForegroundColorAttributeName: on ? NSColor.whiteColor : NSColor.secondaryLabelColor,
    }];
  }
}

- (void)selectKind:(NSInteger)kind {
  self.kind = kind;
  [self restyle];
}

- (void)pick:(NSButton *)sender {
  [self selectKind:sender.tag];
}

- (void)show {
  // Showing a window in an app hidden with ⌘H unhides it and brings the main window back;
  // put the main window away first so only the panel appears. Dock click or Show Someday reopens it.
  if (NSApp.isHidden) {
    Class wailsWindow = NSClassFromString(@"WailsWindow");
    for (NSWindow *w in NSApp.windows) {
      if (wailsWindow && [w isKindOfClass:wailsWindow]) [w orderOut:nil];
    }
    [NSApp unhideWithoutActivation];
  }
  NSRect vf = NSScreen.mainScreen.visibleFrame;
  [self.panel setFrameOrigin:NSMakePoint(NSMidX(vf) - W / 2, NSMinY(vf) + NSHeight(vf) * 0.72 - H / 2)];
  self.error.stringValue = @"";
  [self restyle];
  [self.panel makeKeyAndOrderFront:nil];
  [self.panel makeFirstResponder:self.title];
  [self.panel invalidateShadow];
}

// Keeps whatever was typed, so an accidental dismiss doesn't lose the draft.
- (void)close { [self.panel orderOut:nil]; }

- (void)windowDidResignKey:(NSNotification *)n { [self close]; }

- (void)submit:(id)sender {
  NSString *title = [self.title.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
  if (title.length == 0) {
    self.error.stringValue = @"Give it a title first";
    [self.panel makeFirstResponder:self.title];
    return;
  }
  char *err = goCapture((char *)title.UTF8String, (char *)self.notes.stringValue.UTF8String, (char *)kinds[self.kind].UTF8String);
  if (err) {
    self.error.stringValue = [NSString stringWithUTF8String:err];
    free(err);
    return;
  }
  self.title.stringValue = @"";
  self.notes.stringValue = @"";
  [self close];
}
@end

// Built up front so the first ⌥Space shows instantly.
void captureInit(void) {
  capture = [Capture new];
}

void captureShow(void) {
  [capture show];
}

void captureToggle(void) {
  capture.panel.isKeyWindow ? [capture close] : [capture show];
}
