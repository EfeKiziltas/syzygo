//go:build darwin && cgo && !ios && appkitcheck

#import <AppKit/AppKit.h>
#include <stdbool.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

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
    // Call only our name callback. It must leave the field alone and
    // ignore speculative names. The Save panel itself is cancelled.
    if (cancel || [ext isEqual:@"mid"]) {
        id<NSOpenSavePanelDelegate> delegate = panel.delegate;
        if (![delegate respondsToSelector:@selector(panel:userEnteredFilename:confirmed:)])
            return "missing save proposal delegate";
        NSString *name = cancel ? @"Beat 7" : @"Beat 7.MIDI";
        if (![[delegate panel:panel userEnteredFilename:name confirmed:YES] isEqual:name] ||
            ![[delegate panel:panel userEnteredFilename:@"Other" confirmed:NO] isEqual:@"Other"])
            return "changed the entered name";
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
    if (!find(bar,@"Undo").enabled) return "Command-Z unavailable";
    NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
        modifierFlags:NSEventModifierFlagCommand timestamp:NSProcessInfo.processInfo.systemUptime
        windowNumber:window.windowNumber context:nil characters:@"z" charactersIgnoringModifiers:@"z"
        isARepeat:NO keyCode:6];
    // Let the window return to Gio before keyDown: delivers the command.
    dispatch_async(dispatch_get_main_queue(), ^{ [bar performKeyEquivalent:event]; });
    return NULL;
}

static void sendKey(NSView *content, NSString *key, unsigned short code, NSEventModifierFlags mods,
                    BOOL down, BOOL repeat) {
    NSEvent *event = [NSEvent keyEventWithType:down ? NSEventTypeKeyDown : NSEventTypeKeyUp
        location:NSZeroPoint modifierFlags:mods timestamp:NSProcessInfo.processInfo.systemUptime
        windowNumber:content.window.windowNumber context:nil characters:key
        charactersIgnoringModifiers:key isARepeat:repeat keyCode:code];
    if (down) [content keyDown:event];
    else [content keyUp:event];
}

static void sendPress(NSView *content, NSString *key, unsigned short code, NSEventModifierFlags mods) {
    sendKey(content,key,code,mods,YES,NO);
    sendKey(content,key,code,mods,NO,NO);
}

static void pressKey(NSView *content, NSString *key, unsigned short code, NSEventModifierFlags mods) {
    dispatch_async(dispatch_get_main_queue(), ^{ sendPress(content,key,code,mods); });
}

// Use this view's own events, without moving the system pointer.
static void sendMouse(NSView *content, NSPoint point, BOOL down) {
    NSEvent *event = [NSEvent mouseEventWithType:down ? NSEventTypeLeftMouseDown : NSEventTypeLeftMouseUp
        location:point modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
        windowNumber:content.window.windowNumber context:nil eventNumber:0 clickCount:1 pressure:down];
    if (down) [content mouseDown:event];
    else [content mouseUp:event];
}

