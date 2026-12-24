//go:build darwin

package effects

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework Foundation -framework CoreVideo -framework Vision

#import <Foundation/Foundation.h>
#import <CoreVideo/CoreVideo.h>
#import <Vision/Vision.h>
#include <string.h>

// BPSession is one socket's frames: its requests, and the frame's buffer,
// reused while its size stays. Each frame is looked at on its own: Vision's
// sequence handler smooths the mask over the frames before, which the
// page's compositor does already, and the two together make the mask trail
// behind a moving person.
@interface BPSession : NSObject
@property(nonatomic, strong) VNGeneratePersonSegmentationRequest *segmentation;
@property(nonatomic, strong) VNDetectFaceRectanglesRequest *faces;
@property(nonatomic) CVPixelBufferRef frame;
@end

@implementation BPSession
- (instancetype)init {
	if ((self = [super init])) {
		_segmentation = [[VNGeneratePersonSegmentationRequest alloc] init];
		_segmentation.qualityLevel = VNGeneratePersonSegmentationRequestQualityLevelBalanced;
		_segmentation.outputPixelFormat = kCVPixelFormatType_OneComponent8;
		_faces = [[VNDetectFaceRectanglesRequest alloc] init];
	}
	return self;
}

- (void)dealloc {
	if (_frame) CVPixelBufferRelease(_frame);
}

// load copies an RGBA frame into the buffer Vision reads, as BGRA.
- (BOOL)load:(const uint8_t *)rgba width:(int)width height:(int)height {
	if (!_frame || (int)CVPixelBufferGetWidth(_frame) != width || (int)CVPixelBufferGetHeight(_frame) != height) {
		if (_frame) CVPixelBufferRelease(_frame);
		_frame = NULL;
		// Backed by an IOSurface: the GPU and the Neural Engine read it
		// without another copy.
		NSDictionary *attrs = @{(id)kCVPixelBufferIOSurfacePropertiesKey : @{}};
		if (CVPixelBufferCreate(kCFAllocatorDefault, width, height, kCVPixelFormatType_32BGRA,
		                        (__bridge CFDictionaryRef)attrs, &_frame) != kCVReturnSuccess) {
			_frame = NULL;
			return NO;
		}
	}
	CVPixelBufferLockBaseAddress(_frame, 0);
	uint8_t *dst = CVPixelBufferGetBaseAddress(_frame);
	size_t stride = CVPixelBufferGetBytesPerRow(_frame);
	for (int y = 0; y < height; y++) {
		const uint8_t *s = rgba + (size_t)y * width * 4;
		uint8_t *d = dst + y * stride;
		for (int x = 0; x < width; x++, s += 4, d += 4) {
			d[0] = s[2];
			d[1] = s[1];
			d[2] = s[0];
			d[3] = s[3];
		}
	}
	CVPixelBufferUnlockBaseAddress(_frame, 0);
	return YES;
}
@end

static void fail(char *err, int errLen, NSString *message) {
	strlcpy(err, message.UTF8String ?: "unknown error", errLen);
}

static void *session_new(void) {
	return (__bridge_retained void *)[[BPSession alloc] init];
}

static void session_free(void *s) {
	BPSession *session = (__bridge_transfer BPSession *)s;
	session = nil;
}

