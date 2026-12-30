package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

type Route int

const (
	Auto Route = iota
	Direct
	Mirror
	Custom
	MirrorHost = "gh-proxy.org"
)

type Options struct {
	Route  Route
	Prefix string
}

type Progress struct {
	Host           string
	Done, Total    int64
	BytesPerSecond float64
}

var ErrMirror = errors.New("invalid HTTPS mirror prefix")
var ErrDigest = errors.New("release SHA-256 mismatch")

func MirrorPrefix(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(raw, "\\?#") {
		return "", ErrMirror
	}
	return strings.TrimRight(u.String(), "/") + "/", nil
}

func (o Options) routes(recent bool) ([]string, error) {
	const proxy = "https://" + MirrorHost + "/"
	switch o.Route {
	case Auto:
		if !recent {
			return []string{"", proxy}, nil
		}
		return []string{proxy, ""}, nil
	case Mirror:
		return []string{proxy, ""}, nil
	case Custom:
		prefix, err := MirrorPrefix(o.Prefix)
		if err != nil {
			return nil, err
		}
		return []string{prefix, ""}, nil
	case Direct:
		return []string{""}, nil
	default:
		return nil, ErrMirror
	}
}

func downloadDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "Prismanta", "updates")
}

// Only public release assets may use a mirror. The digest and length always
// come from the GitHub API, including when resuming across different hosts.
func (u Update) fetch(ctx context.Context, client *http.Client, dir string, opts Options, report func(Progress)) ([]byte, error) {
	hash, ok := strings.CutPrefix(u.asset.Digest, "sha256:")
	digest, err := hex.DecodeString(hash)
	if !ok || err != nil || len(digest) != sha256.Size || u.asset.Size <= 0 || u.asset.Size > 192<<20 {
		return nil, invalid
	}
	recent := false
	marker := filepath.Join(dir, "mirror-ok")
	part := filepath.Join(dir, hash+".part")
	if dir != "" && opts.Route == Auto {
		if info, err := os.Stat(marker); err == nil {
			recent = time.Since(info.ModTime()) < 24*time.Hour
		}
	}
	routes, err := opts.routes(recent)
	if err != nil {
		return nil, err
	}
	raw := "https://github.com/" + repo + "/releases/download/" + u.tag + "/" + u.asset.Name
	buf := make([]byte, u.asset.Size)
	offset := 0
	if dir != "" {
		if f, e := os.Open(part); e == nil {
			if st, e := f.Stat(); e == nil && st.Mode().IsRegular() && st.Size() < u.asset.Size {
				offset, _ = io.ReadFull(f, buf[:st.Size()])
			}
			f.Close()
		}
	}
	// One final retry on the preferred route (also gives direct-only users a retry).
	for _, prefix := range append(routes, routes[0]) {
		if ctx.Err() != nil {
			break
		}
		offset, err = transfer(ctx, client, prefix+raw, buf, offset, report)
		if err != nil {
			if errors.Is(err, context.Canceled) && ctx.Err() == nil {
				err = context.DeadlineExceeded
			}
			if errors.Is(err, invalid) {
				offset = 0
			}
			continue
		}
		if dir != "" {
			_ = os.Remove(part)
		}
		sum := sha256.Sum256(buf)
		if !strings.EqualFold(hash, hex.EncodeToString(sum[:])) {
			return nil, ErrDigest
		}
		if dir != "" && opts.Route == Auto {
			if prefix != "" {
				_ = fileio.WriteFile(marker, []byte(MirrorHost))
			} else {
				_ = os.Remove(marker)
			}
		}
		return buf, nil
	}
	if dir != "" {
		if offset > 0 && offset < len(buf) {
			_ = fileio.WriteFile(part, buf[:offset])
		} else {
			_ = os.Remove(part)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, err
}

func transfer(parent context.Context, client *http.Client, raw string, buf []byte, offset int, report func(Progress)) (int, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return offset, err
	}
	req.Header.Set("User-Agent", "Prismanta-Studio/"+Version)
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	p := Progress{Host: req.URL.Hostname(), Total: int64(len(buf)), Done: int64(offset)}
	if report != nil {
		report(p)
	}
	// Bound time to headers and idle time, not the duration of a healthy download.
	const idle = 8 * time.Second
	timer := time.AfterFunc(idle, cancel)
	defer timer.Stop()
	resp, err := client.Do(req)
	if err != nil {
		return offset, err
	}
	defer resp.Body.Close()
	timer.Reset(idle)
	switch resp.StatusCode {
	case http.StatusOK:
		offset = 0
	case http.StatusPartialContent:
		want := fmt.Sprintf("bytes %d-%d/%d", offset, len(buf)-1, len(buf))
		if resp.Header.Get("Content-Range") != want {
			return offset, invalid
		}
	case http.StatusRequestedRangeNotSatisfiable:
		return 0, invalid
	default:
		return offset, errors.New(resp.Status)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != int64(len(buf)-offset) {
		return offset, invalid
	}
	start, last := time.Now(), time.Now()
	initial, previous := offset, offset
	for offset < len(buf) {
		n, readErr := resp.Body.Read(buf[offset:min(offset+64*1024, len(buf))])
		offset += n
		if n > 0 {
			timer.Reset(idle)
		}
		now := time.Now()
		if offset == len(buf) && resp.ContentLength < 0 && readErr == nil {
			var extra [1]byte
			if n, err := io.ReadFull(resp.Body, extra[:]); n != 0 || !errors.Is(err, io.EOF) {
				return 0, invalid
			}
		}
		if report != nil && (now.Sub(last) >= 250*time.Millisecond || offset == len(buf)) {
			p.BytesPerSecond = float64(offset-previous) / max(now.Sub(last).Seconds(), 0.001)
			p.Done = int64(offset)
			report(p)
			last, previous = now, offset
		}
		if offset == len(buf) {
			return offset, nil
		}
		if readErr != nil {
			return offset, readErr
		}
		if now.Sub(start) > idle && offset-initial < 32*1024 {
			return offset, context.DeadlineExceeded
		}
	}
	return offset, nil
}
