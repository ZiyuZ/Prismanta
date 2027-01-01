package camera

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"sync"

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

// Previews only need the name lookup. Build the reverse index on the
// first actual card read, once the resource IDs are needed.
var stocksByName = sync.OnceValues(func() (map[string]film.Film, error) {
	films, err := film.Library()
	return film.WithAliases(films), err
})

// Film IDs hash the full NLUT. Recognize the previous release on read,
// but always publish the current table on the next confirmed sync.
var previousFilmIDs = map[string]uint32{"GR Positive": 0x09a90f83} // v0.4.1

var stocksByID = sync.OnceValues(func() (map[uint32]film.Film, error) {
	films, err := stocksByName()
	idx := make(map[uint32]film.Film, len(films))
	for _, f := range films {
		idx[resourceID(f.Versions[0].Pack(), true)] = f
		if id, ok := previousFilmIDs[f.Name]; ok {
			idx[id] = f
		}
	}
	return idx, err
})

// Convert the previous card's positional scan selectors before reading a shelf
// or carrying over its independent video grade. Leave snapshot bytes intact.
func (l *layout) compactScans(idx []indexRow) (bool, error) {
	stocks, err := stocksByID()
	if err != nil {
		return false, err
	}
	first := map[byte]uint32{}
	for _, m := range idx {
		if m[4] != 0 && m[5] == 0 && first[m[7]] == 0 {
			first[m[7]] = m.id()
		}
	}
	changed := false
	for i := 0; i < l.films; i++ {
		r := &l.rows[i]
		f, ok := stocks[r.id()]
		if !ok || f.PreviousScan(1) == 1 {
			continue
		}
		if first[f.Family] == resourceID(f.Versions[1].Pack(), true) {
			continue
		}
		changed = true
		for _, at := range []int{9, 16} {
			r[at] = r[at]&7 | byte(f.PreviousScan(int(r[at]>>3))<<3)
		}
	}
	return changed, nil
}

func (p *Plan) HasFilmUpdate(name string) bool {
	if id, ok := previousFilmIDs[name]; ok {
		for _, r := range p.before.layout.rows[:p.before.layout.films] {
			if r.id() == id {
				return true
			}
		}
	}
	return false
}

// The released LUMIX Lab tables changed contents but retain their catalog codes.
func (p *Plan) LUTUpdates() int {
	ids := make(map[uint32]bool)
	for _, v := range p.Local.LUTs {
		if c := v.CreatorLook(); !v.Excluded && c != nil && c.PreviousID != 0 {
			ids[c.PreviousID] = true
		}
	}
	count := 0
	for off := indexHeader; off < len(p.before.index); off += indexRowSize {
		if p.before.index[off+4] == 0 && ids[le.Uint32(p.before.index[off:])] {
			count++
		}
	}
	return count
}

func (l *layout) remapSelection(before, after uint32) {
	for _, id := range []*uint32{&l.active, &l.last, &l.videoActive, &l.videoLast} {
		if *id == before {
			*id = after
		}
	}
}

func (r *row) applyPhoto(p film.Tune, grain int) {
	r[4] = byte(p.Strength)
	if grain > 0 {
		r[8] = byte(grain - 1)
	}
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
	l := layout{revision: old.revision + 1, prefs: s.Preferences, accent: old.accent, efc: old.efc, stamp: old.stamp, frame: old.frame, active: old.active, last: old.last}
	l.videoActive, l.videoLast = old.videoActive, old.videoLast
	if !old.prefs.SeparateVideo {
		l.videoActive, l.videoLast = old.active, old.last
	}
	if l.revision == 0 || !l.prefs.Valid() {
		return c, l, ErrInvalid
	}
	stocks, err := stocksByName()
	if err != nil {
		return c, l, err
	}
	previous := map[uint32]row{}
	for _, r := range old.rows {
		previous[r.id()] = r
	}
	if !slices.ContainsFunc(s.Films, func(e film.Entry) bool { return e.Name == film.PreviousHPS && !e.Excluded }) {
		hps := resourceID(stocks[film.PreviousHPS].Versions[0].Pack(), true)
		if legacy, ok := previous[hps]; ok {
			hp := resourceID(stocks[film.HP5].Versions[0].Pack(), true)
			l.remapSelection(hps, hp)
			if _, exists := previous[hp]; !exists {
				previous[hp] = legacy
			}
		}
	}
	for _, e := range s.Films {
		if e.Excluded {
			continue
		}
		f, ok := stocks[e.Name]
		if !ok || !f.Valid(e) || e.Version > 31 {
			return c, l, ErrInvalid
		}
		id, err := c.add(f.Versions[0], byte(f.Category), f.Family, 0)
		if err != nil {
			return c, l, err
		}
		f = f.ForScans(e.Version, int(previous[id][16]>>3))
		for _, scan := range f.Versions[1:] {
			if _, err = c.add(scan, 0, f.Family, 0); err != nil {
				return c, l, err
			}
		}
		// Preserve camera texture settings and any grain that was not overridden.
		r, exists := previous[id]
		if before, ok := previousFilmIDs[f.Name]; ok && !exists {
			r, exists = previous[before]
			if exists {
				l.remapSelection(before, id)
			}
		}
		le.PutUint32(r[:], id)
		p := e.Tune
		r.applyPhoto(p, e.Grain)
		r[5], r[6], r[7] = byte(p.Warm), byte(p.Tint), byte(p.Contrast)
		r[9] = byte(e.Version<<3) | flag(e.Favorite) | flag(e.Version != 0 || p != f.Default || r[8] != 0 || r[10]&0xc0 != 0 || r[11] != 0)<<1
		if l.prefs.SeparateVideo && (!exists || !old.prefs.SeparateVideo || int(r[16]>>3) >= len(f.Versions)) {
			r.copyGrade()
		}
		l.rows = append(l.rows, r)
	}
	l.films = len(l.rows)
	if l.films == 0 {
		return c, l, ErrInvalid
	}
	for _, v := range s.LUTs {
		if v.Excluded {
			continue
		}
		if !v.BodyStyle.Valid() || !v.Tune().Valid(v.Grain) {
			return c, l, ErrInvalid
		}
		rec, group := v.CameraRecord()
		id, err := c.add(rec, group, 0, 0)
		if err != nil {
			return c, l, err
		}
		r := previous[id]
		// Preserve both selections and the independent video grade after a refit.
		if look := v.CreatorLook(); r.id() == 0 && look != nil && look.PreviousID != 0 {
			r = previous[look.PreviousID]
			l.remapSelection(look.PreviousID, id)
		}
		// A change of input changes the NLUT ID, but keeps the selection.
		if r.id() == 0 {
			otherInput := v
			otherInput.VLog = !v.VLog
			other, _ := otherInput.CameraRecord()
			before := resourceID(other.Pack(), false)
			r = previous[before]
			l.remapSelection(before, id)
		}
		newGrade := r.id() == 0 || !old.prefs.SeparateVideo
		le.PutUint32(r[:], id)
		r.applyPhoto(v.Tune(), v.Grain)
		// LUTs use the film scan bits for the user-selected Photo Style.
		r[9] = byte(v.BodyStyle)<<3 | r[9]&2 | flag(!v.Quick)<<2 | flag(v.Strength != 100 || r[8] != 0 || r[10] != 0 || r[11] != 0)<<1
		if l.prefs.SeparateVideo && newGrade {
			r.copyGrade()
		}
		l.rows = append(l.rows, r)
	}
	c.finish()
	return c, l, nil
}

