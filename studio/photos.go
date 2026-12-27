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
	"github.com/ZiyuZ/Prismanta/studio/film"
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

const (
	autoSample  = -2
	localSample = -1
)

var samplePhotos = [...]struct{ file, zh, en string }{
	film.SceneCity:       {"street.jpg", "建筑", "Street"},
	film.ScenePortrait:   {"portrait.jpg", "人像", "Portrait"},
	film.SceneLandscape:  {"landscape.jpg", "风光", "Landscape"},
	film.SceneCoast:      {"coast.webp", "海岸", "Coast"},
	film.SceneSunset:     {"sunset.webp", "日落", "Sunset"},
	film.SceneBlossom:    {"blossom.webp", "樱花", "Blossom"},
	film.SceneTram:       {"tram.webp", "电车", "Tram"},
	film.SceneNight:      {"night.webp", "夜景", "Night"},
	film.SceneMarket:     {"market.webp", "静物", "Still life"},
	film.SceneClassic:    {"classic.webp", "老爷车", "Classic car"},
	film.SceneAlpine:     {"alpine.webp", "雪山", "Peaks"},
	film.SceneSurf:       {"surf.webp", "冲浪", "Surf"},
	film.ScenePet:        {"pet.webp", "宠物", "Pet"},
	film.SceneStorefront: {"storefront.webp", "果摊", "Fruit stall"},
	film.SceneAutumn:     {"autumn.webp", "秋色", "Autumn"},
}

// Decode a sample once per window, only when it is first shown.
func (a *studio) samplePhoto(i int) *photo {
	if i == localSample {
		return a.local.Get()
	}
	if a.photos[i] == nil {
		p, err := readPhoto(bytes.NewReader(embedded("studio/assets/samples/" + samplePhotos[i].file)))
		if err != nil {
			panic(err)
		}
		a.photos[i] = p
	}
	return a.photos[i]
}

func (a *studio) lutPhoto(v film.LUT) *photo {
	i := a.sample.Get()
	if i == autoSample {
		i = v.PreviewScene()
	}
	return a.samplePhoto(i)
}

func (a *studio) currentPhoto() *photo {
	if i := a.sample.Get(); i != autoSample {
		return a.samplePhoto(i)
	}
	page := a.page.Get()
	if page == 2 && a.lutTab.Get() == 0 {
		if look := a.look.Get(); look != nil {
			return a.lutPhoto(look.LUT())
		}
	} else if page == 2 || page == 0 && a.lastLUT {
		if v := a.luts[a.lutIndex.Get()]; v != nil {
			return a.lutPhoto(v.source)
		}
	}
	return a.samplePhoto(film.SceneCity)
}

func openPhoto(path string) (*photo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readPhoto(file)
}
