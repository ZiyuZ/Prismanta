package camera

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/ZiyuZ/Prismanta/studio/film"
)

// Ignore changes to active/last and the revision when comparing a new
// session. During a write the entire captured revision must still match.
func stamp(v Volume, idx, settings []byte) string {
	h := sha256.New()
	h.Write(idx)
	h.Write(settings[12:14])
	h.Write(settings[18:])
	return fmt.Sprintf("%08x-%x", v.Serial, h.Sum(nil))
}

func applyPhoto(r *row, p film.Tune) {
	r[10] = r[10]&0xc0 | byte(p.Shadows)&7 | (byte(p.Highlights)&7)<<3
	if p.Diffusion > 0 {
		r[10] = r[10]&63 | byte(p.Diffusion-1)<<6
	}
	if p.Halation > 0 {
		r[11] = byte(p.Halation - 1)
	}
}
func override(n byte) int {
	if n == 0 {
		return 0
	}
	return int(n) + 1
}
func build(s film.Shelf, old layout) (catalog, layout, error) {
	c := catalog{make([]byte, 12), make([]byte, 12), map[uint32][]byte{}}
	l := layout{revision: old.revision + 1, prefs: s.Preferences, accent: old.accent, active: old.active, last: old.last}
	if l.revision == 0 || !slices.Contains(film.Keys, l.prefs.Key) || l.prefs.UpdateMode < 0 || l.prefs.UpdateMode > 2 {
		return c, l, ErrInvalid
	}
	library, err := film.Library()
	if err != nil {
		return c, l, err
	}
	stocks := map[string]film.Film{}
	for _, f := range library {
		stocks[f.Name] = f
	}
	previous := map[uint32]row{}
	for _, r := range old.rows {
		previous[r.id()] = r
	}
	for _, e := range s.Films {
		if e.Excluded {
			continue
		}
		f, ok := stocks[e.Name]
		if !ok || !f.Valid(e) || e.Version > 31 {
			return c, l, ErrInvalid
		}
		defaults := f.Grain | (byte(f.Default.Warm)&7)<<2 | (byte(f.Default.Tint)&7)<<5
		id, err := c.add(f.Versions[0], byte(f.Category), f.Family, defaults)
		if err != nil {
			return c, l, err
		}
		for _, scan := range f.Versions[1:] {
			if _, err = c.add(scan, 0, f.Family, defaults&0xfc); err != nil {
				return c, l, err
			}
		}
		// Preserve camera texture settings and any grain that was not overridden.
		r, exists := previous[id]
		if !exists {
			r[8] = f.Grain
		}
		le.PutUint32(r[:], id)
		if e.Grain > 0 {
			r[8] = byte(e.Grain - 1)
		}
		p := e.Tune
		r[4], r[5], r[6], r[7] = byte(p.Strength), byte(p.Warm), byte(p.Tint), byte(p.Contrast)
		r[9] = byte(e.Version<<3) | flag(e.Version != 0 || p != f.Default || r[8] != f.Grain || r[10]&0xc0 != 0 || r[11] != 0)<<1
		applyPhoto(&r, p)
		l.rows = append(l.rows, r)
	}
	l.films = len(l.rows)
	if l.films == 0 {
		return c, l, ErrInvalid
	}
	for _, v := range s.LUTs {
		rec, group := v.CameraRecord()
		id, err := c.add(rec, group, 0, 0)
		if err != nil {
			return c, l, err
		}
		r := previous[id]
		// A change of input changes the NLUT ID, but keeps the selection.
		if r.id() == 0 {
			v.VLog = !v.VLog
			other, _ := v.CameraRecord()
			before := resourceID(other.Pack(), false)
			r = previous[before]
			if l.active == before {
				l.active = id
			}
			if l.last == before {
				l.last = id
			}
		}
		le.PutUint32(r[:], id)
		if !v.ValidPhoto() || v.Grain < 0 || v.Grain > 4 {
			return c, l, ErrInvalid
		}
		if v.Grain > 0 {
			r[8] = byte(v.Grain - 1)
		}
		applyPhoto(&r, v.Tune())
		r[4] = byte(v.Strength)
		r[9] = r[9]&2 | flag(!v.Quick)<<2 | flag(v.Strength != 100 || r[8] != 0 || r[10] != 0 || r[11] != 0)<<1
		l.rows = append(l.rows, r)
	}
	c.finish()
	return c, l, nil
}

