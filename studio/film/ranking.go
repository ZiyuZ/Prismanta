package film

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// The six official lists share a region. Only immutable LUT
// codes are stored. Download totals come separately from luts/filter.
type Rankings struct {
	Updated int64
	Codes   [6][]string
}

// LUMIX Lab luts/top, 2026-12-30, weekly then monthly, each overall / still / movie.
//
//go:embed charts.json
var rankingSeed []byte

var offlineRankings = sync.OnceValue(func() map[string][6][]string {
	var data map[string][6][]string
	if err := json.Unmarshal(rankingSeed, &data); err != nil {
		panic(err)
	}
	return data
})

func RankingKey(region int) string {
	return [...]string{"global", "asia", "americas", "europe"}[region]
}

func (r Rankings) valid() bool {
	catalog, err := catalogByCode()
	if err != nil {
		return false
	}
	for _, codes := range r.Codes {
		if len(codes) == 0 || len(codes) > 50 {
			return false
		}
		seen := make(map[string]bool)
		known := false
		for _, code := range codes {
			if code == "" || seen[code] {
				return false
			}
			seen[code] = true
			known = known || catalog[code] != nil
		}
		if !known {
			return false
		}
	}
	return true
}

func CachedRankings(key string, cache map[string]Rankings) Rankings {
	if r := cache[key]; r.Updated > 0 && r.valid() {
		return r
	}
	return Rankings{Codes: offlineRankings()[key]}
}

// Select from the visible catalog without sorting by lifetime downloads.
// Missing or filtered entries leave gaps in the original rank numbers.
func (r Rankings) Select(kind int, visible []*CreatorLook) []*CreatorLook {
	byCode := make(map[string]*CreatorLook, len(visible))
	for _, v := range visible {
		byCode[v.Code] = v
	}
	var selected []*CreatorLook
	for _, code := range r.Codes[kind] {
		if item := byCode[code]; item != nil {
			selected = append(selected, item)
		}
	}
	return selected
}

func rankingRequest(region string, kind int) map[string]any {
	period := [...]string{"weekly", "monthly"}[kind/3]
	genre := [...]string{"", "still", "movie"}[kind%3]
	body := map[string]any{"language": "en", "region": region, "date_range": period, "limit": 50}
	if genre != "" {
		body["genre_code"] = genre
	}
	return body
}

func RefreshRankings(ctx context.Context, key string) (Rankings, error) {
	if _, ok := offlineRankings()[key]; !ok {
		return Rankings{}, errors.New("LUMIX Lab: invalid chart")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var result Rankings
	for i := range result.Codes {
		if i > 0 {
			if err := pauseCommunity(ctx); err != nil {
				return Rankings{}, err
			}
		}
		body := rankingRequest(key, i)
		var page struct{ Top []struct{ Code string } }
		if err := communityRequest(ctx, "luts/top", body, &page); err != nil {
			return Rankings{}, err
		}
		for _, item := range page.Top {
			result.Codes[i] = append(result.Codes[i], item.Code)
		}
	}
	if !result.valid() {
		return Rankings{}, errors.New("LUMIX Lab: incomplete ranking data")
	}
	result.Updated = time.Now().Unix()
	return result, nil
}

func pauseCommunity(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
		return nil
	}
}

// RefreshDownloads gets cumulative download counts without fetching LUTs or images.
func RefreshDownloads(ctx context.Context) (map[string]int, error) {
	const limit = 100
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	counts := make(map[string]int)
	for offset := 0; ; offset += limit {
		body := map[string]string{"language": "en", "limit": fmt.Sprint(limit), "offset": fmt.Sprint(offset)}
		var page struct {
			Filter []struct {
				Code      string
				Downloads *int `json:"download_number"`
			}
		}
		if err := communityRequest(ctx, "luts/filter", body, &page); err != nil {
			return nil, err
		}
		if page.Filter == nil || offset == 0 && len(page.Filter) == 0 {
			return nil, errors.New("LUMIX Lab: missing LUT list")
		}
		previous := len(counts)
		for _, item := range page.Filter {
			if item.Code == "" || item.Downloads == nil {
				return nil, errors.New("LUMIX Lab: missing download data")
			}
			counts[item.Code] = *item.Downloads
		}
		if len(page.Filter) < limit {
			return counts, nil
		}
		if len(counts) == previous {
			return nil, errors.New("LUMIX Lab: repeated LUT page")
		}
		if err := pauseCommunity(ctx); err != nil {
			return nil, err
		}
	}
}

func communityRequest(ctx context.Context, route string, fields any, result any) error {
	const base = "https://lumix-base.jpn.panasonic.com/lutapi/v2/community/"
	body, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+route, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("lutapp-api-key", "111")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("LUMIX Lab: %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result)
}
