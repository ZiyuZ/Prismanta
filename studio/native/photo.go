package native

/*
#include <stdint.h>
#include <stddef.h>
void pm_preview_texture(uint8_t*,unsigned,unsigned,unsigned,unsigned,uint8_t*,size_t);
*/
import "C"
import "image"

// Texture uses the firmware highlight mask. The source may be the original
// sample shared by multiple previews, so convert into a separate BGRA buffer.
func Texture(src *image.RGBA, d, h int) *image.RGBA {
	w, height := src.Rect.Dx(), src.Rect.Dy()
	if d|h == 0 || w <= 0 || height <= 0 || w > 6144 || height > 4608 {
		return src
	}
	img := image.NewRGBA(src.Bounds())
	for y := range height {
		copy(img.Pix[y*img.Stride:(y+1)*img.Stride], src.Pix[y*src.Stride:])
	}
	b := img.Pix
	swap := func() {
		for i := 0; i < len(b); i += 4 {
			b[i], b[i+2] = b[i+2], b[i]
		}
	}
	swap()
	scratch := make([]byte, 2*((w+1)&^1)*((height+1)&^1)+96*65)
	C.pm_preview_texture((*C.uint8_t)(&b[0]), C.uint(w), C.uint(height), C.uint(d), C.uint(h), (*C.uint8_t)(&scratch[0]), C.size_t(len(scratch)))
	swap()
	return img
}
