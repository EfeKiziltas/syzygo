//go:build darwin && cgo

#include "queue_darwin.h"
#include <stddef.h>
#include <stdlib.h>
#include <stdbool.h>
#include <stdint.h>
#include <limits.h>
#include <math.h>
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

// Read the active device period, latency and safety offset together,
// after the stream has negotiated its buffer size. These properties are
// optional. Leave the original format intact for restoration on close.
SyzygoOutputInfo syzygoOutputInfo(AudioObjectID device) {
    SyzygoOutputInfo info = {0};
    AudioObjectPropertyScope global = kAudioObjectPropertyScopeGlobal;
    AudioObjectPropertyScope output = kAudioDevicePropertyScopeOutput;
    property(device, kAudioDevicePropertyTransportType, global,
             sizeof(info.transport), &info.transport);
    info.hardwareTiming =
        property(device, kAudioDevicePropertyBufferFrameSize, global,
                 sizeof(info.period), &info.period) == noErr && info.period != 0 &&
        property(device, kAudioDevicePropertyLatency, output,
                 sizeof(info.latency), &info.latency) == noErr &&
        property(device, kAudioDevicePropertySafetyOffset, output,
                 sizeof(info.safety), &info.safety) == noErr;
    return info;
}

static void runningChanged(void *context, AudioQueueRef queue, AudioQueuePropertyID property) {
    UInt32 running = 0, size = sizeof(running);
    OSStatus status = AudioQueueGetProperty(queue, property, &running, &size);
    if (status != noErr || !running)
        syzygoOutputError((uintptr_t)context, status == noErr ? -1 : status);
}

static void fill(void *context, AudioQueueRef queue, AudioQueueBufferRef buffer) {
    buffer->mAudioDataByteSize = buffer->mAudioDataBytesCapacity;
    int frames = syzygoRender((uintptr_t)context, buffer->mAudioData,
                              (int)(buffer->mAudioDataByteSize / sizeof(float)));
    if (frames == 0) return;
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
    AudioQueueTimelineRef timeline = buffer->mUserData;
    status = AudioQueueGetCurrentTime(queue, timeline, &playing, &jumped);
    if (status == noErr && !jumped &&
        (start.mFlags & playing.mFlags & kAudioTimeStampSampleTimeValid)) {
        double delay = start.mSampleTime + frames - playing.mSampleTime;
        if (delay >= 0 && delay < INT_MAX) queued = (int)ceil(delay);
    }
    syzygoTiming((uintptr_t)context, queued, status == noErr && jumped);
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
    // AudioQueueGetCurrentTime can only report a discontinuity when
    // given a timeline. All three buffers share it. AudioQueueDispose
    // releases it after the last callback, including on a failed start.
    AudioQueueTimelineRef timeline = NULL;
    if (status == noErr) status = AudioQueueCreateTimeline(*queue, &timeline);
    for (int i = 0; status == noErr && i < 3; ++i) {
        AudioQueueBufferRef buffer;
        status = AudioQueueAllocateBuffer(*queue, frames * frameBytes, &buffer);
        if (status != noErr) break;
        buffer->mUserData = timeline;
        buffer->mAudioDataByteSize = frames * frameBytes;
        memset(buffer->mAudioData, 0, buffer->mAudioDataByteSize);
        status = AudioQueueEnqueueBuffer(*queue, buffer, 0, NULL);
        if (status != noErr) break;
    }
    if (status == noErr) status = AudioQueueStart(*queue, NULL);
    if (status != noErr) AudioQueueDispose(*queue, true);
    return status;
}
