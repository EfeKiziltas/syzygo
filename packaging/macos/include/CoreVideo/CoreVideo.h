#pragma once
#include <CoreGraphics/CoreGraphics.h>

typedef int32_t CVReturn;
typedef uint64_t CVOptionFlags;
typedef struct __CVDisplayLink *CVDisplayLinkRef;
typedef struct CVTimeStamp CVTimeStamp;
typedef CVReturn (*CVDisplayLinkOutputCallback)(CVDisplayLinkRef, const CVTimeStamp *,
    const CVTimeStamp *, CVOptionFlags, CVOptionFlags *, void *);
enum { kCVReturnSuccess = 0 };
CVReturn CVDisplayLinkCreateWithActiveCGDisplays(CVDisplayLinkRef *);
CVReturn CVDisplayLinkSetOutputCallback(CVDisplayLinkRef, CVDisplayLinkOutputCallback, void *);
CVReturn CVDisplayLinkSetCurrentCGDisplay(CVDisplayLinkRef, CGDirectDisplayID);
CVReturn CVDisplayLinkStart(CVDisplayLinkRef);
CVReturn CVDisplayLinkStop(CVDisplayLinkRef);
void CVDisplayLinkRelease(CVDisplayLinkRef);
