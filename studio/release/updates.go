package release

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/film"
)

const repo = "ZiyuZ/Prismanta"
const app = "prismanta-studio.exe"

var files = []string{"prismanta-sim.exe", "prismanta_sim.dll", app, File, File + ".version", "NOVA-LICENSE.txt", "Barlow-OFL.txt", "NotoSansSC-OFL.txt", "README.md", "README.zh-CN.md", "manifest.json"}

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
		if !ok || strings.Contains(v, "-") {
			return
		}
		dest, installed, limit = &u.Firmware, fw, 2<<20
	}
	if !Newer(v, installed) || !Newer(v, dest.Version) || strings.Contains(v, "-") && !strings.Contains(Studio, "-") {
		return
	}
	name := "Prismanta-G100D-" + v + ".zip"
	if isApp {
		name = "Prismanta-Studio-" + v + "-windows-x64.zip"
	}
	for _, a := range item.Assets {
		digest, ok := strings.CutPrefix(a.Digest, "sha256:")
		b, err := hex.DecodeString(digest)
		if a.State == "uploaded" && a.Name == name && a.Size > 0 && a.Size <= limit && ok && err == nil && len(b) == 32 {
			*dest = Update{v, item.Tag, a}
			return
		}
	}
}
func get(url string, limit int64, timeout time.Duration) ([]byte, error) {
	client := &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" {
			return invalid
		}
		return nil
	}}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Prismanta-Studio/"+Studio)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New(resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, invalid
	}
	return data, err
}
func Check(fw string) (Updates, error) {
	var u Updates
	for page := 1; page <= 10; page++ {
		b, err := get(fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=100&page=%d", repo, page), 10<<20, 15*time.Second)
		if err != nil {
			return Updates{}, err
		}
		var list []Listing
		if err = json.Unmarshal(b, &list); err != nil {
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
	b, err := get("https://github.com/"+repo+"/releases/download/"+u.tag+"/"+u.asset.Name, u.asset.Size, 180*time.Second)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) != u.asset.Size || !strings.EqualFold(u.asset.Digest, fmt.Sprintf("sha256:%x", sha256.Sum256(b))) {
		return nil, invalid
	}
	return u.unpack(b)
}
func (u Update) Install(exe string) error {
	data, err := u.download()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if strings.HasPrefix(u.tag, "firmware-") {
		return film.WriteFile(filepath.Join(dir, Cache, File), data[File])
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
		allowed = files[3:]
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
		body, err := io.ReadAll(io.LimitReader(r, budget+1))
		r.Close()
		if err != nil || len(body) == 0 || int64(len(body)) > budget {
			return nil, invalid
		}
		data[f.Name] = body
		budget -= int64(len(body))
	}
	var m struct{ Tag, Camera, Stock, Layout, Firmware string }
	v := Firmware(data[File])
	if json.Unmarshal(data["manifest.json"], &m) != nil || m.Tag != u.tag || m.Camera != "DC-G100D" || m.Stock != "1.5/MC3231" || m.Layout != "PMS2" || v == "" || m.Firmware != v || fw && v != u.Version {
		return nil, invalid
	}
	if !strings.EqualFold(strings.TrimSpace(string(data[File+".version"])), fmt.Sprintf("%s %x", v, sha256.Sum256(data[File]))) {
		return nil, invalid
	}
	return data, nil
}
