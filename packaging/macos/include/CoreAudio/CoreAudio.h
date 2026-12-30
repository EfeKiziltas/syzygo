// macOS 13+ LP64 declarations used by internal/device on the Linux build host.
#pragma once
#include <CoreFoundation/CoreFoundation.h>
#include <stddef.h>

typedef UInt32 AudioObjectID, AudioObjectPropertyScope, AudioObjectPropertySelector;
typedef struct { UInt32 mSelector, mScope, mElement; } AudioObjectPropertyAddress;
typedef struct { Float64 mMinimum, mMaximum; } AudioValueRange;
typedef struct { UInt32 mNumberChannels, mDataByteSize; void *mData; } AudioBuffer;
typedef struct { UInt32 mNumberBuffers; AudioBuffer mBuffers[1]; } AudioBufferList;
typedef struct {
    Float64 mSampleRate;
    UInt32 mFormatID, mFormatFlags, mBytesPerPacket, mFramesPerPacket;
    UInt32 mBytesPerFrame, mChannelsPerFrame, mBitsPerChannel, mReserved;
} AudioStreamBasicDescription;
typedef struct {
    Float64 mSampleTime;
    UInt64 mHostTime;
    Float64 mRateScalar;
    UInt64 mWordClockTime;
    unsigned char mSMPTETime[24];
    UInt32 mFlags, mReserved;
} AudioTimeStamp;

_Static_assert(offsetof(AudioBufferList, mBuffers) == 8, "AudioBufferList layout");
_Static_assert(offsetof(AudioTimeStamp, mFlags) == 56 && sizeof(AudioTimeStamp) == 64, "AudioTimeStamp layout");
_Static_assert(sizeof(AudioStreamBasicDescription) == 40, "AudioStreamBasicDescription layout");

enum {
    kAudioFormatLinearPCM = 'lpcm', kAudioFormatFlagsNativeFloatPacked = 9,
    kAudioTimeStampSampleTimeValid = 1, kAudioTimeStampHostTimeValid = 2,
    kAudioObjectSystemObject = 1, kAudioObjectUnknown = 0,
    kAudioHardwarePropertyDefaultOutputDevice = 'dOut',
    kAudioObjectPropertyScopeGlobal = 'glob', kAudioDevicePropertyScopeOutput = 'outp',
    kAudioDevicePropertyBufferFrameSize = 'fsiz', kAudioDevicePropertyBufferFrameSizeRange = 'fsz#',
    kAudioDevicePropertyDataSource = 'ssrc', kAudioDevicePropertyLatency = 'ltnc',
    kAudioDevicePropertyNominalSampleRate = 'nsrt', kAudioDevicePropertySafetyOffset = 'saft',
    kAudioDevicePropertyStreamConfiguration = 'slay', kAudioDevicePropertyTransportType = 'tran',
    kAudioDeviceTransportTypeAggregate = 'grup', kAudioDeviceTransportTypeAirPlay = 'airp',
    kAudioDeviceTransportTypeBluetooth = 'blue', kAudioDeviceTransportTypeBluetoothLE = 'blea',
    kAudioDeviceTransportTypeBuiltIn = 'bltn', kAudioDeviceTransportTypeHDMI = 'hdmi',
    kAudioDeviceTransportTypeThunderbolt = 'thun', kAudioDeviceTransportTypeUSB = 'usb ',
    kAudioDeviceTransportTypeVirtual = 'virt',
    kAudioHardwareBadDeviceError = '!dev', kAudioHardwareBadPropertySizeError = '!siz',
    kAudioHardwareNotRunningError = 'stop', kAudioHardwareUnspecifiedError = 'what'
};
Boolean AudioObjectHasProperty(AudioObjectID, const AudioObjectPropertyAddress *);
OSStatus AudioObjectGetPropertyDataSize(AudioObjectID, const AudioObjectPropertyAddress *,
                                        UInt32, const void *, UInt32 *);
OSStatus AudioObjectGetPropertyData(AudioObjectID, const AudioObjectPropertyAddress *,
                                    UInt32, const void *, UInt32 *, void *);
