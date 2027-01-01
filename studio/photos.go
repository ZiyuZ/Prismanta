package main

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math/rand/v2"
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
	return previewPhoto(src), nil
}

func previewPhoto(src image.Image) *photo {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	scale := min(1., 960./float64(w), 640./float64(h))
	dst := image.NewRGBA(image.Rect(0, 0, max(1, int(scale*float64(w))), max(1, int(scale*float64(h)))))
	draw.Draw(dst, dst.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.ApproxBiLinear.Scale(dst, dst.Rect, src, src.Bounds(), draw.Over, nil)
	thumb := thumbnail(dst)
	return &photo{pixels: dst, original: ui.NewBitmap(dst), thumb: thumb, preview: ui.NewBitmap(thumb)}
}

func thumbnail(src image.Image) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	ratio := min(1., 320./float64(w), 320./float64(h))
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(w)*ratio)), max(1, int(float64(h)*ratio))))
	xdraw.ApproxBiLinear.Scale(thumb, thumb.Rect, src, src.Bounds(), draw.Src, nil)
	return thumb
}

type samplePair struct {
	item   *film.CreatorLook
	before *photo
	after  *ui.Bitmap
}

type sampleMode int

const (
	cachedThumbnail sampleMode = iota
	cachedPreview
	downloadSample
)

// Never apply a LUT to an already graded JPEG. An original on its own
// is enough for local previews, even if the second download failed.
func loadPair(ctx context.Context, item *film.CreatorLook, mode sampleMode) samplePair {
	if item == nil || ctx.Err() != nil {
		return samplePair{}
	}
	read := func(original bool) image.Image {
		if mode == downloadSample {
			img, _ := item.Sample(ctx, original)
			return img
		}
		return item.CachedSample(original)
	}
	src := read(true)
	if src == nil || ctx.Err() != nil {
		return samplePair{}
	}
	pair := samplePair{item: item}
	if mode == cachedThumbnail {
		img := thumbnail(src)
		pair.before = &photo{thumb: img, preview: ui.NewBitmap(img)}
	} else {
		pair.before = previewPhoto(src)
	}
	if after := read(false); after != nil {
		if mode == cachedThumbnail {
			after = thumbnail(after)
		}
		pair.after = ui.NewBitmap(after)
	}
	return pair
}

// Keep cache reads and explicit downloads in the same scope. A new choice
// cancels the previous request even when the picker has already closed.
func (a *studio) watchSamples() {
	ui.Watch(a.sample.Get, func(_, _ int) { a.loadingSample.Set(false) })
	ui.Watch(func() *film.CreatorLook {
		a.reload.Get()
		return a.currentLUT().CreatorLook()
	}, func(item, _ *film.CreatorLook) {
		a.loadingSample.Set(false)
		a.samples.Set(samplePair{})
		if item == nil {
			return
		}
		ui.Watch(a.loadingSample.Get, func(download, _ bool) {
			mode := cachedPreview
			if download {
				mode = downloadSample
			} else if a.samples.Peek().before != nil {
				return
			}
			result := ui.NewAsync(func() sampleMode { return mode }, func(ctx context.Context, m sampleMode) (samplePair, error) {
				return loadPair(ctx, item, m), nil
			})
			ui.Watch(result.Get, func(pair, _ samplePair) {
				if pair.before != nil {
					a.samples.Set(pair)
					if download {
						a.sample.Set(autoSample)
					}
				}
				if download && pair.after == nil {
					ui.Current().Toast(lang(a.english.Peek()).t("作者样片下载未完成，请重试", "Could not download both samples. Try again."))
				}
				a.loadingSample.Set(false)
			})
		})
	})
}

// The creator's finished JPEG already includes the look. A photo selected
// by the user always takes priority over cached examples.
func (a *studio) sampleCover(item *film.CreatorLook, show func(samplePair)) {
	ui.DynamicOn(func() bool { return item != nil && a.sample.Get() == autoSample }, func(auto bool) {
		if !auto {
			show(samplePair{})
			return
		}
		ui.DynamicOn(func() bool { return a.samples.Get().item == item }, func(current bool) {
			if current {
				ui.DynamicOn(a.samples.Get, show)
				return
			}
			ui.Loading(func() {}, func() {
				cached := ui.NewAsync(func() *film.CreatorLook { return item }, func(ctx context.Context, c *film.CreatorLook) (samplePair, error) {
					return loadPair(ctx, c, cachedThumbnail), nil
				})
				ui.DynamicOn(cached.Get, show)
			})
		})
	})
}

const (
	randomSample = -3
	autoSample   = -2
	localSample  = -1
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

// A permutation stays fixed across repaints, detail views and library edits.
type photoOrder [len(samplePhotos)]int

func shufflePhotos() photoOrder {
	return photoOrder(rand.Perm(len(samplePhotos)))
}

func (a *studio) reshufflePhotos() {
	previous := a.photoOrder.Peek()
	for {
		next := shufflePhotos()
		changed := true
		for i, n := range next {
			if previous[i] == n {
				changed = false
				break
			}
		}
		if changed {
			a.photoOrder.Set(next)
			return
		}
	}
}

func (a *studio) randomPhotoIndex(v film.LUT) int {
	order := a.photoOrder.Get()
	if v.StudioBuiltin() {
		return order[v.PreviewScene()%len(order)]
	}
	key := v.Code
	if key == "" {
		key = v.Name
	}
	if key == "" {
		key = a.currentFilmName()
	}
	return a.randomPhotoFor(key)
}

func (a *studio) randomPhotoFor(key string) int {
	order := a.photoOrder.Get()
	h := fnv.New32a()
	h.Write([]byte(key))
	return order[h.Sum32()%uint32(len(order))]
}

func (a *studio) lutPhoto(v film.LUT, pair samplePair) *photo {
	i := a.sample.Get()
	if i == randomSample || i == autoSample && v.StudioBuiltin() {
		return a.samplePhoto(a.randomPhotoIndex(v))
	}
	if i == autoSample {
		if pair.before != nil && pair.item == v.CreatorLook() {
			return pair.before
		}
		i = v.PreviewScene()
	}
	return a.samplePhoto(i)
}

func (a *studio) currentLUT() film.LUT {
	page := a.page.Get()
	if page == 2 && a.lutTab.Get() != myLUTsTab {
		if look := a.look.Get(); look != nil {
			return look.LUT()
		}
	} else if page == 2 || page == 0 && a.lastLUT.Get() {
		if v := a.luts[a.lutIndex.Get()]; v != nil {
			return v.source
		}
	}
	return film.LUT{}
}

func (a *studio) currentFilmName() string {
	if a.page.Get() == 1 && a.filmTab.Get() == filmLibraryTab {
		if name := a.filmDetail.Get(); name != "" {
			return name
		}
	}
	return a.selected.Get()
}

func (a *studio) filmSampleIndex(name string) int {
	return int(a.slots[name].Family) % len(samplePhotos)
}

func (a *studio) filmPhoto(name string) *photo {
	i := a.sample.Get()
	switch i {
	case randomSample:
		i = a.randomPhotoFor(name)
	case autoSample:
		i = a.filmSampleIndex(name)
	}
	return a.samplePhoto(i)
}

func (a *studio) currentPhoto() *photo {
	if a.page.Get() == 1 || a.page.Get() == 0 && !a.lastLUT.Get() {
		return a.filmPhoto(a.currentFilmName())
	}
	return a.lutPhoto(a.currentLUT(), a.samples.Get())
}

func openPhoto(path string) (*photo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readPhoto(file)
}
