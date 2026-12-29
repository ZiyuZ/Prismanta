package camera

import (
	"slices"

	"github.com/ZiyuZ/Prismanta/studio/film"
)

// Preview builds the same PMS2 card as a deployment, entirely in memory.
// Include the item under the pointer even if excluded from the camera shelf.
func Preview(s film.Shelf, stock string, lut int) (map[string][]byte, int, error) {
	chosen := -1
	n := 0
	for i, v := range s.Films {
		if v.Name == stock {
			chosen = n
			if v.Excluded {
				s.Films = slices.Clone(s.Films)
				s.Films[i].Excluded = false
			}
		}
		if !s.Films[i].Excluded {
			n++
		}
	}
	if lut >= 0 && lut < len(s.LUTs) {
		chosen = n + film.Included(s.LUTs[:lut])
		if s.LUTs[lut].Excluded {
			s.LUTs = slices.Clone(s.LUTs)
			s.LUTs[lut].Excluded = false
		}
	}
	c, l, err := build(s, layout{})
	if err != nil {
		return nil, 0, err
	}
	if chosen >= 0 {
		l.prefs.RestoreLast = true
		l.active = l.rows[chosen].id()
		l.last = l.active
		l.videoActive, l.videoLast = l.active, l.active
	}
	files := make(map[string][]byte, len(c.resources)+3)
	for _, f := range c.initialFiles(l.encode()) {
		files[f.name] = f.data
	}
	return files, chosen, nil
}
