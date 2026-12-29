//go:build darwin && cgo && !ios && appkitcheck

#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#include <stdbool.h>
#include <string.h>
#include <sys/stat.h>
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

// Only the tagged integration test uses these helpers. All events are
// delivered to this process's own live controls on the AppKit thread.
static NSMenuItem *find(NSMenu *parent, NSString *name) {
    for (NSMenuItem *entry in parent.itemArray) {
        if ([entry.title isEqualToString:name]) return entry;
        if (entry.submenu) {
            NSMenuItem *child = find(entry.submenu, name);
            if (child) return child;
        }
    }
    return nil;
}

static const char *invoke(NSMenuItem *entry) {
    if (!entry || !entry.enabled || !entry.action) return "menu item disabled or absent";
    if (![NSApp sendAction:entry.action to:entry.target from:entry]) return "action not handled";
    return NULL;
}

static const char *checkMenu(NSMenu *bar, NSString *version) {
    for (NSString *name in @[@"About Syzygo", @"Services", @"Hide Syzygo", @"Hide Others",
        @"Show All", @"Quit Syzygo", @"Close Window", @"Minimise", @"Zoom",
        @"Bring All to Front", @"Syzygo Project Page", @"New Instrument"]) {
        NSMenuItem *entry = find(bar,name);
        if (!entry || !entry.enabled) {
            NSLog(@"Missing or disabled menu item %@", name);
            return "standard command unavailable";
        }
    }
    if (find(bar,@"Services").submenu != NSApp.servicesMenu) return "Services not registered";
    if (![[find(bar,@"About Syzygo").target valueForKey:@"version"] isEqual:version]) return "wrong About version";
    if (find(bar,@"New Instrument").submenu.numberOfItems != 6) return "wrong kit family count";
    if (find(bar,@"Undo").enabled || find(bar,@"Redo").enabled) return "history available on a clean start";
    NSEventModifierFlags cmd = NSEventModifierFlagCommand;
    NSEventModifierFlags shift = cmd | NSEventModifierFlagShift;
    NSEventModifierFlags option = cmd | NSEventModifierFlagOption;
    for (NSArray *spec in @[
        @[@"Open…",@"o",@(cmd)], @[@"Save",@"s",@(cmd)], @[@"Save As…",@"s",@(shift)],
        @[@"Export MIDI…",@"e",@(cmd)], @[@"Export WAV…",@"e",@(shift)],
        @[@"Export Overview…",@"e",@(option)], @[@"Undo",@"z",@(cmd)], @[@"Redo",@"z",@(shift)],
        @[@"Minimise",@"m",@(cmd)], @[@"Quit Syzygo",@"q",@(cmd)]]) {
        NSMenuItem *entry = find(bar,spec[0]);
        if (![entry.keyEquivalent isEqual:spec[1]] ||
            entry.keyEquivalentModifierMask != [spec[2] unsignedIntegerValue]) return "wrong shortcut";
    }
    return NULL;
}

static const char *checkLocked(NSMenu *bar) {
    for (NSString *name in @[@"About Syzygo", @"Services", @"Hide Syzygo", @"Hide Others",
         @"Show All", @"Minimise", @"Zoom", @"Bring All to Front", @"Close Window",
         @"Save", @"Save As…", @"Open…", @"Export MIDI…", @"Export WAV…",
         @"Export Overview…", @"Undo", @"Redo", @"New Instrument", @"Play"]) {
        if (find(bar,name).enabled) return "command still enabled during question";
    }
    if (!find(bar,@"Quit Syzygo").enabled || !find(bar,@"Syzygo Project Page").enabled)
        return "Quit or help unavailable";
    return NULL;
}

