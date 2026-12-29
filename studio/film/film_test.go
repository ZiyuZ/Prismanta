package film

import (
	"context"
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"testing"
)

func TestCatalog(t *testing.T) {
	films, err := Library()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	scans := 0
	for _, f := range films {
		if seen[f.Name] || f.Category < 1 || f.Category > 7 || !f.Valid(f.Initial()) {
			t.Fatalf("invalid stock %s", f.Name)
		}
		seen[f.Name] = true
		scans += len(f.Versions) - 1
	}
	if len(films) != 98 || scans != 213 || films[0].Name != "Classic Neg" || films[1].Name != "Portra 400" || len(films[1].Versions) != 4 {
		t.Fatalf("unexpected catalog: %d films, %d scans", len(films), scans)
	}
}

func TestDefaultMenu(t *testing.T) {
	films, err := Library()
	if err != nil {
		t.Fatal(err)
	}
	var all, featured [8]int
	used := map[string]string{}
	for _, f := range films {
		all[f.Category]++
		if f.Featured {
			featured[f.Category]++
		}
		for _, r := range f.Versions {
			used[string(r.table)] = f.Name
		}
	}
	if all != [8]int{0, 28, 18, 9, 22, 13, 0, 8} || featured != [8]int{0, 12, 7, 6, 10, 6, 0, 5} || films[0].Category != 1 {
		t.Fatalf("film groups: all %v, featured %v, Classic Neg %d", all, featured, films[0].Category)
	}
	list, err := AllLUTs.LUTs()
	if err != nil {
		t.Fatal(err)
	}
	groups := map[LUTCategory]int{}
	for i, v := range list {
		r, group := v.CameraRecord()
		if len(r.table) != tableBytes || slices.Max(r.table) > 63 || v.Quick != (i < QuickCount) {
			t.Fatalf("invalid default LUT %s", v.Name)
		}
		if from := used[v.key()]; from != "" {
			t.Fatalf("%s duplicates %s", v.Name, from)
		}
		used[v.key()] = v.Name
		groups[LUTCategory(group)]++
		if v.Base == "VLOG" && (!v.Adapted() || v.DefaultStyle() != StyleVLog || r.base != 3 || r.group != 0x8b) {
			t.Fatalf("incorrect V-Log L tag or input on %s", v.Name)
		}
		v.VLog = true
		if log, c := v.CameraRecord(); c != group || log.group != 0x8b {
			t.Fatalf("V-Log changed group for %s", v.Name)
		}
	}
	if len(list) == 0 || QuickCount != 6 {
		t.Fatalf("got %d LUTs, %d quick", len(list), QuickCount)
	}
	for _, group := range []LUTCategory{Everyday, Portrait, Landscape, Night, Cinematic, Creative, Mono} {
		if groups[group] == 0 {
			t.Fatalf("LUT groups: %v", groups)
		}
	}
	if !StyleCustom.Manual() || (LUT{Base: "CUST"}).Adapted() {
		t.Fatal("custom photo style must remain manual")
	}
}

func TestInterpolation(t *testing.T) {
	identity := Record{table: grid(nil)}
	for _, rgb := range [][3]int{{128, 128, 128}, {210, 140, 80}, {255, 255, 255}, {0, 0, 0}} {
		r, g, b := identity.sample(rgb[0], rgb[1], rgb[2])
		for i, ch := range []int{r, g, b} {
			if d := ch - rgb[i]; d < -3 || d > 3 {
				t.Fatalf("identity %v gives %d %d %d", rgb, r, g, b)
			}
		}
	}
	for i, v := range []int{0, 32, 64, 96, 128, 160, 192, 224, 255} {
		idx, weight := cell(v)
		if idx*256+weight != i*256 || decode(int(encode(v))*256) != v {
			t.Fatal(v)
		}
	}
}

func TestPreview(t *testing.T) {
	films, err := Library()
	if err != nil {
		t.Fatal(err)
	}
	src := image.NewRGBA(image.Rect(0, 0, 1, 1))
	warm := color.RGBA{210, 140, 80, 255}
	src.SetRGBA(0, 0, warm)
	f := films[3]
	rec := f.Versions[0]
	if f.Name != "Acros 100" {
		t.Fatal(f.Name)
	}
	res, err := rec.Render(t.Context(), src, f.Default)
	if err != nil {
		t.Fatal(err)
	}
	c := res.RGBAAt(0, 0)
	if c.R != c.G || c.G != c.B || c.A != 255 {
		t.Fatal(c)
	}
	bypass, err := rec.Render(t.Context(), src, Tune{Contrast: 20, Warm: 12})
	if err != nil || bypass.RGBAAt(0, 0) != warm {
		t.Fatal("zero strength should bypass all tuning")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := rec.Render(ctx, src, f.Default); !errors.Is(err, context.Canceled) {
		t.Fatal("obsolete preview not cancelled")
	}
}

func TestRejectInvalidShelf(t *testing.T) {
	films, err := Library()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "shelf.json")
	e := films[0].Initial()
	for _, items := range [][]Entry{{e, e}, {{Name: e.Name, Version: 99}}, {{Name: e.Name, Tune: Tune{Warm: 13}}}} {
		if err := Save(path, Shelf{Films: items, Preferences: DefaultPreferences(false)}); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path, films, false); err == nil {
			t.Fatal("invalid shelf accepted")
		}
	}
}
