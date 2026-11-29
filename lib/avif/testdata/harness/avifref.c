// avifref: decodes an AVIF with libavif and writes, per frame, the decoded
// planes (.planes), the RGBA libavif's built-in converter makes of them
// (.rgba.pam, libyuv avoided) and that RGBA with clap, irot and imir applied
// as avifdec applies them (.shown.pam). Prints the timing of each frame.
#include <avif/avif.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static void writePlanes(const char * path, const avifImage * im)
{
    FILE * f = fopen(path, "wb");
    if (!f) { perror(path); exit(1); }
    avifPixelFormatInfo info;
    avifGetPixelFormatInfo(im->yuvFormat, &info);
    int layout = im->yuvFormat == AVIF_PIXEL_FORMAT_YUV400 ? 0 : im->yuvFormat == AVIF_PIXEL_FORMAT_YUV420 ? 1 : im->yuvFormat == AVIF_PIXEL_FORMAT_YUV422 ? 2 : 3;
    fprintf(f, "AVIFPLANES %u %u %u %d %d %d %d %d\n", im->width, im->height, im->depth, layout, im->yuvRange == AVIF_RANGE_FULL,
            im->matrixCoefficients, im->colorPrimaries, im->alphaPlane ? (im->alphaPremultiplied ? 2 : 1) : 0);
    for (int p = 0; p < 4; ++p) {
        const uint8_t * plane = p < 3 ? im->yuvPlanes[p] : im->alphaPlane;
        uint32_t rowBytes = p < 3 ? im->yuvRowBytes[p] : im->alphaRowBytes;
        if (!plane || (p > 0 && p < 3 && layout == 0)) continue;
        uint32_t w = im->width, h = im->height;
        if (p == 1 || p == 2) {
            w = (w + info.chromaShiftX) >> info.chromaShiftX;
            h = (h + info.chromaShiftY) >> info.chromaShiftY;
        }
        for (uint32_t y = 0; y < h; ++y) {
            for (uint32_t x = 0; x < w; ++x) {
                uint16_t v = im->depth > 8 ? ((const uint16_t *)(plane + y * rowBytes))[x] : plane[y * rowBytes + x];
                uint8_t le[2] = { (uint8_t)v, (uint8_t)(v >> 8) };
                fwrite(le, 1, 2, f);
            }
        }
    }
    fclose(f);
}

static void writePAM(const char * path, const avifRGBImage * rgb)
{
    FILE * f = fopen(path, "wb");
    if (!f) { perror(path); exit(1); }
    fprintf(f, "P7\nWIDTH %u\nHEIGHT %u\nDEPTH 4\nMAXVAL %u\nTUPLTYPE RGB_ALPHA\nENDHDR\n", rgb->width, rgb->height, rgb->depth > 8 ? 65535 : 255);
    for (uint32_t y = 0; y < rgb->height; ++y) {
        const uint8_t * row = rgb->pixels + (size_t)y * rgb->rowBytes;
        for (uint32_t x = 0; x < rgb->width * 4; ++x) {
            if (rgb->depth > 8) {
                uint16_t v = ((const uint16_t *)row)[x];
                uint8_t be[2] = { (uint8_t)(v >> 8), (uint8_t)v };
                fwrite(be, 1, 2, f);
            } else {
                fwrite(row + x, 1, 1, f);
            }
        }
    }
    fclose(f);
}

static avifRGBImage rotate(const avifRGBImage * src, int angle)
{
    avifRGBImage dst = *src;
    dst.width = (angle % 2) ? src->height : src->width;
    dst.height = (angle % 2) ? src->width : src->height;
    dst.pixels = NULL;
    if (avifRGBImageAllocatePixels(&dst) != AVIF_RESULT_OK) exit(1);
    uint32_t px = avifRGBImagePixelSize(src);
    for (uint32_t j = 0; j < src->height; ++j) {
        for (uint32_t i = 0; i < src->width; ++i) {
            uint32_t dx = i, dy = j;
            if (angle == 1) { dx = j; dy = src->width - 1 - i; }
            if (angle == 2) { dx = src->width - 1 - i; dy = src->height - 1 - j; }
            if (angle == 3) { dx = src->height - 1 - j; dy = i; }
            memcpy(dst.pixels + (size_t)dy * dst.rowBytes + (size_t)dx * px, src->pixels + (size_t)j * src->rowBytes + (size_t)i * px, px);
        }
    }
    return dst;
}

