//go:build darwin && cgo && !ios

#import <AppKit/AppKit.h>
#import "menu_darwin.h"
#import "access_darwin.h"
#import "_cgo_export.h"

// Keep the editor's shortcut even if the user assigns a different key
// to this menu item in System Settings.
@interface SyzygoCommand : NSObject
@property (nonatomic, copy) NSString *name;
@property (nonatomic, copy) NSString *key;
@property (nonatomic) NSEventModifierFlags modifiers;
@end
@implementation SyzygoCommand
@end

// All AppKit objects below are owned by the main thread. Gio still owns
// the application and window delegates' normal responsibilities.
@interface SyzygoMenuController : NSObject <NSApplicationDelegate, NSOpenSavePanelDelegate>
@property (nonatomic, strong) id<NSApplicationDelegate> original;
@property (nonatomic, weak) NSView *view;
@property (nonatomic, copy) NSString *version;
@property (nonatomic) BOOL lab;
@property (nonatomic, copy) NSString *name;
@property (nonatomic, strong) NSMenu *savedMenu;
@property (nonatomic, strong) NSMenu *instruments;
@property (nonatomic, strong) NSMutableDictionary<NSString *, NSMenuItem *> *items;
@property (nonatomic, strong) NSMutableArray<NSMenuItem *> *standard;
@property (nonatomic, strong) NSSavePanel *panel;
@property (nonatomic) uint64_t panelRequest;
@property (nonatomic) SyzygoMenu state;
@end

static SyzygoMenuController *owner;
static char appearanceKey;

static NSString *textFrom(const char *s) {
    return s ? [NSString stringWithUTF8String:s] : @"";
}

static NSMenu *submenu(NSMenu *parent, NSString *title) {
    NSMenu *menu = [[NSMenu alloc] initWithTitle:title];
    menu.autoenablesItems = NO;
    NSMenuItem *item = [parent addItemWithTitle:title action:nil keyEquivalent:@""];
    item.submenu = menu;
    return menu;
}

static NSMenuItem *item(NSMenu *menu, NSString *title, SEL action, NSString *key,
                        NSEventModifierFlags modifiers) {
    NSMenuItem *entry = [menu addItemWithTitle:title action:action keyEquivalent:key];
    entry.keyEquivalentModifierMask = modifiers;
    return entry;
}

@implementation SyzygoMenuController

// AppKit calls this before adding a required extension and before
// asking about replacement. Never change the user's filename. If the
// final URL differs from our prediction, Go requires a fresh decision.
- (NSString *)panel:(id)sender userEnteredFilename:(NSString *)filename confirmed:(BOOL)confirmed {
    if (confirmed && self == owner && self.panel == sender) {
        NSArray<NSString *> *types = self.panel.allowedFileTypes;
        NSString *name = filename;
        if (types.count && ![types containsObject:name.pathExtension.lowercaseString])
            name = [name stringByAppendingPathExtension:types.firstObject];
        NSURL *url = [self.panel.directoryURL URLByAppendingPathComponent:name isDirectory:NO];
        syzygoPanelProposal(self.panelRequest, (char *)url.fileSystemRepresentation);
    }
    return filename;
}

- (void)keyWindowChanged:(NSNotification *)note {
    syzygoAccessFocus();
}

- (void)observeValueForKeyPath:(NSString *)path ofObject:(id)object
                        change:(NSDictionary *)change context:(void *)context {
    if (context == &appearanceKey) {
        NSAppearanceName selected = [NSApp.effectiveAppearance
            bestMatchFromAppearancesWithNames:@[NSAppearanceNameAqua, NSAppearanceNameDarkAqua]];
        syzygoAppearance([selected isEqualToString:NSAppearanceNameAqua]);
    } else {
        [super observeValueForKeyPath:path ofObject:object change:change context:context];
    }
}

- (void)screenChanged:(NSNotification *)note {
    // Let Gio finish creating or moving the window first. A resize can
    // otherwise re-enter its event loop while a handle is being attached.
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *window = self.view.window;
        if (owner != self || !window || window.miniaturized ||
            (window.styleMask & NSWindowStyleMaskFullScreen)) return;
        NSScreen *screen = window.screen ?: NSScreen.mainScreen;
        if (!screen) return;
        syzygoMinimum();
        NSRect area = screen.visibleFrame;
        NSRect frame = window.frame;
        frame.size.width = MIN(frame.size.width, NSWidth(area));
        frame.size.height = MIN(frame.size.height, NSHeight(area));
        frame.origin.x = MAX(NSMinX(area), MIN(frame.origin.x, NSMaxX(area)-NSWidth(frame)));
        frame.origin.y = MAX(NSMinY(area), MIN(frame.origin.y, NSMaxY(area)-NSHeight(frame)));
        if (!NSEqualRects(frame, window.frame)) [window setFrame:frame display:YES];
    });
}

