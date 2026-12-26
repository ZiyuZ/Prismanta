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
	Quick, VLog                              bool
	Strength                                 int
	Grain                                    int
	Custom                                   *Source `json:",omitempty"`
	builtin                                  *Record
	featured                                 bool
	category                                 LUTCategory
}

type Source struct {
	Table []byte
	Group byte
}

func (l LUT) Record() Record {
	if l.Custom != nil {
		return Record{l.Name, l.Custom.Table, l.Custom.Group}
	}
	return *l.builtin
}

func (l LUT) Tune() Tune {
	return Tune{Strength: l.Strength, VLog: l.VLog, Shadows: l.Shadows, Highlights: l.Highlights, Diffusion: l.Diffusion, Halation: l.Halation}
}

func (l LUT) Featured() bool { return l.featured }

func (l LUT) Category() LUTCategory {
	if l.Custom != nil {
		return Custom
	}
	return l.category
}

func loadLUTs(saved []LUT) ([]LUT, error) {
	defaults, err := lutDefaults()
	if err != nil {
		return nil, err
	}
	remaining := map[string]LUT{}
	for _, v := range defaults {
		remaining[v.Name] = v
	}
	seen := map[[32]byte]bool{}
	for i := range saved {
		v := &saved[i]
		if strings.TrimSpace(v.Name) == "" || v.Strength < 0 || v.Strength > 100 || v.Grain < 0 || v.Grain > 4 || !v.ValidPhoto() {
			return nil, errors.New("invalid LUT settings")
		}
		if v.Custom == nil {
			initial := remaining[v.Name]
			v.builtin, v.featured = initial.builtin, initial.featured
			v.category = initial.category
			if v.builtin == nil {
				return nil, fmt.Errorf("invalid built-in LUT %q", v.Name)
			}
			delete(remaining, v.Name)
		} else if len(v.Custom.Table) != tableBytes || slices.Max(v.Custom.Table) > 63 {
			return nil, fmt.Errorf("invalid LUT data %q", v.Name)
		}
		key := v.key()
		if seen[key] {
			return nil, fmt.Errorf("duplicate LUT %q", v.Name)
		}
		seen[key] = true
	}
	for _, v := range defaults {
		if remaining[v.Name].builtin != nil {
			saved = append(saved, v)
		}
	}
	if len(saved) > maxItems {
		return nil, ErrTooLarge
	}
	return saved, nil
}

func (l LUT) key() [32]byte { return sha256.Sum256(l.Record().table) }

// Merge against the latest list, including edits made while the chooser was open.
func NewLUTs(existing, batch []LUT) ([]LUT, error) {
	seen := map[[32]byte]bool{}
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
	if len(existing)+len(added) > maxItems {
		return nil, ErrTooLarge
	}
	return added, nil
}

func custom(name string, table []byte, log bool) LUT {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) {
		key := sha256.Sum256(table)
		name = fmt.Sprintf("LUT %08X", binary.LittleEndian.Uint32(key[:4]))
	}
	return LUT{Name: name, Strength: 100, Quick: true, Custom: &Source{Table: table, Group: 11}, VLog: log}
}

// Standalone NLUTs have no companion layout. Bake the adjustments and
// input conversion exactly once, leaving the source in Studio editable.
func QuickPack(list []LUT) []byte {
	var out []byte
	for _, v := range list {
		if !v.Quick {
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
	r := list[0]
	v := custom(r.Name, r.table, r.group == 0x8b)
	if !v.VLog {
		v.Custom.Group = r.group
	}
	return v, nil
}
func (v LUT) ValidPhoto() bool {
	return v.Shadows >= -3 && v.Shadows <= 3 && v.Highlights >= -3 && v.Highlights <= 3 && v.Diffusion >= 0 && v.Diffusion <= 4 && v.Halation >= 0 && v.Halation <= 4
}