static void clickPoint(NSView *content, NSPoint point) {
    sendMouse(content,point,YES);
    sendMouse(content,point,NO);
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
            id<NSAccessibility> place = control(content,beat);
            if (![place.accessibilityValue isEqual:beat]) return "AppKit beat differs from the displayed clock";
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
        if ([action isEqualToString:@"set focus"]) {
            id<NSAccessibility> target = control(content,[NSString stringWithUTF8String:expected]);
            if (!target.isAccessibilityEnabled) return "cannot focus control";
            [target setAccessibilityFocused:YES];
            return NULL;
        }
        if ([action isEqualToString:@"hold Space"]) {
            dispatch_async(dispatch_get_main_queue(), ^{ sendKey(content,@" ",49,0,YES,NO); });
            return NULL;
        }
        if ([action isEqualToString:@"Tab"] || [action isEqualToString:@"Shift-Tab"]) {
            BOOL reverse = [action isEqualToString:@"Shift-Tab"];
            pressKey(content,reverse ? @"\031" : @"\t",48,reverse ? NSEventModifierFlagShift : 0);
            return NULL;
        }
        if ([action isEqualToString:@"repeat Space"]) {
            dispatch_async(dispatch_get_main_queue(), ^{
                sendKey(content,@" ",49,0,YES,YES);
                sendKey(content,@" ",49,0,NO,NO);
            });
            return NULL;
        }
        if ([action isEqualToString:@"fresh Space"]) {
            pressKey(content,@" ",49,0);
            return NULL;
        }
        if ([action isEqualToString:@"Return"]) {
            pressKey(content,@"\r",36,0);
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
        if ([action isEqualToString:@"between pads"]) {
            NSRect first = control(content,@"Track 1 step 1:").accessibilityFrame;
            NSRect second = control(content,@"Track 1 step 2:").accessibilityFrame;
            NSMenuItem *entry = find(bar,[NSString stringWithUTF8String:expected]);
            if (NSIsEmptyRect(first) || NSIsEmptyRect(second) || !entry.enabled)
                return "missing pads or command";
            NSPoint a = [window convertPointFromScreen:NSMakePoint(NSMidX(first),NSMidY(first))];
            NSPoint b = [window convertPointFromScreen:NSMakePoint(NSMidX(second),NSMidY(second))];
            BOOL save = [entry.title isEqual:@"Save"];
            dispatch_async(dispatch_get_main_queue(), ^{
                clickPoint(content,save ? b : a);
                invoke(entry);
                clickPoint(content,save ? a : b);
            });
            return NULL;
        }
        if ([action isEqualToString:@"pad save and type"]) {
            NSRect pad = control(content,@"Track 1 step 1:").accessibilityFrame;
            notation = control(content,@"Track 1 notation");
            NSRect line = notation.accessibilityFrame;
            NSMenuItem *save = find(bar,@"Save");
            if (NSIsEmptyRect(pad) || NSIsEmptyRect(line) || !save.enabled)
                return "missing ride pad, notation or Save";
            if (notation.isAccessibilityFocused != [[NSString stringWithUTF8String:expected] isEqual:@"focused"])
                return "wrong initial focus for the ride";
            NSPoint a = [window convertPointFromScreen:NSMakePoint(NSMidX(pad),NSMidY(pad))];
            NSPoint b = [window convertPointFromScreen:NSMakePoint(NSMaxX(line)-3,NSMidY(line))];
            dispatch_async(dispatch_get_main_queue(), ^{
                clickPoint(content,a);
                invoke(save);
                clickPoint(content,b);
                sendPress(content,@"g",5,0);
            });
            return NULL;
        }
        BOOL openAfterClick = [action isEqualToString:@"click type and open"];
        BOOL typeGhost = openAfterClick || [action isEqualToString:@"click and type ghost"];
        if (typeGhost || [action isEqualToString:@"click notation margin"]) {
            notation = control(content,@"Track 1 notation");
            NSRect frame = notation.accessibilityFrame;
            if (NSIsEmptyRect(frame)) return "missing notation bounds";
            NSMenuItem *open = find(bar,@"Open…");
            if (openAfterClick && (!open.enabled || notation.isAccessibilityFocused))
                return "expected an unfocused part and an enabled Open command";
            NSPoint point = [window convertPointFromScreen:NSMakePoint(NSMaxX(frame)-3,NSMidY(frame))];
            dispatch_async(dispatch_get_main_queue(), ^{
                clickPoint(content,point);
                if (typeGhost) sendPress(content,@"g",5,0);
                if (openAfterClick) {
                    invoke(open);
                    sendPress(content,@"x",7,0);
                }
            });
            return NULL;
        }
        BOOL finishLine = [action isEqualToString:@"finish notation and type tempo"];
        BOOL pressTempo = finishLine || [action isEqualToString:@"press and type tempo"];
        if (pressTempo || [action isEqualToString:@"click and type tempo"] ||
            [action isEqualToString:@"lab type length"] ||
            [action isEqualToString:@"lab type name"]) {
            NSString *label = @"Master tempo";
            NSString *text = @"127";
            if ([action isEqualToString:@"lab type length"]) {
                label = @"Sound Lab Bright Length ";
                text = @"1.25";
            } else if ([action isEqualToString:@"lab type name"]) {
                label = @"Sound Lab rename sound Bright";
                text = nil;
            }
            id<NSAccessibility> target = control(content,label);
            BOOL press = pressTempo || strcmp(expected,"press") == 0;
            if (finishLine && (!notation.isAccessibilityFocused ||
                ![notation.accessibilitySelectedText isEqual:@"X.x.x.."]))
                return "missing selected steps before changing tempo";
            if (pressTempo && ![target.accessibilityRole isEqual:NSAccessibilitySliderRole])
                return "missing tempo button";
            if (pressTempo && !finishLine && !target.isAccessibilityFocused)
                return "expected focus on tempo";
            if (press && ![target isAccessibilitySelectorAllowed:@selector(accessibilityPerformPress)])
                return "cannot press this field";
            NSRect frame = target.accessibilityFrame;
            if (NSIsEmptyRect(frame) || ![content respondsToSelector:@selector(insertText:replacementRange:)])
                return "missing button or text input";
            NSPoint point = [window convertPointFromScreen:NSMakePoint(NSMidX(frame),NSMidY(frame))];
            dispatch_async(dispatch_get_main_queue(), ^{
                if (finishLine) {
                    sendPress(content,@"g",5,0);
                    sendPress(content,@"z",6,NSEventModifierFlagCommand);
                }
                if (press) [target accessibilityPerformPress];
                else clickPoint(content,point);
                if (!text) {
                    sendPress(content,@"r",15,0);
                    return;
                }
                id<NSTextInputClient> client = (id<NSTextInputClient>)content;
                [client insertText:text replacementRange:NSMakeRange(NSNotFound,0)];
            });
            return NULL;
        }
        if ([action isEqualToString:@"type after reader tempo"]) {
            id<NSAccessibility> field = control(content,@"Master tempo");
            if (!field.isAccessibilityFocused || ![field.accessibilitySelectedText isEqual:@"100"])
                return "missing tempo selection before the reader edit";
            dispatch_async(dispatch_get_main_queue(), ^{
                [field setAccessibilitySelectedTextRange:NSMakeRange(0,3)];
                [field setAccessibilitySelectedText:@"20"];
                sendPress(content,@"0",29,0);
            });
            return NULL;
        }
        if ([action isEqualToString:@"undo typed tempo"]) {
            id<NSAccessibility> field = control(content,@"Master tempo");
            NSString *digits = [NSString stringWithUTF8String:expected];
            if (!field.isAccessibilityFocused || ![field.accessibilityValue isEqual:digits] ||
                !NSEqualRanges(field.accessibilitySelectedTextRange,NSMakeRange(digits.length,0)) ||
                ![notation.accessibilityValue isEqual:@"X.x.x.."])
                return "expected the edited tempo and all seven steps";
            pressKey(content,@"z",6,NSEventModifierFlagCommand);
            return NULL;
        }
        if ([action isEqualToString:@"undo and type accent"]) {
            if (!notation.isAccessibilityFocused || ![notation.accessibilityValue isEqual:@"g"])
                return "missing ghost note before Undo";
            dispatch_async(dispatch_get_main_queue(), ^{
                sendPress(content,@"z",6,NSEventModifierFlagCommand);
                sendPress(content,@"a",0,NSEventModifierFlagCommand);
                sendPress(content,@"X",7,NSEventModifierFlagShift);
            });
            return NULL;
        }
        if ([action isEqualToString:@"select all by key"] ||
            [action isEqualToString:@"select all and type accent"] ||
            [action isEqualToString:@"left and type accent"] ||
            [action isEqualToString:@"select rest and type accent"]) {
            NSRange before = NSMakeRange(7,0);
            if (strcmp(expected,"step five") == 0) before = NSMakeRange(4,1);
            if (strcmp(expected,"step three") == 0) before = NSMakeRange(2,1);
            if (!notation.isAccessibilityFocused ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,before))
                return before.length ? "Undo missed the selected stroke" : "margin click missed the end of the notation";
            if (before.length && ![notation.accessibilitySelectedText isEqual:@"x"])
                return "Undo did not restore the original x";
            // Deliver both keys in one turn, while AppKit can still
            // have the old insertion point at the end of the field.
            dispatch_async(dispatch_get_main_queue(), ^{
                if ([action isEqualToString:@"left and type accent"]) {
                    sendPress(content,@"\uF702",123,0);
                } else if ([action isEqualToString:@"select rest and type accent"]) {
                    sendPress(content,@"\uF702",123,NSEventModifierFlagShift);
                } else {
                    sendPress(content,@"a",0,NSEventModifierFlagCommand);
                }
                if (![action isEqualToString:@"select all by key"])
                    sendPress(content,@"X",7,NSEventModifierFlagShift);
            });
            return NULL;
        }
        if ([action isEqualToString:@"return to notation via Mute"]) {
            id<NSAccessibility> mute = control(content,@"Track 1 mute");
            if (!notation.isAccessibilityFocused || !mute.isAccessibilityEnabled)
                return "missing notation focus or Mute before returning";
            [mute setAccessibilityFocused:YES];
            [notation setAccessibilityFocused:YES];
            return NULL;
        }
        if ([action isEqualToString:@"all steps selected"]) {
            if (!notation.isAccessibilityFocused ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,NSMakeRange(0,7)) ||
                ![notation.accessibilitySelectedText isEqual:@"X.x.x.."])
                return "expected all seven steps to be selected";
            return NULL;
        }
        if ([action isEqualToString:@"save between volume keys"]) {
            id<NSAccessibility> slider = control(content,@"Track 1 volume");
            NSMenuItem *save = find(bar,@"Save");
            if (!slider.isAccessibilityFocused || !save.enabled)
                return "expected Save and the first volume fader";
            dispatch_async(dispatch_get_main_queue(), ^{
                sendPress(content,@"\uF701",125,0);
                invoke(save);
                sendPress(content,@"\uF701",125,0);
            });
            return NULL;
        }
        if ([action isEqualToString:@"undo fader then adjust"]) {
            id<NSAccessibility> tempo = control(content,@"Master tempo");
            id<NSAccessibility> slider = control(content,@"Track 1 volume");
            NSMenuItem *save = find(bar,@"Save");
            if (![tempo.accessibilityRole isEqual:NSAccessibilityTextFieldRole] ||
                !tempo.isAccessibilityFocused || ![tempo.accessibilitySelectedText isEqual:@"100"] ||
                ![slider.accessibilityValue isEqual:@80] || !save.enabled ||
                ![slider isAccessibilitySelectorAllowed:@selector(accessibilityPerformDecrement)])
                return "expected selected tempo and 80% volume";
            dispatch_async(dispatch_get_main_queue(), ^{
                [slider accessibilityPerformDecrement];
                sendPress(content,@"z",6,NSEventModifierFlagCommand);
                sendPress(content,@"\uF700",126,0);
                invoke(save);
            });
            return NULL;
        }
        if ([action isEqualToString:@"save during volume drag"]) {
            id<NSAccessibility> slider = control(content,@"Track 1 volume");
            NSRect frame = slider.accessibilityFrame;
            NSMenuItem *save = find(bar,@"Save");
            if (NSIsEmptyRect(frame) || !save.enabled || ![slider.accessibilityValue isEqual:@80] ||
                ![slider isAccessibilitySelectorAllowed:@selector(accessibilityPerformDecrement)])
                return "expected Save and an 80% fader";
            NSPoint left = [window convertPointFromScreen:NSMakePoint(NSMinX(frame)+3,NSMidY(frame))];
            NSPoint right = [window convertPointFromScreen:NSMakePoint(NSMaxX(frame)-3,NSMidY(frame))];
            dispatch_async(dispatch_get_main_queue(), ^{
                [slider accessibilityPerformDecrement];
                sendMouse(content,left,YES);
                invoke(save);
                sendMouse(content,right,NO);
            });
            return NULL;
        }
        if ([action isEqualToString:@"open between fader changes"]) {
            id<NSAccessibility> slider = control(content,@"Track 1 volume");
            NSRect button = control(content,@"Open pattern").accessibilityFrame;
            NSRect mute = control(content,@"Track 1 mute").accessibilityFrame;
            if (NSIsEmptyRect(button) || NSIsEmptyRect(mute) || ![slider.accessibilityValue isEqual:@80] ||
                ![slider isAccessibilitySelectorAllowed:@selector(accessibilityPerformDecrement)])
                return "expected Open, Mute and an 80% fader";
            NSPoint point = [window convertPointFromScreen:NSMakePoint(NSMidX(button),NSMidY(button))];
            NSPoint late = [window convertPointFromScreen:NSMakePoint(NSMidX(mute),NSMidY(mute))];
            dispatch_async(dispatch_get_main_queue(), ^{
                [slider accessibilityPerformDecrement];
                clickPoint(content,point);
                clickPoint(content,late);
                [slider accessibilityPerformDecrement];
            });
            return NULL;
        }
        BOOL held = [action isEqualToString:@"save with Mute held"];
        BOOL beforeFader = [action isEqualToString:@"click Save before fader"];
        if (held || beforeFader || [action isEqualToString:@"click Save after fader"]) {
            id<NSAccessibility> slider = control(content,@"Track 1 volume");
            NSRect frame = control(content,@"Track 1 mute").accessibilityFrame;
            NSRect button = control(content,@"Save pattern").accessibilityFrame;
            NSMenuItem *save = find(bar,@"Save");
            if (NSIsEmptyRect(frame) || NSIsEmptyRect(button) || !save.enabled ||
                ![slider.accessibilityValue isEqual:@80] ||
                ![slider isAccessibilitySelectorAllowed:@selector(accessibilityPerformDecrement)])
                return "expected Mute, Save and an 80% fader";
            NSPoint mute = [window convertPointFromScreen:NSMakePoint(NSMidX(frame),NSMidY(frame))];
            NSPoint disk = [window convertPointFromScreen:NSMakePoint(NSMidX(button),NSMidY(button))];
            dispatch_async(dispatch_get_main_queue(), ^{
                if (beforeFader) clickPoint(content,mute);
                else [slider accessibilityPerformDecrement];
                if (held) {
                    sendMouse(content,mute,YES);
                    invoke(save);
                    sendMouse(content,mute,NO);
                } else {
                    clickPoint(content,disk);
                    if (beforeFader) [slider accessibilityPerformDecrement];
                    else clickPoint(content,mute);
                }
            });
            return NULL;
        }
        if ([action isEqualToString:@"save typed Stick"]) {
            NSMenuItem *save = find(bar,@"Save");
            id<NSAccessibility> field = control(content,@"Emphasise the stick landing");
            if (!field.isAccessibilityFocused || ![field.accessibilitySelectedText isEqual:@"96"] ||
                !save.enabled || find(bar,@"Save As…").enabled || find(bar,@"Open…").enabled ||
                find(bar,@"Export MIDI…").enabled || find(bar,@"Play").enabled)
                return "expected just Save alongside the selected Stick value";
            dispatch_async(dispatch_get_main_queue(), ^{
                sendPress(content,@"4",21,0);
                sendPress(content,@"0",29,0);
                invoke(save);
            });
            return NULL;
        }
        if ([action isEqualToString:@"insert volume"]) {
            id<NSAccessibility> field = control(content,@"Edit Track 1 volume");
            if (!field.isAccessibilityFocused || ![field.accessibilitySelectedText isEqual:@"80"] ||
                ![content respondsToSelector:@selector(insertText:replacementRange:)])
                return "volume is not ready for text input";
            dispatch_async(dispatch_get_main_queue(), ^{
                id<NSTextInputClient> client = (id<NSTextInputClient>)content;
                [client insertText:@"7🥁3 percent" replacementRange:NSMakeRange(NSNotFound,0)];
            });
            return NULL;
        }
        if ([action isEqualToString:@"undo inserted volume"]) {
            id<NSAccessibility> field = control(content,@"Edit Track 1 volume");
            if (!field.isAccessibilityFocused || ![field.accessibilityValue isEqual:@"73"] ||
                !NSEqualRanges(field.accessibilitySelectedTextRange,NSMakeRange(2,0)))
                return "expected the caret after the volume";
            pressKey(content,@"z",6,NSEventModifierFlagCommand);
            return NULL;
        }
        if ([action isEqualToString:@"type ghost"]) {
            pressKey(content,@"g",5,0);
            return NULL;
        }
        if ([action isEqualToString:@"save before reader replacement"]) {
            NSMenuItem *save = find(bar,@"Save");
            notation = control(content,@"Track 1 notation");
            if (!control(content,@"Track 1 mute").isAccessibilityFocused ||
                !save.enabled || ![notation.accessibilityValue isEqual:@"x"])
                return "expected a single stroke with Mute focused before Save";
            dispatch_async(dispatch_get_main_queue(), ^{
                invoke(save);
                [notation setAccessibilityValue:@"g"];
            });
            return NULL;
        }
        if ([action isEqualToString:@"save before unmute"]) {
            NSMenuItem *save = find(bar,@"Save");
            id<NSAccessibility> mute = control(content,@"Track 1 mute");
            notation = control(content,@"Track 1 notation");
            if (!save.enabled || !mute.isAccessibilityEnabled || !notation.isAccessibilityFocused ||
                ![notation.accessibilityValue isEqual:@"x"])
                return "expected a single stroke with notation focused before Save";
            dispatch_async(dispatch_get_main_queue(), ^{
                sendPress(content,@"a",0,NSEventModifierFlagCommand);
                sendPress(content,@"g",5,0);
                invoke(save);
                [mute accessibilityPerformPress];
            });
            return NULL;
        }
        BOOL saveTempo = [action isEqualToString:@"save tempo and return to notation"];
        if (saveTempo || [action isEqualToString:@"save between reader selections"]) {
            BOOL fromMute = strcmp(expected,"mute") == 0;
            NSMenuItem *save = find(bar,@"Save");
            id<NSAccessibility> tempo = saveTempo ? control(content,@"Master tempo") : nil;
            if (saveTempo && (![tempo.accessibilityRole isEqual:NSAccessibilitySliderRole] ||
                              ![content respondsToSelector:@selector(insertText:replacementRange:)]))
                return "missing tempo button or text input before Save";
            if (!save.enabled || ![notation.accessibilityValue isEqual:@"X.x.x.."])
                return "missing the original seven steps or Save";
            if (fromMute) {
                if (notation.isAccessibilityFocused || !control(content,@"Track 1 mute").isAccessibilityFocused)
                    return "expected focus on Mute before Save";
            } else if (!notation.isAccessibilityFocused || ![notation.accessibilitySelectedText isEqual:@"X.x.x.."])
                return "expected all seven steps selected before Save";
            dispatch_async(dispatch_get_main_queue(), ^{
                if (saveTempo) {
                    [tempo accessibilityPerformPress];
                    id<NSTextInputClient> client = (id<NSTextInputClient>)content;
                    [client insertText:(fromMute ? @"123" : @"127") replacementRange:NSMakeRange(NSNotFound,0)];
                } else {
                    [notation setAccessibilitySelectedTextRange:NSMakeRange(4,1)];
                    sendPress(content,@"g",5,0);
                }
                invoke(save);
                // This range still describes the original seven steps.
                // Only the tempo change leaves those steps intact.
                [notation setAccessibilitySelectedTextRange:NSMakeRange(2,1)];
                if (saveTempo) sendPress(content,@"g",5,0);
                else sendPress(content,@"x",7,0);
            });
            return NULL;
        }
        BOOL undoBeforeSave = [action isEqualToString:@"undo before Save"];
        BOOL undoAfterSave = [action isEqualToString:@"undo after Save"];
        if (undoBeforeSave || undoAfterSave || [action isEqualToString:@"file whilst typing"]) {
            NSMenuItem *entry = find(bar,[NSString stringWithUTF8String:expected]);
            if (!notation.isAccessibilityFocused || !entry.enabled)
                return "file command unavailable during typing";
            BOOL opensSheet = ![entry.title isEqual:@"Save"];
            dispatch_async(dispatch_get_main_queue(), ^{
                if (undoBeforeSave) sendPress(content,@"z",6,NSEventModifierFlagCommand);
                else sendPress(content,@"g",5,0);
                invoke(entry);
                if (undoAfterSave) sendPress(content,@"z",6,NSEventModifierFlagCommand);
                if (opensSheet) sendPress(content,@"x",7,0);
            });
            return NULL;
        }
        BOOL afterStroke = [action isEqualToString:@"selected step after Cancel"];
        if (afterStroke || [action isEqualToString:@"notation after Cancel"] || [action isEqualToString:@"notation after Save"]) {
            if (window.attachedSheet || !window.keyWindow) return "wait";
            notation = control(content,@"Track 1 notation");
            NSString *notes = [NSString stringWithUTF8String:expected];
            if (!notation.isAccessibilityFocused || ![notation.accessibilityValue isEqual:notes] ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,NSMakeRange(afterStroke ? 3 : notes.length,0)))
                return "lost the last stroke or its caret after the file command";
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
        if ([action isEqualToString:@"fill notation"]) {
            notation = control(content,@"Track 1 notation");
            NSString *steps = [@"" stringByPaddingToLength:255 withString:@"x" startingAtIndex:0];
            [notation setAccessibilityValue:[steps stringByAppendingString:@"🥁g"]];
            return NULL;
        }
        if ([action isEqualToString:@"select last character"]) {
            NSRange drum = NSMakeRange(255,2);
            if (notation.accessibilityNumberOfCharacters != 257 ||
                !NSEqualRanges([notation accessibilityRangeForIndex:256],drum) ||
                ![[notation accessibilityStringForRange:drum] isEqual:@"🥁"])
                return "missing the last complete character at the draft limit";
            [notation setAccessibilitySelectedTextRange:drum];
            return NULL;
        }
        if ([action isEqualToString:@"last character visible"]) {
            NSRange visible = notation.accessibilityVisibleCharacterRange;
            NSRange drum = NSMakeRange(255,2);
            if (!notation.isAccessibilityFocused || visible.location == 0 || NSMaxRange(visible) != 257 ||
                !NSEqualRanges(notation.accessibilitySelectedTextRange,drum) ||
                ![notation.accessibilitySelectedText isEqual:@"🥁"] ||
                NSIsEmptyRect([notation accessibilityFrameForRange:drum]))
                return "missing selection or bounds at the scrolled end of a full draft";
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
        if ([action isEqualToString:@"paste null"]) {
            notation = control(content,@"Track 1 notation");
            [notation setAccessibilityValue:[NSString stringWithCharacters:(unichar[]){'X','.',0,'x','.','.'} length:6]];
            return NULL;
        }
        if ([action isEqualToString:@"replace null"] || [action isEqualToString:@"delete null"]) {
            BOOL replace = [action isEqualToString:@"replace null"];
            NSUInteger index = replace ? 2 : 3;
            NSString *text = notation.accessibilityValue;
            if (text.length != (replace ? 6 : 8) || [text characterAtIndex:index] != 0 ||
                ![text hasSuffix:@"x.."] || ![notation.accessibilityHelp containsString:@"Null character"])
                return "missing null character, suffix or warning";
            [notation setAccessibilitySelectedTextRange:NSMakeRange(index,1)];
            NSString *value = replace ? [NSString stringWithCharacters:(unichar[]){'x',0,'.'} length:3] : @"";
            [notation setAccessibilitySelectedText:value];
            return NULL;
        }
        if ([action isEqualToString:@"type after reader selection"]) {
            notation = control(content,@"Track 1 notation");
            BOOL viaMute = strcmp(expected, "via mute") == 0;
            BOOL fromTempo = strcmp(expected, "from tempo") == 0;
            BOOL thenOpen = strcmp(expected, "then Open") == 0;
            NSMenuItem *open = thenOpen ? find(bar,@"Open…") : nil;
            if (thenOpen && !open.enabled) return "Open unavailable during the edit";
            BOOL all = viaMute || thenOpen || strcmp(expected, "all steps") == 0;
            id<NSAccessibility> mute = viaMute ? control(content,@"Track 1 mute") : nil;
            if (viaMute && (!mute.isAccessibilityEnabled || mute.isAccessibilityFocused))
                return "missing mute control before the reader edit";
            if (![notation.accessibilityValue isEqual:@"X.x.x.."] ||
                notation.isAccessibilityFocused != all ||
                (all && ![notation.accessibilitySelectedText isEqual:@"X.x.x.."]))
                return "unexpected selection before the reader edit";
            // Select one stroke through accessibility and type on the
            // keyboard before the desktop has seen the new selection.
            dispatch_async(dispatch_get_main_queue(), ^{
                if (viaMute) [mute setAccessibilityFocused:YES];
                if (fromTempo) sendPress(content,@"9",25,0);
                [notation setAccessibilitySelectedTextRange:NSMakeRange(2,1)];
                sendPress(content,@"g",5,0);
                if (thenOpen) {
                    invoke(open);
                    sendPress(content,@"x",7,0);
                    // This field is still visible until the sheet opens.
                    // Its late replacement must stay out of the part.
                    [notation setAccessibilityValue:@"x"];
                }
            });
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
        if ([action isEqualToString:@"conflict"] || [action isEqualToString:@"beat range"] ||
            [action isEqualToString:@"cycle time"]) {
            NSString *text = [NSString stringWithUTF8String:expected];
            id<NSAccessibility> note = control(content,text);
            if (![note.accessibilityRole isEqual:NSAccessibilityStaticTextRole] ||
                ![note.accessibilityValue isEqual:text] || NSIsEmptyRect(note.accessibilityFrame))
                return "missing or incomplete overview text";
            if ([note accessibilityPerformPress]) return "overview text accepted a press";
            return NULL;
        }
        if ([action isEqualToString:@"overview summary"]) {
            id<NSAccessibility> heading = control(content,@"Cycle overview");
            if (![heading.accessibilityHelp isEqual:[NSString stringWithUTF8String:expected]])
                return "missing or stale cycle summary";
            return NULL;
        }
        if ([action isEqualToString:@"overview link"] || [action isEqualToString:@"overview"]) {
            id<NSAccessibility> link = control(content,@"Show the overview");
            if (![link.accessibilityRole isEqual:@"AXLink"] ||
                ![link.accessibilityHelp isEqual:@"Show the overview"]) return "overview link not available";
            if ([action isEqualToString:@"overview link"]) [link setAccessibilityFocused:YES];
            else if (![link accessibilityPerformPress]) return "could not follow the overview link";
            return NULL;
        }
        if ([action isEqualToString:@"focus"]) {
            id<NSAccessibility> target = control(content,[NSString stringWithUTF8String:expected]);
            if (!target) return "missing focus target";
            if (!target.isAccessibilityFocused || NSApp.accessibilityApplicationFocusedUIElement != target)
                return "wait";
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
        BOOL renameClick = [action isEqualToString:@"rename and click"];
        if (renameClick || [action isEqualToString:@"rename and escape"]) {
            id<NSAccessibility> field = control(content,@"File path");
            id<NSAccessibility> button = control(content,renameClick ? @"Replace" : @"Export");
            if (window.attachedSheet || !button || NSIsEmptyRect(button.accessibilityFrame) ||
                ![field isAccessibilitySelectorAllowed:@selector(setAccessibilityValue:)])
                return "missing editable path or file button";
            NSRect frame = button.accessibilityFrame;
            NSPoint point = [window convertPointFromScreen:NSMakePoint(NSMidX(frame),NSMidY(frame))];
            NSString *name = [NSString stringWithUTF8String:expected];
            dispatch_async(dispatch_get_main_queue(), ^{
                [field setAccessibilityValue:name];
                if (renameClick) clickPoint(content,point);
                else sendPress(content,@"\033",53,0);
            });
            return NULL;
        }
        if ([action isEqualToString:@"renamed export"]) {
            id<NSAccessibility> field = control(content,@"File path");
            if (![field.accessibilityValue isEqual:[NSString stringWithUTF8String:expected]]) return "wait";
            if (!control(content,@"Export") || control(content,@"Replace") || control(content,@"Name taken."))
                return "renamed file still offered replacement";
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
        if ([action isEqualToString:@"play adjust save and close"]) {
            // Send these requests before the next Gio frame. Updating the
            // Play title must leave the following Save in the queue.
            if (![control(content,@"Play") accessibilityPerformPress] ||
                ![control(content,@"Master tempo") accessibilityPerformIncrement])
                return "could not start playback and adjust the tempo";
            NSMenuItem *save = find(bar,@"Save");
            if (!save.enabled) return "Save unavailable before close";
            dispatch_async(dispatch_get_main_queue(), ^{
                invoke(save);
                [window performClose:nil];
            });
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
        if ([action isEqualToString:@"open"] && [content.accessibilityLabel isEqual:@"Syzygo"]) {
            // Hold the current slider, even if a previous sheet retired
            // the one we used to change the tempo earlier in the test.
            oldTempo = control(content,@"Master tempo");
            if (!oldTempo.isAccessibilityEnabled) return "tempo unavailable before Open";
        }
        NSDictionary *items = @{@"open":@"Open…", @"saveAs":@"Save As…",
            @"midi":@"Export MIDI…", @"wav":@"Export WAV…", @"svg":@"Export Overview…",
            @"play":@"Play", @"stop":@"Stop", @"undo":@"Undo", @"redo":@"Redo",
            @"quit":@"Quit Syzygo", @"lab quit":@"Quit Sound Lab", @"save":@"Save"};
        NSMenuItem *entry = find(bar,items[action]);
        // These commands enter Gio through keyDown:. Run them after
        // the window thread has returned to the event loop.
        if ([@[@"open",@"save",@"saveAs",@"midi",@"wav",@"svg",@"undo",@"redo"] containsObject:action] &&
            [content.accessibilityLabel isEqual:@"Syzygo"]) {
            if (!entry.enabled) return "command unavailable";
            dispatch_async(dispatch_get_main_queue(), ^{ invoke(entry); });
            return NULL;
        }
        return invoke(entry);
    }
}
