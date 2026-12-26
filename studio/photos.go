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
	return &photo{pixels: dst, original: ui.NewBitmap(dst)}, nil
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
		// All home tiles and LUT list rows share these smaller source images.
		w, h := p.pixels.Rect.Dx(), p.pixels.Rect.Dy()
		dst := image.NewRGBA(image.Rect(0, 0, 320, 320*h/w))
		xdraw.ApproxBiLinear.Scale(dst, dst.Rect, p.pixels, p.pixels.Rect, draw.Src, nil)
		p.thumb = dst
		out = append(out, p)
	}
	return out
}
