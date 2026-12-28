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

// CreatorLook is the offline subset of the LUMIX Lab directory. A saved
// selection only stores its code and edits, never a second copy of the grid.
type CreatorLook struct {
	Code       string      `json:"code"`
	Title      string      `json:"title"`
	Creator    string      `json:"creator_name"`
	Overview   string      `json:"overview"`
	OverviewZH string      `json:"overview_zh"`
	Style      string      `json:"photo_style"`
	Downloads  int         `json:"download_number"`
	Group      LUTCategory `json:"category"`
	Table      []byte      `json:"table"`
}

// Keep the initial six shortcuts stable as the selection grows.
// The rest are available through the camera's category tabs.
var featuredLooks = [...]string{
	"lut_0168", "lut_0184", "lut_0037", "lut_0114", "lut_0181", "lut_0176", // Ontario, Fresh Bright, Old Cinema-S, Blue night, Firebird, Ash
	"lut_0120", "lut_0086", "lut_0016", "lut_0157", // Everyday
	"lut_0116", "lut_0174", "lut_0194", "lut_0190", // Portrait
	"lut_0175", "lut_0189", "lut_0045", "lut_0122", "lut_0150", // Landscape
	"lut_0182", "lut_0048", "lut_0110", "lut_0199", "lut_0209", // Cinematic
	"lut_0170", "lut_0039", "lut_0154", "lut_0161", // Night
	"lut_0107", "lut_0098", "lut_0155", "lut_0169", // Creative
	"lut_0204", "lut_0084", "lut_0105", "lut_0099", "lut_0196", // Monochrome
}

const QuickCount = 6

// One example per catalog input, plus two extra V-Log looks for comparison.
var styleTestLooks = [...]string{
	"lut_0120", "lut_0182", "lut_0168", "lut_0204", "lut_0176", "lut_0175", "lut_0174", // STD, VIVD, NAT, LMONO, LMONOD, LAND, PORT
	"lut_0186", "lut_0043", "lut_0151", // CNED2, CNEV2, LEICAMONO
	"lut_0096", "lut_0119", "lut_0165", // Vlog_709, Daydream, Winter-V
	"lut_0117", "lut_0028", "lut_0006", // LCLASN, FLAT, 709L
}

type LUTPreset int

const (
	FeaturedLUTs LUTPreset = iota
	AllLUTs
	StyleTestLUTs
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
	for _, codes := range [][]string{featuredLooks[:], styleTestLooks[:]} {
		for _, code := range codes {
			if byCode[code] == nil {
				return nil, fmt.Errorf("missing preset LUT %s", code)
			}
		}
	}
	return byCode, nil
})

func (l LUT) CreatorLook() *CreatorLook { return l.builtin }

func (l LUT) Creator() string {
	if l.builtin == nil {
		return ""
	}
	return l.builtin.Creator
}

func (l LUT) DefaultQuick() bool { return slices.Contains(featuredLooks[:QuickCount], l.Code) }

func (l LUT) Category() LUTCategory {
	if l.builtin != nil {
		return l.builtin.Group
	}
	return Custom
}

func (l LUT) Matches(query string) bool {
	return query == "" || strings.Contains(strings.ToLower(l.Name+" "+l.Creator()+" "+l.Base+" "+l.StyleName()), query)
}

func (p LUTPreset) looks() ([]string, int) {
	if p == StyleTestLUTs {
		return styleTestLooks[:], len(styleTestLooks)
	}
	return featuredLooks[:], QuickCount
}

func (p LUTPreset) Matches(list []LUT, catalogSize int) bool {
	codes, pins := p.looks()
	count := 0
	for _, v := range list {
		if v.Excluded {
			if p == AllLUTs {
				return false
			}
			continue
		}
		if (p != AllLUTs && !slices.Contains(codes, v.Code)) || v.Quick != slices.Contains(codes[:pins], v.Code) {
			return false
		}
		if v.Code != "" {
			count++
		}
	}
	if p == AllLUTs {
		return count == catalogSize
	}
	return count == len(codes)
}

func (p LUTPreset) LUTs() ([]LUT, error) {
	byCode, err := catalogByCode()
	if err != nil {
		return nil, err
	}
	codes, pins := p.looks()
	list := make([]LUT, 0, len(codes))
	for i, code := range codes {
		v := byCode[code].LUT()
		v.Quick = i < pins
		list = append(list, v)
	}
	if p == AllLUTs {
		items, _ := Community()
		for i := range items {
			if !slices.Contains(codes, items[i].Code) {
				list = append(list, items[i].LUT())
			}
		}
	}
	return list, nil
}

// Applying a preset keeps edits on matching looks and leaves other looks
// in Studio. A preset never removes a user's imports.
func (p LUTPreset) Select(current []LUT) []LUT {
	preset, _ := p.LUTs() // Studio has already loaded the catalog.
	positions := make(map[string]int, len(preset))
	for i, v := range preset {
		positions[v.key()] = i
	}
	for _, v := range current {
		if i, ok := positions[v.key()]; ok {
			v.Excluded, v.Quick = false, preset[i].Quick
			preset[i] = v
		} else {
			v.Excluded, v.Quick = p != AllLUTs, false
			preset = append(preset, v)
		}
	}
	return preset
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
