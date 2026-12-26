// Package native adapts the same C renderers as the desktop simulator.
package native

/*
#cgo CFLAGS: -std=c11 -DPM_STUDIO_LABEL_AA
#include "../../third_party/nova/canister.h"
*/
import "C"

import (
	"image"
	"sync"
	"unsafe"
)

var renderer sync.Mutex

// Canister draws into a premultiplied RGBA canvas. The renderer has shared scratch storage.
func Canister(name string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 172, 196))
	record := append([]byte(name), 0)
	renderer.Lock()
	defer renderer.Unlock()
	C.pm_film_draw((*C.char)(unsafe.Pointer(&record[0])), (*C.uchar)(&img.Pix[0]), 172, 196, 0, 0, 1)
	return img
}
