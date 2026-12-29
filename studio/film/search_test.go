package film

import "testing"

func TestFilmSearch(t *testing.T) {
	films, err := Library()
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]Film, len(films))
	for _, f := range films {
		byName[f.Name] = f
	}
	for _, tc := range []struct {
		name, query string
		want        bool
	}{
		{"Classic Neg", "NC", true},
		{"Classic Neg", " cn ", true},
		{"Classic Neg", "neg fuji", true},
		{"Classic Neg", "富士 经典负片", true},
		{"Classic Neg", "classic-negative", true},
		{"Classic Chrome", "NC", false},
		{"Classic Chrome", "cc", true},
		{"Classic Chrome", "X-T3 Chrome", true},
		{"Fortia SP 50", "Fujichrome Fortia", true},
		{"Fortia SP 50", "富士 SP50", true},
		{"Fortia SP 50", "Forte Chrome", false},
		{"ColorPlus 200", "柯达 color plus", true},
		{"Kodak E100G", "Ektachrome 100 G", true},
		{"Vision3 250D", "5207", true},
		{"Acros 100", "Neopan", true},
		{"Kodak Portra 160 NC", "nc", true},
		{"Kodak Portra 400 NC", "NC", true},
		{"Portra 400", "p400", true},
		{"Portra 400", "400 柯达", true},
		{"Portra 400", "NC", false},
		{"Tri-X 400", "trix400", true},
		{"Tri-X 400", "    ", true},
	} {
		if f, ok := byName[tc.name]; !ok || f.Matches(tc.query) != tc.want {
			t.Errorf("%s search %q, want %v", tc.name, tc.query, tc.want)
		}
	}
}
