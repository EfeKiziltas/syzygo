//go:build darwin && cgo && !ios

#ifndef SYZYGO_MAC_ACCESS_H
#define SYZYGO_MAC_ACCESS_H

#include <stdint.h>
#include <stddef.h>

typedef struct { int x, y, width, height; } SyzygoTextBox;
typedef struct { SyzygoTextBox character, caret; } SyzygoTextPosition;

typedef struct {
    uint64_t serial;
    int x, y, width, height, selected, focused, pressable, opensField;
    double number, low, high;
    size_t role, label, value, valueBytes, hint;
    size_t start, end, visibleStart, visibleEnd, offset, positions;
} SyzygoAccessItem;

void syzygoAccessHost(uintptr_t view);
void syzygoAccessFocus(void);
void syzygoAccessItems(const SyzygoAccessItem *items, size_t count, const char *text,
                       const SyzygoTextPosition *positions, int partial);

#endif
