//go:build darwin && cgo && !ios && appkitcheck

#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#include <stdbool.h>
#include <string.h>
#include <unistd.h>

// Read the public accessibility attributes as a client. Only address
// this test process and never ask to change its accessibility privileges.
static id attribute(id item, CFStringRef key) {
    CFTypeRef value = NULL;
    if (AXUIElementCopyAttributeValue((__bridge AXUIElementRef)item, key, &value) != kAXErrorSuccess) return nil;
    return CFBridgingRelease(value);
}

static void receivedChange(AXObserverRef observer, AXUIElementRef element,
                           CFStringRef name, void *context) {
    *(bool *)context = true;
}

// Listen on the client thread while the main thread continues to draw.
// Register for one event on one control in this process only. Some hosts
// permit actions but deny observers. Still exercise the action there.
static const char *checkChange(id item, CFStringRef event, int *notice,
                               const char *(^apply)(void)) {
    AXUIElementRef control = (__bridge AXUIElementRef)item;
    AXObserverRef observer = NULL;
    bool received = false;
    AXError status = AXObserverCreate(getpid(), receivedChange, &observer);
    if (status == kAXErrorSuccess)
        status = AXObserverAddNotification(observer, control, event, &received);
    if (status != kAXErrorSuccess) {
        if (observer) CFRelease(observer);
        if (status == kAXErrorInvalidUIElement || status == kAXErrorIllegalArgument)
            return "invalid accessibility observer target";
        *notice = status;
        return apply();
    }

    CFRunLoopRef loop = CFRunLoopGetCurrent();
    CFRunLoopSourceRef source = AXObserverGetRunLoopSource(observer);
    CFRunLoopAddSource(loop, source, kCFRunLoopDefaultMode);
    const char *problem = apply();
    NSTimeInterval deadline = NSProcessInfo.processInfo.systemUptime + 4;
    while (!problem && !received && NSProcessInfo.processInfo.systemUptime < deadline) {
        SInt32 result = CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.05, true);
        if (result == kCFRunLoopRunFinished || result == kCFRunLoopRunStopped) break;
    }
    CFRunLoopRemoveSource(loop, source, kCFRunLoopDefaultMode);
    AXObserverRemoveNotification(observer, control, event);
    CFRelease(observer);
    if (problem) return problem;
    if (!received) return "no change notification reached the accessibility client";
    *notice = 1;
    return NULL;
}

static const char *checkConflict(NSArray *children, NSString *expected, int *advance) {
    id note = nil, next = nil;
    for (id item in children) {
        id role = attribute(item, kAXRoleAttribute);
        if ([role isEqual:NSAccessibilityStaticTextRole] && [attribute(item, kAXValueAttribute) isEqual:expected])
            note = item;
        if (advance && [role isEqual:NSAccessibilityButtonRole]) {
            NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
            if ([label isEqual:@"Next conflict"]) next = item;
        }
        if (note && (!advance || next)) break;
    }
    if (!note) return "could not read the full conflict text";
    if (!advance) return NULL;
    if (!next) return "could not find Next conflict";
    return checkChange(note, kAXValueChangedNotification, advance, ^const char *(void) {
        if (AXUIElementPerformAction((__bridge AXUIElementRef)next, kAXPressAction) != kAXErrorSuccess)
            return "accessibility press on Next conflict failed";
        return NULL;
    });
}

static const char *checkSiblings(id focus, NSString *conflict, int *advance) {
    id parent = attribute(focus, kAXParentAttribute);
    if (!parent || CFGetTypeID((__bridge CFTypeRef)parent) != AXUIElementGetTypeID())
        return "missing accessibility parent";
    if (![attribute(parent, kAXRoleAttribute) isEqual:NSAccessibilityGroupRole])
        return "expected the editor group";
    NSArray *children = attribute(parent, kAXChildrenAttribute);
    if (![children isKindOfClass:NSArray.class]) return "missing published controls";
    if (conflict) return checkConflict(children, conflict, advance);
    BOOL accent = NO;
    id undo = nil;
    for (id item in children) {
        id role = attribute(item, kAXRoleAttribute);
        if (![role isEqual:NSAccessibilityButtonRole]) continue;
        NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
        if ([label hasPrefix:@"Track 1 step 1: accent"]) {
            accent = [attribute(item, kAXSelectedAttribute) boolValue];
            if (!accent) return "accent did not expose its selection";
        }
        if ([label isEqual:@"Undo"]) undo = item;
        if (accent && undo) break;
    }
    if (!accent) return "could not find the first accent";
    if (!undo) return "could not find Undo";
    if (AXUIElementPerformAction((__bridge AXUIElementRef)undo, kAXPressAction) != kAXErrorSuccess)
        return "accessibility press on Undo failed";
    return NULL;
}

