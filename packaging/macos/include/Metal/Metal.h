// Metal interfaces used by gioui.org/gpu/internal/metal and gioui.org/app.
#pragma once
#import <Foundation/Foundation.h>

typedef NSUInteger MTLPixelFormat, MTLTextureUsage, MTLResourceOptions, MTLVertexFormat;
typedef NSUInteger MTLPrimitiveType, MTLBlendFactor, MTLLoadAction, MTLSamplerMinMagFilter, MTLSamplerMipFilter;
typedef struct { NSUInteger width, height, depth; } MTLSize;
typedef struct { NSUInteger x, y, z; } MTLOrigin;
typedef struct { double originX, originY, width, height, znear, zfar; } MTLViewport;
typedef struct { double red, green, blue, alpha; } MTLClearColor;
static inline MTLClearColor MTLClearColorMake(double r, double g, double b, double a) {
    return (MTLClearColor){r, g, b, a};
}

enum {
    MTLPixelFormatR16Float = 25, MTLPixelFormatRGBA8Unorm = 70,
    MTLPixelFormatRGBA8Unorm_sRGB = 71, MTLPixelFormatBGRA8Unorm_sRGB = 81,
    MTLTextureUsageShaderRead = 1, MTLTextureUsageShaderWrite = 2, MTLTextureUsageRenderTarget = 4,
    MTLStorageModePrivate = 2, MTLResourceStorageModePrivate = MTLStorageModePrivate << 4,
    MTLResourceStorageModeShared = 0, MTLResourceCPUCacheModeWriteCombined = 1,
    MTLSamplerMinMagFilterNearest = 0, MTLSamplerMinMagFilterLinear = 1,
    MTLSamplerMipFilterNotMipmapped = 0, MTLSamplerMipFilterLinear = 2,
    MTLPrimitiveTypeTriangle = 3, MTLPrimitiveTypeTriangleStrip = 4, MTLIndexTypeUInt16 = 0,
    MTLVertexFormatFloat = 28, MTLVertexFormatFloat2, MTLVertexFormatFloat3, MTLVertexFormatFloat4,
    MTLBlendFactorZero = 0, MTLBlendFactorOne = 1, MTLBlendFactorOneMinusSourceAlpha = 5,
    MTLBlendFactorDestinationColor = 6, MTLMutabilityImmutable = 2,
    MTLLoadActionDontCare = 0, MTLLoadActionLoad, MTLLoadActionClear
};

@protocol MTLTexture, MTLFunction, MTLSamplerState, MTLComputePipelineState, MTLRenderPipelineState;
@protocol MTLDrawable
- (void)present;
@end
@protocol MTLBuffer
- (void *)contents;
- (NSUInteger)length;
@end
@protocol MTLLibrary
@property(copy) NSString *label;
- (id<MTLFunction>)newFunctionWithName:(NSString *)name;
@end

@interface MTLTextureDescriptor : NSObject
+ (instancetype)texture2DDescriptorWithPixelFormat:(MTLPixelFormat)format width:(NSUInteger)width
                                           height:(NSUInteger)height mipmapped:(BOOL)mipmapped;
@property MTLTextureUsage usage;
@property NSUInteger storageMode;
@end
@interface MTLSamplerDescriptor : NSObject
@property MTLSamplerMinMagFilter minFilter, magFilter;
@property MTLSamplerMipFilter mipFilter;
@end
@interface MTLRenderPassColorAttachmentDescriptor : NSObject
@property(strong) id<MTLTexture> texture;
@property MTLLoadAction loadAction;
@property MTLClearColor clearColor;
@end
@interface MTLRenderPipelineColorAttachmentDescriptor : NSObject
@property MTLPixelFormat pixelFormat;
@property(getter=isBlendingEnabled) BOOL blendingEnabled;
@property MTLBlendFactor sourceAlphaBlendFactor, sourceRGBBlendFactor;
@property MTLBlendFactor destinationAlphaBlendFactor, destinationRGBBlendFactor;
@end
@interface MTLVertexBufferLayoutDescriptor : NSObject
@property NSUInteger stride;
@end
@interface MTLVertexAttributeDescriptor : NSObject
@property MTLVertexFormat format;
@property NSUInteger offset, bufferIndex;
@end
@interface MTLPipelineBufferDescriptor : NSObject
@property NSUInteger mutability;
@end
// All five descriptor arrays expose the same indexed getter.
@interface SyzygoMetalDescriptors<__covariant T> : NSObject
- (T)objectAtIndexedSubscript:(NSUInteger)index;
@end
@interface MTLRenderPassDescriptor : NSObject
@property(readonly) SyzygoMetalDescriptors<MTLRenderPassColorAttachmentDescriptor *> *colorAttachments;
@end
@interface MTLVertexDescriptor : NSObject
+ (instancetype)vertexDescriptor;
@property(readonly) SyzygoMetalDescriptors<MTLVertexBufferLayoutDescriptor *> *layouts;
@property(readonly) SyzygoMetalDescriptors<MTLVertexAttributeDescriptor *> *attributes;
@end
@interface MTLRenderPipelineDescriptor : NSObject
@property(strong) id<MTLFunction> vertexFunction, fragmentFunction;
@property(copy) MTLVertexDescriptor *vertexDescriptor;
@property(readonly) SyzygoMetalDescriptors<MTLRenderPipelineColorAttachmentDescriptor *> *colorAttachments;
@property(readonly) SyzygoMetalDescriptors<MTLPipelineBufferDescriptor *> *vertexBuffers, *fragmentBuffers;
@end

