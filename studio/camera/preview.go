package camera

import "github.com/ZiyuZ/Prismanta/studio/film"

// Preview builds the same PMS2 card as a deployment, entirely in memory.
// Include the item under the pointer even if excluded from the camera shelf.
func Preview(s film.Shelf, stock string, lut int) (map[string][]byte, int, error) {
	chosen := -1
	n := 0
	s.Films = append([]film.Entry(nil), s.Films...)
	for i, v := range s.Films {
		if v.Name == stock {
			chosen = n
			s.Films[i].Excluded = false
		}
		if !s.Films[i].Excluded {
			n++
		}
	}
	if lut >= 0 && lut < len(s.LUTs) {
		chosen = n + lut
	}
	c, l, err := build(s, layout{})
	if err != nil {
		return nil, 0, err
	}
	if chosen >= 0 {
		l.prefs.RestoreLast = true
		l.active = l.rows[chosen].id()
		l.last = l.active
	}
	files := map[string][]byte{"INDEX.PMI": c.index, "SWATCH.PMI": c.swatches, "USER1.DAT": l.encode()}
	for id, b := range c.resources {
		files[lutName(id)] = b
	}
	return files, chosen, nil
}
