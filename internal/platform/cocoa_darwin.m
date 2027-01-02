#import <EventKit/EventKit.h>
#import <AVFoundation/AVFoundation.h>
#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <WebKit/WebKit.h>
#import <PDFKit/PDFKit.h>
#import <Vision/Vision.h>
#import <objc/runtime.h>
#include "cocoa.h"

extern void kcEvent(char *kind, int tab, char *data);
extern void kcReply(int token, char *val, char *err);

static NSString *S(const char *c) { return c ? ([NSString stringWithUTF8String:c] ?: @"") : @""; }
static void emit(const char *kind, int tab, NSString *d) { kcEvent((char *)kind, tab, (char *)(d ?: @"").UTF8String); }
static NSString *J(id o) {
  NSData *d = [NSJSONSerialization dataWithJSONObject:o options:NSJSONWritingFragmentsAllowed error:nil];
  return d ? [[NSString alloc] initWithData:d encoding:NSUTF8StringEncoding] : @"null";
}
static void emitJ(const char *kind, int tab, id o) { emit(kind, tab, J(o)); }
static void reply(int token, NSString *v, NSString *err) {
  kcReply(token, (char *)(v ?: @"").UTF8String, err ? (char *)err.UTF8String : NULL);
}
static void onMain(dispatch_block_t b) { dispatch_async(dispatch_get_main_queue(), b); }

@class Tab;
static NSMutableDictionary<NSNumber *, Tab *> *tabs;
static NSMutableDictionary<NSNumber *, WKWebsiteDataStore *> *stores;
static NSMutableDictionary<NSNumber *, id> *naps; // where sleeping tabs were
static NSString *pageJS, *rulesJSON, *uiHTML;
static WKContentRuleList *ruleList;
static NSMutableDictionary<NSString *, WKContentRuleList *> *extraRules; // by name
// Questions the browser answers: may this page open, is this download safe.
static NSMutableDictionary<NSNumber *, void (^)(NSString *)> *questions;
static int nextQuestion = 1;
static void ask(const char *kind, int tab, NSDictionary *about, void (^then)(NSString *)) {
  int q = nextQuestion++;
  questions[@(q)] = then;
  NSMutableDictionary *d = [about mutableCopy];
  d[@"id"] = @(q);
  emitJ(kind, tab, d);
}
static WKContentWorld *world;
static BOOL kcFilming(void);
static int busyJobs; // the browser is saving or downloading
static int nextPopup = 1000000;
static NSEvent *lastDown;

// One browser window: the trusted UI, and above it the stage that holds its pages.
@interface Win : NSObject <NSWindowDelegate, WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate>
@property int ident;
@property(strong) NSWindow *win;
@property(strong) WKWebView *ui;
@property(strong) NSView *stage;
@property(strong) NSMutableDictionary<NSNumber *, NSValue *> *places; // the tabs on screen, in fractions of the stage
@property double gap;
@property int front;    // the tab in use
@property NSRect hole; // of a light one, which takes only its own clicks
@property NSRect menu, note; // what shows through the page
@property int side, notes;
@property double tail;
@property BOOL noteGoing;
@property BOOL popover; // the UI shows through part of the page and takes its clicks
@property NSEdgeInsets insets;
@property BOOL loaded;
- (void)tellTyping;
@end
static NSMutableDictionary<NSNumber *, Win *> *wins;
static void nameWindows(void);
static Win *winOf(NSWindow *w) { return [w.delegate isKindOfClass:Win.class] ? (Win *)w.delegate : nil; }
static Win *keyWin(void) { // the window in use
  Win *w = winOf(NSApp.keyWindow) ?: winOf(NSApp.mainWindow);
  if (w) return w;
  for (NSWindow *o in NSApp.orderedWindows)
    if ((w = winOf(o))) return w;
  return wins.allValues.firstObject;
}

// ---- views ----------------------------------------------------------------

@interface Root : NSView
@property(weak) Win *w;
@end
@implementation Root
- (BOOL)isFlipped { return YES; }
- (void)layout {
  [super layout];
  NSSize s = self.bounds.size;
  NSEdgeInsets insets = self.w.insets;
  self.w.ui.frame = self.bounds;
  self.w.stage.frame = NSMakeRect(insets.left, insets.top, MAX(0, s.width - insets.left - insets.right),
                           MAX(0, s.height - insets.top - insets.bottom));
}
@end

static void placeTabs(Win *w);
@interface Stage : NSView
@property(weak) Win *w;
@end
@implementation Stage
- (BOOL)isFlipped { return YES; }
- (NSView *)hitTest:(NSPoint)p { // only swallow events when a page is showing
  if (self.w.popover) return nil;
  if (!NSIsEmptyRect(self.w.hole) && NSPointInRect([self convertPoint:p fromView:self.superview], self.w.hole)) return nil;
  if (!self.w.noteGoing && NSPointInRect([self convertPoint:p fromView:self.superview], self.w.note)) return nil;
  NSView *v = [super hitTest:p];
  return v == self ? nil : v;
}
- (void)layout {
  [super layout];
  placeTabs(self.w);
}
@end

// Rim draws a shadow inside the edge of the page, as if it were set into the window.
// It lies over the page views and lets every click through.
@interface Rim : NSView
@end
@implementation Rim
- (BOOL)isFlipped { return YES; }
- (NSView *)hitTest:(NSPoint)p { return nil; }
- (void)layout {
  [super layout];
  [CATransaction begin];
  CATransaction.disableActions = YES;
  CGRect b = self.bounds;
  const struct { CGFloat y, blur; float dark; } edges[] = {{3, 5, 0.42}, {0.5, 1.5, 0.4}};
  for (int i = 0; i < 2; i++) {
    if ((int)self.layer.sublayers.count <= i) [self.layer addSublayer:[CAShapeLayer layer]];
    CAShapeLayer *l = (CAShapeLayer *)self.layer.sublayers[i];
    // A frame just outside the page, whose shadow falls inwards.
    CGMutablePathRef p = CGPathCreateMutable();
    CGPathAddRect(p, NULL, CGRectInset(b, -30, -30));
    if (b.size.width > 20 && b.size.height > 20) CGPathAddRoundedRect(p, NULL, b, 10, 10);
    l.frame = b;
    l.path = p;
    l.fillRule = kCAFillRuleEvenOdd;
    l.shadowColor = NSColor.blackColor.CGColor;
    l.shadowOffset = CGSizeMake(0, edges[i].y);
    l.shadowRadius = edges[i].blur / 2;
    l.shadowOpacity = edges[i].dark;
    CGPathRelease(p);
  }
  [CATransaction commit];
}
@end

// ---- tab -------------------------------------------------------------------

@interface Tab : NSObject <WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, WKDownloadDelegate>
@property int ident;
@property int container;
@property(strong) WKWebView *wv;
@property(strong) NSView *pane; // holds the page and the shadow over its edge
@property(strong) NSMutableDictionary<NSNumber *, WKFrameInfo *> *frames;
@property int nextFrame;
@property(strong) NSURL *shown; // address of the document on screen
@property int dialogs;            // this document opened
@property(copy) NSString *mute;   // a site whose messages the user has had enough of
@property NSTimeInterval popped;  // when it last opened a window
@property NSTimeInterval besideAt; // a command-click on something that is not a link
@property BOOL besideFront;
@property CGFloat bar;             // points over the page that belong to the interface
@property BOOL fit, quiet;         // zoomed out to its whole width; without sound
@property CGFloat own;             // the zoom it had before
@property(copy) NSString *without; // blockers the user lifted for this site
@property(strong) WKFrameInfo *clipIn; // where the video is that was right-clicked; nil for the page itself
@property BOOL capture;           // what the page feeds its player is being saved
@property(strong) NSAlert *alert;
@property(strong) NSTextField *field;
@property(copy) void (^finish)(BOOL ok, NSString *text);
@end

// Page adds the AI to the menu that opens on selected text.
@interface Page : WKWebView
@property int ident;
@property(strong) NSDictionary *clip; // the video under the pointer, told just before the menu opens
@property NSTimeInterval clipAt;
@end
static NSString *menuPick; // what a test chooses
static int menuToken;
@implementation Page
- (void)removeIt:(NSMenuItem *)i { emitJ("gone", self.ident, i.representedObject); }
- (void)saveClip:(NSMenuItem *)i { emitJ("clip", self.ident, i.representedObject); }
- (void)askAI:(NSMenuItem *)i { emit("select", self.ident, i.representedObject); }
- (void)willOpenMenu:(NSMenu *)m withEvent:(NSEvent *)e {
  [super willOpenMenu:m withEvent:e];
  [self addClip:m];
  [self addAI:m];
  NSPoint at = [self convertPoint:e.locationInWindow fromView:nil];
  NSMenuItem *off = [[NSMenuItem alloc] initWithTitle:@"Remove This for Good" action:@selector(removeIt:) keyEquivalent:@""];
  off.target = self;
  off.representedObject = @{@"x" : @(at.x / self.pageZoom), @"y" : @((self.isFlipped ? at.y : self.bounds.size.height - at.y) / self.pageZoom)};
  if (m.itemArray.lastObject && !m.itemArray.lastObject.separatorItem) [m addItem:NSMenuItem.separatorItem];
  [m addItem:off];
  if (!menuPick) return;
  NSString *pick = menuPick;
  menuPick = nil;
  NSMenuItem *hit = nil;
  for (NSMenuItem *i in m.itemArray)
    if ([i.title isEqual:pick]) hit = i;
  reply(menuToken, [[m.itemArray valueForKey:@"title"] componentsJoinedByString:@"|"], nil);
  [NSRunLoop.mainRunLoop performInModes:@[ NSEventTrackingRunLoopMode, NSDefaultRunLoopMode ] block:^{
    [m cancelTrackingWithoutAnimation];
    if (hit.enabled) [NSApp sendAction:hit.action to:hit.target from:hit];
  }];
}
// addClip offers to save the video the menu was opened on.
- (void)addClip:(NSMenu *)m {
  NSDictionary *c = self.clip;
  self.clip = nil;
  if (!c || NSProcessInfo.processInfo.systemUptime - self.clipAt > 2) return;
  if ([c[@"pic"] boolValue]) {
    NSMenuItem *i = [[NSMenuItem alloc] initWithTitle:@"Copy Text in Picture" action:@selector(saveClip:) keyEquivalent:@""];
    i.target = self;
    i.representedObject = @{@"ref" : c[@"ref"] ?: @"", @"frame" : c[@"frame"] ?: @0, @"words" : @YES};
    [m insertItem:i atIndex:0];
    return [m insertItem:NSMenuItem.separatorItem atIndex:1];
  }
  for (NSMenuItem *i in m.itemArray)
    if ([i.identifier isEqual:@"WKMenuItemIdentifierDownloadMedia"]) i.hidden = YES; // ours also saves streams
  if ([c[@"locked"] boolValue]) {
    [m insertItem:[[NSMenuItem alloc] initWithTitle:@"This Video Is Protected by the Site" action:nil keyEquivalent:@""] atIndex:0];
  } else {
    int n = 0;
    for (NSArray *x in @[ @[ @"Save Video…", @NO ], @[ @"Save Only Its Sound…", @YES ] ]) {
      NSMenuItem *i = [[NSMenuItem alloc] initWithTitle:x[0] action:@selector(saveClip:) keyEquivalent:@""];
      i.target = self;
      i.representedObject = @{@"ref" : c[@"ref"] ?: @"", @"frame" : c[@"frame"] ?: @0, @"sound" : x[1]};
      [m insertItem:i atIndex:n++];
    }
  }
  [m insertItem:NSMenuItem.separatorItem atIndex:[c[@"locked"] boolValue] ? 1 : 2];
}
- (void)addAI:(NSMenu *)m {
  NSUInteger at = [m.itemArray indexOfObjectPassingTest:^BOOL(NSMenuItem *i, NSUInteger n, BOOL *stop) { return [i.identifier isEqual:@"WKMenuItemIdentifierCopy"]; }];
  if (at == NSNotFound || !m.itemArray[at].enabled) return; // nothing is selected
  NSMenuItem *top = [[NSMenuItem alloc] initWithTitle:@"Ask AI" action:nil keyEquivalent:@""];
  top.submenu = [NSMenu new];
  for (NSArray *x in @[ @[ @"Explain", @"explain" ], @[ @"Translate", @"translate" ], @[ @"Rewrite", @"rewrite" ], @[ @"Ask About This…", @"ask" ] ]) {
    NSMenuItem *i = [top.submenu addItemWithTitle:x[0] action:@selector(askAI:) keyEquivalent:@""];
    i.target = self;
    i.representedObject = x[1];
  }
  [m insertItem:top atIndex:0];
  [m insertItem:NSMenuItem.separatorItem atIndex:1];
}
@end

// Load is one download, listed until the browser quits.
@interface Load : NSObject
@property int ident;
@property(strong) WKDownload *d; // nil once it ended
@property(strong) NSURL *to;
@property(copy) NSString *from;
@property(copy) void (^held)(NSURL *); // starts it, when it is its turn
@property(strong) NSURLRequest *ask;
@property(strong) NSData *rest;  // to go on with after a pause
@property BOOL going, busy; // busy: WebKit is starting or pausing it
@property BOOL wanted; // it should go on, whatever WebKit is doing just now
@property BOOL wrote;  // what is at its place is its own
@property BOOL placed; // WebKit has asked where this go of it belongs; before, nothing is written
@property BOOL parts;  // it came in more than one go
@property int64_t whole; // how large it should be
@property int box;
@property int64_t got, size;
@end
@implementation Load
- (void)tell:(NSString *)state error:(NSString *)e {
  NSProgress *p = self.d.progress;
  if (p && self.going) {
    self.got = p.completedUnitCount;
    self.size = MAX(0, p.totalUnitCount);
  }
  emitJ("download", 0, @{@"id" : @(self.ident), @"name" : self.to.lastPathComponent ?: @"", @"from" : self.from ?: @"", @"state" : state,
                         @"got" : @(self.got), @"size" : @(self.size), @"error" : e ?: @"", @"again" : @([self.ask.HTTPMethod ?: @"" isEqual:@"GET"])});
}
@end
static NSMutableDictionary<NSNumber *, Load *> *loads;
static NSTimer *loadTimer;
static Load *newLoad(NSURL *to, NSString *from) {
  Load *l = [Load new];
  l.ident = (int)loads.count + 1;
  l.to = to;
  l.from = from;
  return loads[@(l.ident)] = l;
}
static BOOL loading(void) {
  for (Load *l in loads.allValues)
    if (l.d) return YES;
  return NO;
}
static void watchLoads(void) {
  if (loadTimer) return;
  loadTimer = [NSTimer scheduledTimerWithTimeInterval:0.25 repeats:YES block:^(NSTimer *t) {
    for (Load *l in loads.allValues)
      if (l.d && l.going) [l tell:@"going" error:nil];
    if (!loading()) {
      [t invalidate];
      loadTimer = nil;
    }
  }];
}

// Parts of WebKit that Safari uses but that are not in its headers. Each is asked for
// before use, so that a version without it only loses the feature.
@interface WKWebpagePreferences (Safari)
- (void)_setNetworkConnectionIntegrityPolicy:(NSUInteger)p;
@end
@interface WKPreferences (Safari)
- (void)_setAllowsPictureInPictureMediaPlayback:(BOOL)on;
@end
@interface WKWebView (Safari)
- (void)_setWindowOcclusionDetectionEnabled:(BOOL)on;
- (BOOL)_isPlayingAudio;
- (void)_setPageMuted:(NSUInteger)what;
@end
static const NSUInteger fingerprintNoise = 1 << 6; // noise in drawings and sound, and no screen size

// The letter under which the user can lift a set of rules for a site; see Answer.
static NSString *letter(NSString *rules) {
  return @{@"ads" : @"a", @"easyads" : @"a", @"easyhide" : @"a", @"bannerblock" : @"c", @"bannerhide" : @"c"}[rules] ?: @"?";
}

static NSArray *watched(void) {
  return @[ @"URL", @"title", @"loading", @"estimatedProgress", @"canGoBack", @"canGoForward", @"hasOnlySecureContent" ];
}

// WebKit stops drawing a page that is covered or on another desktop, and a video then needs a
// second or two to come back. So a page with sound goes on being drawn.
static NSString *const sounding = @"_isPlayingAudio";
static BOOL canKeepDrawing(void) {
  return [WKWebView instancesRespondToSelector:@selector(_isPlayingAudio)] && [WKWebView instancesRespondToSelector:@selector(_setWindowOcclusionDetectionEnabled:)];
}

// The user script handler retains its target; a weak hop lets tabs deallocate.
@interface WeakHandler : NSObject <WKScriptMessageHandler>
@property(weak) id<WKScriptMessageHandler> target;
@end
@implementation WeakHandler
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
  [self.target userContentController:c didReceiveScriptMessage:m];
}
@end

@implementation Tab

