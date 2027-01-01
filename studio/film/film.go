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
	Name, Brand, ISO          string
	Family                    byte
	Featured, DefaultFavorite bool
	Category                  int
	Default                   Tune
	Versions                  []Record
}

type Record struct {
	Name  string
	table []byte
	group byte
	base  byte
}

// Tables are immutable. Build fresh lists for caller-specific order and edits.
var filmPack = sync.OnceValues(func() ([]Record, error) {
	const file = "builtin_films.nlut"
	data, err := assets.Files.ReadFile("studio/assets/" + file)
	if err != nil {
		return nil, err
	}
	return decodePack(file, data)
})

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
		records[i] = Record{Name: strings.TrimSpace(string(name)), table: table, group: b[20]}
		if b[21] == 'P' && b[22] == 'S' {
			records[i].base = b[23]
		}
	}
	return records, nil
}

func Library() ([]Film, error) {
	records, err := filmPack()
	if err != nil {
		return nil, err
	}
	var stocks [len(catalog)]Film
	scan := len(catalog)
	for i, s := range catalog {
		end := scan + s.Scans
		if end > len(records) {
			return nil, fmt.Errorf("missing NLUT for %s", s.Name)
		}
		versions := make([]Record, 1+s.Scans)
		versions[0] = records[i]
		copy(versions[1:], records[scan:end])
		scan = end
		// Leave retired family 74 (Ilford HPS 800) unassigned.
		family := byte(i + 1)
		if family >= 74 {
			family++
		}
		stocks[i] = Film{
			Name: s.Name, Brand: s.Brand, ISO: s.ISO,
			Family: family, Category: s.Category,
			Default: Tune{Strength: 100}, Versions: versions,
		}
	}

	if scan != len(records) {
		return nil, fmt.Errorf("unexpected film record count %d", len(records))
	}
	films := make([]Film, 0, len(stocks))
	for rank, i := range featured {
		stocks[i].DefaultFavorite = rank < defaultFilmFavorites
		stocks[i].Featured = true
		films = append(films, stocks[i])
	}
	for i := range stocks {
		if !stocks[i].Featured {
			films = append(films, stocks[i])
		}
	}
	return films, nil
}
