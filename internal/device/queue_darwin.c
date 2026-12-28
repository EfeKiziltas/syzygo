//go:build darwin && cgo

#include "queue_darwin.h"
#include <stddef.h>
#include <stdlib.h>
#include <stdbool.h>
#include <stdint.h>
#include <limits.h>
#include <string.h>
#include "_cgo_export.h"

static OSStatus property(AudioObjectID object, AudioObjectPropertySelector name,
                         AudioObjectPropertyScope scope, UInt32 bytes, void *value) {
    AudioObjectPropertyAddress addr = {name, scope, 0};
    return AudioObjectGetPropertyData(object, &addr, 0, NULL, &bytes, value);
}

// Query the route on the control worker. No device discovery or memory
// allocation takes place in the Core Audio render callback.
OSStatus syzygoRoute(SyzygoFormat *fmt) {
    AudioObjectPropertyScope global = kAudioObjectPropertyScopeGlobal;
    OSStatus status = property(kAudioObjectSystemObject,
        kAudioHardwarePropertyDefaultOutputDevice, global, sizeof(fmt->device), &fmt->device);
    if (status != noErr) return status;
    if (fmt->device == kAudioObjectUnknown) return kAudioHardwareBadDeviceError;
    status = property(fmt->device, kAudioDevicePropertyNominalSampleRate, global,
                      sizeof(fmt->rate), &fmt->rate);
    return status;
}

OSStatus syzygoDefault(SyzygoFormat *fmt) {
    OSStatus status = syzygoRoute(fmt);
    if (status != noErr) return status;
    AudioObjectPropertyScope global = kAudioObjectPropertyScopeGlobal;
    status = property(fmt->device, kAudioDevicePropertyBufferFrameSize, global,
                      sizeof(fmt->period), &fmt->period);
    if (status != noErr) return status;
    // Some virtual outputs do not report a range. Try 256 before the default.
    fmt->limits = (AudioValueRange){0};
    property(fmt->device, kAudioDevicePropertyBufferFrameSizeRange, global,
             sizeof(fmt->limits), &fmt->limits);

    AudioObjectPropertyAddress addr = {
        kAudioDevicePropertyStreamConfiguration, kAudioDevicePropertyScopeOutput, 0
    };
    UInt32 bytes = 0;
    status = AudioObjectGetPropertyDataSize(fmt->device, &addr, 0, NULL, &bytes);
    if (status != noErr) return status;
    if (bytes < offsetof(AudioBufferList, mBuffers) || bytes > (1u << 20))
        return kAudioHardwareBadPropertySizeError;
    AudioBufferList *list = calloc(1, bytes);
    if (!list) return kAudioHardwareUnspecifiedError;
    status = AudioObjectGetPropertyData(fmt->device, &addr, 0, NULL, &bytes, list);
    if (status == noErr) {
        size_t end = offsetof(AudioBufferList, mBuffers) +
                     (size_t)list->mNumberBuffers * sizeof(AudioBuffer);
        fmt->channels = 0;
        if (end > bytes) status = kAudioHardwareBadPropertySizeError;
        else for (UInt32 i = 0; i < list->mNumberBuffers; i++)
            fmt->channels += list->mBuffers[i].mNumberChannels;
    }
    free(list);
    return status;
}

static void runningChanged(void *context, AudioQueueRef queue, AudioQueuePropertyID property) {
    UInt32 running = 0, size = sizeof(running);
    OSStatus status = AudioQueueGetProperty(queue, property, &running, &size);
    if (status != noErr || !running)
        syzygoOutputError((uintptr_t)context, status == noErr ? -1 : status);
}

static void fill(void *context, AudioQueueRef queue, AudioQueueBufferRef buffer) {
    buffer->mAudioDataByteSize = buffer->mAudioDataBytesCapacity;
    int channels = (int)(uintptr_t)buffer->mUserData;
    int frames = (int)(buffer->mAudioDataByteSize / (sizeof(float) * channels));
    syzygoRender((uintptr_t)context, buffer->mAudioData, frames, channels);
    AudioTimeStamp start = {0}, playing = {0};
    OSStatus status = AudioQueueEnqueueBufferWithParameters(
        queue, buffer, 0, NULL, 0, 0, 0, NULL, NULL, &start);
    if (status != noErr) {
        syzygoOutputError((uintptr_t)context, status);
        return;
    }
    // Both positions must be valid in the queue's sample clock. A device
    // change can temporarily invalidate that clock.
    int queued = -1;
    Boolean jumped = false;
    if ((start.mFlags & kAudioTimeStampSampleTimeValid) &&
        AudioQueueGetCurrentTime(queue, NULL, &playing, &jumped) == noErr &&
        !jumped && (playing.mFlags & kAudioTimeStampSampleTimeValid)) {
        double delay = start.mSampleTime + frames - playing.mSampleTime;
        if (delay >= 0 && delay < INT_MAX) queued = (int)delay;
    }
    syzygoTiming((uintptr_t)context, frames, queued, jumped);
}

// Prime with silence. Core Audio serialises the callbacks on its own thread.
OSStatus syzygoOpen(uintptr_t token, int frames, int rate, int channels, AudioQueueRef *queue) {
    const UInt32 frameBytes = channels * sizeof(float);
    AudioStreamBasicDescription fmt = {
        .mSampleRate = rate,
        .mFormatID = kAudioFormatLinearPCM,
        .mFormatFlags = kAudioFormatFlagsNativeFloatPacked,
        .mBytesPerPacket = frameBytes,
        .mFramesPerPacket = 1,
        .mBytesPerFrame = frameBytes,
        .mChannelsPerFrame = channels,
        .mBitsPerChannel = 32,
    };
    OSStatus status = AudioQueueNewOutput(&fmt, fill, (void *)token, NULL, NULL, 0, queue);
    if (status != noErr) return status;
    status = AudioQueueAddPropertyListener(*queue, kAudioQueueProperty_IsRunning,
                                           runningChanged, (void *)token);
    for (int i = 0; status == noErr && i < 3; ++i) {
        AudioQueueBufferRef buffer;
        status = AudioQueueAllocateBuffer(*queue, frames * frameBytes, &buffer);
        if (status != noErr) break;
        buffer->mUserData = (void *)(uintptr_t)channels;
        buffer->mAudioDataByteSize = frames * frameBytes;
        memset(buffer->mAudioData, 0, buffer->mAudioDataByteSize);
        status = AudioQueueEnqueueBuffer(*queue, buffer, 0, NULL);
        if (status != noErr) break;
    }
    if (status == noErr) status = AudioQueueStart(*queue, NULL);
    if (status != noErr) AudioQueueDispose(*queue, true);
    return status;
}