- (instancetype)initWithId:(int)i container:(int)c config:(WKWebViewConfiguration *)cfg block:(BOOL)block {
  self = [super init];
  _ident = i;
  _container = c;
  _frames = [NSMutableDictionary new];

  // Popups inherit their opener's controller, so always start from a fresh one.
  WKUserContentController *ucc = [WKUserContentController new];
  WeakHandler *h = [WeakHandler new];
  h.target = self;
  [ucc addScriptMessageHandler:h contentWorld:world name:@"kc"];
  [ucc addUserScript:[[WKUserScript alloc] initWithSource:pageJS
                                            injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                                         forMainFrameOnly:NO
                                           inContentWorld:world]];
  [ucc addUserScript:[[WKUserScript alloc]
                         initWithSource:@"try{Object.defineProperty(Navigator.prototype,'globalPrivacyControl',{get:()=>true,configurable:true})}catch(e){}"
                                         // Sites may not ask to send notifications.
                                         @"try{if(window.Notification){Object.defineProperty(Notification,'permission',{get:()=>'denied'});Notification.requestPermission=f=>{f&&f('denied');return Promise.resolve('denied')}}}catch(e){}"
                                         @"try{if(window.PushManager)PushManager.prototype.subscribe=()=>Promise.reject(new DOMException('Not allowed','NotAllowedError'))}catch(e){}"
                          injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                       forMainFrameOnly:NO
                         inContentWorld:WKContentWorld.pageWorld]];
  if (block && ruleList) [ucc addContentRuleList:ruleList];
  for (NSString *k in extraRules)
    [ucc addContentRuleList:extraRules[k]];
  cfg.userContentController = ucc;

  NSView *stage = keyWin().stage; // moved to the right window when it is shown
  Page *page = [[Page alloc] initWithFrame:stage.bounds configuration:cfg];
  page.ident = i;
  _wv = page;
  _wv.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
  _wv.navigationDelegate = self;
  _wv.UIDelegate = self;
  _wv.allowsBackForwardNavigationGestures = YES;
  _wv.allowsMagnification = YES;
  _wv.allowsLinkPreview = NO; // previews load pages without a click
  if (@available(macOS 13.3, *)) _wv.inspectable = YES;
  _pane = [[NSView alloc] initWithFrame:stage.bounds];
  _pane.wantsLayer = YES;
  _pane.layer.cornerRadius = 10;
  _pane.layer.masksToBounds = YES;
  _pane.hidden = YES;
  Rim *rim = [[Rim alloc] initWithFrame:_pane.bounds];
  rim.wantsLayer = YES;
  rim.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
  _pane.subviews = @[ _wv, rim ];
  [stage addSubview:_pane];
  for (NSString *k in watched()) [_wv addObserver:self forKeyPath:k options:0 context:NULL];
  if (canKeepDrawing()) [_wv addObserver:self forKeyPath:sounding options:0 context:NULL];
  return self;
}

- (void)blockWithout:(NSString *)now {
  NSString *was = _without ?: @"";
  _without = now;
  WKUserContentController *u = _wv.configuration.userContentController;
  for (NSString *k in extraRules)
  {
    BOOL before = [was containsString:letter(k)], off = [now containsString:letter(k)];
    if (off && !before) [u removeContentRuleList:extraRules[k]];
    if (!off && before) [u addContentRuleList:extraRules[k]];
  }
}

// decline says no to the cookie banners it knows, in a frame or the page itself, and takes
// away adverts for other browsers.
- (void)decline:(WKFrameInfo *)f {
  if (_without && ![_without containsString:@"a"]) [_wv evaluateJavaScript:@"__kc.unsell()" inFrame:f inContentWorld:world completionHandler:nil];
  if (!_without || [_without containsString:@"c"]) return;
  [_wv evaluateJavaScript:@"__kc.decline()" inFrame:f inContentWorld:world completionHandler:nil];
}

- (NSWindow *)win { return _wv.window ?: keyWin().win; }

- (void)shutdown {
  for (NSString *k in watched()) [_wv removeObserver:self forKeyPath:k];
  if (canKeepDrawing()) [_wv removeObserver:self forKeyPath:sounding];
  [self endDialog:NO text:nil];
  [_wv stopLoading];
  _wv.navigationDelegate = nil;
  _wv.UIDelegate = nil;
  [_wv.configuration.userContentController removeAllScriptMessageHandlers];
  [_pane removeFromSuperview];
}

static BOOL sameOrigin(NSURL *a, NSURL *b) {
  return a && b && [a.scheme isEqual:b.scheme] && (a.host == b.host || [a.host isEqual:b.host]) && (a.port == b.port || [a.port isEqual:b.port]);
}

- (void)observeValueForKeyPath:(NSString *)k ofObject:(id)o change:(NSDictionary *)c context:(void *)x {
  [self state];
  if (![k isEqual:sounding]) return;
  [_wv _setWindowOcclusionDetectionEnabled:![_wv _isPlayingAudio]];
  // WebKit looks again only when it hears that the window was covered or uncovered.
  if (_wv.window) [NSNotificationCenter.defaultCenter postNotificationName:NSWindowDidChangeOcclusionStateNotification object:_wv.window];
}
- (void)state {
  // WebKit already reports the next address while the old page is still showing, which
  // would let a page pose as another site. Only a commit may change the origin;
  // within one (pushState, #anchors) the address may move freely.
  if (sameOrigin(_wv.URL, _shown)) _shown = _wv.URL;
  emitJ("state", _ident, @{
    @"url" : _shown.absoluteString ?: @"",
    @"title" : _wv.title ?: @"",
    @"loading" : @(_wv.loading),
    @"progress" : @(_wv.estimatedProgress),
    @"back" : @(_wv.canGoBack),
    @"forward" : @(_wv.canGoForward),
    @"secure" : @(_wv.hasOnlySecureContent),
    @"sound" : (canKeepDrawing() && [_wv _isPlayingAudio]) ? @YES : @NO,
  });
}

- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
  if (m.webView != _wv) return;
  if ([m.name isEqual:@"kcPlay"]) {
    if (self.capture && [m.body isKindOfClass:NSDictionary.class]) emit("played", _ident, J(m.body));
    return;
  }
  if ([m.body isEqual:@"skipped"]) return emit("skipped", _ident, @"");
  if ([m.body isEqual:@"signin"]) return emit("signin", _ident, @"");
  if ([m.body isEqual:@"password"]) return emit("signin", _ident, [@"password:" stringByAppendingString:m.frameInfo.securityOrigin.host ?: @""]);
  if ([m.body isKindOfClass:NSString.class] && [m.body hasPrefix:@"float"]) return emit("float", _ident, m.body);
  if ([m.body isEqual:@"pass"] || [m.body isEqual:@"scam"]) return emit([m.body UTF8String], _ident, m.frameInfo.securityOrigin.host ?: @"");
  if ([m.body isKindOfClass:NSString.class] && [m.body hasPrefix:@"sel:"] && m.frameInfo.mainFrame) return emit("picked", _ident, [m.body substringFromIndex:4]);
  if ([m.body isKindOfClass:NSString.class] && [m.body hasPrefix:@"beside:"] && [m.body length] > 7) {
    BOOL front = [m.body characterAtIndex:7] == '1';
    NSString *to = [m.body substringFromIndex:8];
    if (to.length) return emitJ("newtab", _ident, @{@"url" : to, @"front" : @(front)});
    _besideAt = NSProcessInfo.processInfo.systemUptime;
    _besideFront = front;
    return;
  }
  if ([m.body isEqual:@"gave"]) return m.frameInfo.mainFrame ? emit("gave", _ident, @"") : (void)0;
  if ([m.body isKindOfClass:NSString.class] && [m.body hasPrefix:@"clip:"]) {
    NSDictionary *d = [NSJSONSerialization JSONObjectWithData:[[m.body substringFromIndex:5] dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
    if (![d isKindOfClass:NSDictionary.class]) return;
    NSMutableDictionary *c = [d mutableCopy];
    _clipIn = m.frameInfo.mainFrame ? nil : m.frameInfo;
    c[@"frame"] = _clipIn ? @(-1) : @0;
    Page *p = (Page *)_wv;
    p.clip = c;
    p.clipAt = NSProcessInfo.processInfo.systemUptime;
    return;
  }
  if ([m.body isEqual:@"nocopy"]) return emit("nocopy", _ident, @"");
  if (m.frameInfo.mainFrame) return;
  if (_frames.count >= 200) [_frames removeAllObjects];
  _frames[@(++_nextFrame)] = m.frameInfo;
  [self decline:m.frameInfo];
}

// -- navigation

- (void)webView:(WKWebView *)w
    decidePolicyForNavigationAction:(WKNavigationAction *)a
                        preferences:(WKWebpagePreferences *)p
                    decisionHandler:(void (^)(WKNavigationActionPolicy, WKWebpagePreferences *))done {
  NSURL *u = a.request.URL;
  NSString *s = u.scheme.lowercaseString;
  if (@available(macOS 15.2, *)) {
    NSString *h = u.host.lowercaseString ?: @"";
    BOOL local = [h isEqual:@"localhost"] || [h hasSuffix:@".localhost"] || [h hasSuffix:@".local"] || ![h containsString:@"."] ||
                 [h rangeOfString:@"^[0-9.]+$" options:NSRegularExpressionSearch].location != NSNotFound;
    p.preferredHTTPSNavigationPolicy = local ? WKWebpagePreferencesUpgradeToHTTPSPolicyKeepAsRequested
                                             : WKWebpagePreferencesUpgradeToHTTPSPolicyUserMediatedFallbackToHTTP;
  }
  if (a.shouldPerformDownload) return done(WKNavigationActionPolicyDownload, p);
  if ([@[ @"http", @"https", @"about", @"blob", @"data" ] containsObject:s ?: @""]) {
    if (a.navigationType == WKNavigationTypeLinkActivated && (a.modifierFlags & NSEventModifierFlagCommand)) {
      emitJ("newtab", _ident, @{@"url" : u.absoluteString ?: @"", @"front" : @((a.modifierFlags & NSEventModifierFlagShift) != 0)});
      return done(WKNavigationActionPolicyCancel, p);
    }
    if (![s hasPrefix:@"http"] || (a.targetFrame && !a.targetFrame.mainFrame)) return done(WKNavigationActionPolicyAllow, p);
    // A word or picture that a page made into a link by itself.
    if (a.targetFrame && a.navigationType == WKNavigationTypeOther && [a.request.HTTPMethod isEqual:@"GET"] && NSProcessInfo.processInfo.systemUptime - _besideAt < 0.7) {
      _besideAt = 0;
      emitJ("newtab", _ident, @{@"url" : u.absoluteString ?: @"", @"front" : @(_besideFront)});
      return done(WKNavigationActionPolicyCancel, p);
    }
    // The browser checks where every page goes, redirects included.
    return ask("gate", _ident, @{@"url" : u.absoluteString ?: @"", @"from" : a.sourceFrame.securityOrigin.host ?: @"", @"link" : @(a.navigationType == WKNavigationTypeLinkActivated)},
               ^(NSString *no) {
                 if (no.length && ![no hasPrefix:@"~"]) return done(WKNavigationActionPolicyCancel, p);
                 [self blockWithout:no ?: @""];
                 if (![no containsString:@"n"] && [p respondsToSelector:@selector(_setNetworkConnectionIntegrityPolicy:)])
                   [p _setNetworkConnectionIntegrityPolicy:fingerprintNoise];
                 done(WKNavigationActionPolicyAllow, p);
               });
  }
  done(WKNavigationActionPolicyCancel, p);
  if ([s isEqual:@"magnet"]) return emit("magnet", _ident, u.absoluteString ?: @"");
  // Never hand data to another app silently.
  NSURL *app = u ? [NSWorkspace.sharedWorkspace URLForApplicationToOpenURL:u] : nil;
  if (!app || [s isEqual:@"file"] || [s isEqual:@"javascript"]) return;
  NSAlert *al = [NSAlert new];
  al.messageText = [NSString stringWithFormat:@"Open %@?", app.lastPathComponent.stringByDeletingPathExtension];
  al.informativeText = [NSString stringWithFormat:@"%@ wants to open this link in another app:\n%@", w.URL.host ?: @"This page",
                                                  [u.absoluteString substringToIndex:MIN(300, u.absoluteString.length)]];
  [al addButtonWithTitle:@"Cancel"];
  [al addButtonWithTitle:@"Open"];
  [al beginSheetModalForWindow:self.win
             completionHandler:^(NSModalResponse r) {
               if (r == NSAlertSecondButtonReturn) [NSWorkspace.sharedWorkspace openURL:u];
             }];
}

- (void)webView:(WKWebView *)w
    decidePolicyForNavigationResponse:(WKNavigationResponse *)r
                      decisionHandler:(void (^)(WKNavigationResponsePolicy))done {
  NSString *cd = [r.response isKindOfClass:NSHTTPURLResponse.class]
                     ? [(NSHTTPURLResponse *)r.response valueForHTTPHeaderField:@"Content-Disposition"]
                     : nil;
  BOOL attach = [cd.lowercaseString hasPrefix:@"attachment"];
  done(r.canShowMIMEType && !attach ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyDownload);
}

- (void)webView:(WKWebView *)w didCommitNavigation:(WKNavigation *)n {
  [_frames removeAllObjects];
  _shown = w.URL;
  _dialogs = 0;
  if (![_mute isEqual:w.URL.host]) _mute = nil;
  emit("commit", _ident, w.URL.absoluteString);
  [self state];
  [self decline:nil];
}
- (void)fail:(NSError *)e {
  if (e.code == NSURLErrorCancelled || e.code == 102 || e.code == 204) return emit("halt", _ident, @""); // cancelled, became a download, plug-in
  emitJ("fail", _ident, @{
    @"url" : [e.userInfo[NSURLErrorFailingURLErrorKey] absoluteString] ?: @"",
    @"error" : e.localizedDescription ?: @"Unknown error"
  });
}
- (void)webView:(WKWebView *)w didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e { [self fail:e]; }
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)w { emit("crash", _ident, @""); }

- (void)webView:(WKWebView *)w
    didReceiveAuthenticationChallenge:(NSURLAuthenticationChallenge *)c
                    completionHandler:(void (^)(NSURLSessionAuthChallengeDisposition, NSURLCredential *))done {
  NSString *m = c.protectionSpace.authenticationMethod;
  if (![@[ NSURLAuthenticationMethodHTTPBasic, NSURLAuthenticationMethodHTTPDigest ] containsObject:m] || c.previousFailureCount > 2)
    return done(NSURLSessionAuthChallengePerformDefaultHandling, nil);
  NSAlert *al = [NSAlert new];
  al.messageText = [NSString stringWithFormat:@"Sign in to %@", c.protectionSpace.host];
  al.informativeText = c.protectionSpace.receivesCredentialSecurely ? @"" : @"Your password will be sent unencrypted.";
  NSTextField *user = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 30, 260, 24)];
  NSSecureTextField *pass = [[NSSecureTextField alloc] initWithFrame:NSMakeRect(0, 0, 260, 24)];
  user.placeholderString = @"User name";
  pass.placeholderString = @"Password";
  NSView *box = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 260, 54)];
  box.subviews = @[ user, pass ];
  al.accessoryView = box;
  [al addButtonWithTitle:@"Sign In"];
  [al addButtonWithTitle:@"Cancel"];
  [al beginSheetModalForWindow:self.win
             completionHandler:^(NSModalResponse r) {
               if (r != NSAlertFirstButtonReturn) return done(NSURLSessionAuthChallengeCancelAuthenticationChallenge, nil);
               emit("signin", self.ident, @"");
               done(NSURLSessionAuthChallengeUseCredential,
                    [NSURLCredential credentialWithUser:user.stringValue
                                               password:pass.stringValue
                                            persistence:NSURLCredentialPersistenceNone]);
             }];
}

// -- windows, dialogs, permissions

- (WKWebView *)webView:(WKWebView *)w
    createWebViewWithConfiguration:(WKWebViewConfiguration *)cfg
               forNavigationAction:(WKNavigationAction *)a
                    windowFeatures:(WKWindowFeatures *)f {
  BOOL block = ruleList != nil && [objc_getAssociatedObject(w, "block") boolValue];
  NSTimeInterval now = NSProcessInfo.processInfo.systemUptime; // one window for each click
  if (now - _popped < 1) {
    emit("popblock", _ident, w.URL.host ?: @"");
    return nil;
  }
  _popped = now;
  int i = nextPopup++;
  Tab *t = [[Tab alloc] initWithId:i container:_container config:cfg block:block];
  objc_setAssociatedObject(t.wv, "block", @(block), OBJC_ASSOCIATION_RETAIN);
  tabs[@(i)] = t;
  emitJ("popup", i, @{@"opener" : @(_ident), @"container" : @(_container)});
  return t.wv;
}
- (void)webViewDidClose:(WKWebView *)w { emit("closed", _ident, @""); }

