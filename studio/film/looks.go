package film

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	assets "github.com/ZiyuZ/Prismanta"
)

// INDEX.PMI categories describe the look, independently of its input style.
type LUTCategory byte

const (
	Custom LUTCategory = 11 + iota
	Mono
	Everyday
	Cinematic
	Night
	Creative
	Portrait
	Landscape
)

// CreatorLook describes a preset from Looks or LUMIX Lab. A saved
// selection only stores its code and edits, never a second copy of the grid.
type CreatorLook struct {
	PreviousID   uint32      `json:"previous_id,omitempty"` // Card resource in v0.5.3.
	Manufacturer string      `json:"-"`
	Code         string      `json:"code"`
	Title        string      `json:"title"`
	Creator      string      `json:"creator_name"`
	Overview     string      `json:"overview"`
	OverviewZH   string      `json:"overview_zh"`
	Style        string      `json:"photo_style"`
	Downloads    int         `json:"download_number"`
	Group        LUTCategory `json:"category"`
	Table        []byte      `json:"table"`
}

const (
	weeklyCount   = 37
	featuredCount = weeklyCount + len(featuredCinema)
	QuickCount    = 6
)

// A release uses the embedded global weekly chart. Refreshing Discover
// must never change the preset, reorder an existing shelf or move its pins.
var featuredLooks = sync.OnceValues(func() ([]string, error) {
	catalog, err := catalogByCode()
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, featuredCount)
	for _, code := range offlineRankings()["global"][0] {
		if look := catalog[code]; look != nil && look.LUT().Adapted() {
			codes = append(codes, code)
			if len(codes) == weeklyCount {
				return append(codes, featuredCinema[:]...), nil
			}
		}
	}
	return nil, fmt.Errorf("only %d compatible LUTs in the built-in weekly chart", len(codes))
})

type LUTPreset int

const (
	FeaturedLUTs LUTPreset = iota
	AllLUTs
)

// The camera stores 19 ASCII characters. Keep variant suffixes legible
// there and retain the full creator title everywhere in Studio.
var shortTitles = map[string]string{
	"lut_0019": "BlockBuster",
	"lut_0020": "Nostalgic Bleach",
	"lut_0049": "BlockBuster-S",
	"lut_0066": "Warm Contrast Mix",
	"lut_0067": "Cold Contrast Mix",
	"lut_0068": "Warm Green Orange",
	"lut_0069": "Cold Green Orange",
	"lut_0102": "Classic Teal Orange",
	"lut_0105": "Classic B&W",
	"lut_0156": "Natural Reel",
	"lut_0170": "BlackWalker-S",
	"lut_0171": "Memento Mori Warm",
	"lut_0172": "Memento Mori Cool",
}

func (c *CreatorLook) LUT() LUT {
	return LUT{Code: c.Code, Name: c.Title, Base: c.Style, VLog: c.Style == "VLOG", Strength: 100, builtin: c}
}

// The gallery never changes when a user edits the shelf or refreshes counts.
var Community = sync.OnceValues(func() ([]CreatorLook, error) {
	archive, err := zip.NewReader(bytes.NewReader(assets.Lumix), int64(len(assets.Lumix)))
	if err != nil {
		return nil, err
	}
	b, err := fs.ReadFile(archive, "catalog.json")
	if err != nil {
		return nil, err
	}
	var items []CreatorLook
	if err = json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	for _, item := range items {
		if len(item.Table) != tableBytes {
			return nil, fmt.Errorf("invalid LUT %s", item.Code)
		}
	}
	return items, nil
})

var catalogByCode = sync.OnceValues(func() (map[string]*CreatorLook, error) {
	items, err := Community()
	if err != nil {
		return nil, err
	}
	byCode := make(map[string]*CreatorLook, len(items))
	for i := range items {
		byCode[items[i].Code] = &items[i]
	}
	items, err = Cinema()
	if err != nil {
		return nil, err
	}
	for i := range items {
		byCode[items[i].Code] = &items[i]
	}
	return byCode, nil
})

func (l LUT) StudioBuiltin() bool { return l.builtin != nil && l.builtin.Manufacturer != "" }

