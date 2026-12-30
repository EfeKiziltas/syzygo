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

static const char *checkExplanation(NSArray *children, NSString *expected, NSString *position, int *advance) {
    if (!expected.length) return "missing explanation to check";
    id note = nil, next = nil;
    BOOL foundPosition = !position, foundPage = !position;
    for (id item in children) {
        id role = attribute(item, kAXRoleAttribute);
        if ([role isEqual:NSAccessibilityStaticTextRole]) {
            id value = attribute(item, kAXValueAttribute);
            if ([value isEqual:expected]) note = item;
            if ([value isEqual:position]) foundPosition = YES;
            if ([value isEqual:@"Beats 1–14 of 42"]) foundPage = YES;
        }
        if (advance && [role isEqual:NSAccessibilityButtonRole]) {
            NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
            if ([label isEqual:@"Next conflict"]) next = item;
        }
        if (note && foundPosition && foundPage && (!advance || next)) break;
    }
    if (!note) return "could not read the full explanation";
    if (!foundPosition || !foundPage) return "missing the conflict number or beat range";
    if (!advance) return NULL;
    if (!next) return "could not find Next conflict";
    return checkChange(note, kAXValueChangedNotification, advance, ^const char *(void) {
        if (AXUIElementPerformAction((__bridge AXUIElementRef)next, kAXPressAction) != kAXErrorSuccess)
            return "accessibility press on Next conflict failed";
        return NULL;
    });
}

static NSArray *siblings(id focus) {
    id parent = attribute(focus, kAXParentAttribute);
    if (!parent || CFGetTypeID((__bridge CFTypeRef)parent) != AXUIElementGetTypeID() ||
        ![attribute(parent, kAXRoleAttribute) isEqual:NSAccessibilityGroupRole]) return nil;
    NSArray *children = attribute(parent, kAXChildrenAttribute);
    return [children isKindOfClass:NSArray.class] ? children : nil;
}

static id button(NSArray *children, NSString *prefix) {
    for (id item in children) {
        if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilityButtonRole]) continue;
        NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
        if ([label hasPrefix:prefix]) return item;
    }
    return nil;
}

static const char *turnPage(id item, NSString *label, NSString *beats, int *notice) {
    NSArray *children = siblings(item);
    id target = button(children, label);
    if (!target || ![attribute(target, kAXEnabledAttribute) boolValue])
        return "missing page control";
    for (id part in children) {
        if (![attribute(part, kAXRoleAttribute) isEqual:NSAccessibilityStaticTextRole] ||
            ![attribute(part, kAXValueAttribute) isEqual:beats]) continue;
        return checkChange(part, kAXValueChangedNotification, notice, ^const char *(void) {
            if (AXUIElementPerformAction((__bridge AXUIElementRef)target, kAXPressAction) != kAXErrorSuccess)
                return "could not change the page";
            return NULL;
        });
    }
    return "could not read the beat range before pressing the page control";
}

// Open and cancel a system sheet while reading the second conflict.
// Focus should return to a new button for the same action.
static const char *secondConflict(id item, NSString *value, BOOL restored) {
    static id beforeSheet;
    NSArray *children = siblings(item);
    if (![button(children, @"Next conflict") isEqual:item] ||
        ![attribute(item, kAXEnabledAttribute) boolValue])
        return "expected focus on Next conflict";
    if (restored) {
        id stale = beforeSheet;
        beforeSheet = nil;
        if (!stale || [stale isEqual:item] || [attribute(stale, kAXEnabledAttribute) boolValue])
            return "previous Next conflict still active after Cancel";
        AXUIElementPerformAction((__bridge AXUIElementRef)stale, kAXPressAction);
    } else {
        beforeSheet = item;
    }
    return checkExplanation(children, value, @"Conflict 2 of 9", NULL);
}