static void mirror(avifRGBImage * im, int axis)
{
    uint32_t px = avifRGBImagePixelSize(im);
    uint8_t tmp[8];
    if (axis == 0) {
        for (uint32_t y = 0; y < im->height / 2; ++y)
            for (uint32_t x = 0; x < im->width * px; ++x) {
                uint8_t * a = im->pixels + (size_t)y * im->rowBytes + x;
                uint8_t * b = im->pixels + (size_t)(im->height - 1 - y) * im->rowBytes + x;
                uint8_t t = *a; *a = *b; *b = t;
            }
    } else {
        for (uint32_t y = 0; y < im->height; ++y)
            for (uint32_t x = 0; x < im->width / 2; ++x) {
                uint8_t * a = im->pixels + (size_t)y * im->rowBytes + (size_t)x * px;
                uint8_t * b = im->pixels + (size_t)y * im->rowBytes + (size_t)(im->width - 1 - x) * px;
                memcpy(tmp, a, px); memcpy(a, b, px); memcpy(b, tmp, px);
            }
    }
}

int main(int argc, char ** argv)
{
    if (argc != 3) { fprintf(stderr, "usage: avifref in.avif outprefix\n"); return 2; }
    avifDecoder * d = avifDecoderCreate();
    d->maxThreads = 1;
    if (avifDecoderSetIOFile(d, argv[1]) != AVIF_RESULT_OK) return 1;
    avifResult r = avifDecoderParse(d);
    if (r != AVIF_RESULT_OK) { fprintf(stderr, "parse: %s %s\n", avifResultToString(r), d->diag.error); return 1; }
    printf("frames %d timescale %llu repetitionCount %d alpha %d\n", d->imageCount, (unsigned long long)d->timescale, d->repetitionCount, d->alphaPresent);
    for (int n = 0; (r = avifDecoderNextImage(d)) == AVIF_RESULT_OK; ++n) {
        const avifImage * im = d->image;
        printf("frame %d duration %llu\n", n, (unsigned long long)d->imageTiming.durationInTimescales);
        char path[4096];
        snprintf(path, sizeof path, "%s-%d.planes", argv[2], n);
        writePlanes(path, im);
        avifRGBImage rgb;
        avifRGBImageSetDefaults(&rgb, im);
        rgb.depth = im->depth > 8 ? 16 : 8;
        rgb.format = AVIF_RGB_FORMAT_RGBA;
        rgb.avoidLibYUV = AVIF_TRUE;
        rgb.alphaPremultiplied = im->alphaPremultiplied;
        if (avifRGBImageAllocatePixels(&rgb) != AVIF_RESULT_OK) return 1;
        if ((r = avifImageYUVToRGB(im, &rgb)) != AVIF_RESULT_OK) { fprintf(stderr, "yuv->rgb: %s\n", avifResultToString(r)); return 1; }
        snprintf(path, sizeof path, "%s-%d.rgba.pam", argv[2], n);
        writePAM(path, &rgb);
        avifRGBImage view = rgb;
        if (im->transformFlags & AVIF_TRANSFORM_CLAP) {
            avifCropRect c;
            avifDiagnostics diag;
            if (!avifCropRectFromCleanApertureBox(&c, &im->clap, im->width, im->height, &diag)) { fprintf(stderr, "clap: %s\n", diag.error); return 1; }
            view.width = c.width;
            view.height = c.height;
            view.pixels = rgb.pixels + (size_t)c.y * rgb.rowBytes + (size_t)c.x * avifRGBImagePixelSize(&rgb);
        }
        avifRGBImage rotated = view;
        if ((im->transformFlags & AVIF_TRANSFORM_IROT) && im->irot.angle) rotated = rotate(&view, im->irot.angle);
        if (im->transformFlags & AVIF_TRANSFORM_IMIR) mirror(&rotated, im->imir.axis);
        snprintf(path, sizeof path, "%s-%d.shown.pam", argv[2], n);
        writePAM(path, &rotated);
        avifRGBImageFreePixels(&rgb);
    }
    if (r != AVIF_RESULT_NO_IMAGES_REMAINING) { fprintf(stderr, "next: %s %s\n", avifResultToString(r), d->diag.error); return 1; }
    avifDecoderDestroy(d);
    return 0;
}
