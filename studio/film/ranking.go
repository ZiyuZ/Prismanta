package film

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// RefreshDownloads gets cumulative download counts without fetching LUTs or images.
func RefreshDownloads(ctx context.Context) (map[string]int, error) {
	const endpoint = "https://lumix-base.jpn.panasonic.com/lutapi/v2/community/luts/filter"
	const limit = 100
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	counts := make(map[string]int)
	for offset := 0; ; offset += limit {
		body := fmt.Sprintf(`{"language":"en","limit":"%d","offset":"%d"}`, limit, offset)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("lutapp-api-key", "111")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("LUMIX Lab: %s", resp.Status)
		}
		var page struct {
			Filter []struct {
				Code      string
				Downloads *int `json:"download_number"`
			}
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&page)
		resp.Body.Close()
		if err != nil {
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
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
