package camera

import (
	"bytes"
	"errors"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/film"
)

// Use the full catalog: the camera may omit unpinned defaults from USER*.DAT.
// Only an exact previous release ID is eligible, never a matching display name.
func catalogUpdates(idx []indexRow) (map[uint32]film.Record, error) {
	items, err := film.Community()
	if err != nil {
		return nil, err
	}
	ids := make(map[uint32]bool, len(idx))
	for _, m := range idx {
		if m[4] == 0 {
			ids[m.id()] = true
		}
	}
	updates := make(map[uint32]film.Record)
	for _, item := range items {
		if ids[item.PreviousID] {
			rec, _ := item.LUT().CameraRecord()
			updates[item.PreviousID] = rec
		}
	}
	return updates, nil
}

func (d *Deployment) LUTUpdates() int { return len(d.updates) }

// Change only resource references. Selection positions, grade bytes (including
// separate video grades), and camera-only preferences stay byte-for-byte intact.
func (d *Deployment) refreshLUTs(dir *os.Root) (catalog, []cardFile, []byte, error) {
	s := d.prior
	var c catalog
	idx, err := decodeIndex(s.index)
	if err != nil {
		return c, nil, nil, err
	}
	sw, err := read(dir, "SWATCH.PMI", 12+10*len(idx))
	if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrInvalid) {
		return c, nil, nil, err
	}
	valid := len(sw) == 12+10*len(idx) && string(sw[:4]) == "PMW1" && bytes.Equal(sw[4:8], s.index[8:12]) && le.Uint32(sw[8:]) == checksum(sw[12:])
	c = catalog{make([]byte, indexHeader), make([]byte, 12), make(map[uint32][]byte)}
	swatches := make(map[uint32][10]byte, len(d.updates))
	remap := make(map[uint32]uint32, len(d.updates))
	for old, rec := range d.updates {
		data := rec.Pack()
		id := resourceID(data, false)
		if id == 0 || c.resources[id] != nil {
			return c, nil, nil, ErrInvalid
		}
		c.resources[id] = data
		remap[old] = id
		swatches[id] = rec.Swatch()
	}
	// The transition index appends old IDs after their replacements.
	// On retry, collapse those pairs at their first position.
	seen := make(map[uint32]bool, len(idx))
	for i, m := range idx {
		var colors [10]byte
		if id, ok := remap[m.id()]; ok {
			le.PutUint32(m[:], id)
		}
		if seen[m.id()] {
			continue
		}
		seen[m.id()] = true
		if replacement, ok := swatches[m.id()]; ok {
			if m[4] != 0 {
				return c, nil, nil, ErrInvalid
			}
			colors = replacement
		} else if valid {
			copy(colors[:], sw[12+10*i:])
		} else if m[4] == 0 {
			data, err := read(dir, lutName(m.id()), 2220)
			if err != nil {
				return c, nil, nil, err
			}
			if resourceID(data, false) != m.id() {
				return c, nil, nil, ErrInvalid
			}
			v, err := film.CameraLUT(data)
			if err != nil {
				return c, nil, nil, err
			}
			colors = v.Record().Swatch()
		}
		c.index = append(c.index, m[:]...)
		c.swatches = append(c.swatches, colors[:]...)
	}
	c.finish()
	settings := bytes.Clone(s.settings)
	header, stride := layoutHeader, layoutRowSize
	if settings[19]&128 != 0 {
		header, stride = videoHeader, videoRowSize
	}
	for i := header + s.layout.films*stride; i < len(settings); i += stride {
		if id, ok := remap[le.Uint32(settings[i:])]; ok {
			le.PutUint32(settings[i:], id)
		}
	}
	l := s.layout
	l.revision++
	le.PutUint32(settings[4:], l.revision)
	le.PutUint32(settings[8:], checksum(settings[12:])^l.revision)
	if _, err := decodeLayout(settings, int(l.revision%2)); err != nil {
		return c, nil, nil, err
	}
	revision, err := c.deploymentRevisions(s.index, l, settings)
	return c, revision, settings, err
}
