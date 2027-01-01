#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import <WebKit/WebKit.h>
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
static NSWindow *win;
static WKWebView *ui;
static NSView *stage; // holds page views, above the UI
static NSMutableDictionary<NSNumber *, NSValue *> *places; // the tabs on screen, in fractions of the stage
static double paneGap;
static int front; // the tab in use
static NSMutableDictionary<NSNumber *, Tab *> *tabs;
static NSMutableDictionary<NSNumber *, WKWebsiteDataStore *> *stores;
static BOOL popover; // the UI shows through part of the page and takes its clicks
static NSString *pageJS, *rulesJSON;
static WKContentRuleList *ruleList;
static WKContentWorld *world;
static NSEdgeInsets insets;
static int nextPopup = 1000000;
static NSEvent *lastDown;
static NSMutableSet *activeDownloads;

// ---- views ----------------------------------------------------------------

@interface Root : NSView
@end
@implementation Root
- (BOOL)isFlipped { return YES; }
- (void)layout {
  [super layout];
  NSSize s = self.bounds.size;
  ui.frame = self.bounds;
  stage.frame = NSMakeRect(insets.left, insets.top, MAX(0, s.width - insets.left - insets.right),
                           MAX(0, s.height - insets.top - insets.bottom));
}
@end

static void placeTabs(void);
@interface Stage : NSView
@end
@implementation Stage
- (BOOL)isFlipped { return YES; }
- (NSView *)hitTest:(NSPoint)p { // only swallow events when a page is showing
  if (popover) return nil;
  NSView *v = [super hitTest:p];
  return v == self ? nil : v;
}
- (void)layout {
  [super layout];
  placeTabs();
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
@property int pending;
@property(strong) NSURL *shown; // address of the document on screen
@property(strong) NSAlert *alert;
@property(strong) NSTextField *field;
@property(copy) void (^finish)(BOOL ok, NSString *text);
@property(strong) NSMapTable<WKDownload *, NSURL *> *dl;
@end

static NSArray *watched(void) {
  return @[ @"URL", @"title", @"loading", @"estimatedProgress", @"canGoBack", @"canGoForward", @"hasOnlySecureContent" ];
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
  _dl = [NSMapTable strongToStrongObjectsMapTable];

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
                          injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                       forMainFrameOnly:NO
                         inContentWorld:WKContentWorld.pageWorld]];
  if (block && ruleList) [ucc addContentRuleList:ruleList];
  cfg.userContentController = ucc;

  _wv = [[WKWebView alloc] initWithFrame:stage.bounds configuration:cfg];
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
  return self;
}

- (void)shutdown {
  for (NSString *k in watched()) [_wv removeObserver:self forKeyPath:k];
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

- (void)observeValueForKeyPath:(NSString *)k ofObject:(id)o change:(NSDictionary *)c context:(void *)x { [self state]; }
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
  });
}

- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
  if (m.webView != _wv) return;
  if ([m.body isEqual:@"signin"]) return emit("signin", _ident, @"");
  if (m.frameInfo.mainFrame) return;
  if (_frames.count >= 200) [_frames removeAllObjects];
  _frames[@(++_nextFrame)] = m.frameInfo;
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
    return done(WKNavigationActionPolicyAllow, p);
  }
  done(WKNavigationActionPolicyCancel, p);
  // Never hand data to another app silently.
  NSURL *app = u ? [NSWorkspace.sharedWorkspace URLForApplicationToOpenURL:u] : nil;
  if (!app || [s isEqual:@"file"] || [s isEqual:@"javascript"]) return;
  NSAlert *al = [NSAlert new];
  al.messageText = [NSString stringWithFormat:@"Open %@?", app.lastPathComponent.stringByDeletingPathExtension];
  al.informativeText = [NSString stringWithFormat:@"%@ wants to open this link in another app:\n%@", w.URL.host ?: @"This page",
                                                  [u.absoluteString substringToIndex:MIN(300, u.absoluteString.length)]];
  [al addButtonWithTitle:@"Cancel"];
  [al addButtonWithTitle:@"Open"];
  [al beginSheetModalForWindow:win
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
  emit("commit", _ident, w.URL.absoluteString);
  [self state];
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
  [al beginSheetModalForWindow:win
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
  NSString *host = f.securityOrigin.host.length ? f.securityOrigin.host : @"This page";
  NSAlert *al = [NSAlert new];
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
  [al beginSheetModalForWindow:win
             completionHandler:^(NSModalResponse r) {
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
  [o beginSheetModalForWindow:win completionHandler:^(NSModalResponse r) { done(r == NSModalResponseOK ? o.URLs : nil); }];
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
  [activeDownloads addObject:d];
  [activeDownloads addObject:self]; // outlive the tab until done
  self.pending++;
}
- (void)untrack:(WKDownload *)d {
  if (![activeDownloads containsObject:d]) return;
  [activeDownloads removeObject:d];
  if (--self.pending == 0) [activeDownloads removeObject:self];
}
- (void)download:(WKDownload *)d
    decideDestinationUsingResponse:(NSURLResponse *)r
                 suggestedFilename:(NSString *)name
                 completionHandler:(void (^)(NSURL *))done {
  NSSavePanel *p = [NSSavePanel savePanel];
  p.nameFieldStringValue = name ?: @"download";
  p.directoryURL = [NSFileManager.defaultManager URLsForDirectory:NSDownloadsDirectory inDomains:NSUserDomainMask].firstObject;
  p.message = [NSString stringWithFormat:@"Download from %@", r.URL.host ?: @"this page"];
  [p beginSheetModalForWindow:win
            completionHandler:^(NSModalResponse m) {
              if (m != NSModalResponseOK) {
                [self untrack:d];
                return done(nil);
              }
              [NSFileManager.defaultManager removeItemAtURL:p.URL error:nil]; // the panel already confirmed replacing
              [self.dl setObject:p.URL forKey:d];
              done(p.URL);
            }];
}
- (void)downloadDidFinish:(WKDownload *)d {
  emitJ("download", _ident, @{@"name" : [self.dl objectForKey:d].lastPathComponent ?: @"", @"ok" : @YES});
  [self untrack:d];
}
- (void)download:(WKDownload *)d didFailWithError:(NSError *)e resumeData:(NSData *)x {
  NSString *n = [self.dl objectForKey:d].lastPathComponent;
  if (n) emitJ("download", _ident, @{@"name" : n, @"ok" : @NO, @"error" : e.localizedDescription ?: @""});
  [self untrack:d];
}
@end

// ---- trusted UI -----------------------------------------------------------

@interface UIBridge : NSObject <WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate, NSApplicationDelegate, NSWindowDelegate>
@property BOOL loaded;
@end
@implementation UIBridge
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
  NSString *s = [m.body isKindOfClass:NSString.class] ? m.body : @"";
  if ([s isEqual:@"drag"]) {
    if (lastDown && (NSEvent.pressedMouseButtons & 1)) [win performWindowDragWithEvent:lastDown];
  } else if ([s isEqual:@"zoom"]) {
    [win performZoom:nil];
  } else if ([s isEqual:@"focus"]) {
    [win makeFirstResponder:ui];
  } else {
    emit("ui", 0, s);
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
  o.message = @"Choose what to send to the AI model";
  [o beginSheetModalForWindow:win completionHandler:^(NSModalResponse r) { done(r == NSModalResponseOK ? o.URLs : nil); }];
}
- (void)menu:(NSMenuItem *)i { emit("menu", 0, i.representedObject); }
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)a { return YES; }
- (BOOL)applicationSupportsSecureRestorableState:(NSApplication *)a { return YES; }
- (void)application:(NSApplication *)a openURLs:(NSArray<NSURL *> *)urls {
  for (NSURL *u in urls) emit("menu", 0, [@"open:" stringByAppendingString:u.absoluteString]);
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
  item(m, @"New Tab", @"new", @"t", C);
  item(m, @"New Terminal", @"terminal", @"t", C | NSEventModifierFlagOption);
  item(m, @"Remote Computers…", @"remote", @"r", C | NSEventModifierFlagOption);
  item(m, @"Open Location…", @"location", @"l", C);
  item(m, @"Reopen Closed Tab", @"reopen", @"t", C | Sh);
  item(m, @"Close Tab", @"close", @"w", C);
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
  item(m, @"Find…", @"find", @"f", C);
  item(m, @"Find Next", @"findnext", @"g", C);
  item(m, @"Find Previous", @"findprev", @"g", C | Sh);
  m = sub(bar, @"View");
  item(m, @"Toggle AI Sidebar", @"sidebar", @"e", C);
  item(m, @"Toggle Bookmark Bar", @"bookmarkBar", @"b", C | Sh);
  item(m, @"Toggle Tools Bar", @"toolsBar", @"k", C | Sh);
  item(m, @"Stop AI", @"stopai", @".", C);
  [m addItem:NSMenuItem.separatorItem];
  item(m, @"Reload", @"reload", @"r", C);
  item(m, @"Home Page", @"home", @"h", C | Sh);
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
    reply(token, J(a), nil);
  });
}