static const char *checkLabMenu(NSMenu *bar, NSView *content) {
    if (![content.accessibilityLabel isEqual:@"Sound Lab"]) return "wrong window group";
    for (NSString *name in @[@"About Sound Lab", @"Quit Sound Lab", @"Open…", @"Save",
                             @"Undo", @"Redo", @"New Instrument…", @"Play"]) {
        if (!find(bar,name)) return "missing Sound Lab command";
    }
    for (NSString *name in @[@"Save As…", @"Export MIDI…", @"Export WAV…", @"Export Overview…"]) {
        if (find(bar,name)) return "pattern menu in Sound Lab";
    }
    NSMenuItem *create = find(bar,@"New Instrument…");
    if (![create.keyEquivalent isEqualToString:@"n"] ||
        create.keyEquivalentModifierMask != NSEventModifierFlagCommand) return "wrong new instrument shortcut";
    return invoke(create);
}

static const char *checkSheet(NSWindow *window, NSString *expected, NSString *folder, char **suggested) {
    NSSavePanel *panel = [(id)NSApp.delegate valueForKey:@"panel"];
    if (!window.attachedSheet || !panel || !panel.visible || !panel.directoryURL) return "wait";
    BOOL sample = [expected isEqualToString:@"sample"];
    BOOL open = sample || [expected isEqualToString:@"open"];
    BOOL cancel = [expected isEqualToString:@"cancel"];
    if (open != [panel isKindOfClass:NSOpenPanel.class]) return "wrong panel class";
    if (open) {
        NSOpenPanel *input = (NSOpenPanel *)panel;
        if (input.canChooseDirectories || !input.canChooseFiles || input.allowsMultipleSelection)
            return "expected a single file";
    }
    NSString *ext = sample ? @"wav" : (open || cancel ? @"json" : expected);
    if (![panel.allowedFileTypes containsObject:ext]) return "wrong file filter";
    if ([ext isEqual:@"mid"] && ![panel.allowedFileTypes containsObject:@"midi"])
        return "missing MIDI extension";
    if (!open && ![panel.nameFieldStringValue isEqualToString:[@"Beat 7" stringByAppendingPathExtension:ext]])
        return "wrong proposed name";
    // Foundation can shorten /private/var to /var. Compare the selected
    // directory itself with the one that contains the pattern.
    struct stat expectedDir, actualDir;
    if (stat(folder.fileSystemRepresentation, &expectedDir) ||
        stat(panel.directoryURL.fileSystemRepresentation, &actualDir) ||
        expectedDir.st_dev != actualDir.st_dev || expectedDir.st_ino != actualDir.st_ino) {
        NSLog(@"Panel %@ opened %@, expected %@",expected,panel.directoryURL.path,folder);
        return "wrong starting folder";
    }
    // macOS 10.15 and later prohibit programmatic confirmation. Read
    // the suggested URL for the Go test, then cancel every system sheet.
    if (!open && !cancel) {
        NSURL *url = [panel.directoryURL URLByAppendingPathComponent:panel.nameFieldStringValue];
        if (!url.fileSystemRepresentation) return "invalid destination";
        *suggested = strdup(url.fileSystemRepresentation);
    }
    dispatch_async(dispatch_get_main_queue(), ^{ [panel cancel:nil]; });
    return NULL;
}

static id<NSAccessibility> control(NSView *view, NSString *prefix) {
    for (id<NSAccessibility> item in NSAccessibilityUnignoredChildren(view.accessibilityChildren)) {
        if ([item.accessibilityLabel hasPrefix:prefix]) return item;
    }
    return nil;
}

static const char *undoByKey(NSWindow *window, NSMenu *bar) {
    NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
        modifierFlags:NSEventModifierFlagCommand timestamp:NSProcessInfo.processInfo.systemUptime
        windowNumber:window.windowNumber context:nil characters:@"z" charactersIgnoringModifiers:@"z"
        isARepeat:NO keyCode:6];
    return [bar performKeyEquivalent:event] ? NULL : "Command-Z did not reach the menu";
}

