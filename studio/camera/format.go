// Package camera implements the mounted G100D library protocol. It keeps storage
// operations separate from service-mode activation.
package camera

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"

	"github.com/ZiyuZ/Prismanta/studio/film"
)

const (
	limit         = 4096
	layoutHeader  = 24
	layoutRowSize = 12
	indexHeader   = 12
	indexRowSize  = 28
	maxLayoutSize = layoutHeader + layoutRowSize*limit
	maxIndexSize  = indexHeader + indexRowSize*limit
)

var (
	ErrInvalid  = errors.New("invalid camera library")
	ErrChanged  = errors.New("camera settings changed")
	ErrTarget   = errors.New("camera volume changed")
	ErrInstall  = errors.New("compatible Prismanta firmware required")
	ErrMissing  = errors.New("camera not connected")
	ErrMultiple = errors.New("multiple camera volumes")
	ErrReadOnly = errors.New("read-only volume")
	le          = binary.LittleEndian
)

func checksum(data []byte) uint32 { h := fnv.New32a(); h.Write(data); return h.Sum32() }
func flag(b bool) byte {
	if b {
		return 1
	}
	return 0
}
func resourceID(data []byte, isFilm bool) uint32 {
	id := checksum(data)
	if isFilm {
		id ^= 1 << 31
	}
	return id
}
func lutName(id uint32) string { return fmt.Sprintf("%08X.LUT", id) }

var triggers = [...][2]byte{{4, 1}, {5, 9}, {6, 10}, {0, 11}, {7, 2}, {8, 3}}

type row [layoutRowSize]byte

func (r row) id() uint32 { return le.Uint32(r[:]) }

func (r row) tune() film.Tune {
	return film.Tune{
		Strength: int(r[4]), Warm: int(int8(r[5])), Tint: int(int8(r[6])), Contrast: int(int8(r[7])),
		Shadows: signed3(r[10]), Highlights: signed3(r[10] >> 3),
		Diffusion: override(r[10] >> 6), Halation: override(r[11]),
	}
}

type layout struct {
	revision     uint32
	active, last uint32 // Stable resource IDs, never positions after reordering.
	prefs        film.Preferences
	accent       byte
	films        int
	rows         []row
}

func (l layout) encode() []byte {
	b := make([]byte, layoutHeader, layoutHeader+layoutRowSize*len(l.rows))
	copy(b, "PMS2")
	le.PutUint32(b[4:], l.revision)
	le.PutUint16(b[12:], uint16(len(l.rows)-l.films))
	p := l.prefs
	b[18] = triggers[slices.Index(film.Keys, p.Key)][flag(p.Hold)]
	b[19] = flag(p.RestoreLast) | flag(p.HalfExit)<<1 | byte(p.Transparency)<<2 |
		flag(p.SwapDials)<<4 | flag(p.LargeText)<<5 | flag(p.TemporaryTune)<<6
	b[20], b[21], b[22] = l.accent, flag(p.English), byte(p.UpdateMode)
	b[23] = byte(p.HideAfter | p.EffectInfo<<2 | p.OpenPage<<4 | p.BootNotice<<6)
	for i, r := range l.rows {
		if r.id() == l.active {
			le.PutUint16(b[14:], uint16(i+1))
		}
		if r.id() == l.last {
			le.PutUint16(b[16:], uint16(i+1))
		}
		b = append(b, r[:]...)
	}
	le.PutUint32(b[8:], checksum(b[12:])^l.revision)
	return b
}