// Keep Gio's URL handlers and lifecycle callbacks. A Dock Quit must
// undergo exactly the same document check as the red close button.
- (BOOL)respondsToSelector:(SEL)selector {
    return [super respondsToSelector:selector] || [self.original respondsToSelector:selector];
}
- (id)forwardingTargetForSelector:(SEL)selector {
    if ([self.original respondsToSelector:selector]) return self.original;
    return [super forwardingTargetForSelector:selector];
}

- (void)requestQuit:(id)sender {
    NSWindow *window = self.view.window;
    [self.panel cancel:nil];
    if (window.miniaturized) [window deminiaturize:nil];
    [NSApp activateIgnoringOtherApps:YES];
    [window makeKeyAndOrderFront:nil];
    syzygoMenuCommand(self.state.version, "quit", NULL, 0);
}

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    [self requestQuit:sender];
    return NSTerminateCancel;
}

- (void)showAbout:(id)sender {
    [NSApp orderFrontStandardAboutPanelWithOptions:@{
        @"ApplicationName": self.name,
        @"ApplicationVersion": self.version,
        @"Version": @""
    }];
}

- (void)showProject:(id)sender {
    NSURL *url = [NSURL URLWithString:@"https://github.com/EfeKiziltas/syzygo"];
    [NSWorkspace.sharedWorkspace openURL:url];
}

// The menu can still describe the previous control. Keep Undo, Redo
// and File commands in the same queue as the taps and typing on
// either side of them in the active pattern window.
- (BOOL)sendShortcut:(SyzygoCommand *)command {
    NSString *key = command.key;
    unsigned short code;
    if ([key isEqual:@"z"]) {
        if (!self.state.text && (self.lab || self.state.locked || !self.view.window.keyWindow)) return NO;
        code = 6;
    } else if (self.lab || !self.view.window.keyWindow) return NO;
    else if ([command.name isEqual:@"save"] ? !self.state.save : !self.state.files) return NO;
    else if ([key isEqual:@"o"]) code = 31;
    else if ([key isEqual:@"s"]) code = 1;
    else if ([key isEqual:@"e"]) code = 14;
    else return NO;
    NSWindow *window = self.view.window;
    for (int down = 1; down >= 0; --down) {
        NSEvent *event = [NSEvent keyEventWithType:down ? NSEventTypeKeyDown : NSEventTypeKeyUp
            location:NSZeroPoint modifierFlags:command.modifiers timestamp:NSProcessInfo.processInfo.systemUptime
            windowNumber:window.windowNumber context:nil characters:key
            charactersIgnoringModifiers:key isARepeat:NO keyCode:code];
        if (down) {
            [self.view keyDown:event];
            // Option-E may be handled as an accent. Give Gio a command
            // selector for any remaining key. If the interpreter sent
            // one already, Gio has cleared the key and noop: does nothing.
            if ([command.name isEqual:@"svg"])
                [self.view doCommandBySelector:@selector(noop:)];
        } else {
            [self.view keyUp:event];
        }
    }
    return YES;
}

- (void)command:(NSMenuItem *)sender {
    if (self != owner || !sender.enabled) return;
    SyzygoCommand *command = sender.representedObject;
    if ([self sendShortcut:command]) return;
    if (!self.state.locked || (self.state.save && [command.name isEqual:@"save"]))
        syzygoMenuCommand(self.state.version, (char *)command.name.UTF8String, NULL, 0);
}

- (void)newTrack:(NSMenuItem *)sender {
    if (!self.state.create) return;
    NSString *family = sender.representedObject;
    syzygoMenuCommand(self.state.version, "new", (char *)family.UTF8String, (int)sender.tag);
}

- (void)add:(NSString *)action to:(NSMenu *)menu title:(NSString *)title key:(NSString *)key
       mods:(NSEventModifierFlags)mods {
    NSMenuItem *entry = item(menu, title, @selector(command:), key, mods);
    entry.target = self;
    SyzygoCommand *command = [SyzygoCommand new];
    command.name = action;
    command.key = key;
    command.modifiers = mods;
    entry.representedObject = command;
    self.items[action] = entry;
}