void kcRun(const char *html, const char *js, const char *rules, const char *rulesID) {
  @autoreleasepool {
    pageJS = S(js);
    rulesJSON = S(rules);
    NSString *uiHTML = S(html);
    [NSApplication sharedApplication];
    NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
    tabs = [NSMutableDictionary new];
    stores = [NSMutableDictionary new];
    activeDownloads = [NSMutableSet new];
    world = [WKContentWorld worldWithName:@"kc"];
    bridge = [UIBridge new];
    NSApp.delegate = bridge;
    buildMenu();

    win = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1360, 860)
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
    [win center];
    [win setFrameAutosaveName:@"main"];

    Root *root = [Root new];
    WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
    cfg.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    [cfg.userContentController addScriptMessageHandler:bridge name:@"kc"];
    ui = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:cfg];
    ui.navigationDelegate = bridge;
    ui.UIDelegate = bridge;
    [ui setValue:@NO forKey:@"drawsBackground"];
    stage = [Stage new];
    stage.wantsLayer = YES;
    places = [NSMutableDictionary new];
    root.subviews = @[ ui, stage ];
    stage.hidden = YES;
    win.contentView = root;

    [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown | NSEventMaskRightMouseDown
                                          handler:^NSEvent *(NSEvent *e) {
                                            if (e.type == NSEventTypeLeftMouseDown) lastDown = e;
                                            if (e.window == win && !stage.hidden && places.count > 1) {
                                              NSView *v = [stage hitTest:[stage.superview convertPoint:e.locationInWindow fromView:nil]];
                                              for (NSNumber *k in places)
                                                if (k.intValue != front && v && [v isDescendantOf:tabs[k].pane]) emit("front", k.intValue, @"");
                                            }
                                            return e;
                                          }];
    void (^start)(void) = ^{
      [ui loadHTMLString:uiHTML baseURL:nil];
      [win makeKeyAndOrderFront:nil];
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
                                for (NSString *o in old) [store removeContentRuleListForIdentifier:o completionHandler:^(NSError *x){}];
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
    [p beginSheetModalForWindow:win
              completionHandler:^(NSModalResponse m) {
                if (m != NSModalResponseOK) return;
                NSError *e = nil;
                BOOL ok = [d writeToURL:p.URL options:NSDataWritingAtomic error:&e];
                emitJ("download", 0, @{@"name" : p.URL.lastPathComponent, @"ok" : @(ok), @"error" : e.localizedDescription ?: @""});
              }];
  });
}
void kcQuit(void) { onMain(^{ [NSApp terminate:nil]; }); }
void kcEvalUI(const char *js) {
  NSString *s = S(js);
  onMain(^{ [ui evaluateJavaScript:s completionHandler:nil]; });
}
void kcInsets(double t, double r, double b, double l) {
  onMain(^{
    insets = NSEdgeInsetsMake(t, l, b, r);
    win.contentView.needsLayout = YES;
  });
}

