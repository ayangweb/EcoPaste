#ifndef ECOPASE_VISION_OCR_H
#define ECOPASE_VISION_OCR_H

// Recognizes text in the image at path using Apple Vision. Returns a newly
// allocated UTF-8 string that the caller must free, or NULL on error with
// *out_error set to a newly allocated message.
char* ecopaste_ocr_recognize(const char* path, const char* languages, char** out_error);

#endif
