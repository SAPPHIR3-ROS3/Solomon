//go:build cgo

package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/message.h>

static WKWebView *solomonFindWebView(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) {
		return (WKWebView *)view;
	}
	for (NSView *child in view.subviews) {
		WKWebView *found = solomonFindWebView(child);
		if (found) {
			return found;
		}
	}
	return nil;
}

static int solomonDisableWebRTC(void) {
	__block int disabled = 0;
	dispatch_sync(dispatch_get_main_queue(), ^{
		SEL setter = NSSelectorFromString(@"_setPeerConnectionEnabled:");
		for (NSWindow *window in [NSApp windows]) {
			WKWebView *webview = solomonFindWebView(window.contentView);
			WKPreferences *preferences = webview.configuration.preferences;
			if ([preferences respondsToSelector:setter]) {
				((void (*)(id, SEL, BOOL))objc_msgSend)(preferences, setter, NO);
				disabled = 1;
			}
		}
	});
	return disabled;
}
*/
import "C"

func disableWebRTC() bool { return C.solomonDisableWebRTC() == 1 }