func signed3(b byte) int { return (int(b&7) ^ 4) - 4 }

// Import the camera's order, variants and preferences. Keep locally
// available, unselected films and LUTs in the editor.
func readShelf(local film.Shelf, idx []indexRow, l layout, read func(uint32) ([]byte, error)) (film.Shelf, error) {
	s := film.Shelf{Preferences: l.prefs}
	films, err := film.Library()
	if err != nil {
		return s, err
	}
	stocks := map[uint32]film.Film{}
	for _, f := range films {
		stocks[resourceID(f.Versions[0].Pack(), true)] = f
	}
	known := map[uint32]int{}
	for i, v := range local.LUTs {
		for _, log := range []bool{false, true} {
			v.VLog = log
			r, _ := v.CameraRecord()
			known[resourceID(r.Pack(), false)] = i
		}
	}
	meta := map[uint32]indexRow{}
	for _, r := range idx {
		meta[r.id()] = r
	}
	used := map[int]bool{}
	listed := map[uint32]bool{}
	selected := map[string]bool{}
	add := func(id uint32, quick bool, strength, grain int, photo row) error {
		if listed[id] {
			return ErrInvalid
		}
		listed[id] = true
		var v film.LUT
		if i, ok := known[id]; ok {
			if used[i] {
				return ErrInvalid
			}
			used[i] = true
			v = local.LUTs[i]
			rec, _ := v.CameraRecord()
			if resourceID(rec.Pack(), false) != id {
				v.VLog = !v.VLog
			}
		} else {
			data, err := read(id)
			if err != nil {
				return err
			}
			if resourceID(data, false) != id {
				return ErrInvalid
			}
			v, err = film.CameraLUT(data)
			if err != nil {
				return err
			}
			for i, x := range local.LUTs {
				if x.Custom != nil && bytes.Equal(x.Custom.Table, v.Custom.Table) {
					used[i] = true
				}
			}
		}
		v.Quick, v.Strength = quick, strength
		v.Shadows, v.Highlights = signed3(photo[10]), signed3(photo[10]>>3)
		v.Diffusion, v.Halation = override(photo[10]>>6), override(photo[11])
		if v.Grain != 0 || grain != 0 {
			v.Grain = grain + 1
		}
		s.LUTs = append(s.LUTs, v)
		return nil
	}
	for i, r := range l.rows {
		m, ok := meta[r.id()]
		if !ok || (m[4] != 0) != (i < l.films) {
			return s, ErrInvalid
		}
		if i >= l.films {
			if err := add(r.id(), r[9]&4 == 0, int(r[4]), int(r[8]), r); err != nil {
				return s, err
			}
			continue
		}
		f, ok := stocks[r.id()]
		if !ok || m[7] != f.Family || m[5] == 0 {
			return s, ErrInvalid
		}
		e := f.Initial()
		e.Excluded = false
		if r[8] != f.Grain {
			e.Grain = int(r[8]) + 1
		}
		e.Version = int(r[9] >> 3)
		e.Tune = film.Tune{Diffusion: override(r[10] >> 6), Halation: override(r[11]), Strength: int(r[4]), Warm: int(int8(r[5])), Tint: int(int8(r[6])), Contrast: int(int8(r[7])), Shadows: signed3(r[10]), Highlights: signed3(r[10] >> 3)}
		if !f.Valid(e) {
			return s, ErrInvalid
		}
		selected[e.Name] = true
		s.Films = append(s.Films, e)
	}
	for _, m := range idx {
		if m[4] == 0 && !listed[m.id()] {
			// An interrupted input change can leave both IDs in the
			// transition index. Prefer the one in the current layout.
			if i, ok := known[m.id()]; ok && used[i] {
				continue
			}
			if err := add(m.id(), false, 100, 0, row{}); err != nil {
				return s, err
			}
		}
	}
	for _, e := range local.Films {
		if !selected[e.Name] {
			e.Excluded = true
			s.Films = append(s.Films, e)
		}
	}
	for i, v := range local.LUTs {
		if !used[i] {
			v.Quick = false
			s.LUTs = append(s.LUTs, v)
		}
	}
	unique, err := film.NewLUTs(nil, s.LUTs)
	if err != nil || len(unique) != len(s.LUTs) {
		return s, ErrInvalid
	}
	return s, nil
}
