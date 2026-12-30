// AppKit entry points used by Gio and the native Syzygo editor.
#pragma once
#import <Foundation/Foundation.h>
#import <CoreVideo/CoreVideo.h>
#import <QuartzCore/CAMetalLayer.h>

typedef CGPoint NSPoint;
typedef CGSize NSSize;
typedef CGRect NSRect;
extern const NSRect NSZeroRect;
extern const NSPoint NSZeroPoint;
static inline NSSize NSMakeSize(CGFloat w, CGFloat h) { return (NSSize){w, h}; }
static inline NSRect NSMakeRect(CGFloat x, CGFloat y, CGFloat w, CGFloat h) {
    return (NSRect){{x, y}, {w, h}};
}
static inline CGFloat NSWidth(NSRect r) { return r.size.width; }
static inline CGFloat NSHeight(NSRect r) { return r.size.height; }
static inline CGFloat NSMinX(NSRect r) { return r.origin.x; }
static inline CGFloat NSMinY(NSRect r) { return r.origin.y; }
static inline CGFloat NSMaxX(NSRect r) { return r.origin.x + r.size.width; }
static inline CGFloat NSMaxY(NSRect r) { return r.origin.y + r.size.height; }
BOOL NSEqualRects(NSRect, NSRect);
BOOL NSEqualSizes(NSSize, NSSize);
BOOL NSIsEmptyRect(NSRect);
BOOL NSPointInRect(NSPoint, NSRect);
NSRect NSOffsetRect(NSRect, CGFloat, CGFloat);
NSRect NSUnionRect(NSRect, NSRect);

typedef NSUInteger NSWindowStyleMask, NSWindowButton, NSEventModifierFlags, NSApplicationTerminateReply;
typedef NSInteger NSWindowTitleVisibility, NSWindowLevel, NSModalResponse;
typedef NSString *NSAppearanceName;
enum {
    NSTitledWindowMask = 1, NSClosableWindowMask = 2, NSMiniaturizableWindowMask = 4, NSResizableWindowMask = 8,
    NSWindowStyleMaskTitled = NSTitledWindowMask, NSWindowStyleMaskClosable = NSClosableWindowMask,
    NSWindowStyleMaskMiniaturizable = NSMiniaturizableWindowMask, NSWindowStyleMaskResizable = NSResizableWindowMask,
    NSWindowStyleMaskFullScreen = 1 << 14, NSWindowStyleMaskFullSizeContentView = 1 << 15,
    NSBackingStoreBuffered = 2, NSFloatingWindowLevel = 3, NSWindowTitleVisible = 0, NSWindowTitleHidden = 1,
    NSViewLayerContentsRedrawDuringViewResize = 2, NSWindowCloseButton = 0, NSWindowMiniaturizeButton, NSWindowZoomButton,
    NSApplicationActivationPolicyRegular = 0, NSApplicationActivateAllWindows = 1,
    NSApplicationActivateIgnoringOtherApps = 2, NSTerminateCancel = 0, NSModalResponseOK = 1,
    NSAccessibilityOrientationVertical = 2, NSEventTypeKeyDown = 10, NSEventTypeKeyUp = 11,
    NSShiftKeyMask = 1 << 17, NSControlKeyMask = 1 << 18, NSAlternateKeyMask = 1 << 19, NSCommandKeyMask = 1 << 20,
    NSEventModifierFlagShift = NSShiftKeyMask, NSEventModifierFlagCommand = NSCommandKeyMask,
    NSEventModifierFlagOption = NSAlternateKeyMask,
    NSUpArrowFunctionKey = 0xf700, NSDownArrowFunctionKey, NSLeftArrowFunctionKey, NSRightArrowFunctionKey,
    NSF1FunctionKey, NSF2FunctionKey, NSF3FunctionKey, NSF4FunctionKey, NSF5FunctionKey, NSF6FunctionKey,
    NSF7FunctionKey, NSF8FunctionKey, NSF9FunctionKey, NSF10FunctionKey, NSF11FunctionKey, NSF12FunctionKey,
    NSDeleteFunctionKey = 0xf728, NSHomeFunctionKey = 0xf729, NSEndFunctionKey = 0xf72b,
    NSPageUpFunctionKey = 0xf72c, NSPageDownFunctionKey = 0xf72d
};

extern NSString *const NSApplicationDidFinishLaunchingNotification, *const NSApplicationWillUnhideNotification,
    *const NSApplicationDidHideNotification, *const NSApplicationDidChangeScreenParametersNotification,
    *const NSWindowDidChangeScreenNotification, *const NSWindowDidBecomeKeyNotification,
    *const NSWindowDidResignKeyNotification, *const NSAppearanceNameDarkAqua, *const NSAppearanceNameAqua,
    *const NSPasteboardTypeString;