- (void)dialog:(NSString *)kind msg:(NSString *)msg def:(NSString *)def frame:(WKFrameInfo *)f done:(void (^)(BOOL, NSString *))done {
  [self endDialog:NO text:nil];
  NSString *host = f.securityOrigin.host.length ? f.securityOrigin.host : @"This page", *site = self.wv.URL.host;
  if (self.mute && [self.mute isEqual:site]) return done(NO, nil);
  NSAlert *al = [NSAlert new];
  if (++self.dialogs > 2) {
    al.showsSuppressionButton = YES;
    al.suppressionButton.title = @"Stop this site from opening more messages";
  }
  al.messageText = [NSString stringWithFormat:@"%@ says", host];
  al.informativeText = msg.length > 2000 ? [msg substringToIndex:2000] : (msg ?: @"");
  [al addButtonWithTitle:@"OK"];
  if (![kind isEqual:@"alert"]) [al addButtonWithTitle:@"Cancel"];
  self.field = nil;
  if ([kind isEqual:@"prompt"]) {
    self.field = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 260, 24)];
    self.field.stringValue = def ?: @"";
    al.accessoryView = self.field;
  }
  self.alert = al;
  self.finish = done;
  emitJ("dialog", _ident, @{@"kind" : kind, @"message" : msg ?: @""});
  __weak Tab *me = self;
  [al beginSheetModalForWindow:self.win
             completionHandler:^(NSModalResponse r) {
               if (al.suppressionButton.state == NSControlStateValueOn) me.mute = site;
               if (me.alert == al) [me endDialog:r == NSAlertFirstButtonReturn text:me.field.stringValue];
             }];
}
- (void)endDialog:(BOOL)ok text:(NSString *)t {
  void (^f)(BOOL, NSString *) = self.finish;
  NSAlert *al = self.alert;
  NSString *val = t ?: self.field.stringValue;
  self.finish = nil;
  self.alert = nil;
  if (al.window.sheetParent) [al.window.sheetParent endSheet:al.window returnCode:NSModalResponseAbort];
  if (f) {
    f(ok, val);
    emit("dialog", _ident, @"");
  }
}
- (void)webView:(WKWebView *)w runJavaScriptAlertPanelWithMessage:(NSString *)m initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(void))done {
  [self dialog:@"alert" msg:m def:nil frame:f done:^(BOOL ok, NSString *t) { done(); }];
}
- (void)webView:(WKWebView *)w runJavaScriptConfirmPanelWithMessage:(NSString *)m initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(BOOL))done {
  [self dialog:@"confirm" msg:m def:nil frame:f done:^(BOOL ok, NSString *t) { done(ok); }];
}
- (void)webView:(WKWebView *)w runJavaScriptTextInputPanelWithPrompt:(NSString *)m defaultText:(NSString *)d initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSString *))done {
  [self dialog:@"prompt" msg:m def:d frame:f done:^(BOOL ok, NSString *t) { done(ok ? (t ?: @"") : nil); }];
}
- (void)webView:(WKWebView *)w runOpenPanelWithParameters:(WKOpenPanelParameters *)p initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSArray<NSURL *> *))done {
  NSOpenPanel *o = [NSOpenPanel openPanel];
  o.allowsMultipleSelection = p.allowsMultipleSelection;
  o.canChooseDirectories = p.allowsDirectories;
  o.message = [NSString stringWithFormat:@"Choose what to share with %@", f.securityOrigin.host];
  int ident = self.ident;
  [o beginSheetModalForWindow:self.win completionHandler:^(NSModalResponse r) {
    if (r == NSModalResponseOK && f.mainFrame) emit("gave", ident, @"");
    done(r == NSModalResponseOK ? o.URLs : nil);
  }];
}
- (void)webView:(WKWebView *)w
    requestMediaCapturePermissionForOrigin:(WKSecurityOrigin *)o
                          initiatedByFrame:(WKFrameInfo *)f
                                      type:(WKMediaCaptureType)t
                           decisionHandler:(void (^)(WKPermissionDecision))done {
  done(WKPermissionDecisionPrompt);
}

// -- downloads: the user picks the destination every time

- (void)webView:(WKWebView *)w navigationAction:(WKNavigationAction *)a didBecomeDownload:(WKDownload *)d { [self track:d]; }
- (void)webView:(WKWebView *)w navigationResponse:(WKNavigationResponse *)r didBecomeDownload:(WKDownload *)d { [self track:d]; }
- (void)track:(WKDownload *)d {
  d.delegate = self;
  Load *l = newLoad(nil, @"");
  l.d = d;
  objc_setAssociatedObject(d, "load", l, OBJC_ASSOCIATION_RETAIN);
  objc_setAssociatedObject(l, "tab", self, OBJC_ASSOCIATION_RETAIN); // outlive the tab until done
}
// macOS checks files marked like this before they first open. The mark does not say
// where the file came from, which would be a trace of browsing.
static void quarantine(NSURL *u) {
  [u setResourceValue:@{(id)kLSQuarantineAgentNameKey : @"Kuwait Cocktail", (id)kLSQuarantineTypeKey : (id)kLSQuarantineTypeWebDownload}
               forKey:NSURLQuarantinePropertiesKey
                error:nil];
}
static void endLoad(WKDownload *d, NSString *state, NSString *error) {
  Load *l = objc_getAssociatedObject(d, "load");
  if (!l.d || l.d != d) return;
  if (l.to && [state isEqual:@"done"]) quarantine(l.to);
  if (l.to) [l tell:state error:error];
  l.d = nil;
  l.going = NO;
  if (l.held) { // WebKit insists on an answer
    void (^no)(NSURL *) = l.held;
    l.held = nil;
    no(nil);
  }
  objc_setAssociatedObject(l, "tab", nil, OBJC_ASSOCIATION_RETAIN);
}
- (void)download:(WKDownload *)d
    decideDestinationUsingResponse:(NSURLResponse *)r
                 suggestedFilename:(NSString *)name
                 completionHandler:(void (^)(NSURL *))done {
  Load *known = objc_getAssociatedObject(d, "load");
  if (known.to) { // once more, or the rest of it
    if (!known.rest) [NSFileManager.defaultManager removeItemAtURL:known.to error:nil];
    known.rest = nil;
    known.wrote = known.placed = YES;
    return done(known.to);
  }
  // Hidden marks can make "fdp.app" read as "ppa.pdf".
  name = [[name ?: @"download" componentsSeparatedByCharactersInSet:[NSCharacterSet characterSetWithCharactersInString:@"\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069"]]
      componentsJoinedByString:@""];
  ask("risk", self.ident, @{@"name" : name, @"mime" : r.MIMEType ?: @"", @"url" : r.URL.absoluteString ?: @""}, ^(NSString *bad) {
    if ([bad isEqual:@"-"]) {
      done(nil);
      return endLoad(d, @"stopped", nil);
    }
    BOOL trap = [bad hasPrefix:@"!"];
    if (trap) bad = [bad substringFromIndex:1];
    if (!trap) return [self save:d from:r name:name note:bad done:done];
    NSAlert *al = [NSAlert new];
    al.alertStyle = NSAlertStyleCritical;
    al.messageText = @"This download may be a trap";
    al.informativeText = bad;
    [al addButtonWithTitle:@"Don’t Download"];
    [al addButtonWithTitle:@"Download Anyway"];
    [al beginSheetModalForWindow:self.win
               completionHandler:^(NSModalResponse m) {
                 if (m == NSAlertSecondButtonReturn) return onMain(^{ [self save:d from:r name:name note:bad done:done]; });
                 done(nil);
                 endLoad(d, @"stopped", nil);
               }];
  });
}
static NSString *saveInto; // in tests, instead of asking
void kcSaveInto(const char *dir) {
  NSString *s = S(dir);
  onMain(^{ saveInto = s.length ? s : nil; });
}
- (void)save:(WKDownload *)d from:(NSURLResponse *)r name:(NSString *)name note:(NSString *)note done:(void (^)(NSURL *))done {
  NSSavePanel *p = [NSSavePanel savePanel];
  p.nameFieldStringValue = name;
  p.directoryURL = [NSFileManager.defaultManager URLsForDirectory:NSDownloadsDirectory inDomains:NSUserDomainMask].firstObject;
  p.message = [NSString stringWithFormat:@"Download from %@%@%@", r.URL.host ?: @"this page", note.length ? @"\n" : @"", note];
  void (^chosen)(NSURL *) = ^(NSURL *to) {
    if (!to) {
      done(nil);
      return endLoad(d, @"stopped", nil);
    }
    Load *l = objc_getAssociatedObject(d, "load");
    l.to = to;
    l.from = r.URL.host ?: @"";
    l.ask = d.originalRequest;
    l.box = self.container;
    l.size = l.whole = MAX(0, r.expectedContentLength);
    l.held = ^(NSURL *u) {
      if (u) [NSFileManager.defaultManager removeItemAtURL:u error:nil]; // the panel already confirmed replacing
      done(u);
    };
    [l tell:@"waiting" error:nil];
  };
  if (saveInto) return chosen([NSURL fileURLWithPath:[saveInto stringByAppendingPathComponent:name]]);
  [p beginSheetModalForWindow:self.win completionHandler:^(NSModalResponse m) { chosen(m == NSModalResponseOK ? p.URL : nil); }];
}
- (void)downloadDidFinish:(WKDownload *)d {
  Load *l = objc_getAssociatedObject(d, "load");
  if (l.d == d && l.parts && l.whole > 0 && [NSFileManager.defaultManager attributesOfItemAtPath:l.to.path error:nil].fileSize != (unsigned long long)l.whole) {
    l.rest = nil; // from the start next time
    return endLoad(d, @"failed", @"It did not arrive whole. Try again");
  }
  endLoad(d, @"done", nil);
}
- (void)download:(WKDownload *)d didFailWithError:(NSError *)e resumeData:(NSData *)x {
  Load *l = objc_getAssociatedObject(d, "load");
  if (l.d == d && l.placed) l.rest = x;
  endLoad(d, @"failed", e.localizedDescription);
}
@end

// ---- trusted UI -----------------------------------------------------------

@implementation Win
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
  NSString *s = [m.body isKindOfClass:NSString.class] ? m.body : @"";
  if ([s isEqual:@"drag"]) {
    if (lastDown && (NSEvent.pressedMouseButtons & 1)) [self.win performWindowDragWithEvent:lastDown];
  } else if ([s isEqual:@"zoom"]) {
    [self.win performZoom:nil];
  } else if ([s isEqual:@"focus"]) {
    [self.win makeFirstResponder:self.ui];
  } else {
    emit("ui", self.ident, s);
  }
}
- (void)webView:(WKWebView *)w decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))done {
  BOOL first = !self.loaded;
  self.loaded = YES;
  done(first ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView *)w runOpenPanelWithParameters:(WKOpenPanelParameters *)p initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSArray<NSURL *> *))done {
  NSOpenPanel *o = [NSOpenPanel openPanel];
  o.allowsMultipleSelection = p.allowsMultipleSelection;
  [o beginSheetModalForWindow:self.win completionHandler:^(NSModalResponse r) { done(r == NSModalResponseOK ? o.URLs : nil); }];
}
// The interface shows where the keyboard goes: to the page, or to itself.
- (void)observeValueForKeyPath:(NSString *)k ofObject:(id)o change:(NSDictionary *)c context:(void *)x { [self tellTyping]; }
- (void)tellTyping {
  NSResponder *r = self.win.firstResponder;
  BOOL page = [r isKindOfClass:NSView.class] && [(NSView *)r isDescendantOf:self.stage];
  [self.ui evaluateJavaScript:page ? @"window.kc?.typing(true)" : @"window.kc?.typing(false)" completionHandler:nil];
}
- (void)windowDidBecomeKey:(NSNotification *)n { emit("winfront", self.ident, @""); }
- (void)windowWillClose:(NSNotification *)n {
  [self.win removeObserver:self forKeyPath:@"firstResponder"];
  [self.ui.configuration.userContentController removeAllScriptMessageHandlers];
  self.ui.navigationDelegate = nil;
  self.ui.UIDelegate = nil;
  emit("winclose", self.ident, @"");
  [wins removeObjectForKey:@(self.ident)];
  nameWindows();
}
@end

@interface UIBridge : NSObject <NSApplicationDelegate>
@end
@implementation UIBridge
- (void)openApp:(NSButton *)b {
  NSURL *u = [NSWorkspace.sharedWorkspace URLForApplicationWithBundleIdentifier:b.identifier];
  if (u) [NSWorkspace.sharedWorkspace openApplicationAtURL:u configuration:NSWorkspaceOpenConfiguration.configuration completionHandler:nil];
}
- (void)menu:(NSMenuItem *)i { emit("menu", keyWin().ident, i.representedObject); }
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)a { return YES; }
// The newest sign-ins are written down before the app goes. If that hangs, it goes anyway.
static BOOL leaving;
static void leave(void) {
  if (!leaving) return;
  leaving = NO;
  [NSApp replyToApplicationShouldTerminate:YES];
}
static NSApplicationTerminateReply lastWords(void) {
  if (!leaving) {
    leaving = YES;
    emit("quit", 0, @"");
    NSTimer *t = [NSTimer timerWithTimeInterval:4 repeats:NO block:^(NSTimer *x) { leave(); }];
    [NSRunLoop.mainRunLoop addTimer:t forMode:NSRunLoopCommonModes];
    [NSRunLoop.mainRunLoop addTimer:t forMode:NSModalPanelRunLoopMode];
  }
  return NSTerminateLater;
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)a {
  if (kcFilming()) { // finish the file first
    emit("recend", 0, @"it was saved. Quit again to close the browser");
    return NSTerminateCancel;
  }
  if (!loading() && !busyJobs) return lastWords();
  NSAlert *al = [NSAlert new];
  al.messageText = @"A download is still running";
  al.informativeText = @"Quitting stops it.";
  [al addButtonWithTitle:@"Keep Downloading"];
  [al addButtonWithTitle:@"Quit"];
  return [al runModal] == NSAlertSecondButtonReturn ? lastWords() : NSTerminateCancel;
}
- (BOOL)applicationSupportsSecureRestorableState:(NSApplication *)a { return YES; }
- (void)application:(NSApplication *)a openURLs:(NSArray<NSURL *> *)urls {
  for (NSURL *u in urls) emit("menu", keyWin().ident, [@"open:" stringByAppendingString:u.absoluteString]);
}
@end
static UIBridge *bridge;

