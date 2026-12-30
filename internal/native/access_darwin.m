//go:build darwin && cgo && !ios

#import <AppKit/AppKit.h>
#import "access_darwin.h"
#import "_cgo_export.h"

// Keep a native element alive while the underlying Gio input target is
// visible. A stale VoiceOver reference cannot operate a replacement.
@interface SyzygoControl : NSAccessibilityElement
@property (nonatomic, weak) NSView *host;
@property (nonatomic) uint64_t serial;
@property (nonatomic) NSRect pixels;
@property (nonatomic) BOOL chosen, focused, adjustable, editable, readOnly, pressable;
@property (nonatomic, strong) id reading;
@end

@implementation SyzygoControl
- (BOOL)isAccessibilityElement { return self.host != nil; }
- (BOOL)isAccessibilityEnabled { return self.host && !self.host.window.attachedSheet; }
- (BOOL)isAccessibilitySelected { return self.chosen; }
- (BOOL)isAccessibilityFocused {
    return self.focused && self.host.window.keyWindow && self.isAccessibilityEnabled;
}
- (id)accessibilityValue { return self.reading; }

- (void)retire {
    self.focused = NO;
    self.host = nil;
    self.accessibilityParent = nil;
}

// Backing scale and screen origin may change without a new layout.
- (NSRect)screenRect:(NSRect)pixels {
    NSView *view = self.host;
    if (!view.window) return NSZeroRect;
    NSRect rect = [view convertRectFromBacking:pixels];
    if (!view.isFlipped) rect.origin.y = NSHeight(view.bounds) - NSMaxY(rect);
    return [view.window convertRectToScreen:[view convertRect:rect toView:nil]];
}
- (NSRect)accessibilityFrame { return [self screenRect:self.pixels]; }

// Reader actions and keys reach the window on different queues.
// Mark each action through Gio's text input client so a shortcut
// such as Save stays on the right side of a press or edit.
- (BOOL)canEndText {
    return [self.host respondsToSelector:@selector(unmarkText)];
}

- (BOOL)send:(char *)action value:(NSString *)value {
    if (!self.isAccessibilityEnabled || self.readOnly) return NO;
    NSData *data = [value dataUsingEncoding:NSUTF8StringEncoding];
    if (value && !data) return NO;
    BOOL endText = self.canEndText;
    syzygoAccessAction(self.serial, action, (void *)data.bytes, data.length, endText);
    if (endText) [(id<NSTextInputClient>)self.host unmarkText];
    return YES;
}
- (void)setAccessibilityFocused:(BOOL)focused {
    // The last published focus can predate a move away and back.
    // Let Gio apply both requests before the next keystroke.
    if (focused) [self send:"focus" value:nil];
}
- (void)setAccessibilityValue:(id)value {
    if (self.editable && [value isKindOfClass:NSString.class]) [self send:"set" value:value];
    if (self.adjustable && [value isKindOfClass:NSNumber.class]) [self send:"set" value:[value stringValue]];
}
- (BOOL)accessibilityPerformPress { return self.pressable && [self send:"press" value:nil]; }
- (BOOL)accessibilityPerformIncrement { return self.adjustable && [self send:"increment" value:nil]; }
- (BOOL)accessibilityPerformDecrement { return self.adjustable && [self send:"decrement" value:nil]; }

- (BOOL)isAccessibilitySelectorAllowed:(SEL)action {
    if (action == @selector(accessibilityPerformIncrement) || action == @selector(accessibilityPerformDecrement))
        return self.isAccessibilityEnabled && self.adjustable;
    if (action == @selector(setAccessibilityValue:))
        return self.isAccessibilityEnabled && (self.adjustable || self.editable);
    if (action == @selector(accessibilityPerformPress))
        return self.isAccessibilityEnabled && self.pressable;
    if (action == @selector(setAccessibilityFocused:))
        return self.isAccessibilityEnabled && !self.readOnly;
    return [super isAccessibilitySelectorAllowed:action];
}
@end

