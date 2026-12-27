package film

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxItems = 4096

// Standard and V-Log inputs use the same immutable camera table. Only
// imported sources need to carry their pixels in the local shelf.
type LUT struct {
	Shadows, Highlights, Diffusion, Halation int
	Name                                     string
	Code                                     string `json:",omitempty"`
	Excluded                                 bool   `json:",omitempty"`
	Base                                     string `json:",omitempty"`
	Quick, VLog                              bool
	Strength                                 int
	Grain                                    int
	Custom                                   *Source `json:",omitempty"`
	builtin                                  *CreatorLook
}

type Source struct {
	Table []byte
	Group byte
}

func (l LUT) Record() Record {
	if l.Custom != nil {
		return Record{Name: l.Name, table: l.Custom.Table, group: l.Custom.Group}
	}
	return Record{Name: l.Name, table: l.builtin.Table}
}

func (l LUT) Tune() Tune {
	return Tune{Strength: l.Strength, VLog: l.VLog, Shadows: l.Shadows, Highlights: l.Highlights, Diffusion: l.Diffusion, Halation: l.Halation}
}

func loadLUTs(saved []LUT) ([]LUT, error) {
	if saved == nil {
		return PresetLUTs(false)
	}
	lookup, err := catalogByCode()
	if err != nil {
		return nil, err
	}
	out := make([]LUT, 0, len(saved))
	for _, v := range saved {
		if v.Custom == nil {
			c := lookup[v.Code]
			if c == nil {
				continue
			}
			v.builtin, v.Name, v.Base, v.VLog = c, c.Title, c.Style, c.Style == "VLOG"
		} else if len(v.Custom.Table) != tableBytes || slices.Max(v.Custom.Table) > 63 {
			return nil, fmt.Errorf("invalid LUT data %q", v.Name)
		}
		if strings.TrimSpace(v.Name) == "" || !v.Tune().Valid(v.Grain) {
			return nil, errors.New("invalid LUT settings")
		}
		out = append(out, v)
	}
	if len(saved) > 0 && len(out) == 0 {
		return PresetLUTs(false)
	}
	return out, nil
}

// Identical nodes with different base styles describe different looks.
func (l LUT) key() string { return l.Base + string(l.Record().table) }

func (l LUT) SameLook(v LUT) bool {
	return l.Base == v.Base && slices.Equal(l.Record().table, v.Record().table)
}

func Included(list []LUT) int {
	n := 0
	for _, v := range list {
		if !v.Excluded {
			n++
		}
	}
	return n
}

// Protocol order matches PRISMANTA_STYLE_* in hal.h.
var styles = [...]struct {
	tag, name string
	automatic bool
}{
	{"", "", false}, {"STD", "Standard", true}, {"NAT", "Natural", true}, {"VLOG", "V-Log L", false},
	{"CNEV2", "Cinelike V2", false}, {"VIVD", "Vivid", true}, {"LMONOD", "L.Monochrome D", true},
	{"PORT", "Portrait", false}, {"LAND", "Landscape", false}, {"LMONO", "L.Monochrome", true},
	{"CNED2", "Cinelike D2", false}, {"LCLASN", "L.Classic Neo", false}, {"709L", "Like709", false},
	{"FLAT", "Flat", false}, {"LEICAMONO", "Leica Monochrome", false},
}

func styleCode(tag string) byte {
	for i, s := range styles {
		if tag == s.tag {
			return byte(i)
		}
	}
	return 255
}
func (l LUT) StyleName() string {
	if i := styleCode(l.Base); int(i) < len(styles) {
		return styles[i].name
	}
	return l.Base
}
func (l LUT) Adapted() bool {
	i := styleCode(l.Base)
	return int(i) < len(styles) && styles[i].automatic
}

// Merge against the latest list, including edits made while the chooser was open.
func NewLUTs(existing, batch []LUT) ([]LUT, error) {
	added := missingLUTs(existing, batch)
	if len(existing)+len(added) > maxItems {
		return nil, ErrTooLarge
	}
	return added, nil
}

