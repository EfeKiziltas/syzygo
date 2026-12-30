#pragma once
#import <CoreGraphics/CoreGraphics.h>
#import <Metal/Metal.h>

enum { kCALayerWidthSizable = 2, kCALayerHeightSizable = 16 };
@protocol CALayerDelegate <NSObject>
@end
@interface CALayer : NSObject
+ (instancetype)layer;
@property CGRect frame, bounds;
@property CGFloat contentsScale;
@property(weak) id<CALayerDelegate> delegate;
@property unsigned int autoresizingMask;
@property BOOL needsDisplayOnBoundsChange;
@end
@protocol CAMetalDrawable <MTLDrawable>
@property(readonly) id<MTLTexture> texture;
@end
@interface CAMetalLayer : CALayer
@property BOOL presentsWithTransaction, allowsNextDrawableTimeout;
@property CGSize drawableSize;
@property(strong) id<MTLDevice> device;
@property MTLPixelFormat pixelFormat;
- (id<CAMetalDrawable>)nextDrawable;
@end
