#pragma once
#include <CoreAudio/CoreAudio.h>

typedef struct OpaqueAudioQueue *AudioQueueRef;
typedef struct OpaqueAudioQueueTimeline *AudioQueueTimelineRef;
typedef UInt32 AudioQueuePropertyID;
typedef struct {
    UInt32 mAudioDataBytesCapacity;
    void *mAudioData;
    UInt32 mAudioDataByteSize;
    void *mUserData;
    UInt32 mPacketDescriptionCapacity;
    void *mPacketDescriptions;
    UInt32 mPacketDescriptionCount;
} AudioQueueBuffer, *AudioQueueBufferRef;
_Static_assert(offsetof(AudioQueueBuffer, mUserData) == 24, "AudioQueueBuffer layout");

enum { kAudioQueueProperty_IsRunning = 'aqrn' };
typedef void (*AudioQueueOutputCallback)(void *, AudioQueueRef, AudioQueueBufferRef);
typedef void (*AudioQueuePropertyListenerProc)(void *, AudioQueueRef, AudioQueuePropertyID);
OSStatus AudioQueueNewOutput(const AudioStreamBasicDescription *, AudioQueueOutputCallback,
                             void *, CFRunLoopRef, CFStringRef, UInt32, AudioQueueRef *);
OSStatus AudioQueueAddPropertyListener(AudioQueueRef, AudioQueuePropertyID, AudioQueuePropertyListenerProc, void *);
OSStatus AudioQueueGetProperty(AudioQueueRef, AudioQueuePropertyID, void *, UInt32 *);
OSStatus AudioQueueCreateTimeline(AudioQueueRef, AudioQueueTimelineRef *);
OSStatus AudioQueueAllocateBuffer(AudioQueueRef, UInt32, AudioQueueBufferRef *);
OSStatus AudioQueueEnqueueBuffer(AudioQueueRef, AudioQueueBufferRef, UInt32, const void *);
OSStatus AudioQueueEnqueueBufferWithParameters(AudioQueueRef, AudioQueueBufferRef, UInt32,
    const void *, UInt32, UInt32, UInt32, const void *, const AudioTimeStamp *, AudioTimeStamp *);
OSStatus AudioQueueGetCurrentTime(AudioQueueRef, AudioQueueTimelineRef, AudioTimeStamp *, Boolean *);
OSStatus AudioQueueStart(AudioQueueRef, const AudioTimeStamp *);
OSStatus AudioQueueDispose(AudioQueueRef, Boolean);