// The client uses screen coordinates. Ask for the selected stroke's
// bounds and find the character under their centre through the same API.
static const char *checkTextBounds(id item, id selection, CFRange range, CFIndex length) {
    id visible = attribute(item, kAXVisibleCharacterRangeAttribute);
    CFRange span;
    if (!visible || CFGetTypeID((__bridge CFTypeRef)visible) != AXValueGetTypeID() ||
        !AXValueGetValue((__bridge AXValueRef)visible, kAXValueCFRangeType, &span) ||
        span.location != 0 || span.length != length) return "expected the entire field in view";
    AXUIElementRef field = (__bridge AXUIElementRef)item;
    CFTypeRef bounds = NULL;
    if (AXUIElementCopyParameterizedAttributeValue(field, kAXBoundsForRangeParameterizedAttribute,
        (__bridge CFTypeRef)selection, &bounds) != kAXErrorSuccess || !bounds)
        return "missing bounds for the notation range";
    CGRect box;
    BOOL found = CFGetTypeID(bounds) == AXValueGetTypeID() &&
        AXValueGetValue((AXValueRef)bounds, kAXValueCGRectType, &box);
    CFRelease(bounds);
    if (!found || CGRectIsEmpty(box)) return "empty character or caret frame";
    if (range.length == 0) return box.size.width <= 1 ? NULL : "caret spans more than a point";
    CGPoint middle = CGPointMake(CGRectGetMidX(box), CGRectGetMidY(box));
    AXValueRef point = AXValueCreate(kAXValueCGPointType, &middle);
    if (!point) return "could not create screen point";
    CFTypeRef hit = NULL;
    AXError status = AXUIElementCopyParameterizedAttributeValue(field, kAXRangeForPositionParameterizedAttribute,
        point, &hit);
    CFRelease(point);
    if (status != kAXErrorSuccess || !hit) return "missing character at screen point";
    found = CFGetTypeID(hit) == AXValueGetTypeID() && AXValueGetValue((AXValueRef)hit, kAXValueCFRangeType, &span);
    CFRelease(hit);
    if (!found || span.location != range.location || span.length != range.length)
        return "screen point did not land on the selected stroke";
    return NULL;
}

// Read the actual range advertised to an accessibility client. On the
// second pass the caret must have advanced past the new ghost note.
static const char *checkNotation(id item, NSString *value, BOOL replace) {
    if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilityTextFieldRole] ||
        ![attribute(item, kAXValueAttribute) isEqual:value] ||
        ![attribute(item, kAXNumberOfCharactersAttribute) isEqual:@(value.length)])
        return "missing notation or character count";
    id selection = attribute(item, kAXSelectedTextRangeAttribute);
    CFRange range;
    if (!selection || CFGetTypeID((__bridge CFTypeRef)selection) != AXValueGetTypeID() ||
        !AXValueGetValue((__bridge AXValueRef)selection, kAXValueCFRangeType, &range))
        return "missing notation selection range";
    const char *problem = checkTextBounds(item, selection, range, value.length);
    if (problem) return problem;
    AXUIElementRef field = (__bridge AXUIElementRef)item;
    if (replace) {
        if (range.location != 2 || range.length != 1 || ![attribute(item, kAXSelectedTextAttribute) isEqual:@"x"])
            return "expected the stroke on step three to be selected";
        if (AXUIElementSetAttributeValue(field, kAXSelectedTextAttribute, CFSTR("g")) != kAXErrorSuccess)
            return "could not replace the selected stroke";
    } else {
        if (range.location != 3 || range.length != 0) return "expected the caret after the ghost note";
        range = CFRangeMake(2, 1);
        AXValueRef stroke = AXValueCreate(kAXValueCFRangeType, &range);
        if (!stroke) return "could not create the notation range";
        AXError status = AXUIElementSetAttributeValue(field, kAXSelectedTextRangeAttribute, stroke);
        CFRelease(stroke);
        if (status != kAXErrorSuccess) return "could not select the ghost note";
    }
    return NULL;
}

// A drum emoji and an e with a combining accent each occupy two UTF-16
// units. Probe the second unit and expect the whole character back.
static const char *checkDraft(id item, NSString *value) {
    if (![attribute(item, kAXValueAttribute) isEqual:value] ||
        ![attribute(item, kAXSelectedTextAttribute) isEqual:[value substringWithRange:NSMakeRange(1,4)]])
        return "incorrect selection in the pasted draft";
    AXUIElementRef field = (__bridge AXUIElementRef)item;
    for (NSNumber *index in @[@2, @4]) {
        CFTypeRef result = NULL;
        if (AXUIElementCopyParameterizedAttributeValue(field, kAXRangeForIndexParameterizedAttribute,
            (__bridge CFTypeRef)index, &result) != kAXErrorSuccess || !result)
            return "missing character at text index";
        id selection = CFBridgingRelease(result);
        CFRange range;
        if (CFGetTypeID((__bridge CFTypeRef)selection) != AXValueGetTypeID() ||
            !AXValueGetValue((__bridge AXValueRef)selection, kAXValueCFRangeType, &range) ||
            range.location != index.integerValue - 1 || range.length != 2)
            return "split a character in the pasted draft";
        const char *problem = checkTextBounds(item, selection, range, value.length);
        if (problem) return problem;
    }
    if (AXUIElementSetAttributeValue(field, kAXSelectedTextAttribute, CFSTR(".")) != kAXErrorSuccess)
        return "could not replace the pasted characters with a rest";
    return NULL;
}