func signed3(b byte) int { return (int(b&7) ^ 4) - 4 }

// Import the camera's order, variants and preferences. Keep locally
// available, unselected films and LUTs in the editor.
func readShelf(local film.Shelf, idx []indexRow, l layout, read func(uint32) ([]byte, error)) (film.Shelf, error) {
	s := film.Shelf{Preferences: l.prefs, CompactScans: true}
	stocks, err := stocksByID()
	if err != nil {
		return s, err
	}
	type lutInput struct {
		pos int
		log bool
	}
	known := map[uint32]lutInput{}
	for i, v := range local.LUTs {
		if look := v.CreatorLook(); look != nil && look.PreviousID != 0 {
			known[look.PreviousID] = lutInput{i, look.Style == "VLOG"}
		}
		for _, log := range []bool{false, true} {
			v.VLog = log
			r, _ := v.CameraRecord()
			known[resourceID(r.Pack(), false)] = lutInput{i, log}
		}
	}
	meta := map[uint32]indexRow{}
	for _, r := range idx {
		meta[r.id()] = r
	}
	used := map[int]bool{}
	listed := map[uint32]bool{}
	selected := map[string]bool{}
	add := func(id uint32, photo row) error {
		if listed[id] {
			return ErrInvalid
		}
		listed[id] = true
		var v film.LUT
		if input, ok := known[id]; ok {
			if used[input.pos] {
				return ErrInvalid
			}
			used[input.pos] = true
			v = local.LUTs[input.pos]
			v.VLog = input.log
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
				if x.SameLook(v) {
					used[i] = true
				}
			}
		}
		p := photo.tune()
		v.BodyStyle = film.BodyStyle(photo[9] >> 3)
		v.Excluded = false
		v.Quick, v.Strength = photo[9]&4 == 0, p.Strength
		v.Shadows, v.Highlights = p.Shadows, p.Highlights
		v.Diffusion, v.Halation = p.Diffusion, p.Halation
		if v.Grain != 0 || photo[8] != 0 {
			v.Grain = int(photo[8]) + 1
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
			if err := add(r.id(), r); err != nil {
				return s, err
			}
			continue
		}
		f, ok := stocks[r.id()]
		if !ok || m[7] != f.Family || m[5] == 0 || selected[f.Name] {
			return s, ErrInvalid
		}
		e := f.Initial()
		e.Excluded = false
		if r[8] != 0 {
			e.Grain = int(r[8]) + 1
		}
		e.Favorite = r[9]&1 != 0
		e.Version = int(r[9] >> 3)
		e.Tune = r.tune()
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
			if input, ok := known[m.id()]; ok && used[input.pos] {
				continue
			}
			if err := add(m.id(), row{4: 100, 9: 4}); err != nil {
				return s, err
			}
		}
	}
	for _, e := range local.Films {
		if !selected[e.Name] {
			e.Excluded, e.Favorite = true, false
			s.Films = append(s.Films, e)
		}
	}
	for i, v := range local.LUTs {
		if !used[i] {
			v.Excluded, v.Quick = true, false
			s.LUTs = append(s.LUTs, v)
		}
	}
	if s.LUTs == nil {
		s.LUTs = []film.LUT{}
	}
	unique, err := film.NewLUTs(nil, s.LUTs)
	if err != nil || len(unique) != len(s.LUTs) {
		return s, ErrInvalid
	}
	return s, nil
}