func missingLUTs(existing, batch []LUT) []LUT {
	seen := map[string]bool{}
	for _, v := range existing {
		seen[v.key()] = true
	}
	var added []LUT
	for _, v := range batch {
		k := v.key()
		if seen[k] {
			continue
		}
		added = append(added, v)
		seen[k] = true
	}
	return added
}

func custom(name string, table []byte, log bool) LUT {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) {
		key := sha256.Sum256(table)
		name = fmt.Sprintf("LUT %08X", binary.LittleEndian.Uint32(key[:4]))
	}
	return LUT{Name: name, Strength: 100, Custom: &Source{Table: table, Group: 11}, VLog: log}
}

// Standalone NLUTs have no companion layout. Bake the adjustments and
// input conversion exactly once, leaving the source in Studio editable.
func QuickPack(list []LUT) []byte {
	var out []byte
	for _, v := range list {
		if v.Excluded || !v.Quick {
			continue
		}
		if out == nil {
			out = make([]byte, 8)
			copy(out, "NLUT")
			binary.LittleEndian.PutUint16(out[6:], size)
		}
		record := v.Record().adjusted(v.Tune())
		out = append(out, record.packRow(len(out)/size+1)...)
	}
	if out != nil {
		binary.LittleEndian.PutUint16(out[4:], uint16(len(out)/size))
	}
	return out
}

func (r Record) packRow(number int) []byte {
	row := make([]byte, size)
	n := 0
	for _, c := range r.Name {
		if c >= 32 && c <= 126 && n < 19 {
			row[n] = byte(c)
			n++
		}
	}
	if n == 0 {
		copy(row, fmt.Sprintf("LUT %d", number))
	}
	row[20] = r.group
	if r.base != 0 {
		row[21], row[22], row[23] = 'P', 'S', r.base
	}
	copy(row[24:], r.table)
	return row
}

// Camera resources are one-record NLUTs. PMS2 carries tuning separately.
func (r Record) Pack() []byte {
	header := []byte{'N', 'L', 'U', 'T', 1, 0, 0, 0}
	binary.LittleEndian.PutUint16(header[6:], size)
	return append(header, r.packRow(1)...)
}

func (r Record) Swatch() [10]byte {
	var colors [10]byte
	for i, rgb := range [...][3]int{{39, 46, 65}, {76, 145, 174}, {123, 151, 96}, {212, 140, 95}, {235, 224, 202}} {
		r, g, b := r.sample(rgb[0], rgb[1], rgb[2])
		binary.LittleEndian.PutUint16(colors[i*2:], uint16((r>>3)<<11|(g>>2)<<5|(b>>3)))
	}
	return colors
}

func (l LUT) CameraRecord() (Record, byte) {
	r := l.Record()
	if name := shortTitles[l.Code]; name != "" {
		r.Name = name
	}
	r.base = styleCode(l.Base)
	if l.VLog {
		r.group = 0x8b
	}
	return r, byte(l.Category())
}

func CameraLUT(data []byte) (LUT, error) {
	list, err := decodePack("camera", data)
	if err != nil || len(list) != 1 {
		return LUT{}, ErrInvalid
	}
	v := list[0].asLUT()
	// Recover the full name and creator even on a different Studio PC.
	items, err := Community()
	if err != nil {
		return LUT{}, err
	}
	for i := range items {
		if items[i].Style == v.Base && slices.Equal(items[i].Table, v.Custom.Table) {
			return items[i].LUT(), nil
		}
	}
	return v, nil
}

func (r Record) asLUT() LUT {
	v := custom(r.Name, r.table, r.group == 0x8b)
	if int(r.base) < len(styles) {
		v.Base = styles[r.base].tag
	} else if r.base != 0 {
		v.Base = "UNKNOWN"
	}
	if !v.VLog {
		v.Custom.Group = r.group
	}
	return v
}