static void pressKey(NSView *content, NSString *key, unsigned short code, NSEventModifierFlags mods) {
    dispatch_async(dispatch_get_main_queue(), ^{
        for (int down = 1; down >= 0; --down) {
            NSEvent *event = [NSEvent keyEventWithType:down ? NSEventTypeKeyDown : NSEventTypeKeyUp
                location:NSZeroPoint modifierFlags:mods timestamp:NSProcessInfo.processInfo.systemUptime
                windowNumber:content.window.windowNumber context:nil characters:key
                charactersIgnoringModifiers:key isARepeat:NO keyCode:code];
            if (down) [content keyDown:event];
            else [content keyUp:event];
        }
    });
}

const char *syzygoCheck(uintptr_t view, const char *step, const char *expected, const char *version, char **suggested) {
    static id<NSAccessibility> oldTempo;
    static id<NSAccessibility> oldClick;
    static id<NSAccessibility> oldStep;
    static id<NSAccessibility> position;
    static id<NSAccessibility> notation;
    @autoreleasepool {
        if (!NSThread.isMainThread) return "not on the AppKit thread";
        NSView *content = (__bridge NSView *)(void *)view;
        NSWindow *window = content.window;
        if (!window || !window.screen || !window.visible) return "wait";
        NSMenu *bar = NSApp.mainMenu;
        NSString *action = [NSString stringWithUTF8String:step];
        if ([action isEqualToString:@"lab new"]) return checkLabMenu(bar,content);
        if ([action isEqualToString:@"lab locked"]) {
            if (find(bar,@"Save").enabled || find(bar,@"Open…").enabled ||
                find(bar,@"New Instrument…").enabled || !find(bar,@"Quit Sound Lab").enabled)
                return "wrong Sound Lab menu during quit";
            if (!control(content,@"Discard this draft?") || !control(content,@"Keep editing") ||
                control(content,@"Sound Lab duplicate sound")) return "wrong draft question";
            return NULL;
        }
        if ([action isEqualToString:@"press"]) {
            NSString *label = [NSString stringWithUTF8String:expected];
            id<NSAccessibility> node = control(content,label);
            if (![node.accessibilityLabel isEqual:label] || ![node accessibilityPerformPress])
                return "control not available";
            return NULL;
        }
        if ([action isEqualToString:@"window"]) {
            NSRect area = window.screen.visibleFrame;
            if (!NSContainsRect(NSInsetRect(area,-1,-1),window.frame)) return "window exceeds work area";
            NSRect available = [window contentRectForFrameRect:area];
            if (!NSEqualSizes(window.contentMinSize, NSMakeSize(MIN(820,NSWidth(available)),MIN(480,NSHeight(available)))))
                return "wrong window minimum";
            return checkMenu(bar,[NSString stringWithUTF8String:version]);
        }
        if ([action isEqualToString:@"delay unknown"]) {
            if (control(content,@"Output latency")) return "invented output latency";
            return NULL;
        }
        if ([action isEqualToString:@"live beat"]) {
            NSString *beat = [NSString stringWithUTF8String:expected];
            id<NSAccessibility> place = control(content,@"Beat ");
            if (![place.accessibilityValue isEqual:beat]) return "wait";
            if (![place.accessibilityRole isEqual:NSAccessibilityStaticTextRole] ||
                !find(bar,@"Stop").enabled || !control(content,@"Stop"))
                return "missing beat or Stop during playback";
            return NULL;
        }
        if ([action isEqualToString:@"stopped beat"]) {
            if (control(content,@"Beat ") || control(content,@"Stop") ||
                !control(content,@"Play") || !find(bar,@"Play").enabled)
                return "beat or transport did not reset after Stop";
            return NULL;
        }
        if ([action isEqualToString:@"delay known"]) {
            id<NSAccessibility> timing = control(content,@"Output latency");
            if (![timing.accessibilityRole isEqual:NSAccessibilityStaticTextRole] ||
                ![timing.accessibilityValue isEqual:@"Output latency 5.3 ms"] ||
                ![control(content,@"Play").accessibilityHelp containsString:@"5.3 ms per buffer"])
                return "missing latency or buffer duration";
            return NULL;
        }
        if ([action isEqualToString:@"count only"] || [action isEqualToString:@"restore click"]) {
            BOOL starting = [action isEqualToString:@"count only"];
            id<NSAccessibility> toggle = control(content,@"Click while playing");
            if (![toggle.accessibilityRole isEqual:NSAccessibilityCheckBoxRole] ||
                ![toggle.accessibilityValue isEqual:@(starting)] ||
                ![toggle accessibilityPerformPress]) return "wrong click choice";
            oldClick = starting ? toggle : nil;
            return NULL;
        }
        if ([action isEqualToString:@"always click"]) {
            id<NSAccessibility> note = control(content,@"Without a count-in");
            if (oldClick.isAccessibilityEnabled || [oldClick accessibilityPerformPress] ||
                ![note.accessibilityRole isEqual:NSAccessibilityStaticTextRole] ||
                [note accessibilityPerformPress]) return "fixed click is still interactive";
            return NULL;
        }
        if ([action isEqualToString:@"controls"]) {
            if (NSAccessibilityUnignoredAncestor(content) != content ||
                ![content.accessibilityRole isEqual:NSAccessibilityGroupRole]) return "missing accessible group";
            id<NSAccessibility> hit = control(content,@"Track 1 step 1:");
            if (!hit.isAccessibilitySelected || !hit.isAccessibilityEnabled || NSIsEmptyRect(hit.accessibilityFrame))
                return "step not marked selected";
            if (hit.accessibilityParent != content || ![hit.accessibilityLabel containsString:@"accent"])
                return "missing step parent or strength";
            NSRect frame = hit.accessibilityFrame;
            NSPoint point = NSMakePoint(NSMidX(frame), NSMidY(frame));
            if ([window accessibilityHitTest:point] != hit || hit.accessibilityWindow != window)
                return "screen position did not identify selected step";
            id<NSAccessibility> tempo = control(content,@"Master tempo");
            if (![tempo.accessibilityRole isEqual:NSAccessibilitySliderRole] ||
                ![tempo.accessibilityValue isEqual:@100] ||
                ![tempo.accessibilityValueDescription isEqual:@"100 BPM"] ||
                ![tempo isAccessibilitySelectorAllowed:@selector(accessibilityPerformIncrement)] ||
                ![tempo accessibilityPerformIncrement]) return "tempo cannot be adjusted";
            return NULL;
        }
        if ([action isEqualToString:@"reset tempo"]) {
            if (![control(content,@"Master tempo").accessibilityValue isEqual:@101])
                return "accessible value not refreshed";
            oldTempo = control(content,@"Master tempo");
            if (!oldTempo.isAccessibilityFocused) return "tempo did not get focus";
            if (NSApp.accessibilityApplicationFocusedUIElement != oldTempo)
                return "application focus did not follow slider";
            return undoByKey(window,bar);
        }
        if ([action isEqualToString:@"click notation margin"]) {
            notation = control(content,@"Track 1 notation");
            NSRect frame = notation.accessibilityFrame;
            if (NSIsEmptyRect(frame)) return "missing notation bounds";
            NSPoint point = [window convertPointFromScreen:NSMakePoint(NSMaxX(frame)-3,NSMidY(frame))];
            // Use this view's own events, without moving the system pointer.
            dispatch_async(dispatch_get_main_queue(), ^{
                for (int down = 1; down >= 0; --down) {
                    NSEvent *event = [NSEvent mouseEventWithType:down ? NSEventTypeLeftMouseDown : NSEventTypeLeftMouseUp
                        location:point modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
                        windowNumber:window.windowNumber context:nil eventNumber:0 clickCount:1 pressure:down];
                    if (down) [content mouseDown:event];
                    else [content mouseUp:event];
                }
            });
            return NULL;
        }
        if ([action isEqualToString:@"select all by key"]) {
            if (!notation.isAccessibilityFocused ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,NSMakeRange(7,0)))
                return "margin click missed the end of the notation";
            pressKey(content,@"a",0,NSEventModifierFlagCommand);
            return NULL;
        }
        if ([action isEqualToString:@"all steps selected"]) {
            if (!notation.isAccessibilityFocused ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,NSMakeRange(0,7)) ||
                ![notation.accessibilitySelectedText isEqual:@"X.x.x.."])
                return "expected all seven steps to be selected";
            return NULL;
        }
        if ([action isEqualToString:@"type ghost"]) {
            pressKey(content,@"g",5,0);
            return NULL;
        }
        if ([action isEqualToString:@"type notation"]) {
            id<NSAccessibility> field = control(content,@"Track 1 notation");
            if (![field.accessibilityRole isEqual:NSAccessibilityTextFieldRole] ||
                ![field.accessibilityValue isEqual:@"X.x.x.."] ||
                ![field.accessibilityHelp containsString:@"capital X"] ||
                ![field.accessibilityHelp containsString:@"lower-case x"] ||
                ![field isAccessibilitySelectorAllowed:@selector(setAccessibilityValue:)])
                return "missing notation key or editable field";
            [field setAccessibilityValue:@"x?x"];
            return NULL;
        }
        if ([action isEqualToString:@"notation error"]) {
            NSString *issue = [NSString stringWithUTF8String:expected];
            id<NSAccessibility> field = control(content,@"Track 1 notation");
            id<NSAccessibility> warning = control(content,@"Track 1 notation · ");
            if (![field.accessibilityValue isEqual:@"x?x"] || !field.isAccessibilityFocused ||
                NSApp.accessibilityApplicationFocusedUIElement != field ||
                ![field.accessibilityHelp containsString:issue] ||
                ![warning.accessibilityRole isEqual:NSAccessibilityStaticTextRole] ||
                ![warning.accessibilityValue containsString:issue] || [warning accessibilityPerformPress])
                return "draft focus or error missing";
            return NULL;
        }
        if ([action isEqualToString:@"paste draft"]) {
            notation = control(content,@"Track 1 notation");
            [notation setAccessibilityValue:[NSString stringWithUTF8String:expected]];
            return NULL;
        }
        if ([action isEqualToString:@"select draft"]) {
            if (notation.accessibilityNumberOfCharacters != 6 ||
                !NSEqualRanges([notation accessibilityRangeForIndex:2], NSMakeRange(1,2)) ||
                !NSEqualRanges([notation accessibilityRangeForIndex:4], NSMakeRange(3,2)))
                return "missing composed characters";
            // Neither half of a character can be edited in isolation.
            [notation setAccessibilitySelectedTextRange:NSMakeRange(1,1)];
            [notation setAccessibilitySelectedText:@"g"];
            [notation setAccessibilitySelectedTextRange:NSMakeRange(4,1)];
            [notation setAccessibilitySelectedText:@"g"];
            [notation setAccessibilitySelectedTextRange:NSMakeRange(1,4)];
            return NULL;
        }
        if ([action isEqualToString:@"selected draft"]) {
            if (!notation.isAccessibilityFocused ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,NSMakeRange(1,4)) ||
                ![notation.accessibilitySelectedText isEqual:[NSString stringWithUTF8String:expected]])
                return "expected both pasted characters to be selected";
            return NULL;
        }
        if ([action isEqualToString:@"field history"]) {
            NSMenuItem *entry = find(bar,[NSString stringWithUTF8String:expected]);
            if (!notation.isAccessibilityFocused || !entry.enabled)
                return "text history unavailable";
            // Text commands enter Gio through keyDown:. Let the window
            // thread return to its event loop before sending the command.
            dispatch_async(dispatch_get_main_queue(), ^{ invoke(entry); });
            return NULL;
        }
        if ([action isEqualToString:@"repair draft"]) {
            [notation setAccessibilitySelectedText:@"."];
            return NULL;
        }
        if ([action isEqualToString:@"select notation"]) {
            notation = control(content,@"Track 1 notation");
            if (![notation.accessibilityValue isEqual:@"X.x.x.."] ||
                notation.accessibilityNumberOfCharacters != 7 ||
                ![notation isAccessibilitySelectorAllowed:@selector(setAccessibilitySelectedTextRange:)] ||
                ![notation isAccessibilitySelectorAllowed:@selector(setAccessibilitySelectedText:)] ||
                ![[notation accessibilityStringForRange:NSMakeRange(1,3)] isEqual:@".x."] ||
                [notation accessibilityStringForRange:NSMakeRange(NSNotFound,1)] != nil)
                return "missing notation range access";
            NSRange stroke = NSMakeRange(2, 1);
            NSRect frame = [notation accessibilityFrameForRange:stroke];
            NSPoint mid = NSMakePoint(NSMidX(frame), NSMidY(frame));
            if (!NSEqualRanges(notation.accessibilityVisibleCharacterRange, NSMakeRange(0,7)) ||
                NSIsEmptyRect(frame) || !NSContainsRect(notation.accessibilityFrame, frame) ||
                !NSEqualRanges([notation accessibilityRangeForPosition:mid], stroke) ||
                !NSIsEmptyRect([notation accessibilityFrameForRange:NSMakeRange(1,NSUIntegerMax)]))
                return "missing on-screen location of the third step";
            [notation setAccessibilitySelectedTextRange:NSMakeRange(1,NSUIntegerMax)];
            [notation setAccessibilitySelectedText:@"."];
            [notation setAccessibilitySelectedTextRange:[notation accessibilityRangeForIndex:2]];
            return NULL;
        }
        if ([action isEqualToString:@"selected notation"]) {
            if (!notation.isAccessibilityFocused ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,NSMakeRange(2,1)) ||
                ![notation.accessibilitySelectedText isEqual:[NSString stringWithUTF8String:expected]])
                return "selected stroke missing";
            return NULL;
        }
        if ([action isEqualToString:@"replace notation"]) {
            [notation setAccessibilitySelectedText:@"g"];
            return NULL;
        }
        if ([action isEqualToString:@"notation caret"]) {
            if (![notation.accessibilityValue isEqual:@"X.g.x.."] ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,NSMakeRange(3,0)) ||
                ![notation.accessibilitySelectedText isEqual:@""])
                return "insertion point missing after replacement";
            return NULL;
        }
        if ([action isEqualToString:@"close then edit"]) {
            if (notation != control(content,@"Track 1 notation") ||
                ![control(content,@"Close track settings") accessibilityPerformPress])
                return "could not close the settings with notation active";
            // Both requests leave AppKit before Gio consumes the press.
            [notation setAccessibilityValue:@"g"];
            return NULL;
        }
        if ([action isEqualToString:@"reopened notation"]) {
            id<NSAccessibility> field = control(content,@"Track 1 notation");
            if (field == notation || !field.isAccessibilityEnabled ||
                ![field.accessibilityValue isEqual:[NSString stringWithUTF8String:expected]])
                return "old edit reached the reopened field";
            return NULL;
        }
        if ([action isEqualToString:@"retired notation"]) {
            if (notation.isAccessibilityEnabled ||
                [notation isAccessibilitySelectorAllowed:@selector(setAccessibilitySelectedTextRange:)] ||
                [notation isAccessibilitySelectorAllowed:@selector(setAccessibilitySelectedText:)])
                return "hidden notation still editable";
            [notation setAccessibilitySelectedTextRange:NSMakeRange(0,1)];
            [notation setAccessibilitySelectedText:@"."];
            notation = nil;
            return NULL;
        }
        if ([action isEqualToString:@"move track"]) {
            position = control(content,@"Track 1 position");
            if (![position.accessibilityRole isEqual:NSAccessibilitySliderRole] ||
                ![position.accessibilityValueDescription isEqual:@"1 of 4"] ||
                [position isAccessibilitySelectorAllowed:@selector(accessibilityPerformPress)] ||
                [position accessibilityPerformPress] || ![position accessibilityPerformIncrement])
                return "cannot adjust track position";
            return NULL;
        }
        if ([action isEqualToString:@"move back"]) {
            if (position != control(content,@"Track 2 position") || !position.isAccessibilityFocused ||
                NSApp.accessibilityApplicationFocusedUIElement != position ||
                ![position.accessibilityValue isEqual:@2]) return "lost the moved track";
            pressKey(content,@"\uF700",126,0); // Up Arrow
            return NULL;
        }
        if ([action isEqualToString:@"check position"]) {
            if (position != control(content,@"Track 1 position") || !position.isAccessibilityFocused ||
                ![position.accessibilityValueDescription isEqual:@"1 of 4"])
                return "keyboard lost the moved track";
            position = nil;
            return NULL;
        }
        if ([action isEqualToString:@"conflict"]) {
            NSString *text = [NSString stringWithUTF8String:expected];
            id<NSAccessibility> note = control(content,text);
            if (![note.accessibilityRole isEqual:NSAccessibilityStaticTextRole] ||
                ![note.accessibilityValue isEqual:text] || NSIsEmptyRect(note.accessibilityFrame))
                return "missing conflict reason, steps or suggestion";
            if ([note accessibilityPerformPress]) return "conflict text accepted a press";
            return NULL;
        }
        if ([action isEqualToString:@"overview"]) {
            id<NSAccessibility> link = control(content,@"Show the overview");
            if (![link.accessibilityRole isEqual:@"AXLink"] ||
                ![link.accessibilityHelp isEqual:@"Show the overview"] ||
                ![link accessibilityPerformPress]) return "overview link not available";
            return NULL;
        }
        if ([action isEqualToString:@"focus"]) {
            id<NSAccessibility> overview = control(content,@"Cycle overview");
            if (!overview.isAccessibilityFocused || NSApp.accessibilityApplicationFocusedUIElement != overview)
                return "overview did not receive focus";
            return NULL;
        }
        if ([action hasPrefix:@"scroll "]) {
            id<NSAccessibility> scroll = control(content,@"Tracks and overview");
            if ([action isEqualToString:@"scroll top"]) {
                if (!scroll || NSHeight(content.bounds)>481) return "wait";
                if (![scroll.accessibilityRole isEqual:NSAccessibilityScrollBarRole] ||
                    scroll.accessibilityOrientation != NSAccessibilityOrientationVertical ||
                    ![scroll.accessibilityMinValue isEqual:@0] || ![scroll.accessibilityMaxValue isEqual:@1] ||
                    [scroll accessibilityPerformPress]) return "wrong vertical scrollbar";
                scroll.accessibilityValue = @0;
                return NULL;
            }
            if (!scroll.isAccessibilityFocused || NSApp.accessibilityApplicationFocusedUIElement != scroll)
                return "missing scroll focus";
            id<NSAccessibility> step = control(content,@"Track 1 step 1:");
            if ([action isEqualToString:@"scroll back"]) {
                if (step || [oldStep accessibilityPerformPress] || [scroll.accessibilityValue doubleValue] <= 0 ||
                    ![scroll accessibilityPerformDecrement]) return "covered step or failed reverse scroll";
                return NULL;
            }
            if (!step || ![scroll.accessibilityValue isEqual:@0]) return "first step missing at top";
            if ([action isEqualToString:@"scroll down"]) {
                oldStep = step;
                if (![scroll accessibilityPerformIncrement]) return "cannot scroll down";
                return NULL;
            }
            if (oldStep == step || [oldStep accessibilityPerformPress]) return "revived a stale step";
            oldStep = nil;
            return NULL;
        }
        if ([action isEqualToString:@"light"] || [action isEqualToString:@"dark"]) {
            NSAppearanceName name = [action isEqualToString:@"light"] ? NSAppearanceNameAqua : NSAppearanceNameDarkAqua;
            NSApp.appearance = [NSAppearance appearanceNamed:name];
            return NULL;
        }
        if ([action isEqualToString:@"replace question"] || [action isEqualToString:@"open question"]) {
            BOOL replacing = [action isEqualToString:@"replace question"];
            id<NSAccessibility> accept = control(content,replacing ? @"Replace" : @"Discard and open");
            if (!accept || window.attachedSheet) return "wait";
            id<NSAccessibility> field = control(content,@"File path");
            if (![field.accessibilityValue isEqual:[NSString stringWithUTF8String:expected]] ||
                !control(content,@"Cancel") || control(content,@"Track 1 step 1:") ||
                find(bar,@"Save").enabled || find(bar,@"Open…").enabled) return "wrong file question scope";
            if (replacing) {
                if (!control(content,@"Name taken.")) return "missing reason for replacement";
            } else if (!control(content,@"Save before opening") ||
                       !control(content,@"Opening a pattern discards")) return "missing dirty open warning";
            return NULL;
        }
        if ([action hasPrefix:@"sheet "]) {
            if (window.attachedSheet && oldTempo && (oldTempo.isAccessibilityEnabled ||
                oldTempo.isAccessibilityFocused || NSApp.accessibilityApplicationFocusedUIElement == oldTempo ||
                [oldTempo isAccessibilitySelectorAllowed:@selector(accessibilityPerformIncrement)] ||
                [oldTempo accessibilityPerformIncrement])) return "covered control still active";
            return checkSheet(window,[action substringFromIndex:6],[NSString stringWithUTF8String:expected],suggested);
        }
        if ([action isEqualToString:@"locked"]) {
            if (oldTempo.isAccessibilityEnabled || [oldTempo accessibilityPerformIncrement])
                return "retired control could still edit the pattern";
            oldTempo = nil;
            if (control(content,@"Master tempo") || !control(content,@"Keep editing"))
                return "wrong accessibility layer during close question";
            return checkLocked(bar);
        }
        if ([action isEqualToString:@"new"]) {
            NSMenu *choices = find(bar,@"New Instrument").submenu;
            return invoke(choices.itemArray.firstObject.submenu.itemArray.firstObject);
        }
        if ([action isEqualToString:@"escape"]) {
            pressKey(content,@"\033",53,0);
            return NULL;
        }
        if ([action isEqualToString:@"close"]) {
            dispatch_async(dispatch_get_main_queue(), ^{ [window performClose:nil]; });
            return NULL;
        }
        if ([action isEqualToString:@"minimise and quit"]) {
            dispatch_async(dispatch_get_main_queue(), ^{
                NSNotificationCenter *centre = NSNotificationCenter.defaultCenter;
                __block id observer;
                observer = [centre addObserverForName:NSWindowDidMiniaturizeNotification
                    object:window queue:nil usingBlock:^(NSNotification *note) {
                        [NSNotificationCenter.defaultCenter removeObserver:observer];
                        observer = nil;
                        dispatch_async(dispatch_get_main_queue(), ^{
                            if (window.miniaturized) invoke(find(bar,@"Quit Syzygo"));
                        });
                    }];
                [window performMiniaturize:nil];
            });
            return NULL;
        }
        NSDictionary *items = @{@"open":@"Open…", @"saveAs":@"Save As…",
            @"midi":@"Export MIDI…", @"wav":@"Export WAV…", @"svg":@"Export Overview…",
            @"play":@"Play", @"stop":@"Stop", @"undo":@"Undo", @"redo":@"Redo",
            @"quit":@"Quit Syzygo", @"lab quit":@"Quit Sound Lab", @"save":@"Save"};
        return invoke(find(bar,items[action]));
    }
}
