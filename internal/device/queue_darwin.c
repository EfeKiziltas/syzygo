//go:build darwin && cgo

#include <AudioToolbox/AudioToolbox.h>
#include <stdbool.h>
#include <stdint.h>
#include <limits.h>
#include <string.h>
#include "_cgo_export.h"

static const int frameBytes = 2 * sizeof(float);

static void runningChanged(void *context, AudioQueueRef queue, AudioQueuePropertyID property) {
    UInt32 running = 0, size = sizeof(running);
    OSStatus status = AudioQueueGetProperty(queue, property, &running, &size);
    if (status != noErr || !running)
        syzygoOutputError((uintptr_t)context, status == noErr ? -1 : status);
}

static void fill(void *context, AudioQueueRef queue, AudioQueueBufferRef buffer) {
    buffer->mAudioDataByteSize = buffer->mAudioDataBytesCapacity;
    int frames = (int)(buffer->mAudioDataByteSize / frameBytes);
    syzygoRender((uintptr_t)context, buffer->mAudioData, frames);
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
    syzygoTiming((uintptr_t)context, frames, queued);
}

// Prime with silence. Core Audio serialises the callbacks on its own thread.
OSStatus syzygoOpen(uintptr_t token, int frames, int rate, AudioQueueRef *queue) {
    AudioStreamBasicDescription fmt = {
        .mSampleRate = rate,
        .mFormatID = kAudioFormatLinearPCM,
        .mFormatFlags = kAudioFormatFlagsNativeFloatPacked,
        .mBytesPerPacket = frameBytes,
        .mFramesPerPacket = 1,
        .mBytesPerFrame = frameBytes,
        .mChannelsPerFrame = 2,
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
        buffer->mAudioDataByteSize = frames * frameBytes;
        memset(buffer->mAudioData, 0, buffer->mAudioDataByteSize);
        status = AudioQueueEnqueueBuffer(*queue, buffer, 0, NULL);
        if (status != noErr) break;
    }
    if (status == noErr) status = AudioQueueStart(*queue, NULL);
    if (status != noErr) AudioQueueDispose(*queue, true);
    return status;
}
