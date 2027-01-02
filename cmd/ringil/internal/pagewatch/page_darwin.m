//go:build desktop && darwin && cgo

// page_darwin.m: the process of the window's page
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static WKWebView *ringil_page_in(NSView *v) {
	if ([v isKindOfClass:[WKWebView class]]) return (WKWebView *)v;
	for (NSView *s in v.subviews) {
		WKWebView *w = ringil_page_in(s);
		if (w) return w;
	}
	return nil;
}

// ringil_page_process is its pid, 0 where WebKit does not say it
int ringil_page_process(void *window) {
	WKWebView *w = ringil_page_in(((NSWindow *)window).contentView);
	if (!w || ![w respondsToSelector:NSSelectorFromString(@"_webProcessIdentifier")]) return 0;
	return [[w valueForKey:@"_webProcessIdentifier"] intValue];
}
