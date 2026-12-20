//go:build darwin && !ios

#import <AppKit/AppKit.h>

int clipSetM(const char *text) {
	NSString *s = [NSString stringWithUTF8String:text];
	if (s == nil) {
		return 0;
	}
	NSPasteboard *pb = [NSPasteboard generalPasteboard];
	NSPasteboardType concealed = @"org.nspasteboard.ConcealedType";
	[pb clearContents];
	[pb declareTypes:@[NSPasteboardTypeString, concealed] owner:nil];
	BOOL ok = [pb setString:s forType:NSPasteboardTypeString];
	[pb setData:[NSData data] forType:concealed];
	return ok ? 1 : 0;
}