@class NSWindow, NSMenu, NSView;
@protocol NSWindowDelegate <NSObject>
@end
@protocol NSApplicationDelegate <NSObject>
@end
@protocol NSOpenSavePanelDelegate <NSWindowDelegate>
@end
@protocol NSTextInputClient <NSObject>
- (void)unmarkText;
@end
@interface NSTextInputContext : NSObject
+ (NSTextInputContext *)currentInputContext;
- (instancetype)initWithClient:(id<NSTextInputClient>)client;
- (id<NSTextInputClient>)client;
- (void)discardMarkedText;
- (void)invalidateCharacterCoordinates;
@end

@interface NSEvent : NSObject
@property(readonly) BOOL hasPreciseScrollingDeltas;
@property(readonly) NSInteger buttonNumber;
@property(readonly) CGFloat scrollingDeltaX, scrollingDeltaY;
@property(readonly) NSPoint locationInWindow;
@property(readonly) double timestamp;
@property(readonly) NSEventModifierFlags modifierFlags;
@property(readonly) NSString *charactersIgnoringModifiers;
+ (NSEvent *)keyEventWithType:(NSUInteger)type location:(NSPoint)location modifierFlags:(NSEventModifierFlags)flags
    timestamp:(double)time windowNumber:(NSInteger)number context:(id)context characters:(NSString *)characters
    charactersIgnoringModifiers:(NSString *)keys isARepeat:(BOOL)repeat keyCode:(unsigned short)code;
@end
@interface NSResponder : NSObject
- (BOOL)becomeFirstResponder;
- (BOOL)resignFirstResponder;
- (void)interpretKeyEvents:(NSArray *)events;
- (void)doCommandBySelector:(SEL)action;
- (void)keyDown:(NSEvent *)event;
- (void)keyUp:(NSEvent *)event;
@end
@interface NSView : NSResponder
@property(readonly) NSWindow *window;
@property(readonly) NSRect frame, bounds;
@property(strong) CALayer *layer;
@property BOOL wantsLayer, needsDisplay;
@property(getter=isHidden) BOOL hidden;
@property NSInteger layerContentsRedrawPolicy;
@property(getter=isAccessibilityElement) BOOL accessibilityElement;
@property(copy) NSString *accessibilityRole, *accessibilityLabel;
@property(copy) NSArray *accessibilityChildren;
- (BOOL)isFlipped;
- (instancetype)initWithFrame:(NSRect)frame;
- (void)setFrameSize:(NSSize)size;
- (NSPoint)convertPoint:(NSPoint)p fromView:(NSView *)view;
- (NSPoint)convertPointToBacking:(NSPoint)p;
- (NSRect)convertRect:(NSRect)r toView:(NSView *)view;
- (NSRect)convertRectFromBacking:(NSRect)r;
@end
@interface NSScreen : NSObject
+ (NSScreen *)mainScreen;
@property(readonly) CGFloat backingScaleFactor;
@property(readonly) NSRect frame, visibleFrame;
@property(readonly) NSDictionary *deviceDescription;
@end
@interface NSWindow : NSResponder
- (instancetype)initWithContentRect:(NSRect)rect styleMask:(NSWindowStyleMask)style backing:(NSUInteger)type defer:(BOOL)defer;
@property(weak) id<NSWindowDelegate> delegate;
@property(strong) NSView *contentView;
@property(readonly) NSScreen *screen;
@property(readonly) NSResponder *firstResponder;
@property(readonly) NSWindow *attachedSheet;
@property(readonly) CGFloat backingScaleFactor;
@property(readonly) NSRect frame;
@property(readonly) NSInteger windowNumber;
@property(readonly,getter=isZoomed) BOOL zoomed;
@property(readonly,getter=isMiniaturized) BOOL miniaturized;
@property(readonly,getter=isKeyWindow) BOOL keyWindow;
@property NSWindowLevel level;
@property NSWindowStyleMask styleMask;
@property NSWindowTitleVisibility titleVisibility;
@property BOOL titlebarAppearsTransparent, acceptsMouseMovedEvents;
@property(copy) NSString *title;
@property NSSize contentMinSize, contentMaxSize, maxFullScreenContentSize;
- (NSView *)standardWindowButton:(NSWindowButton)button;
- (void)setContentSize:(NSSize)size;
- (void)setFrame:(NSRect)frame display:(BOOL)display;
- (NSPoint)cascadeTopLeftFromPoint:(NSPoint)point;
- (NSRect)convertRectToScreen:(NSRect)r;
- (NSPoint)convertPointFromScreen:(NSPoint)p;
- (NSRect)contentRectForFrameRect:(NSRect)frame;
- (void)makeKeyAndOrderFront:(id)sender;
- (BOOL)makeFirstResponder:(NSResponder *)responder;
- (void)toggleFullScreen:(id)sender;
- (void)performWindowDragWithEvent:(NSEvent *)event;
- (void)performClose:(id)sender;
- (void)close;
- (void)miniaturize:(id)sender;
- (void)deminiaturize:(id)sender;
- (void)zoom:(id)sender;
@end

