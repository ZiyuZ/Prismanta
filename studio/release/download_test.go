package release

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (rt roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return rt(r) }

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
}
func testUpdate(body string) Update {
	return Update{tag: "studio-v1.0.0", asset: Asset{Name: "test.zip", Size: int64(len(body)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body)))}}
}

func TestSources(t *testing.T) {
	for _, raw := range []string{"", "http://example.org", "https://u:p@example.org/", "https://a/?q=1", "https://a/#anchor", "https://", "https://example.org\\abc"} {
		if _, err := MirrorPrefix(raw); !errors.Is(err, ErrMirror) {
			t.Fatal(raw, err)
		}
	}
	const mirror = "https://" + MirrorHost + "/"
	for _, tc := range []struct {
		route  Route
		recent bool
		want   []string
	}{
		{Auto, false, []string{"", mirror}}, {Auto, true, []string{mirror, ""}},
		{Direct, true, []string{""}}, {Mirror, false, []string{mirror, ""}},
		{Custom, true, []string{"https://example.org/gh/", ""}},
	} {
		routes, err := (Options{tc.route, " https://example.org/gh "}).routes(tc.recent)
		if err != nil || !slices.Equal(routes, tc.want) {
			t.Fatal(routes, err)
		}
	}
}

func TestUpdateResumeAndRemember(t *testing.T) {
	const body = "0123456789"
	u := testUpdate(body)
	dir := t.TempDir()
	c := releaseClient(0)
	var hosts []string
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Host)
		switch len(hosts) {
		case 1:
			resp := response(200, body[:4])
			resp.ContentLength = int64(len(body))
			return resp, nil
		case 2:
			if r.Header.Get("Range") != "bytes=4-" || !strings.HasPrefix(r.URL.Path, "/https://github.com/"+repo+"/") {
				t.Fatal(r)
			}
			resp := response(206, body[4:])
			resp.Header.Set("Content-Range", "bytes 4-9/10")
			return resp, nil
		}
		return response(200, body), nil
	})
	var p Progress
	for range 2 {
		b, err := u.fetch(t.Context(), c, dir, Options{}, func(v Progress) { p = v })
		if err != nil || string(b) != body || p.Done != 10 || p.Total != 10 || p.Host != MirrorHost {
			t.Fatal(string(b), err, p)
		}
	}
	if !slices.Equal(hosts, []string{"github.com", MirrorHost, MirrorHost}) {
		t.Fatal(hosts)
	}
}

func TestUpdateRetryAndIntegrity(t *testing.T) {
	const body = "0123456789"
	u := testUpdate(body)
	c := releaseClient(0)
	dir := t.TempDir()
	part := filepath.Join(dir, u.asset.Digest[7:]+".part")
	calls := 0
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "github.com" {
			t.Fatal("unexpected mirror")
		}
		if calls == 1 {
			resp := response(200, body[:4])
			resp.ContentLength = -1
			return resp, nil
		}
		return response(503, "unavailable"), nil
	})
	direct := Options{Route: Direct}
	if _, err := u.fetch(t.Context(), c, dir, direct, nil); err == nil {
		t.Fatal("accepted partial response")
	}
	if b, err := os.ReadFile(part); err != nil || string(b) != "0123" {
		t.Fatal("partial not saved", err)
	}
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Range") != "bytes=4-" {
			t.Fatal("did not resume")
		}
		return response(200, body), nil // server ignored Range
	})
	if b, err := u.fetch(t.Context(), c, dir, direct, nil); err != nil || string(b) != body {
		t.Fatal(err)
	}
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatal("partial retained")
	}
	calls = 0
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return response(200, "01234wrong"), nil
	})
	if _, err := u.fetch(t.Context(), c, dir, Options{Route: Mirror}, nil); !errors.Is(err, ErrDigest) || calls != 1 {
		t.Fatal("digest mismatch must stop", err, calls)
	}
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		resp := response(206, "456789")
		resp.Header.Set("Content-Range", "bytes 3-8/10")
		return resp, nil
	})
	if _, err := transfer(t.Context(), c, "https://example.org", make([]byte, 10), 4, nil); !errors.Is(err, invalid) {
		t.Fatal("wrong range accepted", err)
	}
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		resp := response(200, body+"extra")
		resp.ContentLength = -1
		return resp, nil
	})
	if _, err := transfer(t.Context(), c, "https://example.org", make([]byte, 10), 0, nil); !errors.Is(err, invalid) {
		t.Fatal("oversized chunked response accepted", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := u.fetch(ctx, c, dir, direct, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRevalidateReleases(t *testing.T) {
	c := releaseClient(0)
	var checker Checker
	calls := 0
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.github.com" {
			t.Fatal(r.URL)
		}
		if calls == 1 {
			resp := response(200, "[{\"tag_name\":\"studio-v1.0.0\"}]")
			resp.Header.Set("ETag", "v1")
			return resp, nil
		}
		if r.Header.Get("If-None-Match") != "v1" {
			t.Fatal("missing validator")
		}
		if calls == 2 {
			return response(304, ""), nil
		}
		return response(503, ""), nil
	})
	for range 2 {
		list, err := checker.page(c, 0)
		if err != nil || len(list) != 1 || list[0].Tag != "studio-v1.0.0" {
			t.Fatal(list, err)
		}
	}
	if _, err := checker.page(c, 0); err == nil {
		t.Fatal("stale cache accepted")
	}
}