@protocol MTLCommandEncoder
- (void)endEncoding;
@end
@protocol MTLRenderCommandEncoder <MTLCommandEncoder>
- (void)setViewport:(MTLViewport)viewport;
- (void)setFragmentTexture:(id<MTLTexture>)texture atIndex:(NSUInteger)index;
- (void)setFragmentSamplerState:(id<MTLSamplerState>)sampler atIndex:(NSUInteger)index;
- (void)setVertexBuffer:(id<MTLBuffer>)buf offset:(NSUInteger)off atIndex:(NSUInteger)index;
- (void)setFragmentBuffer:(id<MTLBuffer>)buf offset:(NSUInteger)off atIndex:(NSUInteger)index;
- (void)setVertexBytes:(const void *)ptr length:(NSUInteger)len atIndex:(NSUInteger)index;
- (void)setFragmentBytes:(const void *)ptr length:(NSUInteger)len atIndex:(NSUInteger)index;
- (void)setRenderPipelineState:(id<MTLRenderPipelineState>)state;
- (void)drawPrimitives:(MTLPrimitiveType)type vertexStart:(NSUInteger)start vertexCount:(NSUInteger)count;
- (void)drawIndexedPrimitives:(MTLPrimitiveType)type indexCount:(NSUInteger)count indexType:(NSUInteger)idx
                  indexBuffer:(id<MTLBuffer>)buf indexBufferOffset:(NSUInteger)off;
@end
@protocol MTLComputeCommandEncoder <MTLCommandEncoder>
- (void)setComputePipelineState:(id<MTLComputePipelineState>)state;
- (void)setTexture:(id<MTLTexture>)texture atIndex:(NSUInteger)index;
- (void)setBuffer:(id<MTLBuffer>)buf offset:(NSUInteger)off atIndex:(NSUInteger)index;
- (void)setBytes:(const void *)ptr length:(NSUInteger)len atIndex:(NSUInteger)index;
- (void)dispatchThreadgroups:(MTLSize)grid threadsPerThreadgroup:(MTLSize)group;
@end
@protocol MTLBlitCommandEncoder <MTLCommandEncoder>
- (void)generateMipmapsForTexture:(id<MTLTexture>)texture;
- (void)copyFromTexture:(id<MTLTexture>)src sourceSlice:(NSUInteger)s sourceLevel:(NSUInteger)l
           sourceOrigin:(MTLOrigin)origin sourceSize:(MTLSize)size toTexture:(id<MTLTexture>)dst
       destinationSlice:(NSUInteger)ds destinationLevel:(NSUInteger)dl destinationOrigin:(MTLOrigin)target;
- (void)copyFromBuffer:(id<MTLBuffer>)src sourceOffset:(NSUInteger)off sourceBytesPerRow:(NSUInteger)row
   sourceBytesPerImage:(NSUInteger)len sourceSize:(MTLSize)size toTexture:(id<MTLTexture>)dst
      destinationSlice:(NSUInteger)s destinationLevel:(NSUInteger)l destinationOrigin:(MTLOrigin)target;
- (void)copyFromTexture:(id<MTLTexture>)src sourceSlice:(NSUInteger)s sourceLevel:(NSUInteger)l
           sourceOrigin:(MTLOrigin)origin sourceSize:(MTLSize)size toBuffer:(id<MTLBuffer>)dst
      destinationOffset:(NSUInteger)off destinationBytesPerRow:(NSUInteger)row destinationBytesPerImage:(NSUInteger)len;
- (void)copyFromBuffer:(id<MTLBuffer>)src sourceOffset:(NSUInteger)off toBuffer:(id<MTLBuffer>)dst
     destinationOffset:(NSUInteger)target size:(NSUInteger)size;
@end
@protocol MTLCommandBuffer
- (void)commit;
- (void)waitUntilCompleted;
- (void)waitUntilScheduled;
- (id<MTLRenderCommandEncoder>)renderCommandEncoderWithDescriptor:(MTLRenderPassDescriptor *)desc;
- (id<MTLComputeCommandEncoder>)computeCommandEncoder;
- (id<MTLBlitCommandEncoder>)blitCommandEncoder;
@end
@protocol MTLCommandQueue
- (id<MTLCommandBuffer>)commandBuffer;
@end
@protocol MTLDevice
- (id<MTLCommandQueue>)newCommandQueue;
- (id<MTLTexture>)newTextureWithDescriptor:(MTLTextureDescriptor *)desc;
- (id<MTLSamplerState>)newSamplerStateWithDescriptor:(MTLSamplerDescriptor *)desc;
- (id<MTLBuffer>)newBufferWithLength:(NSUInteger)size options:(MTLResourceOptions)options;
- (id<MTLLibrary>)newLibraryWithData:(dispatch_data_t)data error:(NSError **)error;
- (id<MTLComputePipelineState>)newComputePipelineStateWithFunction:(id<MTLFunction>)function error:(NSError **)error;
- (id<MTLRenderPipelineState>)newRenderPipelineStateWithDescriptor:(MTLRenderPipelineDescriptor *)desc error:(NSError **)error;
@end
id<MTLDevice> MTLCreateSystemDefaultDevice(void) __attribute__((ns_returns_retained));
