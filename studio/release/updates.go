package release

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

const repo = "ZiyuZ/Prismanta"
const app = "prismanta-studio.exe"

type Asset struct {
	Name, State, Digest string
	Size                int64
}
type Listing struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []Asset
}
type Update struct {
	Version, tag string
	asset        Asset
}
type Updates struct{ App, Firmware Update }

var invalid = errors.New("invalid release package")

func (u *Updates) consider(item Listing, fw string) {
	if item.Draft || item.Prerelease && !strings.Contains(Studio, "-") {
		return
	}
	v, isApp := strings.CutPrefix(item.Tag, "studio-v")
	dest, installed, limit := &u.App, Studio, int64(192<<20)
	if !isApp {
		var ok bool
		v, ok = strings.CutPrefix(item.Tag, "firmware-g100d-v")
		if !ok || !ValidFirmwareVersion(v) {
			return
		}
		dest, installed, limit = &u.Firmware, fw, 2<<20
	}
	if strings.Contains(v, "+") || !Newer(v, installed) || !Newer(v, dest.Version) || strings.Contains(v, "-") && !strings.Contains(Studio, "-") {
		return
	}
	name := archiveName(v, isApp)
	for _, a := range item.Assets {
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		b, err := hex.DecodeString(digest)
		if a.State == "uploaded" && a.Name == name && a.Size > 0 && a.Size <= limit && ok && err == nil && len(b) == 32 {
			*dest = Update{v, item.Tag, a}
			return
		}
	}
}
func releaseClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil {
			return invalid
		}
		if via[0].URL.Host == "api.github.com" && req.URL.Host != "api.github.com" {
			return invalid
		}
		return nil
	}}
}

// Revalidate cached pages with GitHub on each check. Never consult a mirror
// for release metadata or reuse a stale listing on a failed check.
type Checker struct {
	pages [10]struct {
		etag string
		list []Listing
	}
}

func (c *Checker) page(client *http.Client, page int) ([]Listing, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=100&page=%d", repo, page+1)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Prismanta-Studio/"+Studio)
	cache := &c.pages[page]
	if cache.etag != "" {
		req.Header.Set("If-None-Match", cache.etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && cache.etag != "" {
		return cache.list, nil
	}
	if resp.StatusCode != 200 {
		return nil, errors.New(resp.Status)
	}
	b, err := fileio.ReadLimit(resp.Body, 10<<20, invalid)
	if err != nil {
		return nil, err
	}
	var list []Listing
	if err = json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	cache.etag, cache.list = resp.Header.Get("ETag"), list
	return list, nil
}

func Check(fw string) (Updates, error) {
	return new(Checker).Check(fw)
}

func (c *Checker) Check(fw string) (Updates, error) {
	var u Updates
	client := releaseClient(15 * time.Second)
	for page := range c.pages {
		list, err := c.page(client, page)
		if err != nil {
			return Updates{}, err
		}
		for _, item := range list {
			u.consider(item, fw)
		}
		if len(list) < 100 {
			return u, nil
		}
	}
	return Updates{}, invalid
}
func (u Update) download() (map[string][]byte, error) {
	// Release builds always use GitHub directly, independently of Studio settings.
	b, err := u.fetch(context.Background(), releaseClient(180*time.Second), "", Options{Route: Direct}, nil)
	if err != nil {
		return nil, err
	}
	return u.unpack(b)
}

func (u Update) Install(ctx context.Context, exe string, opts Options, report func(Progress)) error {
	b, err := u.fetch(ctx, releaseClient(15*time.Minute), downloadDir(), opts, report)
	if err != nil {
		return err
	}
	data, err := u.unpack(b)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if strings.HasPrefix(u.tag, "firmware-") {
		return fileio.WriteFile(filepath.Join(dir, Cache, File), data[File])
	}
	return restart(exe, data)
}
func (u Update) unpack(b []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	allowed := files
	fw := strings.HasPrefix(u.tag, "firmware-")
	budget := int64(384 << 20)
	if fw {
		allowed = firmwareFiles
		budget = 4 << 20
	}
	if len(z.File) != len(allowed) {
		return nil, invalid
	}
	data := map[string][]byte{}
	for _, f := range z.File {
		if !slices.Contains(allowed, f.Name) || !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(budget) || data[f.Name] != nil {
			return nil, invalid
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		body, err := fileio.ReadLimit(r, budget, invalid)
		r.Close()
		if err != nil || len(body) == 0 {
			return nil, invalid
		}
		data[f.Name] = body
		budget -= int64(len(body))
	}
	v := Firmware(data[File])
	if !ValidFirmwareVersion(v) || fw && v != u.Version {
		return nil, invalid
	}
	var m manifest
	if json.Unmarshal(data["manifest.json"], &m) != nil || m != packageManifest(u.tag, v) {
		return nil, invalid
	}
	if !strings.EqualFold(strings.TrimSpace(string(data[File+".version"])), firmwareStamp(v, data[File])) {
		return nil, invalid
	}
	return data, nil
}