func (l LUT) CreatorLook() *CreatorLook {
	if l.StudioBuiltin() {
		return nil // No LUMIX Lab creator page or sample downloads.
	}
	return l.builtin
}

func (l LUT) Creator() string {
	if l.builtin == nil {
		return ""
	}
	return l.builtin.Creator
}

func (l LUT) DefaultQuick() bool {
	codes, err := featuredLooks()
	return err == nil && slices.Contains(codes[:QuickCount], l.Code)
}

func (l LUT) Category() LUTCategory {
	if l.builtin != nil {
		return l.builtin.Group
	}
	return Custom
}

func (l LUT) Matches(query string) bool {
	return query == "" || strings.Contains(strings.ToLower(l.Name+" "+l.Creator()+" "+l.Base+" "+l.StyleName()), query)
}

func (p LUTPreset) Matches(list []LUT, catalogSize int) bool {
	codes, err := featuredLooks()
	if err != nil {
		return false
	}
	count := 0
	for _, v := range list {
		if v.Excluded {
			if p == AllLUTs {
				return false
			}
			continue
		}
		if p != AllLUTs && !slices.Contains(codes, v.Code) {
			if v.Quick {
				continue
			}
			return false
		}
		if v.Code != "" {
			count++
		}
	}
	if p == AllLUTs {
		return count == catalogSize+len(cinemaCatalog)
	}
	return count == len(codes)
}

func (p LUTPreset) LUTs() ([]LUT, error) {
	byCode, err := catalogByCode()
	if err != nil {
		return nil, err
	}
	codes, err := featuredLooks()
	if err != nil {
		return nil, err
	}
	list := make([]LUT, 0, len(codes))
	for i, code := range codes {
		v := byCode[code].LUT()
		v.Quick = i < QuickCount
		list = append(list, v)
	}
	if p == AllLUTs {
		items, _ := Community()
		cinema, _ := Cinema()
		for _, items := range [][]CreatorLook{items, cinema} {
			for i := range items {
				if !slices.Contains(codes, items[i].Code) {
					list = append(list, items[i].LUT())
				}
			}
		}
	}
	return list, nil
}

// Applying a preset keeps edits on matching looks and leaves other looks
// in Studio. A preset never removes a user's imports.
func (p LUTPreset) Select(current []LUT) []LUT {
	preset, _ := p.LUTs() // Studio has already loaded the catalog.
	// Preserve user order and favorites. Append only missing preset entries.
	wanted := make(map[string]bool, len(preset))
	for _, v := range preset {
		wanted[v.key()] = true
	}
	result := slices.Clone(current)
	for i, v := range result {
		key := v.key()
		result[i].Excluded = p != AllLUTs && !v.Quick && !wanted[key]
		delete(wanted, key)
	}
	for _, v := range preset {
		if wanted[v.key()] {
			v.Quick = false
			result = append(result, v)
		}
	}
	return result
}

type BrowseOptions struct {
	Query      string
	Compatible bool
	Category   LUTCategory
	ByName     bool
	Downloads  map[string]int
}

func (c *CreatorLook) Count(downloads map[string]int) int {
	if n, ok := downloads[c.Code]; ok {
		return n
	}
	return c.Downloads
}

func Browse(items []CreatorLook, filter BrowseOptions) []*CreatorLook {
	q := strings.ToLower(strings.TrimSpace(filter.Query))
	var shown []*CreatorLook
	for i := range items {
		c := &items[i]
		if filter.Category != 0 && filter.Category != c.Group {
			continue
		}
		v := c.LUT()
		if filter.Compatible && !v.Adapted() || !v.Matches(q) {
			continue
		}
		shown = append(shown, c)
	}
	slices.SortFunc(shown, func(a, b *CreatorLook) int {
		if !filter.ByName {
			if n := cmp.Compare(b.Count(filter.Downloads), a.Count(filter.Downloads)); n != 0 {
				return n
			}
		}
		if n := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); n != 0 {
			return n
		}
		return strings.Compare(a.Code, b.Code)
	})
	return shown
}