// Ask for focus the way a reader does, without a click or a selection
// change. Observe the application, then query its focused control again.
static const char *focusNotation(id application, id item, int *notice) {
    NSArray *children = siblings(item);
    if (![button(children, @"Track 1 settings") isEqual:item])
        return "expected focus on the track settings button";
    for (id child in children) {
        if (![attribute(child, kAXRoleAttribute) isEqual:NSAccessibilityTextFieldRole]) continue;
        id label = attribute(child, kAXDescriptionAttribute) ?: attribute(child, kAXTitleAttribute);
        if (![label isEqual:@"Track 1 notation"]) continue;
        return checkChange(application, kAXFocusedUIElementChangedNotification, notice, ^const char *(void) {
            AXUIElementRef field = (__bridge AXUIElementRef)child;
            Boolean writable = false;
            if (AXUIElementIsAttributeSettable(field, kAXFocusedAttribute, &writable) != kAXErrorSuccess || !writable)
                return "notation does not offer focus";
            if (AXUIElementSetAttributeValue(field, kAXFocusedAttribute, kCFBooleanTrue) != kAXErrorSuccess)
                return "could not focus the notation field";
            return NULL;
        });
    }
    return "could not find the notation field";
}

static const char *checkUndo(id item) {
    NSArray *children = siblings(item);
    if (!children) return "missing published controls";
    id accent = button(children, @"Track 1 step 1: accent");
    if (!accent || ![attribute(accent, kAXSelectedAttribute) boolValue])
        return "could not find the selected accent";
    id undo = button(children, @"Undo");
    if (!undo) return "could not find Undo";
    if (AXUIElementPerformAction((__bridge AXUIElementRef)undo, kAXPressAction) != kAXErrorSuccess)
        return "accessibility press on Undo failed";
    return NULL;
}

// A fader and its editable number both support increments. Only the
// number can open a field, and both must describe the same level.
static const char *openVolume(id focus, NSString *value) {
    BOOL found = NO;
    for (id item in siblings(focus)) {
        if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilitySliderRole]) continue;
        NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
        BOOL field = [label isEqual:@"Edit Track 1 volume"];
        if (!field && ![label isEqual:@"Track 1 volume"]) continue;
        if (![attribute(item, kAXValueAttribute) isEqual:@(value.integerValue)] ||
            ![attribute(item, kAXValueDescriptionAttribute) isEqual:value])
            return "track volume and its number disagree";
        if (field) {
            if (!found || ![attribute(item, kAXHelpAttribute) isEqual:@"Press to type a value"])
                return "expected the volume fader followed by its editable number";
            if (AXUIElementPerformAction((__bridge AXUIElementRef)item, kAXPressAction) != kAXErrorSuccess)
                return "could not open the volume field";
            return NULL;
        }
        found = YES;
    }
    return "missing the editable volume";
}

