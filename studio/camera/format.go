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
	limit         = film.MaxLibraryItems
	layoutHeader  = 24
	layoutRowSize = 12
	indexHeader   = 12
	indexRowSize  = 28
	videoHeader   = 32
	videoRowSize  = 18
	maxLayoutSize = videoHeader + videoRowSize*limit
	maxIndexSize  = indexHeader + indexRowSize*limit
)

var (
	ErrInvalid     = errors.New("invalid camera library")
	ErrLibraryFull = errors.New("camera library capacity exceeded")
	ErrChanged     = errors.New("camera settings changed")
	ErrTarget      = errors.New("camera volume changed")
	ErrInstall     = errors.New("compatible Prismanta firmware required")
	ErrMissing     = errors.New("camera not connected")
	ErrMultiple    = errors.New("multiple camera volumes")
	ErrReadOnly    = errors.New("read-only volume")
	le             = binary.LittleEndian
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

type row [videoRowSize]byte

// Independent grades share the photo row's ID, Quick flag and JPEG effects.
func (r *row) copyGrade() {
	copy(r[12:16], r[4:8])
	r[16], r[17] = r[9]&0xfa, r[10]&63
}

func (r row) id() uint32 { return le.Uint32(r[:]) }

func (r row) tune() film.Tune {
	return film.Tune{
		Strength: int(r[4]), Warm: int(int8(r[5])), Tint: int(int8(r[6])), Contrast: int(int8(r[7])),
		Shadows: signed3(r[10]), Highlights: signed3(r[10] >> 3),
		Diffusion: override(r[10] >> 6), Halation: override(r[11]),
	}
}

type layout struct {
	revision               uint32
	active, last           uint32 // Stable resource IDs, never positions after reordering.
	videoActive, videoLast uint32
	prefs                  film.Preferences
	accent                 byte
	efc                    bool   // Camera-only 3rd-party EFC unlock. Preserve on sync.
	stamp                  uint16 // Camera-only date imprint. Preserve on sync.
	frame                  byte   // JPEG aspect ratio.
	films                  int
	rows                   []row
}

func (l layout) encode() []byte {
	p := l.prefs
	header, stride := layoutHeader, layoutRowSize
	if p.VideoSettings() || l.stamp != 0 {
		header, stride = videoHeader, videoRowSize
	}
	b := make([]byte, header, header+stride*len(l.rows))
	copy(b, "PMS2")
	le.PutUint32(b[4:], l.revision)
	le.PutUint16(b[12:], uint16(len(l.rows)-l.films))
	b[18] = triggers[slices.Index(film.Keys, p.Key)][flag(p.Hold)]
	// Bit 4 is reserved for the retired dial swap option.
	b[19] = flag(p.RestoreLast) | flag(p.HalfExit)<<1 | flag(p.HalfHide)<<4 | byte(p.Transparency)<<2 |
		flag(p.LargeText)<<5 | flag(p.TemporaryTune)<<6
	b[20], b[21], b[22] = l.accent, flag(p.English)|flag(l.efc)<<1, byte(p.UpdateMode)
	b[20] |= l.frame << 2
	b[23] = byte(p.HideAfter | p.EffectInfo<<2 | p.OpenPage<<4 | p.BootNotice<<6)
	if header == videoHeader {
		b[19] |= 128
		b[20] |= byte(l.stamp>>8) << 6
		b[25] = byte(l.stamp)
		b[24] = flag(p.SeparateVideo) | flag(p.ExtendedRecording)<<1 | flag(p.OpenGate)<<2 | flag(p.SynchroScan)<<3
		le.PutUint16(b[26:], uint16(p.ShutterHz10))
	}
	for i, r := range l.rows {
		if r.id() == l.active {
			le.PutUint16(b[14:], uint16(i+1))
		}
		if r.id() == l.last {
			le.PutUint16(b[16:], uint16(i+1))
		}
		if p.SeparateVideo {
			if r.id() == l.videoActive {
				le.PutUint16(b[28:], uint16(i+1))
			}
			if r.id() == l.videoLast {
				le.PutUint16(b[30:], uint16(i+1))
			}
		} else if header == videoHeader {
			r.copyGrade()
		}
		b = append(b, r[:stride]...)
	}
	le.PutUint32(b[8:], checksum(b[12:])^l.revision)
	return b
}

func decodeLayout(b []byte, file int) (layout, error) {
	var l layout
	header, stride := layoutHeader, layoutRowSize
	if len(b) >= layoutHeader && b[19]&128 != 0 {
		header, stride = videoHeader, videoRowSize
	}
	n := len(b) - header
	if n < stride || n > stride*limit || n%stride != 0 || string(b[:4]) != "PMS2" || b[18] >= 12 || b[21] > 127 || b[22] > film.OnMenu || b[23]>>2&3 == 3 || b[23]>>6 == 3 {
		return l, ErrInvalid
	}
	count := n / stride
	l.revision = le.Uint32(b[4:])
	l.films = count - int(le.Uint16(b[12:]))
	if l.revision == 0 || int(l.revision%2) != file || l.films < 1 || le.Uint32(b[8:]) != checksum(b[12:])^l.revision {
		return l, ErrInvalid
	}
	l.accent = b[20] & 3
	l.efc = b[21]&2 != 0
	l.frame = (b[20] >> 2) & 15
	if l.frame >= 10 {
		return layout{}, ErrInvalid
	}
	l.prefs = film.Preferences{
		RestoreLast: b[19]&1 != 0, HalfExit: b[19]&2 != 0, HalfHide: b[19]&16 != 0, Transparency: int(b[19] >> 2 & 3),
		LargeText: b[19]&32 != 0, TemporaryTune: b[19]&64 != 0,
		HideAfter: int(b[23] & 3), EffectInfo: int(b[23] >> 2 & 3), OpenPage: int(b[23] >> 4 & 3), BootNotice: int(b[23] >> 6),
		English: b[21]&1 != 0, UpdateMode: int(b[22]),
		ShutterHz10: film.DefaultHz10,
	}
	if header == videoHeader {
		l.stamp = uint16(b[25]) | uint16(b[20]>>6)<<8
		if b[24] > 15 || int(le.Uint16(b[28:])) > count || int(le.Uint16(b[30:])) > count {
			return layout{}, ErrInvalid
		}
		l.prefs.SeparateVideo, l.prefs.ExtendedRecording = b[24]&1 != 0, b[24]&2 != 0
		l.prefs.OpenGate, l.prefs.SynchroScan = b[24]&4 != 0, b[24]&8 != 0
		l.prefs.ShutterHz10 = int(le.Uint16(b[26:]))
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
		var r row
		copy(r[:], b[header+i*stride:header+(i+1)*stride])
		if r.id() == 0 || seen[r.id()] || !r.tune().Valid(int(r[8])+1) {
			return layout{}, ErrInvalid
		}
		if i < l.films && r[9]&4 != 0 || i >= l.films && !film.BodyStyle(r[9]>>3).Valid() {
			return layout{}, ErrInvalid
		}
		seen[r.id()] = true
		l.rows[i] = r
		pos := uint16(i + 1)
		if l.prefs.SeparateVideo {
			grade := film.Tune{Strength: int(r[12]), Warm: int(int8(r[13])), Tint: int(int8(r[14])), Contrast: int(int8(r[15])), Shadows: signed3(r[17]), Highlights: signed3(r[17] >> 3)}
			if !grade.Valid(0) || r[16]&5 != 0 || r[17] > 63 || i >= l.films && !film.BodyStyle(r[16]>>3).Valid() {
				return layout{}, ErrInvalid
			}
			if pos == le.Uint16(b[28:]) {
				l.videoActive = r.id()
			}
			if pos == le.Uint16(b[30:]) {
				l.videoLast = r.id()
			}
		}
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
	if len(c.resources) >= limit {
		return 0, ErrLibraryFull
	}
	if id == 0 || c.resources[id] != nil {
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
