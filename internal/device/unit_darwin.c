//go:build darwin && cgo

#include "queue_darwin.h"
#include <CoreAudio/HostTime.h>
#include <math.h>
#include <pthread.h>
#include "_cgo_export.h"

uint64_t syzygoRenderElapsed(uint64_t started) {
    return AudioConvertHostTimeToNanos(AudioGetCurrentHostTime() - started);
}

// A call on the Go opening worker reuses an existing runtime thread.
// Core Audio enters Go on its own thread. Exercise that path before
// the hardware clock starts. No device callbacks run during this join.
typedef struct {
    uintptr_t token;
    UInt32 channels;
} Preparation;

static void *prepareRenderer(void *context) {
    Preparation *p = context;
    float scratch[256];
    // Enter through the same bridge as the first hardware buffer. The
    // token belongs only to the one-frame test on this thread.
    int ok = syzygoUnitRender(p->token, scratch, 1, p->channels, 0, 0,
                               AudioGetCurrentHostTime());
    return ok ? context : NULL;
}

uint64_t syzygoPrepareUnit(uintptr_t token, UInt32 channels) {
    if (!channels || channels > 256) return 0;
    Preparation p = {token, channels};
    pthread_t thread;
    uint64_t started = AudioGetCurrentHostTime();
    // Preparation is optional. Thread pressure must not prevent playback.
    if (pthread_create(&thread, NULL, prepareRenderer, &p) != 0) return 0;
    void *result = NULL;
    pthread_join(thread, &result);
    if (!result) return 0;
    return syzygoRenderElapsed(started);
}

// The HAL output unit supplies the hardware buffer. There is no queue
// to refill. Ask for interleaved floats and check the returned shape
// before exposing the buffer to Go.
static OSStatus render(void *context, AudioUnitRenderActionFlags *flags,
                       const AudioTimeStamp *time, UInt32 bus, UInt32 frames,
                       AudioBufferList *buffers) {
    if (frames == 0) return noErr;
    if (!buffers || buffers->mNumberBuffers != 1) goto invalid;
    AudioBuffer *b = &buffers->mBuffers[0];
    UInt32 channels = b->mNumberChannels;
    if (channels == 0 || channels > 256 || frames > (1u << 20) ||
        !b->mData || b->mDataByteSize / sizeof(float) / channels < frames)
        goto invalid;

    double sample = NAN;
    uint64_t started = AudioGetCurrentHostTime();
    int64_t ahead = INT64_MIN;
    if (time && (time->mFlags & kAudioTimeStampSampleTimeValid))
        sample = time->mSampleTime;
    if (time && (time->mFlags & kAudioTimeStampHostTimeValid)) {
        if (time->mHostTime >= started)
            ahead = (int64_t)AudioConvertHostTimeToNanos(time->mHostTime - started);
        else
            ahead = -(int64_t)AudioConvertHostTimeToNanos(started - time->mHostTime);
    }
    if (syzygoUnitRender((uintptr_t)context, b->mData, frames, channels, sample, ahead, started))
        return noErr;
invalid:
    if (flags) *flags |= kAudioUnitRenderAction_OutputIsSilence;
    syzygoOutputError((uintptr_t)context, kAudioUnitErr_FormatNotSupported);
    return kAudioUnitErr_FormatNotSupported;
}

OSStatus syzygoOpenUnit(uintptr_t token, const SyzygoFormat *fmt, UInt32 period,
                        AudioUnit *unit) {
    if (!fmt->channels || fmt->channels > 256)
        return kAudioUnitErr_FormatNotSupported;

    // Bind this unit to the observed device. If the default changes, the
    // monitor opens a fresh, stopped player on the new route.
    AudioComponentDescription desc = {
        .componentType = kAudioUnitType_Output,
        .componentSubType = kAudioUnitSubType_HALOutput,
        .componentManufacturer = kAudioUnitManufacturer_Apple,
    };
    AudioComponent component = AudioComponentFindNext(NULL, &desc);
    if (!component) return kAudioUnitErr_Uninitialized;
    OSStatus status = AudioComponentInstanceNew(component, unit);
    if (status != noErr) return status;

    UInt32 bytes = sizeof(float) * fmt->channels;
    AudioStreamBasicDescription stream = {
        .mSampleRate = fmt->rate,
        .mFormatID = kAudioFormatLinearPCM,
        .mFormatFlags = kAudioFormatFlagsNativeFloatPacked,
        .mBytesPerPacket = bytes,
        .mFramesPerPacket = 1,
        .mBytesPerFrame = bytes,
        .mChannelsPerFrame = fmt->channels,
        .mBitsPerChannel = 32,
    };
    AURenderCallbackStruct callback = {render, (void *)token};
    status = AudioUnitSetProperty(*unit, kAudioOutputUnitProperty_CurrentDevice,
                                  kAudioUnitScope_Global, 0, &fmt->device, sizeof(fmt->device));
    if (status == noErr)
        status = AudioUnitSetProperty(*unit, kAudioUnitProperty_StreamFormat,
                                      kAudioUnitScope_Input, 0, &stream, sizeof(stream));
    if (status == noErr)
        status = AudioUnitSetProperty(*unit, kAudioUnitProperty_SetRenderCallback,
                                      kAudioUnitScope_Input, 0, &callback, sizeof(callback));
    // The fallback attempt leaves the device's own period in place.
    UInt32 requested = 0;
    if (status == noErr && period != fmt->period) {
        status = AudioUnitSetProperty(*unit, kAudioDevicePropertyBufferFrameSize,
                                      kAudioUnitScope_Global, 0, &period, sizeof(period));
        if (status == noErr) requested = period;
    }
    if (status == noErr) status = AudioUnitInitialize(*unit);
    if (status == noErr) status = AudioOutputUnitStart(*unit);
    if (status != noErr) syzygoCloseUnit(*unit, fmt, requested);
    return status;
}

OSStatus syzygoUnitStatus(AudioUnit unit) {
    UInt32 running = 0, size = sizeof(running);
    OSStatus status = AudioUnitGetProperty(unit, kAudioOutputUnitProperty_IsRunning,
                                          kAudioUnitScope_Global, 0, &running, &size);
    if (status != noErr) return status;
    return running ? noErr : kAudioHardwareNotRunningError;
}

void syzygoCloseUnit(AudioUnit unit, const SyzygoFormat *original, UInt32 requested) {
    AudioOutputUnitStop(unit);
    AudioUnitUninitialize(unit);
    // The buffer size can outlive the unit. Do not write to a replacement
    // device or undo a different size chosen while Syzygo was running.
    SyzygoFormat current = {0};
    if (requested && original->period && original->period != requested &&
        syzygoDefault(&current) == noErr && current.device == original->device &&
        current.rate == original->rate && current.period == requested) {
        AudioUnitSetProperty(unit, kAudioDevicePropertyBufferFrameSize,
                             kAudioUnitScope_Global, 0, &original->period, sizeof(original->period));
    }
    AudioComponentInstanceDispose(unit);
}