@interface NSMenuItem : NSObject
+ (NSMenuItem *)separatorItem;
- (instancetype)initWithTitle:(NSString *)title action:(SEL)action keyEquivalent:(NSString *)key;
@property(copy) NSString *title;
@property(strong) NSMenu *submenu;
@property(weak) id target;
@property(strong) id representedObject;
@property NSInteger tag;
@property(getter=isEnabled) BOOL enabled;
@property NSEventModifierFlags keyEquivalentModifierMask;
@end
@interface NSMenu : NSObject
- (instancetype)initWithTitle:(NSString *)title;
@property BOOL autoenablesItems;
@property(readonly) NSArray<NSMenuItem *> *itemArray;
- (void)addItem:(NSMenuItem *)item;
- (NSMenuItem *)addItemWithTitle:(NSString *)title action:(SEL)action keyEquivalent:(NSString *)key;
- (NSMenuItem *)itemWithTitle:(NSString *)title;
@end
@interface NSAppearance : NSObject
- (NSAppearanceName)bestMatchFromAppearancesWithNames:(NSArray<NSAppearanceName> *)names;
@end
@interface NSApplication : NSResponder
+ (NSApplication *)sharedApplication;
@property(weak) id<NSApplicationDelegate> delegate;
@property(strong) NSMenu *mainMenu, *servicesMenu;
@property(readonly) NSAppearance *effectiveAppearance;
@property(strong) id accessibilityApplicationFocusedUIElement;
- (BOOL)setActivationPolicy:(NSInteger)policy;
- (void)activateIgnoringOtherApps:(BOOL)flag;
- (void)orderFrontStandardAboutPanelWithOptions:(NSDictionary *)options;
- (void)run;
@end
extern NSApplication *NSApp;
@interface NSRunningApplication : NSObject
+ (NSRunningApplication *)currentApplication;
- (BOOL)isActive;
- (BOOL)activateWithOptions:(NSUInteger)options;
@end
@interface NSWorkspace : NSObject
+ (NSWorkspace *)sharedWorkspace;
- (BOOL)openURL:(NSURL *)url;
@end
@interface NSSavePanel : NSWindow
+ (NSSavePanel *)savePanel;
@property(weak) id<NSOpenSavePanelDelegate> delegate;
@property(copy) NSString *nameFieldStringValue, *prompt;
@property(copy) NSArray<NSString *> *allowedFileTypes;
@property BOOL canCreateDirectories, allowsOtherFileTypes, extensionHidden;
@property(copy) NSURL *directoryURL;
@property(readonly) NSURL *URL;
- (void)cancel:(id)sender;
- (void)beginSheetModalForWindow:(NSWindow *)window completionHandler:(void (^)(NSModalResponse))handler;
@end
@interface NSOpenPanel : NSSavePanel
+ (NSOpenPanel *)openPanel;
@property BOOL canChooseDirectories, canChooseFiles, allowsMultipleSelection;
@end
@interface NSPasteboard : NSObject
+ (NSPasteboard *)generalPasteboard;
- (NSInteger)declareTypes:(NSArray *)types owner:(id)owner;
- (BOOL)setString:(NSString *)str forType:(NSString *)type;
- (NSString *)stringForType:(NSString *)type;
@end
@interface NSCursor : NSObject
+ (void)hide;
+ (void)unhide;
- (void)set;
@property(class,readonly) NSCursor *arrowCursor, *IBeamCursor, *IBeamCursorForVerticalLayout;
@property(class,readonly) NSCursor *pointingHandCursor, *crosshairCursor, *resizeLeftRightCursor, *resizeUpDownCursor;
@property(class,readonly) NSCursor *openHandCursor, *closedHandCursor, *operationNotAllowedCursor;
@property(class,readonly) NSCursor *resizeLeftCursor, *resizeRightCursor, *resizeUpCursor, *resizeDownCursor;
@end

extern NSString *const NSAccessibilityGroupRole, *const NSAccessibilityButtonRole, *const NSAccessibilitySliderRole,
    *const NSAccessibilityStaticTextRole, *const NSAccessibilityTextFieldRole, *const NSAccessibilityScrollBarRole,
    *const NSAccessibilityCheckBoxRole, *const NSAccessibilityRadioButtonRole,
    *const NSAccessibilityFocusedUIElementChangedNotification, *const NSAccessibilityLayoutChangedNotification,
    *const NSAccessibilitySelectedTextChangedNotification, *const NSAccessibilityValueChangedNotification,
    *const NSAccessibilityTitleChangedNotification;
void NSAccessibilityPostNotification(id element, NSString *notification);
@interface NSAccessibilityElement : NSObject
@property(weak) id accessibilityParent;
@property(copy) NSString *accessibilityRole, *accessibilityLabel, *accessibilityHelp, *accessibilityValueDescription;
@property(strong) id accessibilityMinValue, accessibilityMaxValue;
@property NSInteger accessibilityOrientation;
- (BOOL)isAccessibilitySelectorAllowed:(SEL)selector;
@end