// AppKit clients can query a single-line Gio field by character. Keep
// the last requested range until the next publication so a reader can
// set a selection and replace it in one turn of the event loop.
@interface SyzygoField : SyzygoControl
@property (nonatomic) NSRange selection, requested, visible;
@property (nonatomic, strong) NSData *positions;
@end

static NSRect textRect(SyzygoTextBox box) {
    return NSMakeRect(box.x, box.y, box.width, box.height);
}

@implementation SyzygoField
- (NSInteger)accessibilityNumberOfCharacters { return [(NSString *)self.reading length]; }
- (NSRange)accessibilitySelectedTextRange { return self.selection; }
- (NSString *)accessibilitySelectedText { return [self accessibilityStringForRange:self.selection]; }
- (NSRange)accessibilityRangeForIndex:(NSInteger)index {
    NSString *text = self.reading;
    if (index < 0 || (NSUInteger)index > text.length) return NSMakeRange(NSNotFound, 0);
    if ((NSUInteger)index == text.length) return NSMakeRange(text.length, 0);
    return [text rangeOfComposedCharacterSequenceAtIndex:index];
}
- (BOOL)containsRange:(NSRange)range {
    NSString *text = self.reading;
    return range.location <= text.length && range.length <= text.length - range.location;
}
- (NSRange)accessibilityVisibleCharacterRange { return self.visible; }
- (NSRect)accessibilityFrameForRange:(NSRange)range {
    const SyzygoTextPosition *positions = self.positions.bytes;
    if (!positions || ![self containsRange:range]) return NSZeroRect;
    NSRect frame = NSZeroRect;
    if (!range.length) frame = textRect(positions[range.location].caret);
    for (NSUInteger i = range.location; i < NSMaxRange(range); i++)
        frame = NSUnionRect(frame, textRect(positions[i].character));
    if (NSIsEmptyRect(frame)) return NSZeroRect;
    return [self screenRect:NSOffsetRect(frame, NSMinX(self.pixels), NSMinY(self.pixels))];
}
- (NSRange)accessibilityRangeForPosition:(NSPoint)point {
    const SyzygoTextPosition *positions = self.positions.bytes;
    NSView *view = self.host;
    if (positions && view.window) {
        NSPoint p = [view convertPoint:[view.window convertPointFromScreen:point] fromView:nil];
        if (!view.isFlipped) p.y = NSHeight(view.bounds) - p.y;
        p = [view convertPointToBacking:p];
        p.x -= NSMinX(self.pixels);
        p.y -= NSMinY(self.pixels);
        for (NSUInteger i = self.visible.location; i < NSMaxRange(self.visible); i++) {
            if (NSPointInRect(p, textRect(positions[i].character)))
                return [self accessibilityRangeForIndex:i];
        }
        NSUInteger end = self.accessibilityNumberOfCharacters;
        if (NSPointInRect(p, textRect(positions[end].caret))) return NSMakeRange(end, 0);
    }
    return NSMakeRange(NSNotFound, 0);
}
- (NSString *)accessibilityStringForRange:(NSRange)range {
    if (![self containsRange:range]) return nil;
    return [(NSString *)self.reading substringWithRange:range];
}
- (NSInteger)accessibilityInsertionPointLineNumber { return 0; }
- (NSRange)accessibilityRangeForLine:(NSInteger)line {
    return line == 0 ? NSMakeRange(0, self.accessibilityNumberOfCharacters) : NSMakeRange(NSNotFound, 0);
}
- (NSInteger)accessibilityLineForIndex:(NSInteger)index {
    return index >= 0 && index <= self.accessibilityNumberOfCharacters ? 0 : NSNotFound;
}
- (void)sendSelection:(NSRange)range replacement:(NSString *)value {
    NSData *before = [self.reading dataUsingEncoding:NSUTF8StringEncoding];
    NSData *replacement = [value dataUsingEncoding:NSUTF8StringEncoding];
    if (!before || (value && !replacement)) return;
    BOOL endText = self.canEndText;
    syzygoAccessSelection(self.serial, (void *)before.bytes, before.length,
                          range.location, NSMaxRange(range),
                          (void *)replacement.bytes, replacement.length, value != nil, endText);
    if (endText) [(id<NSTextInputClient>)self.host unmarkText];
}
- (void)setAccessibilitySelectedTextRange:(NSRange)range {
    self.requested = NSMakeRange(NSNotFound, 0);
    if (!self.isAccessibilityEnabled || ![self containsRange:range]) return;
    // Refuse to split a composed character, including a surrogate pair.
    if ([self accessibilityRangeForIndex:range.location].location != range.location ||
        [self accessibilityRangeForIndex:NSMaxRange(range)].location != NSMaxRange(range)) return;
    self.requested = range;
    [self sendSelection:range replacement:nil];
}
- (void)setAccessibilitySelectedText:(NSString *)value {
    if (!self.isAccessibilityEnabled || ![value isKindOfClass:NSString.class]) return;
    NSRange range = self.requested;
    if ([self containsRange:range]) [self sendSelection:range replacement:value];
}
- (BOOL)isAccessibilitySelectorAllowed:(SEL)action {
    if (action == @selector(setAccessibilitySelectedTextRange:) || action == @selector(setAccessibilitySelectedText:))
        return self.isAccessibilityEnabled;
    return [super isAccessibilitySelectorAllowed:action];
}
@end

