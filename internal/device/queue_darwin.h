//go:build darwin && cgo

#ifndef SYZYGO_AUDIO_QUEUE_H
#define SYZYGO_AUDIO_QUEUE_H

#include <AudioToolbox/AudioToolbox.h>
#include <AudioUnit/AudioUnit.h>
#include <CoreAudio/CoreAudio.h>
#include <stdint.h>

typedef struct {
    AudioObjectID device;
    Float64 rate;
    UInt32 channels;
    UInt32 period;
    AudioValueRange limits;
    UInt32 transport, latency, safety;
    int hardwareTiming;
} SyzygoFormat;

OSStatus syzygoRoute(SyzygoFormat *format);
OSStatus syzygoDefault(SyzygoFormat *format);
OSStatus syzygoOpen(uintptr_t token, int frames, int rate, int channels, AudioQueueRef *queue);
OSStatus syzygoOpenUnit(uintptr_t token, const SyzygoFormat *format, UInt32 period, AudioUnit *unit);
OSStatus syzygoUnitStatus(AudioUnit unit);
uint64_t syzygoPrepareUnit(uintptr_t token, UInt32 channels);
uint64_t syzygoRenderElapsed(uint64_t started);
void syzygoCloseUnit(AudioUnit unit, const SyzygoFormat *original, UInt32 requested);

#endif