- (void)install {
    self.items = [NSMutableDictionary dictionary];
    self.standard = [NSMutableArray array];
    self.savedMenu = NSApp.mainMenu;
    NSEventModifierFlags cmd = NSEventModifierFlagCommand;
    NSEventModifierFlags shift = cmd | NSEventModifierFlagShift;
    NSEventModifierFlags option = cmd | NSEventModifierFlagOption;
    NSMenu *bar = [NSMenu new];
    NSMenu *app = submenu(bar, self.name);
    NSMenuItem *about = item(app, [@"About " stringByAppendingString:self.name], @selector(showAbout:), @"", 0);
    about.target = self;
    [self.standard addObject:about];
    [app addItem:NSMenuItem.separatorItem];
    NSApp.servicesMenu = submenu(app, @"Services");
    [self.standard addObject:app.itemArray.lastObject];
    [app addItem:NSMenuItem.separatorItem];
    [self.standard addObject:item(app, [@"Hide " stringByAppendingString:self.name], @selector(hide:), @"h", cmd)];
    [self.standard addObject:item(app, @"Hide Others", @selector(hideOtherApplications:), @"h", option)];
    [self.standard addObject:item(app, @"Show All", @selector(unhideAllApplications:), @"", 0)];
    [app addItem:NSMenuItem.separatorItem];
    item(app, [@"Quit " stringByAppendingString:self.name], @selector(requestQuit:), @"q", cmd).target = self;

    NSMenu *file = submenu(bar, @"File");
    [self add:@"open" to:file title:@"Open…" key:@"o" mods:cmd];
    [self add:@"save" to:file title:@"Save" key:@"s" mods:cmd];
    if (!self.lab) {
        [self add:@"saveAs" to:file title:@"Save As…" key:@"s" mods:shift];
        [file addItem:NSMenuItem.separatorItem];
        [self add:@"midi" to:file title:@"Export MIDI…" key:@"e" mods:cmd];
        [self add:@"wav" to:file title:@"Export WAV…" key:@"e" mods:shift];
        [self add:@"svg" to:file title:@"Export Overview…" key:@"e" mods:option];
    }
    [file addItem:NSMenuItem.separatorItem];
    [self.standard addObject:item(file, @"Close Window", @selector(performClose:), @"w", cmd)];

    NSMenu *edit = submenu(bar, @"Edit");
    [self add:@"undo" to:edit title:@"Undo" key:@"z" mods:cmd];
    [self add:@"redo" to:edit title:@"Redo" key:@"z" mods:shift];
    [edit addItem:NSMenuItem.separatorItem];
    if (self.lab) {
        [self add:@"new" to:edit title:@"New Instrument…" key:@"n" mods:cmd];
    } else {
        self.instruments = submenu(edit, @"New Instrument");
        self.items[@"new"] = edit.itemArray.lastObject;
    }

    NSMenu *playback = submenu(bar, @"Playback");
    [self add:@"play" to:playback title:@"Play" key:@"" mods:0];
    NSMenu *window = submenu(bar, @"Window");
    [self.standard addObject:item(window, @"Minimise", @selector(performMiniaturize:), @"m", cmd)];
    [self.standard addObject:item(window, @"Zoom", @selector(performZoom:), @"", 0)];
    [window addItem:NSMenuItem.separatorItem];
    [self.standard addObject:item(window, @"Bring All to Front", @selector(arrangeInFront:), @"", 0)];

    NSMenu *help = submenu(bar, @"Help");
    item(help, @"Syzygo Project Page", @selector(showProject:), @"", 0).target = self;
    NSApp.mainMenu = bar;
    self.original = NSApp.delegate;
    NSApp.delegate = self;
    [NSApp addObserver:self forKeyPath:@"effectiveAppearance"
               options:NSKeyValueObservingOptionInitial | NSKeyValueObservingOptionNew context:&appearanceKey];
    NSNotificationCenter *centre = NSNotificationCenter.defaultCenter;
    [centre addObserver:self selector:@selector(keyWindowChanged:)
                   name:NSWindowDidBecomeKeyNotification object:self.view.window];
    [centre addObserver:self selector:@selector(keyWindowChanged:)
                   name:NSWindowDidResignKeyNotification object:self.view.window];
    [centre addObserver:self selector:@selector(screenChanged:)
                   name:NSWindowDidChangeScreenNotification object:self.view.window];
    [centre addObserver:self selector:@selector(screenChanged:)
                   name:NSApplicationDidChangeScreenParametersNotification object:nil];
    [self screenChanged:nil];
}
@end

void syzygoMinimum(void) {
    @autoreleasepool {
        NSWindow *window = owner.view.window;
        NSScreen *screen = window.screen ?: NSScreen.mainScreen;
        if (!screen || !window) return;
        NSRect available = [window contentRectForFrameRect:screen.visibleFrame];
        NSSize minimum = NSMakeSize(MIN(820, NSWidth(available)), MIN(480, NSHeight(available)));
        if (!NSEqualSizes(minimum, window.contentMinSize)) window.contentMinSize = minimum;
    }
}

