// Public Objective-C interfaces used by Gio and Syzygo. Implemented by macOS.
// Only the Linux cross compiler includes this directory.
#pragma once
#import <CoreFoundation/CoreFoundation.h>
#import <objc/NSObject.h>
#import <dispatch/dispatch.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>
#include <sys/param.h>

#define CFBridgingRetain(x) ((__bridge_retained CFTypeRef)(x))
#define CFBridgingRelease(x) ((__bridge_transfer id)(x))
typedef unsigned short unichar;
typedef NSString *NSAttributedStringKey;
typedef struct _NSRange { NSUInteger location, length; } NSRange, *NSRangePointer;
static inline NSRange NSMakeRange(NSUInteger loc, NSUInteger len) { return (NSRange){loc, len}; }
static inline NSUInteger NSMaxRange(NSRange r) { return r.location + r.length; }
static inline BOOL NSEqualRanges(NSRange a, NSRange b) {
    return a.location == b.location && a.length == b.length;
}
enum { NSNotFound = NSIntegerMax, NSUTF8StringEncoding = 4,
       NSKeyValueObservingOptionNew = 1, NSKeyValueObservingOptionInitial = 4 };

@class NSData, NSDictionary;
@interface NSObject (NSKeyValueObserving)
- (void)addObserver:(NSObject *)observer forKeyPath:(NSString *)key options:(NSUInteger)options context:(void *)ctx;
- (void)removeObserver:(NSObject *)observer forKeyPath:(NSString *)key context:(void *)ctx;
- (void)observeValueForKeyPath:(NSString *)key ofObject:(id)object change:(NSDictionary *)change context:(void *)ctx;
@end

@interface NSString : NSObject
+ (instancetype)string;
+ (instancetype)stringWithUTF8String:(const char *)bytes;
+ (instancetype)stringWithCharacters:(const unichar *)chars length:(NSUInteger)length;
- (instancetype)initWithBytes:(const void *)bytes length:(NSUInteger)length encoding:(NSUInteger)encoding;
@property(readonly) NSUInteger length;
@property(readonly) const char *UTF8String;
@property(readonly) NSString *pathExtension, *lowercaseString;
- (void)getCharacters:(unichar *)buffer range:(NSRange)range;
- (NSRange)rangeOfComposedCharacterSequenceAtIndex:(NSUInteger)index;
- (NSRange)rangeOfComposedCharacterSequencesForRange:(NSRange)range;
- (NSString *)substringWithRange:(NSRange)range;
- (NSString *)stringByAppendingString:(NSString *)str;
- (NSString *)stringByAppendingPathExtension:(NSString *)ext;
- (NSData *)dataUsingEncoding:(NSUInteger)encoding;
- (BOOL)isEqualToString:(NSString *)str;
- (BOOL)hasPrefix:(NSString *)prefix;
@end
@interface NSAttributedString : NSObject
- (instancetype)initWithString:(NSString *)str attributes:(NSDictionary *)attrs;
@property(readonly) NSString *string;
@end
@interface NSData : NSObject
@property(readonly) const void *bytes;
@property(readonly) NSUInteger length;
+ (instancetype)dataWithBytes:(const void *)bytes length:(NSUInteger)length;
@end
@interface NSNumber : NSObject
+ (NSNumber *)numberWithUnsignedLongLong:(unsigned long long)value;
+ (NSNumber *)numberWithInt:(int)value;
+ (NSNumber *)numberWithBool:(BOOL)value;
+ (NSNumber *)numberWithDouble:(double)value;
@property(readonly) unsigned int unsignedIntValue;
@property(readonly) NSString *stringValue;
@end
@protocol NSFastEnumeration
- (NSUInteger)countByEnumeratingWithState:(void *)state objects:(id __unsafe_unretained *)objects count:(NSUInteger)count;
@end
@interface NSArray<__covariant ObjectType> : NSObject <NSFastEnumeration>
+ (instancetype)arrayWithObjects:(const id [])objects count:(NSUInteger)count;
+ (instancetype)arrayWithObject:(ObjectType)obj;
@property(readonly) ObjectType firstObject, lastObject;
@property(readonly) NSUInteger count;
- (ObjectType)objectAtIndexedSubscript:(NSUInteger)index;
- (BOOL)containsObject:(ObjectType)obj;
- (BOOL)isEqualToArray:(NSArray *)array;
@end
@interface NSMutableArray<ObjectType> : NSArray<ObjectType>
+ (instancetype)array;
+ (instancetype)arrayWithCapacity:(NSUInteger)count;
- (void)addObject:(ObjectType)obj;
@end
@interface NSDictionary<__covariant KeyType, __covariant ObjectType> : NSObject <NSFastEnumeration>
+ (instancetype)dictionaryWithObjects:(const id [])objects forKeys:(const id [])keys count:(NSUInteger)count;
- (ObjectType)objectForKeyedSubscript:(KeyType)key;
@property(readonly) NSArray<ObjectType> *allValues;
@end
@interface NSMutableDictionary<KeyType, ObjectType> : NSDictionary<KeyType, ObjectType>
+ (instancetype)dictionary;
+ (instancetype)dictionaryWithCapacity:(NSUInteger)count;
- (void)setObject:(ObjectType)obj forKeyedSubscript:(KeyType)key;
@end
@interface NSURL : NSObject
+ (instancetype)URLWithString:(NSString *)str;
+ (instancetype)fileURLWithPath:(NSString *)path isDirectory:(BOOL)isDir;
- (NSURL *)URLByAppendingPathComponent:(NSString *)name isDirectory:(BOOL)isDir;
@property(readonly) NSString *absoluteString;
@property(readonly) const char *fileSystemRepresentation;
@end
@interface NSError : NSObject
@property(readonly) NSString *localizedDescription;
@end
@interface NSNotification : NSObject
@property(readonly) id object;
@end
@interface NSNotificationCenter : NSObject
+ (NSNotificationCenter *)defaultCenter;
- (void)addObserver:(id)obj selector:(SEL)action name:(NSString *)name object:(id)sender;
- (void)removeObserver:(id)obj;
@end
@interface NSThread : NSObject
+ (BOOL)isMainThread;
- (void)start;
@end
@interface NSProcessInfo : NSObject
+ (NSProcessInfo *)processInfo;
@property(readonly) double systemUptime;
@end
