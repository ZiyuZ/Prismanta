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
)

// CreatorLook is the offline subset of the LUMIX Lab directory. A saved
// selection only stores its code and edits, never a second copy of the grid.
type CreatorLook struct {
	Code      string      `json:"code"`
	Title     string      `json:"title"`
	Creator   string      `json:"creator_name"`
	Style     string      `json:"photo_style"`
	Downloads int         `json:"download_number"`
	Group     LUTCategory `json:"category"`
	Table     []byte      `json:"table"`
}

var featuredLooks = [...]string{"lut_0168", "lut_0120", "lut_0184", "lut_0116", "lut_0086", "lut_0037"}

const QuickCount = len(featuredLooks)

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
	byCode := make(map[string]*CreatorLook, len(items))
	for i := range items {
		byCode[items[i].Code] = &items[i]
	}
	return byCode, err
})

func (l LUT) Creator() string {
	if l.builtin == nil {
		return ""
	}
	return l.builtin.Creator
}

func (l LUT) Featured() bool { return slices.Contains(featuredLooks[:], l.Code) }

func (l LUT) Category() LUTCategory {
	if l.builtin != nil {
		return l.builtin.Group
	}
	return Custom
}

func (l LUT) Matches(query string) bool {
	return query == "" || strings.Contains(strings.ToLower(l.Name+" "+l.Creator()+" "+l.Base+" "+l.StyleName()), query)
}

// The six initial pins stay first even in an installation of the full catalog.
func PresetLUTs(all bool) ([]LUT, error) {
	byCode, err := catalogByCode()
	if err != nil {
		return nil, err
	}
	var list []LUT
	for _, code := range featuredLooks {
		if c := byCode[code]; c != nil {
			v := c.LUT()
			v.Quick = true
			list = append(list, v)
		}
	}
	if all {
		items, _ := Community()
		for i := range items {
			if v := items[i].LUT(); !v.Featured() {
				list = append(list, v)
			}
		}
	}
	return list, nil
}

// An installation preset changes membership without resetting edits or
// duplicating an imported copy of a catalog entry.
func SelectLUTs(current []LUT, all bool) []LUT {
	// The shelf has already loaded this immutable catalog. The camera
	// builder checks capacity against the combined film and LUT count.
	preset, _ := PresetLUTs(all)
	out := slices.Clone(current)
	for i := range out {
		v := &out[i]
		v.Excluded = !all && !v.Featured()
		v.Quick = v.Featured()
	}
	return append(out, missingLUTs(out, preset)...)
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
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return shown
}
