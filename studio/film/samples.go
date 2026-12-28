package film

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

func sampleName(original bool) string {
	if original {
		return "before.jpg"
	}
	return "after.jpg"
}

// CachedSample never initiates a download while browsing thumbnails.
func (c *CreatorLook) CachedSample(original bool) image.Image {
	data, err := os.ReadFile(c.cachePath(sampleName(original)))
	if err != nil {
		return nil
	}
	img, _ := decodeSample(data)
	return img
}

// Cache each image separately so an interrupted pair can resume.
func (c *CreatorLook) Sample(ctx context.Context, original bool) (image.Image, error) {
	if img := c.CachedSample(original); img != nil {
		return img, nil
	}
	name := sampleName(original)

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	url := "https://lumix-base.jpn.panasonic.com/lut/images/lut/" + c.Code + "/" + name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("LUMIX Lab: %s", resp.Status)
	}
	data, err := fileio.ReadLimit(resp.Body, 8<<20, ErrTooLarge)
	if err != nil {
		return nil, err
	}
	img, err := decodeSample(data)
	if err != nil {
		return nil, err
	}
	// A read-only cache should not prevent viewing the downloaded image.
	if path := c.cachePath(name); path != "" {
		_ = fileio.WriteFile(path, data)
	}
	return img, nil
}

func decodeSample(data []byte) (image.Image, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width*cfg.Height > 16_000_000 {
		return nil, ErrTooLarge
	}
	return jpeg.Decode(bytes.NewReader(data))
}

func (c *CreatorLook) cachePath(name string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Prismanta", "LUMIX Lab", c.Code, name)
}
