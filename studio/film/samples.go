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

// Creator samples are fetched only on request. Cache each image separately
// so an interrupted pair can resume without downloading the first image again.
func (c *CreatorLook) Sample(ctx context.Context, original bool) (image.Image, error) {
	name := "after.jpg"
	if original {
		name = "before.jpg"
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "Prismanta", "LUMIX Lab", c.Code, name)
	if data, err := os.ReadFile(path); err == nil {
		if img, err := decodeSample(data); err == nil {
			return img, nil
		}
	}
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
	_ = fileio.WriteFile(path, data)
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
