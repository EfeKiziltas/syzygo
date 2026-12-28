//go:build darwin && cgo

#include <AudioToolbox/AudioToolbox.h>
#include <stdbool.h>
#include <stdint.h>
#include <string.h>
#include "_cgo_export.h"

static void fill(void *context, AudioQueueRef queue, AudioQueueBufferRef buffer) {
    buffer->mAudioDataByteSize = buffer->mAudioDataBytesCapacity;
    syzygoRender((uintptr_t)context, buffer->mAudioData,
                 (int)(buffer->mAudioDataByteSize / sizeof(float)));
    OSStatus status = AudioQueueEnqueueBuffer(queue, buffer, 0, NULL);
    if (status != noErr) syzygoOutputError((uintptr_t)context, status);
}

// Prime with silence. Core Audio serialises the callbacks on its own thread.
OSStatus syzygoOpen(uintptr_t token, int frames, int rate, AudioQueueRef *queue) {
    AudioStreamBasicDescription fmt = {
        .mSampleRate = rate,
        .mFormatID = kAudioFormatLinearPCM,
        .mFormatFlags = kAudioFormatFlagsNativeFloatPacked,
        .mBytesPerPacket = sizeof(float),
        .mFramesPerPacket = 1,
        .mBytesPerFrame = sizeof(float),
        .mChannelsPerFrame = 1,
        .mBitsPerChannel = 32,
    };
    OSStatus status = AudioQueueNewOutput(&fmt, fill, (void *)token, NULL, NULL, 0, queue);
    if (status != noErr) return status;
    for (int i = 0; i < 3; ++i) {
        AudioQueueBufferRef buffer;
        status = AudioQueueAllocateBuffer(*queue, frames * sizeof(float), &buffer);
        if (status != noErr) break;
        buffer->mAudioDataByteSize = frames * sizeof(float);
        memset(buffer->mAudioData, 0, buffer->mAudioDataByteSize);
        status = AudioQueueEnqueueBuffer(*queue, buffer, 0, NULL);
        if (status != noErr) break;
    }
    if (status == noErr) status = AudioQueueStart(*queue, NULL);
    if (status != noErr) AudioQueueDispose(*queue, true);
    return status;
}