// session_segment writes how sure each pixel is background (255 sure), on
// an outW×outH mask scaled from Vision's, bilinear.
static int session_segment(void *s, const uint8_t *rgba, int width, int height, uint8_t *out, int outW, int outH, char *err, int errLen) {
	@autoreleasepool {
		BPSession *session = (__bridge BPSession *)s;
		if (![session load:rgba width:width height:height]) {
			fail(err, errLen, @"no buffer for the frame");
			return -1;
		}
		NSError *error = nil;
		VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCVPixelBuffer:session.frame options:@{}];
		if (![handler performRequests:@[ session.segmentation ] error:&error]) {
			fail(err, errLen, error.localizedDescription);
			return -1;
		}
		VNPixelBufferObservation *result = session.segmentation.results.firstObject;
		if (!result) {
			fail(err, errLen, @"no mask");
			return -1;
		}
		CVPixelBufferRef mask = result.pixelBuffer;
		CVPixelBufferLockBaseAddress(mask, kCVPixelBufferLock_ReadOnly);
		const int w = (int)CVPixelBufferGetWidth(mask);
		const int h = (int)CVPixelBufferGetHeight(mask);
		const size_t stride = CVPixelBufferGetBytesPerRow(mask);
		const uint8_t *src = CVPixelBufferGetBaseAddress(mask);
		for (int y = 0; y < outH; y++) {
			float fy = (y + 0.5f) * h / outH - 0.5f;
			if (fy < 0) fy = 0;
			int y0 = (int)fy, y1 = y0 + 1 < h ? y0 + 1 : h - 1;
			float wy = fy - y0;
			for (int x = 0; x < outW; x++) {
				float fx = (x + 0.5f) * w / outW - 0.5f;
				if (fx < 0) fx = 0;
				int x0 = (int)fx, x1 = x0 + 1 < w ? x0 + 1 : w - 1;
				float wx = fx - x0;
				float top = src[y0 * stride + x0] * (1 - wx) + src[y0 * stride + x1] * wx;
				float bottom = src[y1 * stride + x0] * (1 - wx) + src[y1 * stride + x1] * wx;
				// Vision says how sure it is the person.
				out[y * outW + x] = 255 - (uint8_t)(top * (1 - wy) + bottom * wy + 0.5f);
			}
		}
		CVPixelBufferUnlockBaseAddress(mask, kCVPixelBufferLock_ReadOnly);
		return 0;
	}
}

// session_face finds the largest face: 1 and its box (fractions of the
// frame, from its top left), 0 without one.
static int session_face(void *s, const uint8_t *rgba, int width, int height, float *box, char *err, int errLen) {
	@autoreleasepool {
		BPSession *session = (__bridge BPSession *)s;
		if (![session load:rgba width:width height:height]) {
			fail(err, errLen, @"no buffer for the frame");
			return -1;
		}
		NSError *error = nil;
		VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCVPixelBuffer:session.frame options:@{}];
		if (![handler performRequests:@[ session.faces ] error:&error]) {
			fail(err, errLen, error.localizedDescription);
			return -1;
		}
		VNFaceObservation *largest = nil;
		for (VNFaceObservation *face in session.faces.results) {
			CGRect b = face.boundingBox, l = largest.boundingBox;
			if (!largest || b.size.width * b.size.height > l.size.width * l.size.height) largest = face;
		}
		if (!largest) return 0;
		// Vision's boxes start at the bottom left.
		CGRect b = largest.boundingBox;
		box[0] = b.origin.x;
		box[1] = 1 - b.origin.y - b.size.height;
		box[2] = b.size.width;
		box[3] = b.size.height;
		return 1;
	}
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// systemFinder is Vision.
func systemFinder() Finder { return vision{} }

// vision finds the person and the face with Vision.
type vision struct{}

func (vision) NewSession() (Session, error) {
	return &visionSession{ref: C.session_new()}, nil
}

// visionSession is one socket's Vision requests.
type visionSession struct {
	ref unsafe.Pointer
}

func (s *visionSession) Segment(rgba []byte, width, height int) ([]byte, int, int, error) {
	mw, mh := MaskWidth, max(1, (MaskWidth*height+width/2)/width)
	mask := make([]byte, mw*mh)
	var msg [256]C.char
	if C.session_segment(s.ref, (*C.uint8_t)(&rgba[0]), C.int(width), C.int(height),
		(*C.uint8_t)(&mask[0]), C.int(mw), C.int(mh), &msg[0], C.int(len(msg))) != 0 {
		return nil, 0, 0, errors.New(C.GoString(&msg[0]))
	}
	return mask, mw, mh, nil
}

func (s *visionSession) Face(rgba []byte, width, height int) (Face, bool, error) {
	var box [4]C.float
	var msg [256]C.char
	switch C.session_face(
		s.ref,
		(*C.uint8_t)(&rgba[0]),
		C.int(width),
		C.int(height),
		&box[0],
		&msg[0],
		C.int(len(msg)),
	) {
	case 1:
		return Face{X: float32(box[0]), Y: float32(box[1]), Width: float32(box[2]), Height: float32(box[3])}, true, nil
	case 0:
		return Face{}, false, nil
	default:
		return Face{}, false, errors.New(C.GoString(&msg[0]))
	}
}

func (s *visionSession) Close() {
	if s.ref != nil {
		C.session_free(s.ref)
		s.ref = nil
	}
}
