// Package simulator owns the camera DLL. It has a single global camera, so
// all calls and synchronous mount callbacks stay on the MyGo UI thread.
package simulator

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"golang.org/x/sys/windows"
)

const Width = 960
const Height = 640

type Engine struct {
	dll           *windows.DLL
	proc          map[string]*windows.Proc
	lastFrame     time.Time
	readyDuration time.Duration
}

var files map[string][]byte
var read = windows.NewCallback(func(name *byte, ptr *byte, n uintptr) uintptr {
	if name == nil || ptr == nil || n > 128*1024 {
		return ^uintptr(0)
	}
	b, ok := files[windows.BytePtrToString(name)]
	if !ok || uintptr(len(b)) > n {
		return ^uintptr(0)
	}
	return uintptr(copy(unsafe.Slice(ptr, len(b)), b))
})
var write = windows.NewCallback(func(name *byte, ptr *byte, n uintptr) uintptr {
	if name == nil || ptr == nil || n < 24 || n > 32+18*film.MaxLibraryItems {
		return ^uintptr(0)
	}
	key := windows.BytePtrToString(name)
	if key != "USER0.DAT" && key != "USER1.DAT" {
		return ^uintptr(0)
	}
	files[key] = bytes.Clone(unsafe.Slice(ptr, n))
	return n
})

func LoadDLL(path string) (*Engine, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("simulator requires an absolute DLL path")
	}
	dll, err := windows.LoadDLL(path)
	if err != nil {
		return nil, err
	}
	e := &Engine{dll: dll, proc: map[string]*windows.Proc{}, lastFrame: time.Now()}
	for _, key := range []string{"init_pack", "lut_active", "card", "open", "key", "movie", "is_open", "touch", "idle", "set_bg_rgb", "set_lang", "lcd", "ready", "render", "notice_ms"} {
		p, err := dll.FindProc("prismanta_sim_" + key)
		if err != nil {
			dll.Release()
			return nil, err
		}
		e.proc[key] = p
	}
	return e, nil
}
func (e *Engine) Close() { e.dll.Release(); files = nil }
func (e *Engine) call(name string, args ...uintptr) int {
	n, _, _ := e.proc[name].Call(args...)
	return int(int32(n))
}
func (e *Engine) Mount(card map[string][]byte, index, tab int) error {
	old := files
	files = card
	preview := uintptr(0)
	if index >= 0 {
		preview = 1
	}
	if n := e.call("card", read, write, preview); n != 0 {
		files = old
		return fmt.Errorf("mount: %d", n)
	}
	e.lastFrame = time.Now()
	e.call("open")
	if index >= 0 {
		// Enter the real category picker to populate the firmware's visible rows.
		if tab == 1 {
			e.call("key", 2)
		}
		e.call("key", 5)
	}
	return nil
}
func (e *Engine) Background(im *image.RGBA) {
	w, h := im.Rect.Dx(), im.Rect.Dy()
	if w <= 0 || h <= 0 || w > Width || h > Height {
		return
	}
	b := make([]byte, 0, w*h*3)
	for y := range h {
		for x := range w {
			i := y*im.Stride + x*4
			b = append(b, im.Pix[i:i+3]...)
		}
	}
	e.call("set_bg_rgb", uintptr(unsafe.Pointer(&b[0])), uintptr(w), uintptr(h))
	runtime.KeepAlive(b)
}
func (e *Engine) Key(n int) {
	e.tick()
	if n == 0 {
		e.call("open")
	} else {
		e.call("key", uintptr(n))
	}
	e.call("idle")
}
func (e *Engine) Touch(x, y, phase int) {
	e.tick()
	e.call("touch", uintptr(min(959, max(0, x))), uintptr(min(639, max(0, y))), uintptr(phase))
	if phase == 2 {
		e.call("idle")
	}
}
func (e *Engine) Language(lang int) { e.call("set_lang", uintptr(lang)) }
func (e *Engine) Movie(mode int)    { e.call("movie", uintptr(mode)) }
func (e *Engine) NoticeDuration() time.Duration {
	return time.Duration(e.call("notice_ms", 0)) * time.Millisecond
}
func (e *Engine) ReadyDuration() time.Duration { return e.readyDuration }
func (e *Engine) tick() {
	now := time.Now()
	e.call("notice_ms", uintptr(now.Sub(e.lastFrame).Milliseconds()))
	e.lastFrame = now
}
func (e *Engine) Frame(budget, elapsed int, notice bool) (*image.RGBA, bool) {
	if elapsed == 0 {
		e.tick()
	}
	dst := image.NewRGBA(image.Rect(0, 0, Width, Height))
	b := dst.Pix
	more := false
	if notice || e.call("is_open") == 0 {
		e.call("render", 0, uintptr(unsafe.Pointer(&b[0])))
		if notice {
			e.readyDuration = time.Duration(e.call("ready", uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))) * time.Millisecond
		}
	} else {
		more = e.call("lcd", uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(budget), uintptr(elapsed)) > 0
		for i := 0; i < len(b); i += 4 {
			b[i], b[i+2] = b[i+2], b[i]
		}
	}
	runtime.KeepAlive(dst)
	return dst, more
}

func SavePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(f, img), f.Close())
}