func decodeLayout(b []byte, file int) (layout, error) {
	var l layout
	n := len(b) - layoutHeader
	if n < layoutRowSize || len(b) > maxLayoutSize || n%layoutRowSize != 0 || string(b[:4]) != "PMS2" || b[18] >= 12 || b[21] > 1 || b[22] > film.Auto || b[23]>>2&3 == 3 || b[23]>>6 == 3 {
		return l, ErrInvalid
	}
	count := n / layoutRowSize
	l.revision = le.Uint32(b[4:])
	l.films = count - int(le.Uint16(b[12:]))
	if l.revision == 0 || int(l.revision%2) != file || l.films < 1 || le.Uint32(b[8:]) != checksum(b[12:])^l.revision {
		return l, ErrInvalid
	}
	l.accent = b[20]
	l.prefs = film.Preferences{
		RestoreLast: b[19]&1 != 0, HalfExit: b[19]&2 != 0, Transparency: int(b[19] >> 2 & 3),
		SwapDials: b[19]&16 != 0, LargeText: b[19]&32 != 0, TemporaryTune: b[19]&64 != 0,
		HideAfter: int(b[23] & 3), EffectInfo: int(b[23] >> 2 & 3), OpenPage: int(b[23] >> 4 & 3), BootNotice: int(b[23] >> 6),
		English: b[21] != 0, UpdateMode: int(b[22]),
	}
	if l.prefs.Transparency > film.TransparencyHigh {
		l.prefs.Transparency = film.TransparencyMedium
	}
	for i, pair := range triggers {
		for j, id := range pair {
			if id == b[18] {
				l.prefs.Key = film.Keys[i]
				l.prefs.Hold = j == 1
			}
		}
	}
	if !l.prefs.Valid() {
		return layout{}, ErrInvalid
	}
	l.rows = make([]row, count)
	seen := make(map[uint32]bool, count)
	for i := range l.rows {
		r := row(b[layoutHeader+i*layoutRowSize:])
		if r.id() == 0 || seen[r.id()] || !r.tune().Valid(int(r[8])+1) {
			return layout{}, ErrInvalid
		}
		if i < l.films && r[9]&4 != 0 || i >= l.films && !film.BodyStyle(r[9]>>3).Valid() {
			return layout{}, ErrInvalid
		}
		seen[r.id()] = true
		l.rows[i] = r
		pos := uint16(i + 1)
		if pos == le.Uint16(b[14:]) {
			l.active = r.id()
		}
		if pos == le.Uint16(b[16:]) {
			l.last = r.id()
		}
	}
	return l, nil
}

type indexRow [indexRowSize]byte

func (r indexRow) id() uint32 { return le.Uint32(r[:]) }
func decodeIndex(b []byte) ([]indexRow, error) {
	if len(b) < indexHeader+indexRowSize || len(b) > maxIndexSize || string(b[:4]) != "PMI1" || len(b) != indexHeader+int(le.Uint32(b[4:]))*indexRowSize || le.Uint32(b[8:]) != checksum(b[indexHeader:]) {
		return nil, ErrInvalid
	}
	result := make([]indexRow, (len(b)-indexHeader)/indexRowSize)
	seen := make(map[uint32]bool, len(result))
	for i := range result {
		r := indexRow(b[indexHeader+i*indexRowSize:])
		if seen[r.id()] || r.id() == 0 || r[4] > 1 {
			return nil, ErrInvalid
		}
		seen[r.id()] = true
		result[i] = r
	}
	return result, nil
}

type catalog struct {
	index, swatches []byte
	resources       map[uint32][]byte
}

func (c *catalog) add(r film.Record, category, family, defaults byte) (uint32, error) {
	data := r.Pack()
	id := resourceID(data, family != 0)
	if id == 0 || c.resources[id] != nil || len(c.resources) >= limit {
		return 0, ErrInvalid
	}
	c.resources[id] = data
	var meta indexRow
	le.PutUint32(meta[:], id)
	meta[4], meta[5], meta[6], meta[7] = flag(family != 0), category, defaults, family
	copy(meta[8:], data[8:28])
	c.index = append(c.index, meta[:]...)
	var colors [10]byte
	if family == 0 {
		colors = r.Swatch()
	}
	c.swatches = append(c.swatches, colors[:]...)
	return id, nil
}
func finishIndex(b []byte) {
	copy(b, "PMI1")
	le.PutUint32(b[4:], uint32((len(b)-indexHeader)/indexRowSize))
	le.PutUint32(b[8:], checksum(b[indexHeader:]))
}

func (c *catalog) finish() {
	finishIndex(c.index)
	copy(c.swatches, "PMW1")
	copy(c.swatches[4:], c.index[8:12])
	le.PutUint32(c.swatches[8:], checksum(c.swatches[12:]))
}

type cardFile struct {
	name string
	data []byte
}

func (c catalog) resourceFiles() []cardFile {
	files := make([]cardFile, 0, len(c.resources)+3)
	for id, data := range c.resources {
		files = append(files, cardFile{lutName(id), data})
	}
	return files
}

// Both the simulator and a fresh installation use the first layout slot.
func (c catalog) initialFiles(settings []byte) []cardFile {
	return append(c.resourceFiles(), cardFile{"SWATCH.PMI", c.swatches}, cardFile{"INDEX.PMI", c.index}, cardFile{"USER1.DAT", settings})
}
