// Package film owns the offline catalog and the camera-space preview pipeline.
package film

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"sync"

	assets "github.com/ZiyuZ/Prismanta"
)

type Film struct {
	Name, Brand, ISO string
	Family, Grain    byte
	Featured         bool
	Category         int
	Default          Tune
	Versions         []Record
}

type Record struct {
	Name  string
	table []byte
	group byte
}

// Tables are immutable. Build fresh lists for caller-specific order and edits.
var filmPack = sync.OnceValues(func() ([]Record, error) { return pack("builtin_films.nlut") })
var lutPack = sync.OnceValues(func() ([]Record, error) { return pack("builtin_luts.nlut") })

func pack(file string) ([]Record, error) {
	data, err := assets.Files.ReadFile("studio/assets/" + file)
	if err != nil {
		return nil, err
	}
	return decodePack(file, data)
}

const size = 2212
const tableBytes = 9 * 9 * 9 * 3

func decodePack(file string, data []byte) ([]Record, error) {
	if len(data) <= 8 || string(data[:4]) != "NLUT" || binary.LittleEndian.Uint16(data[6:]) != size || len(data) != 8+size*int(binary.LittleEndian.Uint16(data[4:])) {
		return nil, fmt.Errorf("invalid NLUT pack %s", file)
	}
	records := make([]Record, (len(data)-8)/size)
	for i := range records {
		b := data[8+i*size:]
		name, _, _ := bytes.Cut(b[:20], []byte{0})
		table := b[24 : 24+tableBytes]
		if slices.Max(table) > 63 {
			return nil, fmt.Errorf("invalid NLUT record %s[%d]", file, i)
		}
		records[i] = Record{strings.TrimSpace(string(name)), table, b[20]}
	}
	return records, nil
}

func Library() ([]Film, error) {
	original, err := filmPack()
	if err != nil {
		return nil, err
	}
	luts, err := lutPack()
	if err != nil {
		return nil, err
	}
	films := make([]Film, 0, len(catalog))
	order := slices.Clone(featured[:])
	for i := range catalog {
		if !slices.Contains(featured[:], i) {
			order = append(order, i)
		}
	}
	for _, i := range order {
		s := catalog[i]
		f := Film{Name: s.Name, Brand: s.Brand, ISO: s.ISO, Category: s.Category, Default: Tune{Strength: 100, Warm: s.Warm, Tint: s.Tint}}
		f.Featured = slices.Contains(featured[:], i)
		f.Family = byte(i + 1)
		grain := [...]byte{1, 1, 1, 0, 0, 1, 2, 1, 2, 1, 0, 0, 1, 1, 2, 0, 1, 1, 1, 3, 2, 0, 0, 0}
		if i < len(grain) {
			f.Grain = grain[i]
		} else if (s.Category == 1 || s.Category == 4) && s.ISO != "" {
			f.Grain = 1
		}
		for _, idx := range append([]int{s.Record}, s.Scans...) {
			pack := luts
			if idx < 0 {
				pack, idx = original, -idx-1
			}
			if idx >= len(pack) {
				return nil, fmt.Errorf("missing NLUT for %s", s.Name)
			}
			f.Versions = append(f.Versions, pack[idx])
		}
		films = append(films, f)
	}
	return films, nil
}
