package film

import "slices"

// v0.6.1 stored scan positions, not names. Each affected family lost
// its first alternate. The 400 NC + look still exists under 160 NC.
// An existing selection keeps that exact grid at the end of the list.
func (f Film) PreviousScan(n int) int {
	switch f.Family {
	case 20, 25, 26, 27, 71, 76, 89, 91:
		if f.Family == 27 && n == 1 {
			return 3
		}
		if n > 0 && n <= len(f.ForScans(0, 0).Versions) {
			return n - 1
		}
	}
	return n
}

const PreviousHPS = "Ilford HPS 800"
const HP5 = "HP5 Plus 400"

// Aliases are only for reading existing user choices. They share the
// surviving table and are never part of a new library.
func WithAliases(films []Film) map[string]Film {
	byName := make(map[string]Film, len(films)+1)
	for _, f := range films {
		byName[f.Name] = f
	}
	if hp, ok := byName[HP5]; ok {
		r := hp.Versions[0]
		r.Name = PreviousHPS
		byName[PreviousHPS] = Film{Name: PreviousHPS, Brand: hp.Brand, ISO: "800", Family: 74, Category: hp.Category, Default: hp.Default, Versions: []Record{r}}
	}
	if f, ok := byName["Kodak Portra 400 NC"]; ok {
		r := byName["Kodak Portra 160 NC"].Versions[1]
		r.Name = "Portra 400 NC +"
		f.Versions = append(f.Versions, r)
		byName[f.Name] = f
	}
	return byName
}

func (f Film) ForScans(photo, video int) Film {
	if f.Family == 27 && photo != 3 && video != 3 {
		f.Versions = f.Versions[:3]
	}
	return f
}

// When both slots carry distinct edits, keep the old user's second slot.
// Never replace a tuned HP5 with an unrelated set of adjustments.
func MergeHPS(entries []Entry) []Entry {
	hps := slices.IndexFunc(entries, func(e Entry) bool { return e.Name == PreviousHPS })
	if hps < 0 {
		return entries
	}
	hp := slices.IndexFunc(entries, func(e Entry) bool { return e.Name == HP5 })
	if hp < 0 {
		entries[hps].Name = HP5
		return entries
	}
	a, b := entries[hp], entries[hps]
	if b.Tune != a.Tune || b.Grain != a.Grain || a.Version != 0 {
		// An unused default slot has no independent edits to preserve.
		unused := func(e Entry) bool {
			return e.Excluded && e.Version == 0 && e.Tune == (Tune{Strength: 100}) && e.Grain == 0
		}
		switch {
		case unused(a):
			entries[hps].Name = HP5
			return slices.Delete(entries, hp, hp+1)
		case !unused(b):
			return entries
		}
	}
	entries[hp].Excluded = a.Excluded && b.Excluded
	entries[hp].Favorite = a.Favorite || b.Favorite
	return slices.Delete(entries, hps, hps+1)
}
