//go:build darwin && cgo && !ios

#ifndef SYZYGO_MAC_MENU_H
#define SYZYGO_MAC_MENU_H

#include <stdint.h>

typedef struct {
    uint64_t version;
    int locked, files, save, undo, redo, create, playback, playing, text;
} SyzygoMenu;

void syzygoInstall(uintptr_t view, const char *version, int lab);
void syzygoMinimum(void);
void syzygoPreset(const char *family, const char *title, const char *label, int slot);
void syzygoUpdateMenu(SyzygoMenu state);
void syzygoPanel(uint64_t request, int open, const char *title, const char *folder,
                 const char *name, const char *extension);
void syzygoUninstall(void);
void syzygoCloseApproved(void);

#endif
