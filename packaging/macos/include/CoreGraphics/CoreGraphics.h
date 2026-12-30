#pragma once
#include <stdint.h>
typedef double CGFloat;
typedef uint32_t CGDirectDisplayID;
typedef struct CGPoint { CGFloat x, y; } CGPoint;
typedef struct CGSize { CGFloat width, height; } CGSize;
typedef struct CGRect { CGPoint origin; CGSize size; } CGRect;
