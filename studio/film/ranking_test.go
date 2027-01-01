package film

import (
	"slices"
	"testing"
)

func TestOfficialCharts(t *testing.T) {
	catalog, err := catalogByCode()
	if err != nil {
		t.Fatal(err)
	}
	for i, region := range []string{"global", "asia", "americas", "europe"} {
		if RankingKey(i) != region {
			t.Fatal("region mismatch", i)
		}
		top := CachedRankings(region, nil)
		if !top.valid() {
			t.Fatal("invalid snapshot", region)
		}
		for kind, codes := range top.Codes {
			if len(codes) != 50 {
				t.Fatalf("%s chart %d: %d entries", region, kind, len(codes))
			}
			for _, code := range codes {
				if catalog[code] == nil {
					t.Fatal("unknown look", region, kind, code)
				}
			}
			body := rankingRequest(region, kind)
			wantPeriod := []string{"weekly", "weekly", "weekly", "monthly", "monthly", "monthly"}[kind]
			wantGenre := []string{"", "still", "movie", "", "still", "movie"}[kind]
			if body["region"] != region || body["limit"] != 50 || body["date_range"] != wantPeriod {
				t.Fatal("wrong request", body)
			}
			genre, set := body["genre_code"]
			if set != (wantGenre != "") || set && genre != wantGenre {
				t.Fatal("wrong genre", body)
			}
		}
	}
}

func TestFeaturedWeeklyChart(t *testing.T) {
	list, err := FeaturedLUTs.LUTs()
	if err != nil {
		t.Fatal(err)
	}
	items, err := Community()
	if err != nil {
		t.Fatal(err)
	}
	chart := CachedRankings("global", nil).Select(0, Browse(items, BrowseOptions{Compatible: true}))
	if len(list) != featuredCount || len(chart) < weeklyCount || !FeaturedLUTs.Matches(list, len(items)) {
		t.Fatal("incomplete featured set")
	}
	quickLogs := 0
	for i, lut := range list[:weeklyCount] {
		if lut.Code != chart[i].Code || lut.Quick != (i < QuickCount) || lut.Quick != lut.DefaultQuick() {
			t.Fatal("wrong weekly rank or shortcut", i, lut.Name)
		}
		if lut.Quick && lut.VLog {
			quickLogs++
		}
	}
	if quickLogs == 0 || quickLogs == QuickCount {
		t.Fatalf("expected mixed quick styles, got %d V-Log shortcuts", quickLogs)
	}
}

func TestDownloadRanking(t *testing.T) {
	items := []CreatorLook{
		{Code: "b", Title: "Look B", Group: Portrait, Style: "STD", Downloads: 20},
		{Code: "a", Title: "Look A", Group: Portrait, Style: "STD", Downloads: 10},
		{Title: "Look C", Group: Everyday, Style: "STD"},
		{Title: "Look D", Group: Portrait, Style: "unknown"},
		{Title: "Other", Group: Portrait, Style: "STD"},
	}
	opts := BrowseOptions{Query: "look", Category: Portrait, Compatible: true}
	a, b := &items[1], &items[0]
	if !slices.Equal(Browse(items, opts), []*CreatorLook{b, a}) {
		t.Fatal("filter or download order ignored")
	}
	opts.Downloads = map[string]int{"a": 20}
	if !slices.Equal(Browse(items, opts), []*CreatorLook{a, b}) {
		t.Fatal("refreshed totals or tie order ignored")
	}
	opts.ByName, opts.Downloads = true, nil
	if !slices.Equal(Browse(items, opts), []*CreatorLook{a, b}) {
		t.Fatal("name sort ignored")
	}
}

func TestChartOrderAndCache(t *testing.T) {
	top := CachedRankings("global", nil)
	codes := top.Codes[0]
	first, third := &CreatorLook{Code: codes[0]}, &CreatorLook{Code: codes[2], Downloads: 100000}
	got := top.Select(0, []*CreatorLook{third, first})
	if !slices.Equal(got, []*CreatorLook{first, third}) || slices.Index(codes, got[1].Code) != 2 {
		t.Fatal("lost official order or original rank")
	}
	top.Updated = 123
	cache := map[string]Rankings{"global": top}
	if CachedRankings("global", cache).Updated != 123 || CachedRankings("asia", cache).Updated != 0 {
		t.Fatal("cache must be scoped by region")
	}
	top.Codes[5] = []string{codes[0], codes[0]}
	cache["global"] = top
	if CachedRankings("global", cache).Updated != 0 {
		t.Fatal("invalid chart set replaced snapshot")
	}
}
