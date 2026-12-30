#pragma once
#include <CoreAudio/CoreAudio.h>

typedef struct OpaqueAudioComponent *AudioComponent;
typedef struct OpaqueAudioComponentInstance *AudioUnit;
typedef UInt32 AudioUnitRenderActionFlags;
typedef struct {
    UInt32 componentType, componentSubType, componentManufacturer, componentFlags, componentFlagsMask;
} AudioComponentDescription;
typedef OSStatus (*AURenderCallback)(void *, AudioUnitRenderActionFlags *, const AudioTimeStamp *,
                                     UInt32, UInt32, AudioBufferList *);
typedef struct { AURenderCallback inputProc; void *inputProcRefCon; } AURenderCallbackStruct;

enum {
    kAudioUnitErr_FormatNotSupported = -10868, kAudioUnitErr_Uninitialized = -10867,
    kAudioUnitType_Output = 'auou', kAudioUnitSubType_HALOutput = 'ahal',
    kAudioUnitManufacturer_Apple = 'appl', kAudioUnitRenderAction_OutputIsSilence = 16,
    kAudioOutputUnitProperty_CurrentDevice = 2000, kAudioOutputUnitProperty_IsRunning = 2001,
    kAudioUnitScope_Global = 0, kAudioUnitScope_Input = 1,
    kAudioUnitProperty_StreamFormat = 8, kAudioUnitProperty_SetRenderCallback = 23
};
AudioComponent AudioComponentFindNext(AudioComponent, const AudioComponentDescription *);
OSStatus AudioComponentInstanceNew(AudioComponent, AudioUnit *);
OSStatus AudioUnitSetProperty(AudioUnit, UInt32, UInt32, UInt32, const void *, UInt32);
OSStatus AudioUnitGetProperty(AudioUnit, UInt32, UInt32, UInt32, void *, UInt32 *);
OSStatus AudioUnitInitialize(AudioUnit);
OSStatus AudioOutputUnitStart(AudioUnit);
OSStatus AudioOutputUnitStop(AudioUnit);
OSStatus AudioUnitUninitialize(AudioUnit);
OSStatus AudioComponentInstanceDispose(AudioUnit);
