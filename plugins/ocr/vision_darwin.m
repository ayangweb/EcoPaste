#import <Foundation/Foundation.h>
#import <Vision/Vision.h>
#include <stdlib.h>
#include <string.h>
#include "vision_darwin.h"

char* ecopaste_ocr_recognize(const char* path, const char* languages, char** out_error) {
    if (out_error != NULL) {
        *out_error = NULL;
    }
    @autoreleasepool {
        @try {
            if (path == NULL || strlen(path) == 0) {
                if (out_error != NULL) *out_error = strdup("image path is empty");
                return NULL;
            }
            NSString* filePath = [NSString stringWithUTF8String:path];
            if (filePath == nil || ![[NSFileManager defaultManager] fileExistsAtPath:filePath]) {
                if (out_error != NULL) *out_error = strdup("image file does not exist");
                return NULL;
            }
            NSURL* url = [NSURL fileURLWithPath:filePath];
            VNImageRequestHandler* handler = [[VNImageRequestHandler alloc] initWithURL:url options:@{}];
            if (handler == nil) {
                if (out_error != NULL) *out_error = strdup("cannot create Vision image handler");
                return NULL;
            }
            VNRecognizeTextRequest* request = [[VNRecognizeTextRequest alloc] init];
            request.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
            request.usesLanguageCorrection = YES;
            if (languages != NULL && strlen(languages) > 0) {
                NSString* list = [NSString stringWithUTF8String:languages];
                NSMutableArray<NSString*>* codes = [NSMutableArray array];
                for (NSString* part in [list componentsSeparatedByString:@","]) {
                    NSString* trimmed = [part stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceAndNewlineCharacterSet]];
                    if (trimmed.length > 0) {
                        [codes addObject:trimmed];
                    }
                }
                if (codes.count > 0) {
                    request.recognitionLanguages = codes;
                }
            }
            NSError* error = nil;
            if (![handler performRequests:@[request] error:&error]) {
                NSString* message = error != nil ? [error localizedDescription] : @"Vision request failed";
                if (out_error != NULL) *out_error = strdup([message UTF8String]);
                return NULL;
            }
            NSMutableArray<NSString*>* lines = [NSMutableArray array];
            for (VNRecognizedTextObservation* observation in request.results) {
                VNRecognizedText* candidate = [[observation topCandidates:1] firstObject];
                if (candidate != nil && candidate.string.length > 0) {
                    [lines addObject:candidate.string];
                }
            }
            NSString* text = [lines componentsJoinedByString:@"\n"];
            const char* utf8 = [text UTF8String];
            return strdup(utf8 != NULL ? utf8 : "");
        } @catch (NSException* exception) {
            if (out_error != NULL) {
                NSString* reason = exception.reason != nil ? exception.reason : exception.name;
                const char* utf8 = reason != nil ? [reason UTF8String] : NULL;
                *out_error = strdup(utf8 != NULL ? utf8 : "Vision request failed");
            }
            return NULL;
        }
    }
}