static void item(NSMenu *m, NSString *title, NSString *cmd, NSString *key, NSEventModifierFlags f) {
  NSMenuItem *i = [m addItemWithTitle:title action:@selector(menu:) keyEquivalent:key];
  i.target = bridge;
  i.representedObject = cmd;
  i.keyEquivalentModifierMask = f;
}
static NSMenu *sub(NSMenu *bar, NSString *title) {
  NSMenu *m = [[NSMenu alloc] initWithTitle:title];
  [bar addItemWithTitle:title action:nil keyEquivalent:@""].submenu = m;
  return m;
}
static NSMenu *tabsMenu;
static NSInteger tabsCount;
static void buildMenu(void) {
  NSEventModifierFlags C = NSEventModifierFlagCommand, Sh = NSEventModifierFlagShift, Ct = NSEventModifierFlagControl;
  NSMenu *bar = [NSMenu new], *m = sub(bar, @"Kuwait Cocktail");
  [m addItemWithTitle:@"About Kuwait Cocktail" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
  item(m, @"Check for Updates…", @"update", @"", 0);
  item(m, @"Go Back to the Earlier Version…", @"older", @"", 0);
  [m addItem:NSMenuItem.separatorItem];
  item(m, @"Settings…", @"settings", @",", C);
  item(m, @"Privacy Ledger", @"ledger", @"l", C | Sh);
  item(m, @"Erase Everything…", @"erase", @"\b", C | Sh);
  [m addItem:NSMenuItem.separatorItem];
  [m addItemWithTitle:@"Hide Kuwait Cocktail" action:@selector(hide:) keyEquivalent:@"h"];
  [m addItemWithTitle:@"Hide Others" action:@selector(hideOtherApplications:) keyEquivalent:@"h"].keyEquivalentModifierMask =
      C | NSEventModifierFlagOption;
  [m addItemWithTitle:@"Quit Kuwait Cocktail" action:@selector(terminate:) keyEquivalent:@"q"];
  m = sub(bar, @"File");
  item(m, @"New Window", @"window", @"n", C);
  item(m, @"New Tab", @"new", @"t", C);
  item(m, @"New Terminal", @"terminal", @"t", C | NSEventModifierFlagOption);
  item(m, @"Remote Computers…", @"remote", @"r", C | NSEventModifierFlagOption);
  item(m, @"Open Location…", @"location", @"l", C);
  item(m, @"Reopen Closed Tab", @"reopen", @"t", C | Sh);
  item(m, @"Close Tab", @"close", @"w", C);
  [m addItemWithTitle:@"Close Window" action:@selector(performClose:) keyEquivalent:@"W"];
  item(m, @"Downloads", @"downloads", @"l", C | NSEventModifierFlagOption);
  item(m, @"Attach a File for the AI…", @"attach", @"o", C);
  item(m, @"Save Video, Sound or Pictures…", @"media", @"s", C | NSEventModifierFlagOption);
  item(m, @"Float Video", @"float", @"p", C | NSEventModifierFlagOption);
  item(m, @"Print…", @"print", @"p", C);
  m = sub(bar, @"Edit");
  [m addItemWithTitle:@"Undo" action:NSSelectorFromString(@"undo:") keyEquivalent:@"z"];
  [m addItemWithTitle:@"Redo" action:NSSelectorFromString(@"redo:") keyEquivalent:@"Z"];
  [m addItem:NSMenuItem.separatorItem];
  [m addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
  [m addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
  [m addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
  [m addItemWithTitle:@"Paste and Match Style" action:@selector(pasteAsPlainText:) keyEquivalent:@"V"];
  [m addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
  [m addItem:NSMenuItem.separatorItem];
  NSMenu *sel = sub(m, @"Ask AI About Selection");
  item(sel, @"Explain", @"sel:explain", @"e", C | Ct);
  item(sel, @"Translate", @"sel:translate", @"t", C | Ct);
  item(sel, @"Rewrite", @"sel:rewrite", @"r", C | Ct);
  item(sel, @"Ask About This…", @"sel:ask", @"a", C | Ct);
  [m addItem:NSMenuItem.separatorItem];
  item(m, @"Fill In a Password…", @"fillPass", @"\\", C | Sh);
  [m addItem:NSMenuItem.separatorItem];
  item(m, @"Find…", @"find", @"f", C);
  item(m, @"Find Next", @"findnext", @"g", C);
  item(m, @"Find Previous", @"findprev", @"g", C | Sh);
  m = sub(bar, @"View");
  item(m, @"Command Palette…", @"palette", @"k", C);
  item(m, @"Toggle AI Sidebar", @"sidebar", @"e", C);
  item(m, @"Toggle Bookmark Bar", @"bookmarkBar", @"b", C | Sh);
  item(m, @"Toggle Tools Bar", @"toolsBar", @"k", C | Sh);
  item(m, @"Stop AI", @"stopai", @".", C);
  [m addItem:NSMenuItem.separatorItem];
  item(m, @"Reload", @"reload", @"r", C);
  item(m, @"Start Page", @"home", @"h", C | Sh);
  item(m, @"My Website", @"web", @"h", C | Ct);
  [m addItem:NSMenuItem.separatorItem];
  item(m, @"Summarize Page", @"summarize", @"s", C | Ct);
  item(m, @"Translate Page…", @"translate", @"l", C | Ct);
  item(m, @"Notes Beside This Page", @"memo", @"n", C | Ct);
  item(m, @"Read an Archived Copy", @"archive", @"y", C | Ct);
  item(m, @"Allow Copying and Right-Click", @"freeCopy", @"", 0);
  [m addItem:NSMenuItem.separatorItem];
  item(m, @"Actual Size", @"zoomreset", @"0", C);
  item(m, @"Zoom In", @"zoomin", @"=", C);
  item(m, @"Zoom Out", @"zoomout", @"-", C);
  [m addItemWithTitle:@"Enter Full Screen" action:@selector(toggleFullScreen:) keyEquivalent:@"f"].keyEquivalentModifierMask = C | Ct;
  m = sub(bar, @"Go");
  item(m, @"Back", @"back", @"[", C);
  item(m, @"Forward", @"forward", @"]", C);
  item(m, @"Bookmark Page…", @"bookmark", @"d", C);
  m = sub(bar, @"Window");
  [m addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
  item(m, @"Next Tab", @"next", @"\t", Ct);
  item(m, @"Previous Tab", @"prev", @"\t", Ct | Sh);
  item(m, @"Duplicate Tab", @"dup", @"", 0);
  item(m, @"Pin or Unpin Tab", @"pin", @"", 0);
  item(m, @"Close Other Tabs", @"others", @"", 0);
  item(m, @"Last Tab", @"tab9", @"9", C);
  m.itemArray.lastObject.hidden = m.itemArray.lastObject.allowsKeyEquivalentWhenHidden = YES;
  [m addItem:NSMenuItem.separatorItem];
  tabsMenu = m;
  NSApp.windowsMenu = m;
  NSApp.mainMenu = bar;
}

// The Window menu lists the tabs that are really open.
void kcTabsMenu(const char *titles, int active) {
  NSArray<NSString *> *l = [NSJSONSerialization JSONObjectWithData:[S(titles) dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
  onMain(^{
    NSUInteger at = [tabsMenu.itemArray indexOfObjectPassingTest:^BOOL(NSMenuItem *i, NSUInteger n, BOOL *stop) { return [i.representedObject isEqual:@"tab9"]; }];
    if (!tabsMenu || at == NSNotFound) return;
    at += 2; // after the separator
    for (; tabsCount > 0; tabsCount--) [tabsMenu removeItemAtIndex:at];
    for (NSString *t in l) {
      NSMenuItem *i = [[NSMenuItem alloc] initWithTitle:t action:@selector(menu:) keyEquivalent:tabsCount < 8 ? [NSString stringWithFormat:@"%d", (int)tabsCount + 1] : @""];
      i.target = bridge;
      i.representedObject = [NSString stringWithFormat:@"pick%d", (int)tabsCount];
      i.state = tabsCount == active ? NSControlStateValueOn : NSControlStateValueOff;
      [tabsMenu insertItem:i atIndex:at + tabsCount++];
    }
  });
}
// For the end-to-end test.
void kcTabsMenuText(int token) {
  onMain(^{
    NSMutableArray *a = [NSMutableArray new];
    for (NSMenuItem *i in tabsMenu.itemArray)
      if ([i.representedObject hasPrefix:@"pick"]) [a addObject:[NSString stringWithFormat:@"%@%@", i.state ? @"*" : @"", i.title]];
      else if (i.action == @selector(makeKeyAndOrderFront:)) [a addObject:[@"window: " stringByAppendingString:i.title]];
    reply(token, J(a), nil);
  });
}

// The system lists windows below the tabs. One window says nothing new there and looks
// like a second tab, so windows are listed only when there are several.
static void nameWindows(void) {
  for (Win *w in wins.allValues) {
    w.win.title = wins.count > 1 ? [NSString stringWithFormat:@"Kuwait Cocktail, window %d", w.ident] : @"Kuwait Cocktail";
    w.win.excludedFromWindowsMenu = wins.count < 2;
  }
}

static void openWindow(int ident) {
  Win *w = [Win new];
  w.ident = ident;
  w.places = [NSMutableDictionary new];
  NSWindow *win = w.win = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1360, 860)
                                                      styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable |
                                                                NSWindowStyleMaskResizable | NSWindowStyleMaskFullSizeContentView
                                                        backing:NSBackingStoreBuffered
                                                          defer:NO];
  win.releasedWhenClosed = NO;
  win.title = @"Kuwait Cocktail";
  win.titleVisibility = NSWindowTitleHidden;
  win.titlebarAppearsTransparent = YES;
  win.minSize = NSMakeSize(760, 480);
  win.tabbingMode = NSWindowTabbingModeDisallowed;
  win.restorable = NO; // leave no trace of what was open
  win.backgroundColor = NSColor.windowBackgroundColor;
  NSToolbar *tb = [[NSToolbar alloc] initWithIdentifier:@"kc"]; // centres the traffic lights in the tab strip
  tb.showsBaselineSeparator = NO;
  win.toolbar = tb;
  win.toolbarStyle = NSWindowToolbarStyleUnifiedCompact;
  Win *from = keyWin();
  if (from) {
    NSRect f = NSOffsetRect(from.win.frame, 28, -28);
    [win setFrame:[win constrainFrameRect:f toScreen:from.win.screen] display:NO];
  } else {
    [win center];
    [win setFrameAutosaveName:@"main"];
  }

  Root *root = [Root new];
  root.w = w;
  WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
  cfg.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
  [cfg.userContentController addScriptMessageHandler:w name:@"kc"];
  w.ui = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:cfg];
  w.ui.navigationDelegate = w;
  w.ui.UIDelegate = w;
  [w.ui setValue:@NO forKey:@"drawsBackground"];
  Stage *stage = [Stage new];
  stage.w = w;
  stage.wantsLayer = YES;
  w.stage = stage;
  root.subviews = @[ w.ui, stage ];
  stage.hidden = YES;
  win.contentView = root;
  win.delegate = w;
  [win addObserver:w forKeyPath:@"firstResponder" options:0 context:NULL];
  wins[@(ident)] = w;
  nameWindows();
  [w.ui loadHTMLString:uiHTML baseURL:nil];
  [win makeKeyAndOrderFront:nil];
}

void kcRun(const char *html, const char *js, const char *rules, const char *rulesID) {
  @autoreleasepool {
    pageJS = S(js);
    rulesJSON = S(rules);
    uiHTML = S(html);
    [NSApplication sharedApplication];
    NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
    tabs = [NSMutableDictionary new];
    stores = [NSMutableDictionary new];
    loads = [NSMutableDictionary new];
    wins = [NSMutableDictionary new];
    questions = [NSMutableDictionary new];
    extraRules = [NSMutableDictionary new];
    world = [WKContentWorld worldWithName:@"kc"];
    bridge = [UIBridge new];
    NSApp.delegate = bridge;
    buildMenu();

    [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown
                                          handler:^NSEvent *(NSEvent *e) {
                                            if (e.type == NSEventTypeLeftMouseDown) lastDown = e;
                                            Win *w = winOf(e.window);
                                            if (w && !w.stage.hidden && w.places.count > 1) {
                                              NSView *v = [w.stage hitTest:[w.stage.superview convertPoint:e.locationInWindow fromView:nil]];
                                              for (NSNumber *k in w.places)
                                                if (k.intValue != w.front && v && [v isDescendantOf:tabs[k].pane]) emit("front", k.intValue, @"");
                                            }
                                            return e;
                                          }];
    void (^start)(void) = ^{
      openWindow(1);
      [NSApp activateIgnoringOtherApps:YES];
    };
    // Compile the blocker before any page can load.
    // It takes a moment, so the result is kept until the rules change.
    WKContentRuleListStore *store = WKContentRuleListStore.defaultStore;
    NSString *ident = [NSString stringWithFormat:@"kc-%s", rulesID];
    void (^ready)(WKContentRuleList *, NSError *) = ^(WKContentRuleList *l, NSError *e) {
      ruleList = l;
      if (!l) emit("noblock", 0, e.localizedDescription);
      start();
    };
    [store lookUpContentRuleListForIdentifier:ident
                            completionHandler:^(WKContentRuleList *l, NSError *e) {
                              if (l) return ready(l, nil);
                              [store getAvailableContentRuleListIdentifiers:^(NSArray<NSString *> *old) {
                                for (NSString *o in old)
                                  if (![o hasPrefix:@"kcx-"]) [store removeContentRuleListForIdentifier:o completionHandler:^(NSError *x){}];
                                [store compileContentRuleListForIdentifier:ident encodedContentRuleList:rulesJSON completionHandler:ready];
                              }];
                            }];
    [NSApp run];
  }
}

void kcSave(const char *name, const void *data, long n) {
  NSString *s = S(name);
  NSData *d = [NSData dataWithBytes:data length:n];
  onMain(^{
    NSSavePanel *p = [NSSavePanel savePanel];
    p.nameFieldStringValue = s;
    p.directoryURL = [NSFileManager.defaultManager URLsForDirectory:NSDownloadsDirectory inDomains:NSUserDomainMask].firstObject;
    [p beginSheetModalForWindow:keyWin().win
              completionHandler:^(NSModalResponse m) {
                if (m != NSModalResponseOK) return;
                NSError *e = nil;
                BOOL ok = [d writeToURL:p.URL options:NSDataWritingAtomic error:&e];
                [newLoad(p.URL, @"") tell:ok ? @"saved" : @"failed" error:e.localizedDescription];
              }];
  });
}
// kcSavePath asks where to put a file that is still to be made.
void kcSavePath(const char *name, const char *msg, int token) {
  NSString *s = S(name), *t = S(msg);
  onMain(^{
    NSSavePanel *p = [NSSavePanel savePanel];
    p.nameFieldStringValue = s;
    p.message = t;
    p.directoryURL = [NSFileManager.defaultManager URLsForDirectory:NSDownloadsDirectory inDomains:NSUserDomainMask].firstObject;
    [p beginSheetModalForWindow:keyWin().win completionHandler:^(NSModalResponse m) { reply(token, m == NSModalResponseOK ? p.URL.path : @"", nil); }];
  });
}
void kcReveal(const char *path) {
  NSURL *u = [NSURL fileURLWithPath:S(path)];
  onMain(^{ [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[ u ]]; });
}
void kcAnswer(int q, const char *s) {
  NSString *a = S(s);
  onMain(^{
    void (^f)(NSString *) = questions[@(q)];
    [questions removeObjectForKey:@(q)];
    if (f) f(a);
  });
}
// kcRules adds a named list of blocking rules to every tab, or takes it away. Without
// rules it only looks for the list compiled earlier under this identifier.
void kcRules(const char *name, const char *ident, const char *rules, int token) {
  NSString *n = S(name), *i = [NSString stringWithFormat:@"kcx-%@-%@", n, S(ident)], *js = S(rules), *mine = [NSString stringWithFormat:@"kcx-%@-", n];
  BOOL drop = !*ident;
  onMain(^{
    WKContentRuleListStore *store = WKContentRuleListStore.defaultStore;
    void (^swap)(WKContentRuleList *) = ^(WKContentRuleList *l) {
      WKContentRuleList *old = extraRules[n];
      extraRules[n] = l;
      for (Tab *t in tabs.allValues) {
        WKUserContentController *u = t.wv.configuration.userContentController;
        if (old) [u removeContentRuleList:old];
        if (l && ![t.without ?: @"" containsString:letter(n)]) [u addContentRuleList:l];
      }
      [store getAvailableContentRuleListIdentifiers:^(NSArray<NSString *> *all) {
        for (NSString *o in all)
          if ([o hasPrefix:mine] && !(l && [o isEqual:i])) [store removeContentRuleListForIdentifier:o completionHandler:^(NSError *x){}];
      }];
    };
    if (drop) {
      swap(nil);
      return reply(token, @"", nil);
    }
    void (^ready)(WKContentRuleList *, NSError *) = ^(WKContentRuleList *l, NSError *e) {
      if (!l) return reply(token, nil, e.userInfo[NSHelpAnchorErrorKey] ?: e.localizedDescription ?: @"not there");
      swap(l);
      reply(token, @"", nil);
    };
    if (js.length) [store compileContentRuleListForIdentifier:i encodedContentRuleList:js completionHandler:ready];
    else [store lookUpContentRuleListForIdentifier:i completionHandler:ready];
  });
}

// ---- saving video and sound

static NSString *const captureJS = @"(()=>{"
"if(window.__kcp)return;Object.defineProperty(window,'__kcp',{value:1});"
"const post=o=>{try{webkit.messageHandlers.kcPlay.postMessage(o)}catch(e){}},ids=new WeakMap();let next=1+Math.floor(Math.random()*1e12);"
// YouTube starts low and goes up, which would leave a file of two qualities. It is told to
// begin with the best, and gets its own choice back once it has.
"let back=()=>{};try{if(/(^|\\.)youtube\\.com$/.test(location.hostname)){const k='yt-player-quality',was=localStorage.getItem(k),now=Date.now();"
"localStorage.setItem(k,JSON.stringify({data:JSON.stringify({quality:1080,previousQuality:1080}),expiration:now+864e5,creation:now}));"
"back=()=>{back=()=>{};setTimeout(()=>{try{was===null?localStorage.removeItem(k):localStorage.setItem(k,was)}catch(e){}},3000)};setTimeout(()=>back(),20000);"
"let n=0;const hold=setInterval(()=>{const p=document.querySelector('#movie_player, #shorts-player'),q=p&&p.getAvailableQualityLevels&&p.getAvailableQualityLevels().find(x=>!/^(hd1440|hd2160|highres|auto)$/.test(x));if(q)p.setPlaybackQualityRange(q,q);if(q||++n>200)clearInterval(hold)},50)}}catch(e){}"
"const b64=u=>{let s='';for(let i=0;i<u.length;i+=32768)s+=String.fromCharCode.apply(null,u.subarray(i,i+32768));return btoa(s)};"
// Each part says which player it is for: pages have several, such as for the next video.
"const at=new WeakMap(),mk=URL.createObjectURL;URL.createObjectURL=function(o){const u=mk.call(this,o);if(o&&typeof o==='object')at.set(o,u);return u};"
"for(const M of [window.MediaSource,window.ManagedMediaSource]){if(!M)continue;"
"const ok=M.isTypeSupported.bind(M);M.isTypeSupported=t=>!/webm|av01|vp0?9/i.test(t)&&ok(t);" // so that the site sends MP4 that plays anywhere
"const add=M.prototype.addSourceBuffer;M.prototype.addSourceBuffer=function(t){const b=add.call(this,t);ids.set(b,next);post({id:next++,type:String(t),src:at.get(this)||''});back();return b};"
"const end=M.prototype.endOfStream;M.prototype.endOfStream=function(...a){if(!a.length)post({end:1});return end.apply(this,a)}}"
"const S=window.SourceBuffer&&SourceBuffer.prototype,T=window.ManagedSourceBuffer&&ManagedSourceBuffer.prototype;"
"for(const P of [S,T]){if(!P||!Object.hasOwn(P,'appendBuffer'))continue;const f=P.appendBuffer;P.appendBuffer=function(d){"
"const u=ArrayBuffer.isView(d)?new Uint8Array(d.buffer,d.byteOffset,d.byteLength):new Uint8Array(d),id=ids.get(this);"
"if(id)for(let i=0;i<u.length;i+=786432)post({id,data:b64(u.subarray(i,i+786432))});return f.call(this,d)}}"
"if(window.navigator.requestMediaKeySystemAccess)document.addEventListener('encrypted',()=>post({drm:1}),true);"
"})()";

// kcCapture reloads the page so that what it feeds its player is also kept, or stops that.
void kcCapture(int tab, bool on) {
  onMain(^{
    Tab *t = tabs[@(tab)];
    if (!t || t.capture == on) return;
    t.capture = on;
    WKUserContentController *u = t.wv.configuration.userContentController;
    NSMutableArray<WKUserScript *> *all = [u.userScripts mutableCopy];
    if (on) [all addObject:[[WKUserScript alloc] initWithSource:captureJS injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:NO inContentWorld:WKContentWorld.pageWorld]];
    else [all filterUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(WKUserScript *s, NSDictionary *d) { return ![s.source isEqual:captureJS]; }]];
    [u removeScriptMessageHandlerForName:@"kcPlay" contentWorld:WKContentWorld.pageWorld]; // other pages never see it
    if (on) {
      WeakHandler *h = [WeakHandler new];
      h.target = t;
      [u addScriptMessageHandler:h contentWorld:WKContentWorld.pageWorld name:@"kcPlay"];
    }
    [u removeAllUserScripts];
    for (WKUserScript *s in all) [u addUserScript:s];
    if (on) [t.wv reload];
  });
}

// ---- recording

// Records one tab from the window server's picture of this browser's own window; no other
// window is ever in it. While the tab is out of sight its last picture stays.
@interface Filmer : NSObject <SCStreamOutput, SCStreamDelegate>
@property(strong) Tab *tab;
@property BOOL crop, sound, over;
@property(strong) SCStream *stream;
@property(strong) SCStreamConfiguration *conf;
@property(strong) AVAssetWriter *writer;
@property(strong) AVAssetWriterInput *video, *audio;
@property(strong) dispatch_queue_t queue;
@property(strong) NSTimer *timer;
@property NSInteger window;
@property NSRect rect;
@property BOOL seen;  // the tab is on screen
@property BOOL heard; // anything but silence
@property CMTime last;
@property NSSize size;
@end
static Filmer *filmer;
static BOOL kcFilming(void) { return filmer != nil; }

@implementation Filmer
- (NSRect)area { // of the page in its window, from the top left
  WKWebView *w = self.tab.wv;
  NSRect r = [w convertRect:w.bounds toView:nil];
  r.origin.y = w.window.frame.size.height - NSMaxY(r);
  return r;
}
- (void)follow:(void (^)(void))then {
  WKWebView *w = self.tab.wv;
  if (!self.crop) {
    self.rect = self.area;
    return then();
  }
  [w evaluateJavaScript:@"(()=>{let b=null,n=0;for(const v of document.querySelectorAll('video')){const r=v.getBoundingClientRect(),x=Math.max(0,r.left),y=Math.max(0,r.top),w=Math.min(innerWidth,r.right)-x,h=Math.min(innerHeight,r.bottom)-y;if(w>80&&h>60&&w*h>n){n=w*h;b=[x/innerWidth,y/innerHeight,w/innerWidth,h/innerHeight]}}return b})()"
                inFrame:nil
         inContentWorld:world
      completionHandler:^(id v, NSError *e) {
        NSRect a = self.area;
        if ([v isKindOfClass:NSArray.class] && [v count] == 4) {
          NSArray<NSNumber *> *n = v;
          a = NSMakeRect(a.origin.x + n[0].doubleValue * a.size.width, a.origin.y + n[1].doubleValue * a.size.height, n[2].doubleValue * a.size.width, n[3].doubleValue * a.size.height);
        }
        self.rect = NSIntegralRect(a);
        then();
      }];
}
- (void)tick {
  WKWebView *w = self.tab.wv;
  self.seen = w.window && !w.isHiddenOrHasHiddenAncestor;
  if (!self.seen || self.sound) return;
  NSRect was = self.rect;
  [self follow:^{
    if (self.over || !w.window) return;
    if (!NSEqualRects(was, self.rect)) {
      self.conf.sourceRect = self.rect;
      [self.stream updateConfiguration:self.conf completionHandler:nil];
    }
    if (w.window.windowNumber != self.window) { // gone full screen, or moved to another window
      self.window = w.window.windowNumber;
      [self filter:^(SCContentFilter *f, NSError *e) { if (f) [self.stream updateContentFilter:f completionHandler:nil]; }];
    }
  }];
}
- (void)filter:(void (^)(SCContentFilter *, NSError *))then {
  NSInteger n = self.window;
  [SCShareableContent getShareableContentExcludingDesktopWindows:YES
                                             onScreenWindowsOnly:NO
                                               completionHandler:^(SCShareableContent *c, NSError *e) {
                                                 for (SCWindow *w in c.windows)
                                                   if (w.windowID == n) return then([[SCContentFilter alloc] initWithDesktopIndependentWindow:w], nil);
                                                 then(nil, e);
                                               }];
}
- (void)stream:(SCStream *)s didOutputSampleBuffer:(CMSampleBufferRef)b ofType:(SCStreamOutputType)type {
  if (self.over || !CMSampleBufferDataIsReady(b)) return;
  CMTime at = CMSampleBufferGetPresentationTimeStamp(b);
  BOOL pic = type == SCStreamOutputTypeScreen;
  if (pic) {
    NSArray *info = (__bridge NSArray *)CMSampleBufferGetSampleAttachmentsArray(b, NO);
    if (self.sound || !self.seen || !info.count || [info[0][SCStreamFrameInfoStatus] integerValue] != SCFrameStatusComplete) return;
  }
  if (!pic && !self.heard) {
    CMBlockBufferRef d = CMSampleBufferGetDataBuffer(b);
    size_t n = 0;
    char *p = NULL;
    if (d && CMBlockBufferGetDataPointer(d, 0, NULL, &n, &p) == noErr)
      for (size_t i = 0; i + 4 <= n && !self.heard; i += 16)
        if (fabsf(*(float *)(p + i)) > 1e-4) self.heard = YES;
  }
  if (self.writer.status == AVAssetWriterStatusUnknown) {
    if (!pic && !self.sound) return; // begins with a picture
    [self.writer startWriting];
    [self.writer startSessionAtSourceTime:at];
  }
  AVAssetWriterInput *in = pic ? self.video : self.audio;
  if (self.writer.status == AVAssetWriterStatusWriting && in.readyForMoreMediaData && [in appendSampleBuffer:b]) self.last = CMTimeMaximum(self.last, at);
}
- (void)stream:(SCStream *)s didStopWithError:(NSError *)e {
  onMain(^{ if (!self.over) emit("recend", self.tab.ident, e.localizedDescription ?: @""); });
}
- (void)end:(void (^)(NSError *))then {
  [self.timer invalidate];
  [self.stream stopCaptureWithCompletionHandler:^(NSError *x) {
    dispatch_async(self.queue, ^{
      self.over = YES;
      if (self.writer.status != AVAssetWriterStatusWriting)
        return then(self.writer.error ?: [NSError errorWithDomain:@"kc" code:1 userInfo:@{NSLocalizedDescriptionKey : self.sound ? @"No sound was heard" : @"Nothing was shown"}]);
      [self.video markAsFinished];
      [self.audio markAsFinished];
      [self.writer endSessionAtSourceTime:CMTimeAdd(self.last, CMTimeMake(1, 30))];
      [self.writer finishWritingWithCompletionHandler:^{ then(self.writer.status == AVAssetWriterStatusCompleted ? nil : self.writer.error); }];
    });
  }];
}
@end

void kcFilm(int tab, bool crop, bool sound, const char *path, int token) {
  NSURL *to = [NSURL fileURLWithPath:S(path)];
  onMain(^{
    Tab *t = tabs[@(tab)];
    if (!t.wv.window) return reply(token, nil, @"Bring the tab to the front first");
    if (filmer) return reply(token, nil, @"A recording is already running");
    if (!CGPreflightScreenCaptureAccess() && !CGRequestScreenCaptureAccess())
      return reply(token, nil, @"macOS needs your permission for this: allow Kuwait Cocktail in System Settings → Privacy & Security → Screen & System Audio Recording, then open the browser again");
    Filmer *r = filmer = [Filmer new];
    r.tab = t;
    r.crop = crop;
    r.sound = sound;
    r.seen = YES;
    r.last = kCMTimeZero;
    r.window = t.wv.window.windowNumber;
    r.queue = dispatch_queue_create("kc.record", DISPATCH_QUEUE_SERIAL);
    void (^fail)(NSString *) = ^(NSString *s) { onMain(^{ filmer = nil; reply(token, nil, s); }); };
    double scale = t.wv.window.backingScaleFactor;
    [r follow:^{
      NSSize z = r.rect.size;
      double k = MIN(scale, 2560 / MAX(1, MAX(z.width, z.height)));
      r.size = NSMakeSize(MAX(2, (int)(z.width * k) / 2 * 2), MAX(2, (int)(z.height * k) / 2 * 2));
      [r filter:^(SCContentFilter *f, NSError *e) {
        if (!f) return fail(e.localizedDescription ?: @"The window could not be found");
        SCStreamConfiguration *c = r.conf = [SCStreamConfiguration new];
        c.capturesAudio = YES;
        c.sampleRate = 48000;
        c.channelCount = 2;
        c.showsCursor = NO;
        c.minimumFrameInterval = sound ? CMTimeMake(1, 1) : CMTimeMake(1, 60);
        c.width = sound ? 16 : r.size.width;
        c.height = sound ? 16 : r.size.height;
        c.scalesToFit = YES;
        c.preservesAspectRatio = YES;
        c.queueDepth = 6;
        if (!sound) c.sourceRect = r.rect;
        NSError *x = nil;
        r.writer = [AVAssetWriter assetWriterWithURL:to fileType:sound ? AVFileTypeAppleM4A : AVFileTypeMPEG4 error:&x];
        if (!r.writer) return fail(x.localizedDescription);
        if (!sound) {
          r.video = [AVAssetWriterInput assetWriterInputWithMediaType:AVMediaTypeVideo
                                                       outputSettings:@{AVVideoCodecKey : AVVideoCodecTypeH264, AVVideoWidthKey : @(r.size.width), AVVideoHeightKey : @(r.size.height),
                                                                        AVVideoCompressionPropertiesKey : @{AVVideoAverageBitRateKey : @(MAX(2000000, r.size.width * r.size.height * 5))}}];
          r.video.expectsMediaDataInRealTime = YES;
          [r.writer addInput:r.video];
        }
        r.audio = [AVAssetWriterInput assetWriterInputWithMediaType:AVMediaTypeAudio
                                                     outputSettings:@{AVFormatIDKey : @(kAudioFormatMPEG4AAC), AVSampleRateKey : @48000, AVNumberOfChannelsKey : @2, AVEncoderBitRateKey : @192000}];
        r.audio.expectsMediaDataInRealTime = YES;
        [r.writer addInput:r.audio];
        r.stream = [[SCStream alloc] initWithFilter:f configuration:c delegate:r];
        if (![r.stream addStreamOutput:r type:SCStreamOutputTypeScreen sampleHandlerQueue:r.queue error:&x] || ![r.stream addStreamOutput:r type:SCStreamOutputTypeAudio sampleHandlerQueue:r.queue error:&x])
          return fail(x.localizedDescription);
        [r.stream startCaptureWithCompletionHandler:^(NSError *e) {
          if (e) return fail(e.localizedDescription);
          onMain(^{
            r.timer = [NSTimer scheduledTimerWithTimeInterval:.4 repeats:YES block:^(NSTimer *t) { [r tick]; }];
            reply(token, @"", nil);
          });
        }];
      }];
    }];
  });
}
void kcFilmStop(int token) {
  onMain(^{
    Filmer *r = filmer;
    if (!r) return reply(token, nil, @"Nothing is being recorded");
    [r end:^(NSError *e) { onMain(^{ filmer = nil; reply(token, e ? nil : r.heard ? @"" : @"silent", e.localizedDescription); }); }];
  });
}

// kcConvert joins pieces of picture and sound into one MP4, or only the sound into M4A.
// Nothing is encoded again unless the pieces cannot be joined as they are.
void kcConvert(const char *js, const char *out, bool sound, int token) {
  NSArray<NSDictionary *> *pieces = [NSJSONSerialization JSONObjectWithData:[S(js) dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
  NSURL *to = [NSURL fileURLWithPath:S(out)];
  dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    AVMutableComposition *c = [AVMutableComposition composition];
    AVMutableCompositionTrack *v = nil, *a = nil;
    NSMutableDictionary<NSNumber *, NSValue *> *ends = [NSMutableDictionary new];
    NSError *e = nil;
    NSMutableSet<NSString *> *sizes = [NSMutableSet new];
    NSMutableArray<NSArray *> *shots = [NSMutableArray new]; // when each piece of picture begins, and its size
    CGSize big = CGSizeZero;
    double first = -1;
    for (NSDictionary *p in pieces) {
      double at = [p[@"at"] doubleValue];
      if (at >= 0 && (first < 0 || at < first)) first = at;
    }
    for (NSDictionary *p in pieces) {
      AVURLAsset *x = [AVURLAsset URLAssetWithURL:[NSURL fileURLWithPath:p[@"path"]] options:@{AVURLAssetPreferPreciseDurationAndTimingKey : @YES}];
      double when = [p[@"at"] doubleValue];
      NSValue *end = ends[p[@"track"]];
      CMTime at = when >= 0 ? CMTimeMakeWithSeconds(when - first, 90000) : end ? end.CMTimeValue : kCMTimeZero;
      CMTime last = end ? end.CMTimeValue : kCMTimeZero;
      for (AVMediaType k in @[ AVMediaTypeVideo, AVMediaTypeAudio ]) {
        BOOL pic = [k isEqual:AVMediaTypeVideo];
        AVAssetTrack *s = pic && sound ? nil : [x tracksWithMediaType:k].firstObject;
        if (!s) continue;
        AVMutableCompositionTrack *d = pic ? v : a;
        if (!d) {
          d = [c addMutableTrackWithMediaType:k preferredTrackID:kCMPersistentTrackID_Invalid];
          if (pic) {
            v = d;
            d.preferredTransform = s.preferredTransform;
          } else {
            a = d;
          }
        }
        CMTime t = CMTimeAdd(at, s.timeRange.start);
        if (CMTimeCompare(t, CMTimeRangeGetEnd(d.timeRange)) < 0 && d.segments.count) t = CMTimeRangeGetEnd(d.timeRange);
        NSError *x1 = nil;
        if (![d insertTimeRange:s.timeRange ofTrack:s atTime:t error:&x1]) e = x1;
        if (pic) {
          CGSize z = s.naturalSize;
          [sizes addObject:NSStringFromSize(z)];
          [shots addObject:@[ [NSValue valueWithCMTime:t], [NSValue valueWithSize:z] ]];
          if (z.width * z.height > big.width * big.height) big = z;
        }
        last = CMTimeMaximum(last, CMTimeAdd(t, s.timeRange.duration));
      }
      ends[p[@"track"]] = [NSValue valueWithCMTime:last];
    }
    AVMutableVideoComposition *even = nil;
    if (v && !sound && sizes.count > 1) { // pieces of several sizes become one picture; few players cope with a file that changes
      even = [AVMutableVideoComposition videoCompositionWithPropertiesOfAsset:c];
      AVMutableVideoCompositionLayerInstruction *l = [AVMutableVideoCompositionLayerInstruction videoCompositionLayerInstructionWithAssetTrack:v];
      for (NSArray *x in shots) {
        CGSize z = [x[1] sizeValue];
        if (z.width > 0 && z.height > 0) [l setTransform:CGAffineTransformMakeScale(big.width / z.width, big.height / z.height) atTime:[x[0] CMTimeValue]];
      }
      AVMutableVideoCompositionInstruction *all = [AVMutableVideoCompositionInstruction videoCompositionInstruction];
      all.timeRange = CMTimeRangeMake(kCMTimeZero, c.duration);
      all.layerInstructions = @[ l ];
      even.instructions = @[ all ];
      even.renderSize = big;
    }
    if (!v && !a) return reply(token, nil, e ? e.localizedDescription : sound ? @"There is no sound in it that this Mac can read" : @"This Mac can’t read this kind of video");
#pragma clang diagnostic pop
    NSArray *ways = sound ? @[ AVAssetExportPresetAppleM4A ] : even ? @[ AVAssetExportPresetHighestQuality, AVAssetExportPresetPassthrough ] : @[ AVAssetExportPresetPassthrough, AVAssetExportPresetHighestQuality ];
    __block void (^try)(NSUInteger) = nil;
    void (^go)(NSUInteger) = ^(NSUInteger i) {
      [NSFileManager.defaultManager removeItemAtURL:to error:nil];
      AVAssetExportSession *s = [[AVAssetExportSession alloc] initWithAsset:c presetName:ways[i]];
      s.outputURL = to;
      s.outputFileType = sound ? AVFileTypeAppleM4A : AVFileTypeMPEG4;
      s.shouldOptimizeForNetworkUse = YES;
      if (even && i == 0) s.videoComposition = even;
      if (!s) {
        try = nil;
        return reply(token, nil, @"This Mac can’t convert this");
      }
      [s exportAsynchronouslyWithCompletionHandler:^{
        if (s.status == AVAssetExportSessionStatusCompleted) {
          try = nil;
          return reply(token, @"", nil);
        }
        if (i + 1 < ways.count) return try(i + 1);
        try = nil;
        reply(token, nil, s.error.localizedDescription ?: @"This could not be converted");
      }];
    };
    try = go;
    go(0);
  });
}
void kcBusy(int n) { onMain(^{ busyJobs = n; }); }
void kcMark(const char *path) { // files from websites are checked by macOS before they open
  @autoreleasepool { quarantine([NSURL fileURLWithPath:S(path)]); }
}
// Not from within the block: the main queue would stand still while the app waits to leave.
void kcQuit(void) { onMain(^{ [NSApp performSelector:@selector(terminate:) withObject:nil afterDelay:0]; }); }
void kcLeave(void) { onMain(^{ leave(); }); }
void kcEvalUI(int win, const char *js) {
  NSString *s = S(js);
  onMain(^{
    if (win) [wins[@(win)].ui evaluateJavaScript:s completionHandler:nil];
    else for (Win *w in wins.allValues) [w.ui evaluateJavaScript:s completionHandler:nil];
  });
}
void kcOpenWindow(int win) { onMain(^{ openWindow(win); }); }
void kcCloseWindow(int win) { onMain(^{ [wins[@(win)].win close]; }); }
void kcInsets(int win, double t, double r, double b, double l) {
  onMain(^{
    wins[@(win)].insets = NSEdgeInsetsMake(t, l, b, r);
    [wins[@(win)] tellTyping]; // also after the interface has loaded
    wins[@(win)].win.contentView.needsLayout = YES;
  });
}
static void runLoad(Load *l) {
  l.wanted = YES;
  if (l.busy) return;
  if (l.held) {
    void (^go)(NSURL *) = l.held;
    l.held = nil;
    l.going = l.wrote = l.placed = YES;
    go(l.to);
    [l tell:@"going" error:nil];
    return watchLoads();
  }
  if (l.d) return;
  Tab *t = objc_getAssociatedObject(l, "tab");
  for (Tab *o in tabs.allValues)
    if (!t && o.container == l.box) t = o;
  if (!t) return [l tell:@"failed" error:@"Its page is closed. Open it and download again"];
  l.busy = l.parts = YES;
  l.placed = NO;
  void (^on)(WKDownload *) = ^(WKDownload *d) {
    l.busy = NO;
    if (!l.wanted) return [d cancel:^(NSData *x) { }]; // paused or stopped meanwhile
    d.delegate = t;
    l.d = d;
    l.going = YES;
    objc_setAssociatedObject(d, "load", l, OBJC_ASSOCIATION_RETAIN);
    objc_setAssociatedObject(l, "tab", t, OBJC_ASSOCIATION_RETAIN);
    [l tell:@"going" error:nil];
    watchLoads();
  };
  if (l.rest) [t.wv resumeDownloadFromResumeData:l.rest completionHandler:on];
  else [t.wv startDownloadUsingRequest:l.ask completionHandler:on];
}
// kcLoad starts a download whose turn it is, pauses or stops it, or shows its file in the
// Finder.
void kcLoad(int ident, const char *what) {
  NSString *c = S(what);
  onMain(^{
    Load *l = loads[@(ident)];
    if ([c isEqual:@"show"] && l.to) return [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[ l.to ]];
    WKDownload *d = l.d;
    if (!l) return;
    if ([c isEqual:@"start"]) return runLoad(l);
    l.wanted = NO;
    if ([c isEqual:@"pause"]) {
      if (l.held || !d) return; // it has not begun
      l.d = nil;
      l.going = NO;
      l.busy = YES;
      return [d cancel:^(NSData *x) {
        l.busy = NO;
        if (l.placed) l.rest = x; // else the file is still as the last pause left it
        if (!l.rest) l.got = 0; // the site can't go on, so it begins again
        if (l.wanted) runLoad(l);
      }];
    }
    if (![c isEqual:@"stop"]) return;
    if (!d) { // paused
      [l tell:@"stopped" error:nil];
      l.rest = nil;
      objc_setAssociatedObject(l, "tab", nil, OBJC_ASSOCIATION_RETAIN);
      if (l.wrote) [NSFileManager.defaultManager removeItemAtURL:l.to error:nil]; // else it was there before
      l.wrote = NO;
      return;
    }
    BOOL wrote = l.wrote;
    l.wrote = NO;
    endLoad(d, @"stopped", nil);
    [d cancel:^(NSData *x) {
      if (wrote) [NSFileManager.defaultManager removeItemAtURL:l.to error:nil]; // only the unfinished part
    }];
  });
}

// ---- microphone: recorded in memory as 16 kHz mono sound, never on disk

static AVAudioEngine *mic;
static NSMutableData *heard;
static int micAsk; // the request that may still switch it on
void kcRecord(int token) {
  onMain(^{
    if (mic) return reply(token, nil, @"The microphone is already in use here.");
    micAsk = token;
    [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL ok) {
      onMain(^{
        if (micAsk != token) return reply(token, nil, @"Cancelled."); // stopped before macOS had an answer
        if (!ok) return reply(token, nil, @"The microphone is not allowed. Turn it on in System Settings, Privacy & Security, Microphone.");
        if (mic) return reply(token, nil, @"The microphone is already in use here.");
        AVAudioEngine *e = [AVAudioEngine new];
        AVAudioFormat *in = [e.inputNode outputFormatForBus:0], *to = [[AVAudioFormat alloc] initWithCommonFormat:AVAudioPCMFormatInt16 sampleRate:16000 channels:1 interleaved:YES];
        AVAudioConverter *cv = in.sampleRate > 0 && in.channelCount > 0 ? [[AVAudioConverter alloc] initFromFormat:in toFormat:to] : nil;
        if (!cv) return reply(token, nil, @"No microphone was found.");
        NSMutableData *all = [NSMutableData new];
        [e.inputNode installTapOnBus:0 bufferSize:4096 format:in block:^(AVAudioPCMBuffer *b, AVAudioTime *t) {
          AVAudioPCMBuffer *out = [[AVAudioPCMBuffer alloc] initWithPCMFormat:to frameCapacity:(AVAudioFrameCount)(b.frameLength * 16000 / in.sampleRate) + 32];
          __block BOOL given = NO;
          [cv convertToBuffer:out error:nil withInputFromBlock:^AVAudioBuffer *(AVAudioPacketCount n, AVAudioConverterInputStatus *st) {
            *st = given ? AVAudioConverterInputStatus_NoDataNow : AVAudioConverterInputStatus_HaveData;
            if (given) return nil;
            given = YES;
            return b;
          }];
          @synchronized(all) {
            if (all.length < 24 << 20) [all appendBytes:out.int16ChannelData[0] length:out.frameLength * 2];
          }
        }];
        NSError *err = nil;
        if (![e startAndReturnError:&err]) {
          [e.inputNode removeTapOnBus:0];
          return reply(token, nil, err.localizedDescription);
        }
        mic = e;
        heard = all;
        reply(token, @"", nil);
      });
    }];
  });
}
void kcRecordStop(int token) {
  onMain(^{
    micAsk = 0;
    if (!mic) return reply(token, nil, @"Nothing is being recorded.");
    [mic.inputNode removeTapOnBus:0];
    [mic stop];
    mic = nil;
    NSMutableData *d = heard;
    heard = nil;
    @synchronized(d) { reply(token, [d base64EncodedStringWithOptions:0], nil); }
  });
}

// ---- tabs & containers ----------------------------------------------------

// Lets a page ask for another ahead of time. Only page.js does so, and only if the user
// turned it on.
@protocol Feature
- (NSString *)key;
@end
static void allowPrefetch(WKPreferences *p) {
  SEL all = NSSelectorFromString(@"_features"), set = NSSelectorFromString(@"_setEnabled:forFeature:");
  if (![WKPreferences respondsToSelector:all] || ![p respondsToSelector:set]) return;
  static id f;
  static dispatch_once_t once;
  dispatch_once(&once, ^{
    for (id x in ((NSArray * (*)(id, SEL))[WKPreferences methodForSelector:all])(WKPreferences.class, all))
      if ([x respondsToSelector:@selector(key)] && [[(id<Feature>)x key] hasPrefix:@"LinkPrefetch"]) f = x;
  });
  if (f) ((void (*)(id, SEL, BOOL, id))[p methodForSelector:set])(p, set, YES, f);
}

void kcOpenTab(int tab, int c, bool block, bool fraud) {
  onMain(^{
    WKWebsiteDataStore *ds = stores[@(c)];
    if (!ds) ds = stores[@(c)] = WKWebsiteDataStore.nonPersistentDataStore;
    WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
    cfg.websiteDataStore = ds;
    cfg.applicationNameForUserAgent = @"Version/27.0 Safari/605.1.15";
    cfg.upgradeKnownHostsToHTTPS = YES;
    cfg.preferences.javaScriptCanOpenWindowsAutomatically = NO;
    cfg.preferences.fraudulentWebsiteWarningEnabled = fraud;
    if ([cfg.preferences respondsToSelector:@selector(_setAllowsPictureInPictureMediaPlayback:)]) [cfg.preferences _setAllowsPictureInPictureMediaPlayback:YES];
    if (@available(macOS 12.3, *)) cfg.preferences.elementFullscreenEnabled = YES;
    cfg.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeAudio;
    allowPrefetch(cfg.preferences);
    Tab *t = [[Tab alloc] initWithId:tab container:c config:cfg block:block];
    objc_setAssociatedObject(t.wv, "block", @(block), OBJC_ASSOCIATION_RETAIN);
    tabs[@(tab)] = t;
  });
}
void kcCloseTab(int tab) {
  onMain(^{
    [tabs[@(tab)] shutdown];
    [tabs removeObjectForKey:@(tab)];
    [naps removeObjectForKey:@(tab)];
  });
}
void kcSleep(int tab, int token) {
  onMain(^{
    Tab *t = tabs[@(tab)];
    if (!t || t.wv.microphoneCaptureState != WKMediaCaptureStateNone || t.wv.cameraCaptureState != WKMediaCaptureStateNone || t.alert) return reply(token, @"", nil);
    if (!naps) naps = [NSMutableDictionary new];
    naps[@(tab)] = t.wv.interactionState;
    [t shutdown];
    [tabs removeObjectForKey:@(tab)];
    reply(token, @"asleep", nil);
  });
}
void kcWake(int tab, const char *url) {
  NSString *s = S(url);
  onMain(^{
    id was = naps[@(tab)];
    [naps removeObjectForKey:@(tab)];
    WKWebView *w = tabs[@(tab)].wv;
    if (was) w.interactionState = was;
    if (!w.loading && !w.URL) [w loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:s]]];
  });
}
static NSString *const seedMark = @"/*kcseed*/";
void kcSeed(int tab, const char *js) {
  NSString *s = S(js);
  onMain(^{
    WKUserContentController *u = tabs[@(tab)].wv.configuration.userContentController;
    NSMutableArray<WKUserScript *> *all = [u.userScripts mutableCopy];
    NSUInteger was = all.count;
    [all filterUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(WKUserScript *x, NSDictionary *d) { return ![x.source hasPrefix:seedMark]; }]];
    if (!s.length && all.count == was) return;
    if (s.length) [all addObject:[[WKUserScript alloc] initWithSource:[seedMark stringByAppendingString:s] injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES inContentWorld:world]];
    [u removeAllUserScripts];
    for (WKUserScript *x in all) [u addUserScript:x];
  });
}

