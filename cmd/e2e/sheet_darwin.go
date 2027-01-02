package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#import <objc/runtime.h>
#include <stdbool.h>
#import <WebKit/WebKit.h>
#import <Cocoa/Cocoa.h>
#include <dlfcn.h>
static void fields(NSView *v, NSMutableArray *to) {
  if ([v isKindOfClass:NSTextField.class] && ((NSTextField *)v).editable) [to addObject:v];
  for (NSView *k in v.subviews) fields(k, to);
}
static NSWindow *sheet(void) {
  for (NSWindow *w in NSApp.windows) if (w.attachedSheet) return w.attachedSheet;
  return nil;
}
// Fills the open sheet as a password manager would, takes its picture and presses Return.
static int fillSheet(const char *user, const char *pass, const char *pic) {
  __block int n = -1;
  NSString *u = @(user), *p = @(pass), *f = @(pic);
  dispatch_sync(dispatch_get_main_queue(), ^{
    NSWindow *w = sheet();
    if (!w) return;
    NSMutableArray<NSTextField *> *l = [NSMutableArray new];
    fields(w.contentView, l);
    n = (int)l.count;
    for (NSTextField *t in l) t.stringValue = [t isKindOfClass:NSSecureTextField.class] ? p : u;
    NSView *v = w.contentView;
    NSBitmapImageRep *r = [v bitmapImageRepForCachingDisplayInRect:v.bounds];
    [v cacheDisplayInRect:v.bounds toBitmapImageRep:r];
    [[r representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:f atomically:YES];
    [NSApp endSheet:w returnCode:NSAlertFirstButtonReturn];
  });
  return n;
}
// Each run starts with the window at its first size, whatever earlier runs or the ones beside
// it saved.
static void steady(void) {
  NSUserDefaults *d = NSUserDefaults.standardUserDefaults;
  NSMutableDictionary *a = [[d volatileDomainForName:NSArgumentDomain] mutableCopy] ?: [NSMutableDictionary new];
  a[@"NSWindow Frame main"] = @"";
  [d removeVolatileDomainForName:NSArgumentDomain];
  [d setVolatileDomain:a forName:NSArgumentDomain];
}

// WebKit stops animations and slows timers in a window that others cover. The tests go on
// beside whatever else is on the screen, so their pages count as visible. Only the test
// program does this.
@interface WKWebView (Covered)
- (void)_setWindowOcclusionDetectionEnabled:(BOOL)on;
@end
static IMP firstInit;
static id initSeen(id me, SEL s, NSRect f, WKWebViewConfiguration *c) {
  WKWebView *v = ((id (*)(id, SEL, NSRect, id))firstInit)(me, s, f, c);
  if ([v respondsToSelector:@selector(_setWindowOcclusionDetectionEnabled:)]) [v _setWindowOcclusionDetectionEnabled:NO];
  return v;
}
static void stayVisible(void) {
  firstInit = method_setImplementation(class_getInstanceMethod(WKWebView.class, @selector(initWithFrame:configuration:)), (IMP)initSeen);
}

// A plain window over the browser's own, which is otherwise kept in front of other programs.
static void cover(bool on) {
  dispatch_sync(dispatch_get_main_queue(), ^{
    static NSWindow *lid;
    [lid orderOut:nil]; lid = nil;
    for (NSWindow *w in NSApp.windows) if (w.visible) { w.level = NSFloatingWindowLevel; [w orderFrontRegardless]; }
    if (!on) return;
    NSRect f = NSZeroRect;
    for (NSWindow *w in NSApp.windows) if (w.visible) f = NSUnionRect(f, w.frame);
    lid = [[NSWindow alloc] initWithContentRect:NSInsetRect(f, -20, -20) styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
    lid.releasedWhenClosed = NO; lid.opaque = YES; lid.backgroundColor = NSColor.darkGrayColor; lid.level = NSFloatingWindowLevel + 1;
    [lid orderFrontRegardless];
  });
}
// toFront makes the window the one in use, and tells whether it was.
static int toFront(void) {
  __block int was = 0;
  dispatch_sync(dispatch_get_main_queue(), ^{
    was = NSApp.active && NSApp.keyWindow != nil;
    if (was) return;
    [NSApp activateIgnoringOtherApps:YES];
    for (NSWindow *w in NSApp.orderedWindows) if (w.canBecomeKeyWindow && w.visible) { [w makeKeyAndOrderFront:nil]; break; }
  });
  return was;
}
// muted counts the pages that WebKit keeps silent.
static int mutedIn(NSView *v) {
  int n = 0;
  if ([v isKindOfClass:NSClassFromString(@"WKWebView")] && [v respondsToSelector:NSSelectorFromString(@"_mediaMutedState")])
    n += ([[v valueForKey:@"_mediaMutedState"] intValue] & 1);
  for (NSView *s in v.subviews) n += mutedIn(s);
  return n;
}
static int muted(void) {
  __block int n = 0;
  dispatch_sync(dispatch_get_main_queue(), ^{ for (NSWindow *w in NSApp.windows) n += mutedIn(w.contentView); });
  return n;
}
// picture takes the front window of this program as it is on the screen, pages and all.
static void picture(const char *to) {
  NSString *f = @(to);
  dispatch_sync(dispatch_get_main_queue(), ^{
    CGImageRef (*take)(CGRect, uint32_t, uint32_t, uint32_t) = dlsym(RTLD_DEFAULT, "CGWindowListCreateImage");
    NSWindow *w = NSApp.keyWindow;
    if (!take || !w) return;
    CGImageRef i = take(CGRectNull, kCGWindowListOptionIncludingWindow, (uint32_t)w.windowNumber, kCGWindowImageBoundsIgnoreFraming);
    if (!i) return;
    [[[[NSBitmapImageRep alloc] initWithCGImage:i] representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:f atomically:YES];
    CGImageRelease(i);
  });
}
*/
import "C"
import "time"
import "os"

func fillSheet(user, pass, pic string) int {
	return int(C.fillSheet(C.CString(user), C.CString(pass), C.CString(pic)))
}

func steady() {
	C.steady()
	if os.Getenv("KC_PART") != "cover" {
		C.stayVisible()
	}
}

func cover(on bool) { C.cover(C.bool(on)) }

// toFront makes the window the one in use, and tells whether it was.
func toFront() bool { return C.toFront() != 0 }

// muted counts the pages that WebKit keeps silent.
func muted() int { return int(C.muted()) }

// picture takes the front window of this program, as it is on the screen.
func picture(to string) { C.picture(C.CString(to)) }

// ahead waits until the window is in front; the other test windows get there now and then.
func ahead() {
	for range 10 {
		if toFront() {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}