// The scrollbar is focused in the compact editor. Keep the client's
// first pad across a page change, including the return to the same row.
static const char *checkScroll(id item, const char *action, int *notice) {
    static id oldPad;
    if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilityScrollBarRole] ||
        ![attribute(item, kAXOrientationAttribute) isEqual:(__bridge NSString *)kAXVerticalOrientationValue] ||
        ![attribute(item, kAXMinValueAttribute) isEqual:@0] ||
        ![attribute(item, kAXMaxValueAttribute) isEqual:@1])
        return "expected focus on the vertical scrollbar with range zero to one";

    NSArray *children = siblings(item);
    if (!children) return "could not read controls beside the scrollbar";
    id pad = button(children, @"Track 1 step 1:");
    NSNumber *position = attribute(item, kAXValueAttribute);
    BOOL back = strcmp(action, "page back") == 0;
    if (back) {
        if (pad || position.doubleValue <= 0 || !oldPad)
            return "first step still on screen after scrolling";
        if ([attribute(oldPad, kAXEnabledAttribute) boolValue]) return "hidden step still enabled";
        AXUIElementPerformAction((__bridge AXUIElementRef)oldPad, kAXPressAction);
    } else {
        if (!pad || ![attribute(pad, kAXSelectedAttribute) boolValue] || ![position isEqual:@0] ||
            ![attribute(item, kAXValueDescriptionAttribute) isEqual:@"0%"])
            return "expected the selected accent at the top";
        if (strcmp(action, "page restored") == 0) {
            if (!oldPad || [oldPad isEqual:pad]) return "reused a hidden step";
            AXUIElementPerformAction((__bridge AXUIElementRef)oldPad, kAXPressAction);
            oldPad = nil;
            return NULL;
        }
        oldPad = pad;
    }
    return checkChange(item, kAXValueChangedNotification, notice, ^const char *(void) {
        CFStringRef change = back ? kAXDecrementAction : kAXIncrementAction;
        if (AXUIElementPerformAction((__bridge AXUIElementRef)item, change) != kAXErrorSuccess)
            return "accessibility scrollbar action failed";
        return NULL;
    });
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
        id application = CFBridgingRelease(app);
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
        if (strcmp(action, "press step") == 0) {
            NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
            NSString *step = [@"Track 1 step 1: " stringByAppendingString:value];
            BOOL selected = ![value hasPrefix:@"rest "];
            if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilityButtonRole] ||
                ![label isEqual:step] || ![attribute(item, kAXSelectedAttribute) isEqual:@(selected)])
                return "missing the focused step's current stroke, selection or next action";
            return checkChange(item, kAXTitleChangedNotification, notice, ^const char *(void) {
                if (AXUIElementPerformAction((__bridge AXUIElementRef)item, kAXPressAction) != kAXErrorSuccess)
                    return "could not change the first step";
                return NULL;
            });
        }
        if (strcmp(action, "open volume") == 0) return openVolume(item, value);
        if (strcmp(action, "type volume") == 0 || strcmp(action, "undo volume") == 0) {
            NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
            if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilityTextFieldRole] ||
                ![label isEqual:@"Edit Track 1 volume"] || ![attribute(item, kAXValueAttribute) isEqual:value])
                return "expected focus on the track volume field";
            if (strcmp(action, "undo volume") == 0) return checkUndo(item);
            if (![attribute(item, kAXSelectedTextAttribute) isEqual:value])
                return "opening volume did not select the whole number";
            if (AXUIElementSetAttributeValue((__bridge AXUIElementRef)item, kAXSelectedTextAttribute,
                                             CFSTR("51")) != kAXErrorSuccess)
                return "could not replace the selected volume";
            return NULL;
        }
        if (strcmp(action, "closed warning") == 0) {
            NSArray *children = siblings(item);
            if (![button(children, @"Track 1 settings") isEqual:item])
                return "closing notation did not return focus to track settings";
            return checkExplanation(children, value, nil, NULL);
        }
        if (strcmp(action, "focus notation") == 0) return focusNotation(application, item, notice);
        if (strcmp(action, "notation help") == 0) {
            if (![attribute(item, kAXRoleAttribute) isEqual:NSAccessibilityTextFieldRole] ||
                ![attribute(item, kAXFocusedAttribute) boolValue] ||
                ![attribute(item, kAXHelpAttribute) isEqual:value] ||
                ![attribute(item, kAXValueAttribute) isEqual:@"X.x.x.."])
                return "missing focus, notation help or original steps";
            return NULL;
        }
        if (strcmp(action, "page down") == 0 || strcmp(action, "page back") == 0 ||
            strcmp(action, "page restored") == 0) return checkScroll(item, action, notice);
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
        if (strcmp(action, "overview") == 0 || strcmp(action, "limb notice") == 0) {
            BOOL link = strcmp(action, "overview") == 0;
            NSString *role = link ? @"AXLink" : NSAccessibilityButtonRole;
            NSString *help = link ? @"Show the overview" : @"Show the limb check in the overview";
            if (![attribute(item, kAXRoleAttribute) isEqual:role])
                return "incorrect role for the overview shortcut";
            if (![attribute(item, kAXHelpAttribute) isEqual:help])
                return "missing help for the overview shortcut";
            if (!link) {
                NSString *label = attribute(item, kAXDescriptionAttribute) ?: attribute(item, kAXTitleAttribute);
                if (![label isEqual:value]) return "wrong limb warning";
            }
            if (![attribute(item, kAXFocusedAttribute) boolValue])
                return "the overview shortcut did not report focus";
            return checkChange(application, kAXFocusedUIElementChangedNotification, notice, ^const char *(void) {
                if (AXUIElementPerformAction((__bridge AXUIElementRef)item, kAXPressAction) != kAXErrorSuccess)
                    return "could not follow the overview shortcut";
                return NULL;
            });
        }
        if (strcmp(action, "Next beats") == 0 || strcmp(action, "Follow playhead") == 0)
            return turnPage(item, [NSString stringWithUTF8String:action], value, notice);
        if (strcmp(action, "next conflict") == 0)
            return checkExplanation(siblings(item), value, @"Conflict 1 of 9", notice);
        if (strcmp(action, "conflict") == 0) return secondConflict(item, value, NO);
        if (strcmp(action, "conflict after cancel") == 0) return secondConflict(item, value, YES);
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
        if (strcmp(action, "undo") == 0) return checkUndo(item);
        return "unknown accessibility check";
    }
}
