#pragma once
#include <CoreAudio/CoreAudio.h>
UInt64 AudioGetCurrentHostTime(void);
UInt64 AudioConvertHostTimeToNanos(UInt64);