static __weak NSView *host;
static __weak SyzygoControl *focused;
static NSDictionary<NSNumber *, SyzygoControl *> *active;

// Gio keeps its view as the first responder. Report the specific keyboard
// target to accessibility clients while this window is in front. Hand
// focus back to AppKit for a sheet or another key window.
void syzygoAccessFocus(void) {
    SyzygoControl *node = focused;
    if (node.isAccessibilityFocused) {
        NSApp.accessibilityApplicationFocusedUIElement = node;
        NSAccessibilityPostNotification(node, NSAccessibilityFocusedUIElementChangedNotification);
    } else if ([NSApp.accessibilityApplicationFocusedUIElement isKindOfClass:SyzygoControl.class]) {
        NSApp.accessibilityApplicationFocusedUIElement = nil;
    }
}

void syzygoAccessHost(uintptr_t view) {
    focused = nil;
    syzygoAccessFocus();
    for (SyzygoControl *node in active.allValues) [node retire];
    host.accessibilityChildren = nil;
    active = nil;
    host = (__bridge NSView *)(void *)view;
    if (host) {
        host.accessibilityElement = YES;
        host.accessibilityRole = NSAccessibilityGroupRole;
        host.accessibilityLabel = @"Syzygo";
    }
}

void syzygoAccessItems(const SyzygoAccessItem *items, size_t count, const char *text,
                       const SyzygoTextPosition *positions, int partial) {
    @autoreleasepool {
        if (!host) return;
        NSDictionary *roles = @{@"checkbox":NSAccessibilityCheckBoxRole,
            @"radio":NSAccessibilityRadioButtonRole, @"link":@"AXLink",
            @"text":NSAccessibilityStaticTextRole, @"slider":NSAccessibilitySliderRole,
            @"scrollbar":NSAccessibilityScrollBarRole, @"editor":NSAccessibilityTextFieldRole};
        NSMutableDictionary *next = partial ? nil : [NSMutableDictionary dictionaryWithCapacity:count];
        NSMutableArray *children = partial ? nil : [NSMutableArray arrayWithCapacity:count];
        SyzygoControl *newFocus = nil;
        for (size_t i = 0; i < count; ++i) {
            const SyzygoAccessItem *item = items + i;
            NSNumber *key = @(item->serial);
            NSString *kind = [NSString stringWithUTF8String:text+item->role];
            NSString *label = [NSString stringWithUTF8String:text+item->label];
            NSString *value = [[NSString alloc] initWithBytes:text+item->value
                                                      length:item->valueBytes encoding:NSUTF8StringEncoding];
            NSString *hint = [NSString stringWithUTF8String:text+item->hint];
            SyzygoControl *node = active[key];
            if (!node) {
                if (partial) continue;
                node = [kind isEqualToString:@"editor"] ? [SyzygoField new] : [SyzygoControl new];
                node.host = host;
                node.serial = item->serial;
                node.accessibilityParent = host;
                node.accessibilityRole = roles[kind] ?: NSAccessibilityButtonRole;
                BOOL vertical = [kind isEqualToString:@"scrollbar"];
                node.adjustable = vertical || [kind isEqualToString:@"slider"];
                if (vertical) node.accessibilityOrientation = NSAccessibilityOrientationVertical;
                node.editable = [kind isEqualToString:@"editor"];
                node.readOnly = [kind isEqualToString:@"text"];
            }
            if (item->focused) newFocus = node;
            id prior = node.reading;
            BOOL selected = node.chosen;
            BOOL renamed = ![node.accessibilityLabel isEqual:label];
            node.pixels = NSMakeRect(item->x, item->y, item->width, item->height);
            node.accessibilityLabel = label;
            node.accessibilityHelp = hint.length ? hint : nil;
            node.focused = item->focused;
            node.chosen = item->selected;
            node.pressable = item->pressable;
            if (node.adjustable) {
                node.reading = @(item->number);
                node.accessibilityMinValue = @(item->low);
                node.accessibilityMaxValue = @(item->high);
                node.accessibilityValueDescription = value;
            } else if (node.editable) {
                node.reading = value;
                SyzygoField *field = (SyzygoField *)node;
                // Copy the field's boxes before returning to Go. The final
                // caret has its own entry, even for an empty field.
                field.positions = nil;
                field.visible = NSMakeRange(0, 0);
                if (positions && item->positions == value.length + 1 &&
                    item->visibleStart <= item->visibleEnd && item->visibleEnd <= value.length) {
                    field.positions = [NSData dataWithBytes:positions + item->offset
                                                     length:item->positions * sizeof(*positions)];
                    NSRange visible = NSMakeRange(item->visibleStart, item->visibleEnd - item->visibleStart);
                    if (visible.length) field.visible = [value rangeOfComposedCharacterSequencesForRange:visible];
                }
                NSRange range = NSMakeRange(item->start, item->end - item->start);
                BOOL moved = !NSEqualRanges(field.selection, range);
                field.selection = range;
                field.requested = range;
                if (active[key] && moved)
                    NSAccessibilityPostNotification(field, NSAccessibilitySelectedTextChangedNotification);
            } else if (node.readOnly) {
                node.reading = label;
            } else if ([kind isEqualToString:@"checkbox"] || [kind isEqualToString:@"radio"]) {
                node.reading = @(node.chosen);
            }
            if (active[key] && (selected != node.chosen || (prior && ![prior isEqual:node.reading])))
                NSAccessibilityPostNotification(node, NSAccessibilityValueChangedNotification);
            // Crossing a rest changes both the pad's selection and its
            // title. Static text already reports its label as the value.
            if (active[key] && renamed && !node.readOnly)
                NSAccessibilityPostNotification(node, NSAccessibilityTitleChangedNotification);
            if (!partial) {
                next[key] = node;
                [children addObject:node];
            }
        }
        // The same children retain their places and keyboard focus.
        if (partial) return;
        BOOL focusChanged = focused != newFocus;
        for (NSNumber *key in active) {
            if (!next[key]) [active[key] retire];
        }
        active = next;
        BOOL layoutChanged = ![host.accessibilityChildren isEqualToArray:children];
        if (layoutChanged) host.accessibilityChildren = children;
        // VoiceOver can query focus as soon as the layout changes.
        // Point it at the opener before announcing the loss of Close.
        if (focusChanged) {
            focused = newFocus;
            syzygoAccessFocus();
        }
        if (layoutChanged)
            NSAccessibilityPostNotification(host, NSAccessibilityLayoutChangedNotification);
    }
}
