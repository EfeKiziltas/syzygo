#!/usr/bin/env bash
# The Open SDK has public C symbols but omits Objective-C class exports.
# Supply the linker's view of the classes used by the desktop app. These
# files stay on the build host. The Mac loads its own system frameworks.
set -euo pipefail
out="$1"
framework() {
    local name=$1
    shift
    local source="$SDKROOT/System/Library/Frameworks/$name.framework/$name.tbd"
    mkdir -p "$out/$name.framework"
    local IFS=,
    sed "/^    symbols:/i\\    objc-classes: [ $* ]" "$source" > "$out/$name.framework/$name.tbd"
}
framework AppKit NSAccessibilityElement NSApplication NSCursor NSEvent NSMenu NSMenuItem \
    NSOpenPanel NSPasteboard NSRunningApplication NSSavePanel NSScreen NSTextInputContext NSView NSWindow NSWorkspace
framework CoreFoundation NSArray NSConstantArray NSData NSDictionary NSMutableArray NSMutableDictionary NSURL
framework Foundation NSAttributedString NSNotificationCenter NSNumber NSProcessInfo NSString NSThread
framework Metal MTLRenderPassDescriptor MTLRenderPipelineDescriptor MTLSamplerDescriptor MTLTextureDescriptor MTLVertexDescriptor
framework QuartzCore CAMetalLayer