// ---- documents

// Words in a picture of a page, in reading order from top to bottom.
static NSString *wordsIn(CGImageRef g) {
  VNRecognizeTextRequest *r = [VNRecognizeTextRequest new];
  r.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
  r.automaticallyDetectsLanguage = YES;
  [[[VNImageRequestHandler alloc] initWithCGImage:g options:@{}] performRequests:@[ r ] error:nil];
  NSMutableArray *l = [NSMutableArray new];
  for (VNRecognizedTextObservation *o in r.results)
    if ([o topCandidates:1].firstObject) [l addObject:[o topCandidates:1].firstObject.string];
  return [l componentsJoinedByString:@"\n"];
}
static NSString *recognised(PDFPage *p) {
  NSRect b = [p boundsForBox:kPDFDisplayBoxMediaBox];
  if (b.size.width < 1 || b.size.height < 1) return @"";
  CGFloat k = MIN(3, 2400 / MAX(b.size.width, b.size.height));
  NSImage *i = [p thumbnailOfSize:NSMakeSize(b.size.width * k, b.size.height * k) forBox:kPDFDisplayBoxMediaBox];
  CGImageRef g = [i CGImageForProposedRect:NULL context:nil hints:nil];
  return g ? wordsIn(g) : @"";
}
void kcText(const char *name, const void *data, long n, int token) {
  NSString *ext = S(name).pathExtension.lowercaseString;
  NSData *d = [NSData dataWithBytes:data length:n];
  dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
    if ([ext isEqual:@"pdf"]) {
      PDFDocument *doc = [[PDFDocument alloc] initWithData:d];
      if (!doc) return reply(token, nil, @"this PDF is damaged");
      if (doc.isLocked) return reply(token, nil, @"this PDF is locked with a password");
      NSMutableString *out = [NSMutableString new];
      int pictures = 0;
      for (NSUInteger i = 0; i < doc.pageCount && out.length < 2000000; i++) @autoreleasepool {
        PDFPage *p = [doc pageAtIndex:i];
        NSString *s = [p.string stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet] ?: @"";
        if (s.length < 8 && pictures < 40) {
          pictures++;
          NSString *seen = recognised(p);
          if (seen.length > s.length) s = seen;
        }
        if (s.length) [out appendFormat:@"[Page %lu]\n%@\n\n", (unsigned long)i + 1, s];
      }
      return reply(token, J(@{@"text" : out, @"pages" : @(doc.pageCount)}), nil);
    }
    if ([ext isEqual:@"png"]) { // any picture
      CGImageSourceRef s = CGImageSourceCreateWithData((__bridge CFDataRef)d, NULL);
      CGImageRef g = s ? CGImageSourceCreateImageAtIndex(s, 0, NULL) : NULL;
      NSString *text = g ? wordsIn(g) : nil;
      if (g) CGImageRelease(g);
      if (s) CFRelease(s);
      return text ? reply(token, J(@{@"text" : text, @"pages" : @0}), nil) : reply(token, nil, @"this picture is damaged");
    }
    NSString *kind = @{@"docx" : NSOfficeOpenXMLTextDocumentType, @"doc" : NSDocFormatTextDocumentType, @"rtf" : NSRTFTextDocumentType, @"odt" : NSOpenDocumentTextDocumentType}[ext];
    if (!kind) return reply(token, nil, @"this kind of file cannot be read");
    NSAttributedString *a = [[NSAttributedString alloc] initWithData:d options:@{NSDocumentTypeDocumentOption : kind} documentAttributes:nil error:nil];
    if (!a) return reply(token, nil, @"this file is damaged");
    reply(token, J(@{@"text" : a.string, @"pages" : @0}), nil);
  });
}
static void hush(Tab *t, BOOL on) {
  if (t.quiet == on || ![t.wv respondsToSelector:@selector(_setPageMuted:)]) return;
  t.quiet = on;
  [t.wv _setPageMuted:on ? 1 : 0]; // what the page plays, not the microphone
}
static void placeTabs(Win *w) {
  NSSize s = w.stage.bounds.size;
  for (NSNumber *k in tabs) {
    NSView *p = tabs[k].pane;
    if (p.superview != w.stage) continue;
    NSValue *v = w.places[k];
    NSRect r = v ? v.rectValue : NSMakeRect(0, 0, 1, 1);
    // Whole points, so that neighbours and text stay sharp.
    CGFloat x = round(r.origin.x * (s.width + w.gap)), y = round(r.origin.y * (s.height + w.gap));
    NSRect f = NSMakeRect(x, y, MAX(0, round(NSMaxX(r) * (s.width + w.gap)) - w.gap - x), MAX(0, round(NSMaxY(r) * (s.height + w.gap)) - w.gap - y));
    CGFloat bar = v ? MIN(tabs[k].bar, f.size.height) : 0;
    f.origin.y += bar;
    f.size.height -= bar;
    if (!NSEqualRects(p.frame, f)) p.frame = f;
    if (!v || !tabs[k].fit || f.size.width < 1) continue;
    CGFloat z = MAX(0.25, MIN(1, f.size.width / MIN(1200, s.width))); // as wide inside as in a window of its own
    if (fabs(tabs[k].wv.pageZoom - z) > 0.004) tabs[k].wv.pageZoom = z;
  }
}
void kcShow(int win, const double *v, int n, int f, double gap) {
  NSMutableDictionary *at = [NSMutableDictionary new];
  NSMutableDictionary<NSNumber *, NSArray *> *how = [NSMutableDictionary new];
  for (int i = 0; i < n; i++, v += 8) {
    at[@((int)v[0])] = [NSValue valueWithRect:NSMakeRect(v[1], v[2], v[3], v[4])];
    how[@((int)v[0])] = @[ @(v[5]), @(v[6] != 0), @(v[7] != 0) ];
  }
  onMain(^{
    Win *w = wins[@(win)];
    if (!w) return;
    w.places = at;
    w.gap = gap;
    w.front = f;
    w.stage.hidden = at.count == 0;
    for (NSNumber *k in at)
      if (tabs[k] && tabs[k].pane.superview != w.stage) [w.stage addSubview:tabs[k].pane]; // came from another window
    for (NSNumber *k in tabs)
      if (tabs[k].pane.superview == w.stage) tabs[k].pane.hidden = at[k] == nil;
    for (NSNumber *k in how) {
      Tab *t = tabs[k];
      if (!t) continue;
      t.bar = [how[k][0] doubleValue];
      hush(t, [how[k][2] boolValue]);
      BOOL fit = [how[k][1] boolValue];
      if (fit == t.fit) continue;
      if (fit) t.own = t.wv.pageZoom;
      else t.wv.pageZoom = t.own;
      t.fit = fit;
    }
    placeTabs(w);
    NSView *to = at[@(f)] ? tabs[@(f)].wv : nil, *now = [w.win.firstResponder isKindOfClass:NSView.class] ? (NSView *)w.win.firstResponder : nil;
    if (!to) to = w.ui;
    if (!now || ![now isDescendantOf:to]) [w.win makeFirstResponder:to]; // a click has already done so
  });
}
void kcTile(const double *v, int n) {
  NSMutableArray *l = [NSMutableArray new];
  for (int i = 0; i < n * 8; i++) [l addObject:@(v[i])];
  onMain(^{
    NSRect s = (keyWin().win.screen ?: NSScreen.mainScreen).visibleFrame;
    for (int i = 0; i < n; i++) {
      NSWindow *w = wins[l[i * 8]].win;
      if (!w || (w.styleMask & NSWindowStyleMaskFullScreen)) continue;
      double x = [l[i * 8 + 1] doubleValue], y = [l[i * 8 + 2] doubleValue], wd = [l[i * 8 + 3] doubleValue], h = [l[i * 8 + 4] doubleValue];
      if (w.miniaturized) [w deminiaturize:nil];
      if (w.zoomed) [w zoom:nil];
      [w setFrame:NSIntegralRect(NSMakeRect(s.origin.x + x * s.size.width, s.origin.y + (1 - y - h) * s.size.height, wd * s.size.width, h * s.size.height)) display:YES animate:!NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion];
      [w orderFront:nil];
    }
  });
}
void kcDropContainer(int c) {
  onMain(^{
    WKWebsiteDataStore *ds = stores[@(c)];
    [stores removeObjectForKey:@(c)];
    [ds removeDataOfTypes:WKWebsiteDataStore.allWebsiteDataTypes modifiedSince:NSDate.distantPast completionHandler:^{}];
  });
}
void kcContainerSites(int c, int token) {
  onMain(^{
    WKWebsiteDataStore *ds = stores[@(c)];
    if (!ds) return reply(token, @"[]", nil);
    [ds fetchDataRecordsOfTypes:WKWebsiteDataStore.allWebsiteDataTypes
              completionHandler:^(NSArray<WKWebsiteDataRecord *> *r) { reply(token, J([r valueForKey:@"displayName"]), nil); }];
  });
}
void kcRemoveSites(int c, const char *js, int token) {
  NSArray *sites = [NSJSONSerialization JSONObjectWithData:[S(js) dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
  onMain(^{
    WKWebsiteDataStore *ds = stores[@(c)];
    if (!ds) return reply(token, @"", nil);
    NSSet *all = WKWebsiteDataStore.allWebsiteDataTypes;
    [ds fetchDataRecordsOfTypes:all
              completionHandler:^(NSArray<WKWebsiteDataRecord *> *r) {
                NSArray *gone = [r filteredArrayUsingPredicate:[NSPredicate predicateWithFormat:@"displayName IN %@", sites]];
                [ds removeDataOfTypes:all forDataRecords:gone completionHandler:^{ reply(token, @"", nil); }];
              }];
  });
}

// Cookies of sites the user stays signed in to.
static NSHTTPCookie *cookie(NSDictionary *d) {
  NSMutableDictionary *p = [@{NSHTTPCookieName : d[@"name"], NSHTTPCookieValue : d[@"value"], NSHTTPCookieDomain : d[@"domain"], NSHTTPCookiePath : d[@"path"]} mutableCopy];
  if ([d[@"expires"] doubleValue] > 0) p[NSHTTPCookieExpires] = [NSDate dateWithTimeIntervalSince1970:[d[@"expires"] doubleValue]];
  if ([d[@"secure"] boolValue]) p[NSHTTPCookieSecure] = @"TRUE";
  if ([d[@"httpOnly"] boolValue]) p[@"HttpOnly"] = @"TRUE";
  if ([d[@"sameSite"] length]) p[NSHTTPCookieSameSitePolicy] = d[@"sameSite"];
  return [NSHTTPCookie cookieWithProperties:p];
}
void kcCookies(int c, int token) {
  onMain(^{
    WKWebsiteDataStore *ds = stores[@(c)];
    if (!ds) return reply(token, @"[]", nil);
    [ds.httpCookieStore getAllCookies:^(NSArray<NSHTTPCookie *> *l) {
      NSMutableArray *out = [NSMutableArray new];
      for (NSHTTPCookie *k in l)
        [out addObject:@{@"name" : k.name, @"value" : k.value, @"domain" : k.domain, @"path" : k.path ?: @"/", @"expires" : @(k.expiresDate.timeIntervalSince1970),
                         @"secure" : @(k.secure), @"httpOnly" : @(k.HTTPOnly), @"sameSite" : k.sameSitePolicy ?: @""}];
      reply(token, J(out), nil);
    }];
  });
}
void kcSetCookies(int c, const char *drop, const char *set, int token) {
  NSArray *d = [NSJSONSerialization JSONObjectWithData:[S(drop) dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
  NSArray *s = [NSJSONSerialization JSONObjectWithData:[S(set) dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
  onMain(^{
    WKWebsiteDataStore *ds = stores[@(c)];
    if (!ds) return reply(token, @"", nil);
    dispatch_group_t g = dispatch_group_create();
    for (NSDictionary *x in d) {
      NSHTTPCookie *k = cookie(x);
      if (!k) continue;
      dispatch_group_enter(g);
      [ds.httpCookieStore deleteCookie:k completionHandler:^{ dispatch_group_leave(g); }];
    }
    for (NSDictionary *x in s) {
      NSHTTPCookie *k = cookie(x);
      if (!k) continue;
      dispatch_group_enter(g);
      [ds.httpCookieStore setCookie:k completionHandler:^{ dispatch_group_leave(g); }];
    }
    dispatch_group_notify(g, dispatch_get_main_queue(), ^{ reply(token, @"", nil); });
  });
}

void kcNavigate(int tab, const char *url) {
  NSString *s = S(url);
  onMain(^{
    NSURL *u = [NSURL URLWithString:s];
    if (u) [tabs[@(tab)].wv loadRequest:[NSURLRequest requestWithURL:u]];
    else emitJ("fail", tab, @{@"url" : s, @"error" : @"That address is not valid."});
  });
}
void kcCommand(int tab, const char *name) {
  NSString *n = S(name);
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    if ([n hasPrefix:@"zoom"]) tabs[@(tab)].fit = NO;
    if ([n hasSuffix:@"mute"]) return hush(tabs[@(tab)], [n isEqual:@"mute"]);
    if ([n isEqual:@"back"]) [w goBack];
    else if ([n isEqual:@"forward"]) [w goForward];
    else if ([n isEqual:@"reload"]) [w reload];
    else if ([n isEqual:@"stop"]) [w stopLoading];
    else if ([n isEqual:@"zoomin"]) w.pageZoom = MIN(5, w.pageZoom * 1.15);
    else if ([n isEqual:@"zoomout"]) w.pageZoom = MAX(0.3, w.pageZoom / 1.15);
    else if ([n isEqual:@"zoomreset"]) w.pageZoom = 1;
    else if ([n isEqual:@"focus"]) [w.window makeFirstResponder:w];
    else if ([n isEqual:@"print"] && w) {
      NSPrintOperation *op = [w printOperationWithPrintInfo:NSPrintInfo.sharedPrintInfo];
      op.view.frame = w.bounds;
      [op runOperationModalForWindow:w.window delegate:nil didRunSelector:NULL contextInfo:NULL];
    }
  });
}
void kcFind(int tab, const char *text, bool back) {
  NSString *s = S(text);
  onMain(^{
    WKFindConfiguration *c = [WKFindConfiguration new];
    c.backwards = back;
    c.wraps = YES;
    [tabs[@(tab)].wv findString:s withConfiguration:c completionHandler:^(WKFindResult *r){}];
  });
}

// ---- automation -----------------------------------------------------------

static void run(int tab, int frame, NSString *body, NSDictionary *args, WKContentWorld *w, int token) {
  Tab *t = tabs[@(tab)];
  if (!t) return reply(token, nil, @"that tab is closed or blank");
  WKFrameInfo *f = nil;
  if (frame && !(f = frame == -1 ? t.clipIn : t.frames[@(frame)])) return reply(token, nil, @"that frame is gone; read the page again");
  [t.wv callAsyncJavaScript:body
                  arguments:args
                    inFrame:f
             inContentWorld:w
          completionHandler:^(id r, NSError *e) {
            if (e) {
              NSString *m = e.userInfo[@"WKJavaScriptExceptionMessage"] ?: e.localizedDescription;
              if (frame && !e.userInfo[@"WKJavaScriptExceptionMessage"]) [t.frames removeObjectForKey:@(frame)];
              return reply(token, nil, m);
            }
            reply(token, [r isKindOfClass:NSString.class] ? r : @"null", nil);
          }];
}
void kcCall(int tab, int frame, const char *fn, const char *args, int token) {
  NSDictionary *a = @{@"fn" : S(fn), @"json" : S(args)};
  onMain(^{
    run(tab, frame, @"return JSON.stringify((await globalThis.__kc[fn](JSON.parse(json))) ?? null)", a, world, token);
  });
}
void kcScript(int tab, const char *body, int token) {
  NSString *b = [NSString stringWithFormat:@"const __r = await (async () => {%@\n})(); return JSON.stringify(__r ?? null) ?? 'null'", S(body)];
  onMain(^{ run(tab, 0, b, @{}, WKContentWorld.pageWorld, token); });
}
void kcFrames(int tab, int token) {
  onMain(^{ reply(token, J([tabs[@(tab)].frames.allKeys sortedArrayUsingSelector:@selector(compare:)] ?: @[]), nil); });
}
// The outline of a menu and its arrow; side is where the menu lies from its button.
static CGPathRef menuShape(CGRect r, int side, double tail) {
  CGPathRef box = CGPathCreateWithRoundedRect(r, MIN(14, r.size.width / 2), MIN(14, r.size.height / 2), NULL);
  if (side < 0) return box;
  const CGFloat n = 11; // how far the arrow sticks out, as in style.css
  CGPoint at = side == 0 ? CGPointMake(r.origin.x + tail, CGRectGetMaxY(r)) : side == 1 ? CGPointMake(r.origin.x + tail, r.origin.y)
             : side == 2 ? CGPointMake(CGRectGetMaxX(r), r.origin.y + tail) : CGPointMake(r.origin.x, r.origin.y + tail);
  CGMutablePathRef t = CGPathCreateMutable(); // a square on its corner, half of it inside
  CGPathMoveToPoint(t, NULL, at.x - n, at.y);
  CGPathAddLineToPoint(t, NULL, at.x, at.y - n);
  CGPathAddLineToPoint(t, NULL, at.x + n, at.y);
  CGPathAddLineToPoint(t, NULL, at.x, at.y + n);
  CGPathCloseSubpath(t);
  CGPathRef all = CGPathCreateCopyByUnioningPath(box, t, false);
  CGPathRelease(t);
  CGPathRelease(box);
  return all;
}
// What shows through the page: a menu and a message, each with its shadow on the page,
// --high in style.css, which draws the part beside the page. fade: 1 as the message comes,
// -1 as it goes.
static void cutOut(Win *o, int fade) {
  NSView *stage = o.stage;
  const double t = NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion ? 0 : 0.18;
  [CATransaction begin];
  CATransaction.disableActions = YES;
  for (CALayer *l in stage.layer.sublayers.copy)
    if ([l.name isEqual:@"lift"]) [l removeFromSuperlayer];
  stage.layer.mask = nil;
  CGPathRef shapes[] = {NSIsEmptyRect(o.menu) ? NULL : menuShape(o.menu, o.side, o.tail), NSIsEmptyRect(o.note) ? NULL : menuShape(o.note, -1, 0)};
  if (shapes[0] || shapes[1]) {
    CGPathRef p = CGPathCreateWithRect(stage.bounds, NULL);
    for (int k = 0; k < 2; k++) {
      if (!shapes[k]) continue;
      CGPathRef q = CGPathCreateCopyBySubtractingPath(p, shapes[k], false);
      CGPathRelease(p);
      p = q;
    }
    CAShapeLayer *m = [CAShapeLayer layer];
    m.frame = stage.bounds;
    m.path = p;
    CGPathRelease(p);
    CABasicAnimation *(^turn)(NSString *, double, double) = ^(NSString *what, double from, double to) {
      CABasicAnimation *a = [CABasicAnimation animationWithKeyPath:what];
      a.fromValue = @(from);
      a.toValue = @(to);
      a.duration = t;
      return a;
    };
    if (fade && t && shapes[1]) { // the page itself, over the message, less or more of it
      CAShapeLayer *v = [CAShapeLayer layer];
      v.frame = stage.bounds;
      v.path = shapes[1];
      v.opacity = fade < 0;
      [v addAnimation:turn(@"opacity", fade > 0, fade < 0) forKey:@"fade"];
      [m addSublayer:v];
    }
    stage.layer.mask = m;
    BOOL dark = [[stage.effectiveAppearance bestMatchFromAppearancesWithNames:@[ NSAppearanceNameAqua, NSAppearanceNameDarkAqua ]] isEqual:NSAppearanceNameDarkAqua];
    const struct { CGFloat y, blur; float day, night; } falls[] = {{2, 5, 0.25, 0.6}, {14, 34, 0.38, 0.8}};
    for (int k = 0; k < 2; k++) {
      if (!shapes[k]) continue;
      for (int i = 0; i < 2; i++) {
        float full = dark ? falls[i].night : falls[i].day;
        CALayer *l = [CALayer layer];
        l.name = @"lift";
        l.frame = stage.bounds;
        l.zPosition = 1000;
        l.shadowPath = shapes[k];
        l.shadowColor = NSColor.blackColor.CGColor;
        l.shadowOffset = CGSizeMake(0, falls[i].y);
        l.shadowRadius = falls[i].blur / 2;
        l.shadowOpacity = k && fade < 0 ? 0 : full;
        if (k && fade && t) [l addAnimation:turn(@"shadowOpacity", fade > 0 ? 0 : full, fade > 0 ? full : 0) forKey:@"fade"];
        [stage.layer addSublayer:l];
      }
      CGPathRelease(shapes[k]);
    }
  }
  [CATransaction commit];
}
void kcPopover(int win, double x, double y, double w, double h, bool light, int side, double tail) {
  onMain(^{
    Win *o = wins[@(win)];
    o.popover = w > 0 && !light;
    o.menu = w > 0 ? NSMakeRect(x, y, w, h) : NSZeroRect;
    o.hole = light ? o.menu : NSZeroRect;
    o.side = side;
    o.tail = tail;
    cutOut(o, 0);
  });
}
void kcNote(int win, double x, double y, double w, double h) {
  onMain(^{
    Win *o = wins[@(win)];
    int turn = ++o.notes;
    if (w > 0) {
      BOOL fresh = NSIsEmptyRect(o.note) || o.noteGoing;
      o.note = NSMakeRect(x, y, w, h);
      o.noteGoing = NO;
      return cutOut(o, fresh);
    }
    if (NSIsEmptyRect(o.note)) return;
    o.noteGoing = YES;
    cutOut(o, -1);
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.18 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
      if (o.notes != turn) return;
      o.note = NSZeroRect;
      o.noteGoing = NO;
      cutOut(o, 0);
    });
  });
}
// Today's appointments, from every calendar on this Mac.
static void listEvents(EKEventStore *store, int token) {
  NSCalendar *c = NSCalendar.currentCalendar;
  NSDate *from = [c startOfDayForDate:NSDate.date], *to = [c dateByAddingUnit:NSCalendarUnitDay value:1 toDate:from options:0];
  NSMutableArray *l = [NSMutableArray new];
  for (EKEvent *e in [[store eventsMatchingPredicate:[store predicateForEventsWithStartDate:from endDate:to calendars:nil]] sortedArrayUsingSelector:@selector(compareStartDateWithEvent:)]) {
    if (e.status == EKEventStatusCanceled || l.count >= 30) continue;
    [l addObject:@{@"title" : e.title ?: @"", @"where" : e.location ?: @"", @"start" : @(e.startDate.timeIntervalSince1970), @"end" : @(e.endDate.timeIntervalSince1970), @"day" : @(e.allDay)}];
  }
  reply(token, J(l), nil);
}
void kcEvents(bool ask, int token) {
  onMain(^{
    static EKEventStore *store;
    if (!store) store = [EKEventStore new];
    if ([EKEventStore authorizationStatusForEntityType:EKEntityTypeEvent] == EKAuthorizationStatusFullAccess) return listEvents(store, token);
    if (!ask) return reply(token, nil, @"Connect the calendar to see today’s appointments.");
    [store requestFullAccessToEventsWithCompletion:^(BOOL ok, NSError *e) {
      onMain(^{
        if (!ok) return reply(token, nil, @"macOS does not let this browser read the calendar. You can allow it in System Settings → Privacy & Security → Calendars.");
        listEvents(store, token);
      });
    }];
  });
}
static NSArray<NSString *> *macLanguages(void) {
  NSArray *l = CFBridgingRelease(CFPreferencesCopyValue(CFSTR("AppleLanguages"), kCFPreferencesAnyApplication, kCFPreferencesCurrentUser, kCFPreferencesAnyHost));
  return [l isKindOfClass:NSArray.class] && l.count ? l : NSLocale.preferredLanguages;
}
// The languages the user reads, most wanted first. The caller frees the result.
char *kcLanguages(void) {
  @autoreleasepool {
    return strdup([macLanguages() componentsJoinedByString:@" "].UTF8String ?: "");
  }
}
// WebKit asks websites for the languages of the app, which may differ from the Mac's.
void kcPrefer(const char *lang) {
  @autoreleasepool {
    NSString *l = S(lang), *first = [macLanguages().firstObject componentsSeparatedByString:@"-"].firstObject;
    NSUserDefaults *d = NSUserDefaults.standardUserDefaults;
    if (l.length == 2 && ![l isEqual:first]) {
      [d setObject:@[ l ] forKey:@"AppleLanguages"];
      [d setBool:YES forKey:@"SiteLanguage"];
    } else if ([d boolForKey:@"SiteLanguage"]) { // only what was set here
      [d removeObjectForKey:@"AppleLanguages"];
      [d removeObjectForKey:@"SiteLanguage"];
    }
  }
}
bool kcConfirm(const char *title, const char *text, const char *yes, const char *no) {
  NSString *a = S(title), *b = S(text), *c = S(yes), *d = S(no);
  __block bool ok = false;
  dispatch_block_t f = ^{
    [NSApplication sharedApplication];
    NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
    [NSApp activateIgnoringOtherApps:YES];
    NSAlert *al = [NSAlert new];
    al.messageText = a;
    al.informativeText = b;
    [al addButtonWithTitle:c];
    [al addButtonWithTitle:d];
    ok = [al runModal] == NSAlertFirstButtonReturn;
  };
  if (NSThread.isMainThread) f();
  else dispatch_sync(dispatch_get_main_queue(), f);
  return ok;
}
// A sheet with fields that password managers know. What is entered goes to the page's
// isolated world and nowhere else, and only if the tab is still on the same site.
void kcFill(int tab, int token) {
  onMain(^{
    Tab *t = tabs[@(tab)];
    NSURL *u = t.wv.URL;
    if (!u.host.length || !t.win || t.win.attachedSheet) return reply(token, nil, @"the page is not ready");
    NSView *box = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 300, 98)];
    NSTextField *name = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 70, 300, 26)];
    NSSecureTextField *pass = [[NSSecureTextField alloc] initWithFrame:NSMakeRect(0, 36, 300, 26)];
    name.placeholderString = @"Name or email";
    pass.placeholderString = @"Password";
    name.contentType = NSTextContentTypeUsername;
    pass.contentType = NSTextContentTypePassword;
    name.nextKeyView = pass;
    [box addSubview:name];
    [box addSubview:pass];
    CGFloat x = 0;
    for (NSArray *a in @[ @[ @"Open Passwords", @"com.apple.Passwords" ], @[ @"Open 1Password", @"com.1password.1password" ] ]) {
      if (![NSWorkspace.sharedWorkspace URLForApplicationWithBundleIdentifier:a[1]]) continue;
      NSButton *b = [NSButton buttonWithTitle:a[0] target:bridge action:@selector(openApp:)];
      b.identifier = a[1];
      b.controlSize = NSControlSizeSmall;
      b.font = [NSFont systemFontOfSize:NSFont.smallSystemFontSize];
      [b sizeToFit];
      b.frameOrigin = NSMakePoint(x, 2);
      x += b.frame.size.width + 6;
      [box addSubview:b];
    }
    NSAlert *al = [NSAlert new];
    al.messageText = [NSString stringWithFormat:@"Sign in to %@", u.host];
    al.informativeText = @"Let Apple Passwords or 1Password fill this in, or paste it. It goes straight into the page. The browser and the AI do not see or keep it.";
    al.accessoryView = box;
    [al addButtonWithTitle:@"Fill In"];
    [al addButtonWithTitle:@"Cancel"];
    al.window.initialFirstResponder = name;
    __weak Tab *me = t;
    [al beginSheetModalForWindow:t.win
               completionHandler:^(NSModalResponse r) {
                 NSString *who = name.stringValue, *word = pass.stringValue;
                 name.stringValue = pass.stringValue = @"";
                 if (r != NSAlertFirstButtonReturn || !(who.length + word.length)) return reply(token, @"", nil);
                 NSURL *now = me.wv.URL;
                 if (![now.host isEqual:u.host] || ![now.scheme isEqual:u.scheme]) return reply(token, nil, @"the tab went to another site meanwhile");
                 run(tab, 0, @"return JSON.stringify(globalThis.__kc.login({ user, pass, host }))", @{@"user" : who, @"pass" : word, @"host" : u.host}, world, token);
               }];
  });
}
// kcTermStyle reads the font and colours of Terminal's default profile.
// It touches no views, so it may run on any thread. The caller frees the result.
char *kcTermStyle(void) {
  @autoreleasepool {
    NSUserDefaults *d = [[NSUserDefaults alloc] initWithSuiteName:@"com.apple.Terminal"];
    NSString *name = [d stringForKey:@"Default Window Settings"];
    NSDictionary *all = [d dictionaryForKey:@"Window Settings"];
    NSDictionary *p = name ? all[name] : nil;
    if (![p isKindOfClass:NSDictionary.class]) return strdup("{}");
    id (^read)(NSString *, Class) = ^id(NSString *k, Class c) {
      return [p[k] isKindOfClass:NSData.class] ? [NSKeyedUnarchiver unarchivedObjectOfClass:c fromData:p[k] error:nil] : nil;
    };
    NSMutableDictionary *out = [NSMutableDictionary new], *theme = [NSMutableDictionary new];
    NSMutableDictionary *names = [@{@"BackgroundColor" : @"background", @"TextColor" : @"foreground", @"CursorColor" : @"cursor", @"SelectionColor" : @"selectionBackground"} mutableCopy];
    for (NSString *c in @[ @"Black", @"Red", @"Green", @"Yellow", @"Blue", @"Magenta", @"Cyan", @"White" ]) {
      names[[NSString stringWithFormat:@"ANSI%@Color", c]] = c.lowercaseString;
      names[[NSString stringWithFormat:@"ANSIBright%@Color", c]] = [@"bright" stringByAppendingString:c];
    }
    for (NSString *k in names) {
      NSColor *c = [read(k, NSColor.class) colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
      if (!c) continue;
      int (^b)(CGFloat) = ^int(CGFloat v) { return (int)lround(MIN(1, MAX(0, v)) * 255); };
      NSString *s = [NSString stringWithFormat:@"#%02x%02x%02x", b(c.redComponent), b(c.greenComponent), b(c.blueComponent)];
      if ([k isEqual:@"SelectionColor"]) s = [s stringByAppendingFormat:@"%02x", b(c.alphaComponent)]; // the rest is drawn solid
      theme[names[k]] = s;
    }
    out[@"theme"] = theme;
    NSFont *f = read(@"Font", NSFont.class);
    if (f) {
      NSMutableArray *files = [NSMutableArray new];
      NSMutableSet *seen = [NSMutableSet new];
      const NSFontTraitMask want[] = {0, NSBoldFontMask, NSItalicFontMask, NSBoldFontMask | NSItalicFontMask};
      for (int i = 0; i < 4; i++) {
        NSFont *v = i ? [NSFontManager.sharedFontManager convertFont:f toHaveTrait:want[i]] : f;
        NSURL *u = CFBridgingRelease(CTFontCopyAttribute((__bridge CTFontRef)v, kCTFontURLAttribute));
        if (!u || [seen containsObject:u]) continue;
        [seen addObject:u];
        NSData *data = [NSData dataWithContentsOfURL:u];
        if (data && data.length < 12 << 20)
          [files addObject:@{@"weight" : i & 1 ? @"bold" : @"normal", @"style" : i & 2 ? @"italic" : @"normal", @"data" : [data base64EncodedStringWithOptions:0]}];
      }
      out[@"font"] = @{@"size" : @(f.pointSize), @"family" : f.familyName ?: @"", @"files" : files};
    }
    if (p[@"CursorType"]) out[@"cursor"] = p[@"CursorType"];
    if (p[@"CursorBlink"]) out[@"blink"] = p[@"CursorBlink"];
    return strdup(J(out).UTF8String);
  }
}
void kcShot(int tab, int token) {
  onMain(^{
    WKWebView *w = tab > 0 ? tabs[@(tab)].wv : tab ? wins[@(-tab)].ui : keyWin().ui; // below zero: that window’s own interface
    if (!w) return reply(token, nil, @"that tab is closed or blank");
    WKSnapshotConfiguration *c = [WKSnapshotConfiguration new];
    // One image pixel per CSS pixel, so the model's coordinates are page coordinates.
    c.snapshotWidth = @(w.bounds.size.width / w.pageZoom / (w.window.backingScaleFactor ?: 1));
    [w takeSnapshotWithConfiguration:c
                   completionHandler:^(NSImage *img, NSError *e) {
                     CGImageRef cg = [img CGImageForProposedRect:NULL context:nil hints:nil];
                     if (!cg) return reply(token, nil, e.localizedDescription ?: @"could not capture the page");
                     NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithCGImage:cg];
                     NSData *d = [rep representationUsingType:NSBitmapImageFileTypeJPEG properties:@{NSImageCompressionFactor : @0.7}];
                     reply(token, [d base64EncodedStringWithOptions:0], nil);
                   }];
  });
}
void kcRegion(int tab, double x, double y, double wide, double high, double width, int token) {
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    if (!w) return reply(token, nil, @"that tab is closed or blank");
    WKSnapshotConfiguration *c = [WKSnapshotConfiguration new];
    CGFloat z = w.pageZoom;
    c.rect = NSIntersectionRect(NSMakeRect(x * z, y * z, wide * z, high * z), w.bounds);
    if (NSIsEmptyRect(c.rect)) return reply(token, nil, @"it is not on screen");
    c.snapshotWidth = @(width / (w.window.backingScaleFactor ?: 1));
    [w takeSnapshotWithConfiguration:c
                   completionHandler:^(NSImage *img, NSError *e) {
                     CGImageRef cg = [img CGImageForProposedRect:NULL context:nil hints:nil];
                     if (!cg) return reply(token, nil, e.localizedDescription ?: @"could not capture the page");
                     NSData *d = [[[NSBitmapImageRep alloc] initWithCGImage:cg] representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
                     reply(token, [d base64EncodedStringWithOptions:0], nil);
                   }];
  });
}
void kcPlay(const void *wav, int n) {
  NSData *d = [NSData dataWithBytes:wav length:n];
  onMain(^{
    static NSMutableArray<NSSound *> *on; // it stops when it is let go
    if (!on) on = [NSMutableArray new];
    [on filterUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(NSSound *s, NSDictionary *b) { return s.playing; }]];
    NSSound *s = on.count < 4 ? [[NSSound alloc] initWithData:d] : nil;
    if ([s play]) [on addObject:s];
  });
}
void kcCopy(const char *text) {
  NSString *s = S(text);
  onMain(^{
    [NSPasteboard.generalPasteboard clearContents];
    [NSPasteboard.generalPasteboard setString:s forType:NSPasteboardTypeString];
  });
}
void kcMouse(int tab, double x, double y, int clicks) {
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    if (!w || tabs[@(tab)].pane.hidden) return;
    NSPoint p = [w convertPoint:NSMakePoint(x * w.pageZoom, y * w.pageZoom) toView:nil];
    NSEvent * (^ev)(NSEventType, int) = ^(NSEventType t, int n) {
      return [NSEvent mouseEventWithType:t location:p modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
                            windowNumber:w.window.windowNumber context:nil eventNumber:0 clickCount:n pressure:t == NSEventTypeLeftMouseDown];
    };
    [w mouseMoved:ev(NSEventTypeMouseMoved, 0)];
    for (int i = 1; i <= clicks; i++) {
      [w mouseDown:ev(NSEventTypeLeftMouseDown, i)];
      [w mouseUp:ev(NSEventTypeLeftMouseUp, i)];
    }
  });
}
// kcPress clicks at a point of the window the way the user would, for tests.
void kcPress(double x, double y, int mods) {
  onMain(^{
    NSWindow *win = keyWin().win;
    NSPoint p = NSMakePoint(x, win.contentView.bounds.size.height - y);
    for (int i = 0; i < 2; i++)
      [NSApp postEvent:[NSEvent mouseEventWithType:i ? NSEventTypeLeftMouseUp : NSEventTypeLeftMouseDown location:p modifierFlags:mods
                                         timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:win.windowNumber context:nil eventNumber:0 clickCount:1 pressure:!i]
               atStart:NO];
  });
}
// kcPoint moves the pointer over a point of the interface, for tests.
void kcPoint(double x, double y) {
  onMain(^{
    WKWebView *w = keyWin().ui;
    NSPoint p = NSMakePoint(x, w.window.contentView.bounds.size.height - y);
    [w mouseDragged:[NSEvent mouseEventWithType:NSEventTypeLeftMouseDragged location:p modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
                                   windowNumber:w.window.windowNumber context:nil eventNumber:0 clickCount:0 pressure:1]]; // see kcHover
  });
}
// kcMenu right-clicks at a point of a page, answers what the menu offers and chooses from it,
// for tests.
void kcMenu(int tab, double x, double y, const char *pick, int token) {
  NSString *s = S(pick);
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    if (!w) return reply(token, nil, @"no such tab");
    menuPick = s;
    menuToken = token;
    NSPoint p = [w convertPoint:NSMakePoint(x, w.isFlipped ? y : w.bounds.size.height - y) toView:nil];
    for (int i = 0; i < 2; i++)
      [NSApp postEvent:[NSEvent mouseEventWithType:i ? NSEventTypeRightMouseUp : NSEventTypeRightMouseDown location:p modifierFlags:0
                                         timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:w.window.windowNumber context:nil eventNumber:0 clickCount:1 pressure:!i]
               atStart:NO];
  });
}
// kcDrag presses at one point, moves to another and lets go, for tests.
void kcDrag(double x, double y, double x2, double y2) {
  const int steps = 12;
  for (int i = 0; i <= steps + 1; i++)
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, i * 25 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
      NSWindow *win = keyWin().win;
      double f = MIN(1, (double)i / steps);
      NSPoint p = NSMakePoint(x + (x2 - x) * f, win.contentView.bounds.size.height - (y + (y2 - y) * f));
      NSEventType t = i == 0 ? NSEventTypeLeftMouseDown : i > steps ? NSEventTypeLeftMouseUp : NSEventTypeLeftMouseDragged;
      [NSApp postEvent:[NSEvent mouseEventWithType:t location:p modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
                                      windowNumber:win.windowNumber context:nil eventNumber:0 clickCount:1 pressure:i <= steps]
               atStart:NO];
    });
}
// kcHover moves the pointer over a point of a page, for tests. A page in a window that is
// not in front only hears of it with the button down.
void kcHover(int tab, double x, double y) {
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    NSPoint p = [w convertPoint:NSMakePoint(x, w.isFlipped ? y : w.bounds.size.height - y) toView:nil];
    [w mouseDragged:[NSEvent mouseEventWithType:NSEventTypeLeftMouseDragged location:p modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
                                 windowNumber:w.window.windowNumber context:nil eventNumber:0 clickCount:0 pressure:1]];
  });
}
void kcKey(int tab, const char *chars, int code, int mods) {
  NSString *c = S(chars);
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    if (!w || tabs[@(tab)].pane.hidden) return;
    if (w.window.firstResponder != w) [w.window makeFirstResponder:w];
    for (int i = 0; i < 2; i++) {
      NSEvent *e = [NSEvent keyEventWithType:i ? NSEventTypeKeyUp : NSEventTypeKeyDown location:NSZeroPoint modifierFlags:mods
                                   timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:w.window.windowNumber context:nil
                                  characters:c charactersIgnoringModifiers:c isARepeat:NO keyCode:code];
      i ? [w keyUp:e] : [w keyDown:e];
    }
  });
}
void kcDialog(int tab, bool ok, const char *text) {
  NSString *s = S(text);
  onMain(^{ [tabs[@(tab)] endDialog:ok text:s.length ? s : nil]; });
}
