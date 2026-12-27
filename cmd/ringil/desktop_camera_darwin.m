//go:build desktop && cgo

// desktop_camera_darwin.m: a page's picture by WKWebView, never shown
//
// WKWebView gives what its window shows and no more: a page taller than it
// is taken a windowful at a time, scrolled, and put together here. All on
// the main thread; no ARC, what is made here is released here.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

#import <Cocoa/Cocoa.h>
#import <Network/Network.h>
#import <WebKit/WebKit.h>
#include <stdint.h>

extern void ringilShot(uint64_t id, char *title, void *pixels, int width, int height, char *failed);

// WebKit's own, not in its public headers: asked for before they are used
@interface NSObject (RingilWebKit)
- (id)initNonPersistentConfiguration;
- (void)setAllowsServerPreconnect:(BOOL)allowed;
- (id)_initWithConfiguration:(id)c;
@end

// ringil_shot_store keeps nothing, has nothing of the app's, and opens no
// connection ahead: a page's policy stops neither one it asks for
// (preconnect) nor the one WebKit makes as a link is followed, before it
// asks whether it may be (CI 27/12: past the proxy too)
static WKWebsiteDataStore *ringil_shot_store(void) {
	id c = [[[NSClassFromString(@"_WKWebsiteDataStoreConfiguration") alloc] initNonPersistentConfiguration] autorelease];
	if (![c respondsToSelector:@selector(setAllowsServerPreconnect:)] ||
	    ![WKWebsiteDataStore instancesRespondToSelector:@selector(_initWithConfiguration:)])
		return [WKWebsiteDataStore nonPersistentDataStore];
	[c setAllowsServerPreconnect:NO];
	return [[[WKWebsiteDataStore alloc] _initWithConfiguration:c] autorelease];
}

@interface RingilShot : NSObject <WKNavigationDelegate, WKScriptMessageHandler> {
@public
	uint64_t number;
	WKWebView *view;
	NSString *link, *ready, *said;
	int width, height, tall, tallest;
	CGContextRef sheet;
	BOOL asked;
}
- (void)begin;
- (void)end;
@end

static RingilShot *ringil_now; // one at a time: camera.go

@implementation RingilShot

- (void)failed:(NSString *)why {
	if (ringil_now == self) ringilShot(number, "", NULL, 0, 0, (char *)why.UTF8String);
}

- (void)begin {
	WKWebViewConfiguration *c = [[WKWebViewConfiguration alloc] init];
	WKWebsiteDataStore *store = ringil_shot_store();
	if (@available(macOS 14.0, *)) {
		// all but this computer goes to a proxy that is not there
		nw_endpoint_t nowhere = nw_endpoint_create_host("127.0.0.1", "1");
		nw_proxy_config_t proxy = nw_proxy_config_create_http_connect(nowhere, NULL);
		nw_proxy_config_add_excluded_domain(proxy, "127.0.0.1");
		store.proxyConfigurations = @[ proxy ];
		nw_release(proxy);
		nw_release(nowhere);
	}
	c.websiteDataStore = store;
	[c.userContentController addScriptMessageHandler:self name:@"ringil"];
	c.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeAll;
	view = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, width, height) configuration:c];
	[c release];
	view.navigationDelegate = self;
	[view loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:link]]];
}

- (void)end {
	[view.configuration.userContentController removeScriptMessageHandlerForName:@"ringil"];
	view.navigationDelegate = nil;
	[view stopLoading];
	SEL kill = NSSelectorFromString(@"_killWebContentProcess"); // a script may never end
	if ([view respondsToSelector:kill]) [view performSelector:kill];
	[view release];
	[link release];
	[ready release];
	[said release];
	if (sheet) CGContextRelease(sheet);
	view = nil;
	sheet = NULL;
}