// ---- tabs & containers ----------------------------------------------------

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
    if (@available(macOS 12.3, *)) cfg.preferences.elementFullscreenEnabled = YES;
    cfg.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeAudio;
    Tab *t = [[Tab alloc] initWithId:tab container:c config:cfg block:block];
    objc_setAssociatedObject(t.wv, "block", @(block), OBJC_ASSOCIATION_RETAIN);
    tabs[@(tab)] = t;
  });
}
void kcCloseTab(int tab) {
  onMain(^{
    [tabs[@(tab)] shutdown];
    [tabs removeObjectForKey:@(tab)];
  });
}
static void placeTabs(void) {
  NSSize s = stage.bounds.size;
  for (NSNumber *k in tabs) {
    NSValue *v = places[k];
    NSRect r = v ? v.rectValue : NSMakeRect(0, 0, 1, 1);
    // Whole points, so that neighbours and text stay sharp.
    CGFloat x = round(r.origin.x * (s.width + paneGap)), y = round(r.origin.y * (s.height + paneGap));
    NSRect f = NSMakeRect(x, y, MAX(0, round(NSMaxX(r) * (s.width + paneGap)) - paneGap - x), MAX(0, round(NSMaxY(r) * (s.height + paneGap)) - paneGap - y));
    NSView *p = tabs[k].pane;
    if (!NSEqualRects(p.frame, f)) p.frame = f;
  }
}
void kcShow(const double *v, int n, int f, double gap) {
  NSMutableDictionary *at = [NSMutableDictionary new];
  for (int i = 0; i < n; i++, v += 5) at[@((int)v[0])] = [NSValue valueWithRect:NSMakeRect(v[1], v[2], v[3], v[4])];
  onMain(^{
    places = at;
    paneGap = gap;
    front = f;
    stage.hidden = at.count == 0;
    for (NSNumber *k in tabs) tabs[k].pane.hidden = at[k] == nil;
    placeTabs();
    NSView *to = at[@(f)] ? tabs[@(f)].wv : nil, *now = [win.firstResponder isKindOfClass:NSView.class] ? (NSView *)win.firstResponder : nil;
    if (!to) to = ui;
    if (!now || ![now isDescendantOf:to]) [win makeFirstResponder:to]; // a click has already done so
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
    if ([n isEqual:@"back"]) [w goBack];
    else if ([n isEqual:@"forward"]) [w goForward];
    else if ([n isEqual:@"reload"]) [w reload];
    else if ([n isEqual:@"stop"]) [w stopLoading];
    else if ([n isEqual:@"zoomin"]) w.pageZoom = MIN(5, w.pageZoom * 1.15);
    else if ([n isEqual:@"zoomout"]) w.pageZoom = MAX(0.3, w.pageZoom / 1.15);
    else if ([n isEqual:@"zoomreset"]) w.pageZoom = 1;
    else if ([n isEqual:@"focus"]) [win makeFirstResponder:w];
    else if ([n isEqual:@"print"] && w) {
      NSPrintOperation *op = [w printOperationWithPrintInfo:NSPrintInfo.sharedPrintInfo];
      op.view.frame = w.bounds;
      [op runOperationModalForWindow:win delegate:nil didRunSelector:NULL contextInfo:NULL];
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
  if (frame && !(f = t.frames[@(frame)])) return reply(token, nil, @"that frame is gone; read the page again");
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
void kcPopover(double x, double y, double w, double h) {
  onMain(^{
    popover = w > 0;
    if (!popover) {
      stage.layer.mask = nil;
      return;
    }
    CGMutablePathRef p = CGPathCreateMutable();
    CGPathAddRect(p, NULL, stage.bounds);
    CGPathAddRoundedRect(p, NULL, CGRectMake(x, y, w, h), 14, 14);
    CAShapeLayer *m = [CAShapeLayer layer];
    m.frame = stage.bounds;
    m.path = p;
    m.fillRule = kCAFillRuleEvenOdd;
    CGPathRelease(p);
    stage.layer.mask = m;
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
    WKWebView *w = tab ? tabs[@(tab)].wv : ui;
    if (!w) return reply(token, nil, @"that tab is closed or blank");
    WKSnapshotConfiguration *c = [WKSnapshotConfiguration new];
    // One image pixel per CSS pixel, so the model's coordinates are page coordinates.
    c.snapshotWidth = @(w.bounds.size.width / w.pageZoom / (win.backingScaleFactor ?: 1));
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
void kcMouse(int tab, double x, double y, int clicks) {
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    if (!w || tabs[@(tab)].pane.hidden) return;
    NSPoint p = [w convertPoint:NSMakePoint(x * w.pageZoom, y * w.pageZoom) toView:nil];
    NSEvent * (^ev)(NSEventType, int) = ^(NSEventType t, int n) {
      return [NSEvent mouseEventWithType:t location:p modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
                            windowNumber:win.windowNumber context:nil eventNumber:0 clickCount:n pressure:t == NSEventTypeLeftMouseDown];
    };
    [w mouseMoved:ev(NSEventTypeMouseMoved, 0)];
    for (int i = 1; i <= clicks; i++) {
      [w mouseDown:ev(NSEventTypeLeftMouseDown, i)];
      [w mouseUp:ev(NSEventTypeLeftMouseUp, i)];
    }
  });
}
// kcPress clicks at a point of the window the way the user would, for tests.
void kcPress(double x, double y) {
  onMain(^{
    NSPoint p = NSMakePoint(x, win.contentView.bounds.size.height - y);
    for (int i = 0; i < 2; i++)
      [NSApp postEvent:[NSEvent mouseEventWithType:i ? NSEventTypeLeftMouseUp : NSEventTypeLeftMouseDown location:p modifierFlags:0
                                         timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:win.windowNumber context:nil eventNumber:0 clickCount:1 pressure:!i]
               atStart:NO];
  });
}
void kcKey(int tab, const char *chars, int code, int mods) {
  NSString *c = S(chars);
  onMain(^{
    WKWebView *w = tabs[@(tab)].wv;
    if (!w || tabs[@(tab)].pane.hidden) return;
    if (win.firstResponder != w) [win makeFirstResponder:w];
    for (int i = 0; i < 2; i++) {
      NSEvent *e = [NSEvent keyEventWithType:i ? NSEventTypeKeyUp : NSEventTypeKeyDown location:NSZeroPoint modifierFlags:mods
                                   timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:win.windowNumber context:nil
                                  characters:c charactersIgnoringModifiers:c isARepeat:NO keyCode:code];
      i ? [w keyUp:e] : [w keyDown:e];
    }
  });
}
void kcDialog(int tab, bool ok, const char *text) {
  NSString *s = S(text);
  onMain(^{ [tabs[@(tab)] endDialog:ok text:s.length ? s : nil]; });
}