void syzygoInstall(uintptr_t view, const char *version, int lab) {
    @autoreleasepool {
        owner = [SyzygoMenuController new];
        owner.view = (__bridge NSView *)(void *)view;
        owner.version = textFrom(version);
        owner.lab = lab;
        owner.name = lab ? @"Sound Lab" : @"Syzygo";
        [owner install];
        syzygoAccessHost(view);
        owner.view.accessibilityLabel = owner.name;
    }
}

void syzygoPreset(const char *family, const char *title, const char *label, int slot) {
    @autoreleasepool {
        NSMenu *list = [owner.instruments itemWithTitle:textFrom(title)].submenu;
        if (!list) list = submenu(owner.instruments, textFrom(title));
        NSMenuItem *sound = item(list, textFrom(label), @selector(newTrack:), @"", 0);
        sound.tag = slot;
        sound.representedObject = textFrom(family);
        sound.target = owner;
    }
}

void syzygoUpdateMenu(SyzygoMenu state) {
    @autoreleasepool {
        owner.state = state;
        for (NSMenuItem *entry in owner.standard) entry.enabled = !state.locked;
        for (NSString *key in @[@"open", @"saveAs", @"midi", @"wav", @"svg"])
            owner.items[key].enabled = state.files;
        owner.items[@"save"].enabled = state.save;
        owner.items[@"undo"].enabled = state.undo;
        owner.items[@"redo"].enabled = state.redo;
        owner.items[@"new"].enabled = state.create;
        owner.items[@"play"].enabled = state.playback;
        owner.items[@"play"].title = state.playing ? @"Stop" : @"Play";
    }
}

// A close already approved by the editor must not enter windowShouldClose:
// again from inside Gio's frame callback. Let AppKit unwind the first
// request and release our accessibility children before closing once.
void syzygoCloseApproved(void) {
    SyzygoMenuController *source = owner;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!source || owner != source) return;
        NSWindow *window = source.view.window;
        syzygoAccessHost(0);
        [window close];
        // AppKit may retain a closed window (and its view) after a sheet.
        // Detach explicitly so Gio can stop the display link and release
        // its graphics resources without waiting for deallocation.
        window.contentView = nil;
    });
}

void syzygoUninstall(void) {
    @autoreleasepool {
        if (!owner) return;
        syzygoAccessHost(0);
        [NSApp removeObserver:owner forKeyPath:@"effectiveAppearance" context:&appearanceKey];
        [NSNotificationCenter.defaultCenter removeObserver:owner];
        NSApp.delegate = owner.original;
        NSApp.mainMenu = owner.savedMenu;
        [owner.panel cancel:nil];
        owner = nil;
    }
}

void syzygoPanel(uint64_t request, int open, const char *title, const char *folder,
                 const char *name, const char *extension) {
    @autoreleasepool {
        NSSavePanel *picker;
        if (open) {
            NSOpenPanel *input = [NSOpenPanel openPanel];
            input.canChooseDirectories = NO;
            input.canChooseFiles = YES;
            input.allowsMultipleSelection = NO;
            picker = input;
        } else {
            picker = [NSSavePanel savePanel];
            picker.nameFieldStringValue = textFrom(name);
            picker.canCreateDirectories = YES;
            if ([textFrom(title) hasPrefix:@"Export"]) picker.prompt = @"Export";
        }
        picker.title = textFrom(title);
        NSString *ext = textFrom(extension);
        picker.allowedFileTypes = [ext isEqualToString:@"mid"] ? @[@"mid", @"midi"] : @[ext];
        picker.allowsOtherFileTypes = NO;
        picker.extensionHidden = NO;
        // Changing the filter may refresh the directory. Choose the
        // pattern's folder last, immediately before presenting the sheet.
        picker.directoryURL = [NSURL fileURLWithPath:textFrom(folder) isDirectory:YES];
        SyzygoMenuController *source = owner;
        source.panel = picker;
        source.panelRequest = request;
        if (!open) picker.delegate = source;
        // A sheet may generate layout or focus events synchronously. Let
        // Gio finish its current frame before entering AppKit's sheet code.
        dispatch_async(dispatch_get_main_queue(), ^{
            if (source != owner || source.panel != picker) return;
            NSWindow *window = source.view.window;
            if (!window) {
                source.panel = nil;
                syzygoPanelAnswer(request, NULL);
                return;
            }
            [picker beginSheetModalForWindow:window completionHandler:^(NSModalResponse result) {
                if (source != owner || source.panel != picker) return;
                source.panel = nil;
                NSURL *chosen = result == NSModalResponseOK ? picker.URL : nil;
                syzygoPanelAnswer(request, (char *)chosen.fileSystemRepresentation);
            }];
        });
    }
}