// the page's own link and no other: it goes nowhere, opens nothing
- (void)webView:(WKWebView *)v decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))decide {
	NSString *to = a.request.URL.absoluteString;
	BOOL own = a.targetFrame && ([to isEqualToString:link] || [to hasPrefix:[link stringByAppendingString:@"#"]] || [to isEqualToString:@"about:srcdoc"]);
	decide(own ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webView:(WKWebView *)v didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e {
	if (!v.URL || [v.URL.absoluteString isEqualToString:@"about:blank"]) [self failed:e.localizedDescription];
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)v {
	[self failed:@"the page stopped the browser"];
}

- (void)userContentController:(WKUserContentController *)u didReceiveScriptMessage:(WKScriptMessage *)m {
	NSString *told = m.body;
	if (asked || ringil_now != self || ![told isKindOfClass:[NSString class]] || ![told hasPrefix:ready]) return;
	asked = YES;
	said = [[told substringFromIndex:ready.length] copy]; // " tall wide ..."
	NSArray *words = [said componentsSeparatedByString:@" "];
	tall = words.count > 1 ? [words[1] intValue] : height;
	tall = MIN(MAX(tall, height), tallest);
	if (height < 100) { // a drawing: no window's height matters to it, taken at once
		height = tall;
		view.frame = NSMakeRect(0, 0, width, height);
	}
	CGColorSpaceRef rgb = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
	sheet = CGBitmapContextCreate(NULL, width, tall, 8, (size_t)width * 4, rgb, (CGBitmapInfo)kCGImageAlphaPremultipliedLast);
	CGColorSpaceRelease(rgb);
	if (!sheet) {
		[self failed:@"its picture is too large"];
		return;
	}
	CGContextSetRGBFillColor(sheet, 1, 1, 1, 1);
	CGContextFillRect(sheet, CGRectMake(0, 0, width, tall));
	if (tall <= height) {
		[self takeFrom:0];
		return;
	}
	// what stays in the window as the page scrolls stays where it is
	// instead, or each windowful would have it again
	// nothing pulls the page back as it is gone through
	[view evaluateJavaScript:@"{ const still = new CSSStyleSheet(); still.replaceSync('*{scroll-snap-type:none!important;scroll-behavior:auto!important}');"
		"document.adoptedStyleSheets = [...document.adoptedStyleSheets, still]; } 0"
		completionHandler:^(id r, NSError *e) { [self takeFrom:0]; }];
}

// takeFrom takes the windowful at y, then those after it
- (void)takeFrom:(int)y {
	if (ringil_now != self) return;
	NSString *to = [NSString stringWithFormat:@"scrollTo({top: %d, behavior: 'instant'}); Math.round(scrollY)", y];
	[view evaluateJavaScript:to completionHandler:^(id at, NSError *e) {
		if (ringil_now != self) return;
		int top = [at isKindOfClass:[NSNumber class]] ? [at intValue] : y;
		WKSnapshotConfiguration *c = [[[WKSnapshotConfiguration alloc] init] autorelease];
		c.rect = NSMakeRect(0, 0, width, height);
		[view takeSnapshotWithConfiguration:c completionHandler:^(NSImage *image, NSError *err) {
			if (ringil_now != self) return;
			CGImageRef shown = [image CGImageForProposedRect:NULL context:nil hints:nil];
			if (!shown) {
				[self failed:err ? err.localizedDescription : @"no picture"];
				return;
			}
			CGContextDrawImage(sheet, CGRectMake(0, tall - top - height, width, height), shown); // from the bottom up
			if (y + height < tall) {
				[self takeFrom:y + height];
				return;
			}
			ringilShot(number, (char *)said.UTF8String, CGBitmapContextGetData(sheet), width, tall, NULL);
		}];
	}];
}

@end

void ringil_shot_end(uint64_t id);

void ringil_shot_start(uint64_t id, const char *link, const char *ready, int width, int height, int tallest) {
	if (ringil_now) ringil_shot_end(ringil_now->number);
	RingilShot *s = [[RingilShot alloc] init];
	s->number = id;
	s->link = [[NSString alloc] initWithUTF8String:link];
	s->ready = [[NSString alloc] initWithUTF8String:ready];
	s->width = width;
	s->height = height;
	s->tallest = tallest;
	ringil_now = s;
	[s begin];
}

void ringil_shot_end(uint64_t id) {
	RingilShot *s = ringil_now;
	if (!s || s->number != id) return;
	ringil_now = nil;
	[s end];
	[s release];
}
