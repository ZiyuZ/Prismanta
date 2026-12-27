package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"

	assets "github.com/ZiyuZ/Prismanta"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type photo struct {
	pixels   *image.RGBA
	original *ui.Bitmap
	thumb    *image.RGBA
	preview  *ui.Bitmap
}

func embedded(name string) []byte {
	b, err := assets.Files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return b
}

func readPhoto(r io.ReadSeeker) (*photo, error) {
	cfg, _, err := image.DecodeConfig(r)
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 64_000_000 {
		return nil, fmt.Errorf("invalid image dimensions %d × %d", cfg.Width, cfg.Height)
	}
	if _, err = r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, err
	}
	scale := min(1., 960./float64(cfg.Width), 640./float64(cfg.Height))
	dst := image.NewRGBA(image.Rect(0, 0, max(1, int(scale*float64(cfg.Width))), max(1, int(scale*float64(cfg.Height)))))
	draw.Draw(dst, dst.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.ApproxBiLinear.Scale(dst, dst.Rect, src, src.Bounds(), draw.Over, nil)
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	ratio := min(1., 320./float64(w), 320./float64(h))
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(w)*ratio)), max(1, int(float64(h)*ratio))))
	xdraw.ApproxBiLinear.Scale(thumb, thumb.Rect, dst, dst.Rect, draw.Src, nil)
	return &photo{pixels: dst, original: ui.NewBitmap(dst), thumb: thumb, preview: ui.NewBitmap(thumb)}, nil
}

func (a *studio) currentPhoto() *photo {
	i := a.sample.Get()
	if i >= 0 && i < len(a.photos) {
		return a.photos[i]
	}
	return a.local.Get()
}

func openPhoto(path string) (*photo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readPhoto(file)
}

func samples() []*photo {
	var out []*photo
	for _, file := range []string{"street", "portrait", "landscape"} {
		p, err := readPhoto(bytes.NewReader(embedded("studio/assets/samples/" + file + ".jpg")))
		if err != nil {
			panic(err)
		}
		out = append(out, p)
	}
	return out
}