// The transport replaces Stop with Play in the same place on screen.
// Keep the client's old reference for a second press after Play appears.
static const char *checkTransport(id item, NSString *label, BOOL stop) {
    static id previousStop;
    NSString *name = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
    if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilityButtonRole] ||
        ![name isEqual:label] || ![attribute(item, kAXEnabledAttribute) boolValue])
        return "expected focus on the active transport button";
    if (stop) {
        previousStop = item;
        if (AXUIElementPerformAction((__bridge AXUIElementRef)item, kAXPressAction) != kAXErrorSuccess)
            return "accessibility press on Stop failed";
        return NULL;
    }
    id stale = previousStop;
    previousStop = nil;
    if (!stale || [stale isEqual:item] || [attribute(stale, kAXEnabledAttribute) boolValue])
        return "previous Stop is still active";
    // macOS may discard the old element or forward the action. The
    // window test checks that neither path actually restarts the player.
    AXUIElementPerformAction((__bridge AXUIElementRef)stale, kAXPressAction);
    return NULL;
}

const char *syzygoCheckClient(const char *action, const char *expected, int *unavailable, int *notice) {
    @autoreleasepool {
        AXUIElementRef app = AXUIElementCreateApplication(getpid());
        if (!app) return "could not address test application";
        AXUIElementSetMessagingTimeout(app, 2);
        CFTypeRef focus = NULL;
        AXError status = AXUIElementCopyAttributeValue(app, kAXFocusedUIElementAttribute, &focus);
        CFRelease(app);
        if (status != kAXErrorSuccess) {
            if (status == kAXErrorAPIDisabled || status == kAXErrorCannotComplete || !AXIsProcessTrusted()) {
                *unavailable = status;
                return NULL;
            }
            return "accessibility client could not find a focused element";
        }
        if (!focus || CFGetTypeID(focus) != AXUIElementGetTypeID()) {
            if (focus) CFRelease(focus);
            return "invalid accessibility focus";
        }
        id item = CFBridgingRelease(focus);
        NSString *value = [NSString stringWithUTF8String:expected];
        if (strcmp(action, "press stop") == 0) return checkTransport(item, value, YES);
        if (strcmp(action, "retired stop") == 0) return checkTransport(item, value, NO);
        if (strcmp(action, "replace stroke") == 0) {
            return checkChange(item, kAXValueChangedNotification, notice, ^const char *(void) {
                return checkNotation(item, value, YES);
            });
        }
        if (strcmp(action, "select ghost") == 0) {
            return checkChange(item, kAXSelectedTextChangedNotification, notice, ^const char *(void) {
                return checkNotation(item, value, NO);
            });
        }
        if (strcmp(action, "repair draft") == 0) return checkDraft(item, value);
        BOOL advance = strcmp(action, "next conflict") == 0;
        if (advance || strcmp(action, "conflict") == 0) {
            if (!value.length) return "missing conflict to check";
            return checkSiblings(item, value, advance ? notice : NULL);
        }
        if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilitySliderRole] ||
            ![attribute(item, kAXValueAttribute) isEqual:@(value.integerValue)] ||
            ![attribute(item, kAXValueDescriptionAttribute) isEqual:value])
            return "expected the focused slider and its updated value";
        if (strcmp(action, "move down") == 0 || strcmp(action, "move up") == 0 ||
            strcmp(action, "position") == 0) {
            NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
            NSString *name = [NSString stringWithFormat:@"Track %ld position", (long)value.integerValue];
            if (![label isEqual:name] || ![attribute(item, kAXMinValueAttribute) isEqual:@1] ||
                ![attribute(item, kAXMaxValueAttribute) isEqual:@4])
                return "expected the moved track's position and range";
            if (strcmp(action, "position") == 0) return NULL;
            CFStringRef change = strcmp(action, "move down") == 0 ? kAXIncrementAction : kAXDecrementAction;
            if (AXUIElementPerformAction((__bridge AXUIElementRef)item, change) != kAXErrorSuccess)
                return "could not move the focused track";
            return NULL;
        }
        if (strcmp(action, "increment") == 0) {
            return checkChange(item, kAXValueChangedNotification, notice, ^const char *(void) {
                if (AXUIElementPerformAction((__bridge AXUIElementRef)item, kAXIncrementAction) != kAXErrorSuccess)
                    return "could not increment the tempo through accessibility";
                return NULL;
            });
        }
        if (strcmp(action, "undo") == 0) return checkSiblings(item, nil, NULL);
        return "unknown accessibility check";
    }
}
