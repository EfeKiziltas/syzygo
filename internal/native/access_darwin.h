//go:build darwin && cgo && !ios

#ifndef SYZYGO_MAC_ACCESS_H
#define SYZYGO_MAC_ACCESS_H

#include <stdint.h>
#include <stddef.h>

typedef struct {
    uint64_t serial;
    int x, y, width, height, selected, focused;
    double number, low, high;
    size_t role, label, value, hint;
} SyzygoAccessItem;

void syzygoAccessHost(uintptr_t view);
void syzygoAccessItems(const SyzygoAccessItem *items, size_t count, const char *text);

#endif
