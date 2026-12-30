package release

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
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

var invalid = errors.New("invalid release package")

func (item Listing) update() (Update, error) {
	v, ok := strings.CutPrefix(item.Tag, "v")
	if !ok || item.Draft || item.Prerelease || !ValidFirmwareVersion(v) || !Newer(v, Version) {
		return Update{}, nil
	}
	name := archiveName(v)
	for _, a := range item.Assets {
		if a.Name != name {
			continue
		}
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		b, err := hex.DecodeString(digest)
		if !ok || err != nil || len(b) != 32 || a.State != "uploaded" || a.Size <= 0 || a.Size > 192<<20 {
			return Update{}, invalid
		}
		return Update{v, item.Tag, a}, nil
	}
	return Update{}, invalid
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

// Only GitHub supplies the version and digest. Mirrors serve archive bytes.
type Checker struct {
	etag   string
	latest Listing
}

func (c *Checker) Check() (Update, error) {
	req, err := http.NewRequest("GET", "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return Update{}, err
	}
	req.Header.Set("User-Agent", "Prismanta-Studio/"+Version)
	if c.etag != "" {
		req.Header.Set("If-None-Match", c.etag)
	}
	resp, err := releaseClient(15 * time.Second).Do(req)
	if err != nil {
		return Update{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && c.etag != "" {
		return c.latest.update()
	}
	if resp.StatusCode != http.StatusOK {
		return Update{}, errors.New(resp.Status)
	}
	b, err := fileio.ReadLimit(resp.Body, 2<<20, invalid)
	if err != nil {
		return Update{}, err
	}
	var item Listing
	if err = json.Unmarshal(b, &item); err != nil {
		return Update{}, err
	}
	c.etag, c.latest = resp.Header.Get("ETag"), item
	return item.update()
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
	return restart(exe, data)
}
func (u Update) unpack(b []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	budget := int64(384 << 20)
	if len(z.File) != len(files) {
		return nil, invalid
	}
	data := map[string][]byte{}
	for _, f := range z.File {
		if !slices.Contains(files, f.Name) || !f.Mode().IsRegular() || f.UncompressedSize64 > uint64(budget) || data[f.Name] != nil {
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
	if !ValidFirmwareVersion(v) || v != u.Version || u.tag != "v"+v {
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
