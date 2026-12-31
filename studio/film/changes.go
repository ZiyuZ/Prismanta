package film

// Position is one-based in the selected list, or zero for an absent item.
type SyncItem struct {
	Name                     string
	Position, Version, Grain int
	BodyStyle                BodyStyle
	Quick                    bool
	Tune                     Tune
}

type ResourceChange struct {
	Camera, Local  SyncItem
	LUT, Reordered bool
}

// The camera decoder uses zero for the stock grain and disabled effects.
// Resolve these defaults when comparing an explicit Studio override.
func (c *SyncItem) resolveDefaults(local SyncItem, lut bool) {
	if local.Tune.Diffusion != 0 && c.Tune.Diffusion == 0 {
		c.Tune.Diffusion = 1
	}
	if local.Tune.Halation != 0 && c.Tune.Halation == 0 {
		c.Tune.Halation = 1
	}
	if local.Grain == 0 || c.Grain != 0 {
		return
	}
	c.Grain = 1
	if !lut {
		for _, f := range catalog {
			if f.Name == c.Name {
				c.Grain += int(f.Grain)
				break
			}
		}
	}
}

// Compare the resources visible on the camera. A read shelf also contains
// excluded Studio items, and LUT names alone do not identify a look.
func ResourceChanges(camera, local Shelf) []ResourceChange {
	var changes []ResourceChange
	for _, lut := range []bool{false, true} {
		before, left := camera.syncItems(lut)
		after, right := local.syncItems(lut)
		// Compare the relative order of shared items so inserting or
		// removing one does not report a move for everything after it.
		var shared []string
		for _, id := range after {
			if _, ok := left[id]; ok {
				shared = append(shared, id)
			}
		}
		for _, id := range before {
			a, b := left[id], right[id]
			if b.Position == 0 {
				changes = append(changes, ResourceChange{Camera: a, LUT: lut})
				continue
			}
			moved := shared[0] != id && a.Position != b.Position
			shared = shared[1:]
			a.resolveDefaults(b, lut)
			if moved || a.Name != b.Name || a.Version != b.Version || a.Grain != b.Grain || a.Tune != b.Tune || a.Quick != b.Quick || a.BodyStyle != b.BodyStyle {
				changes = append(changes, ResourceChange{Camera: a, Local: b, LUT: lut, Reordered: moved})
			}
		}
		for _, id := range after {
			if _, ok := left[id]; !ok {
				changes = append(changes, ResourceChange{Local: right[id], LUT: lut})
			}
		}
	}
	return changes
}

func (s Shelf) syncItems(lut bool) ([]string, map[string]SyncItem) {
	var order []string
	items := map[string]SyncItem{}
	if lut {
		for _, v := range s.LUTs {
			if !v.Excluded {
				id := v.key()
				order = append(order, id)
				items[id] = SyncItem{Name: v.Name, Position: len(order), Quick: v.Quick, BodyStyle: v.BodyStyle, Grain: v.Grain, Tune: v.Tune()}
			}
		}
	} else {
		for _, e := range s.Films {
			if !e.Excluded {
				order = append(order, e.Name)
				items[e.Name] = SyncItem{Name: e.Name, Position: len(order), Quick: e.Favorite, Version: e.Version, Grain: e.Grain, Tune: e.Tune}
			}
		}
	}
	return order, items
}
