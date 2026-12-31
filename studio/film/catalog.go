package film

// The first six featured stocks are the initial bookmarks. Catalog IDs stay fixed.
const defaultFilmFavorites = 6

var featured = [...]int{
	0, 2, 1, 5, 98, 18, // Classic Neg, Portra, Classic Chrome, Gold, Fortia, Acros
	13, 10,
	14, 21, 22, 23, 4, 7, 19, 83, 88,
	3, 29, 6, 8, 34, 42, // Portra 160/800, UltraMax, Superia, Reala, ProNeg Hi
	11, 12, 46, 52, // Provia, Kodachrome, Astia, E100VS
	15, 16, 17, 59, // CineStill 50D, Vision3, Eterna
	20, 64, 63, 69, 70, 71, 74, // HP5, T-Max, Delta, FP4, XP2
	84, 90, 94, 93, // FP-3000B, 690, PX-70, PX-680
	41, 48, 67, 96, 97, // redscale, cross process, infrared, sepia
}

// The pack stores the main records in catalog order, then each stock's
// alternate scans in the same order. Display order never changes these IDs.
type stock struct {
	Name, Brand, ISO     string
	Category, Warm, Tint int
	Grain                byte
	Scans                int
}

var catalog = [...]stock{
	{"Classic Neg", "FUJIFILM", "400", 1, 1, -1, 1, 0},
	{"Classic Chrome", "FUJIFILM", "200", 2, -1, 0, 1, 0},
	{"Portra 400", "KODAK", "400", 1, 2, -1, 1, 3},
	{"Portra 160", "KODAK", "160", 1, 1, -1, 0, 3},
	{"Ektar 100", "KODAK", "100", 1, 1, 0, 0, 1},
	{"Gold 200", "KODAK", "200", 1, 3, 0, 1, 0},
	{"UltraMax 400", "KODAK", "400", 1, 2, 0, 2, 0},
	{"Pro 400H", "FUJIFILM", "400", 1, -1, 1, 1, 3},
	{"Superia 400", "FUJIFILM", "400", 1, -1, 1, 2, 3},
	{"Vista 200", "AGFA", "200", 1, 1, 0, 1, 0},
	{"Velvia 50", "FUJIFILM", "50", 2, 0, -1, 0, 1},
	{"Provia 100F", "FUJIFILM", "100", 2, 0, 0, 0, 2},
	{"Kodachrome 64", "KODAK", "64", 2, 2, -1, 1, 1},
	{"Vision 2383", "KODAK", "500", 3, 1, 0, 1, 2},
	{"CineStill 800T", "CINESTILL", "800", 3, -3, -1, 2, 0},
	{"CineStill 50D", "CINESTILL", "50", 3, 1, 0, 0, 0},
	{"Vision3 250D", "KODAK", "250", 3, 1, 0, 1, 0},
	{"Eterna 250D", "FUJIFILM", "250", 3, -1, 0, 1, 0},
	{"Acros 100", "FUJIFILM", "100", 4, 0, 0, 1, 4},
	{"Tri-X 400", "KODAK", "400", 4, 0, 0, 3, 5},
	{"HP5 Plus 400", "ILFORD", "400", 4, 0, 0, 2, 4},
	{"GR Positive", "RICOH", "", 2, 0, 0, 0, 0},
	{"GR Negative", "RICOH", "", 1, 1, -1, 0, 0},
	{"GR Hi-Contrast B&W", "RICOH", "", 4, 0, 0, 0, 0},
	{"Kodak Portra 160 NC", "KODAK", "160", 1, 2, -1, 1, 4},
	{"Kodak Portra 160 VC", "KODAK", "160", 1, 2, -1, 1, 4},
	{"Kodak Portra 400 NC", "KODAK", "400", 1, 2, -1, 1, 3},
	{"Kodak Portra 400 VC", "KODAK", "400", 1, 2, -1, 1, 3},
	{"Kodak Portra 400 UC", "KODAK", "400", 1, 2, -1, 1, 3},
	{"Kodak Portra 800", "KODAK", "800", 1, 2, -1, 1, 4},
	{"Elite Color 200", "KODAK", "200", 1, 1, 0, 1, 0},
	{"Elite Color 400", "KODAK", "400", 1, 1, 0, 1, 0},
	{"Fuji 160C", "FUJIFILM", "160", 1, -1, 1, 1, 3},
	{"Fuji 800Z", "FUJIFILM", "800", 1, -1, 1, 1, 3},
	{"Fuji Reala 100", "FUJIFILM", "100", 1, -1, 1, 1, 0},
	{"Fuji Superia 100", "FUJIFILM", "100", 1, -1, 1, 1, 3},
	{"Fuji Superia 200", "FUJIFILM", "200", 1, -1, 1, 1, 0},
	{"Fuji Superia 800", "FUJIFILM", "800", 1, -1, 1, 1, 3},
	{"Superia HG 1600", "FUJIFILM", "1600", 1, -1, 1, 1, 4},
	{"Superia X-TRA 800", "FUJIFILM", "800", 1, -1, 1, 1, 0},
	{"Agfa Ultra 100", "AGFA", "100", 1, 1, -1, 1, 0},
	{"Lomo Redscale 100", "LOMO", "100", 7, 0, 0, 0, 0},
	{"X-T3 ProNeg Hi", "FUJIFILM", "", 1, -1, 1, 0, 1},
	{"Fuji Velvia 100 Gen", "FUJIFILM", "100", 2, 0, 0, 0, 1},
	{"Fuji Provia 400F", "FUJIFILM", "400", 2, 0, 0, 0, 0},
	{"Fuji Provia 400X", "FUJIFILM", "400", 2, 0, 0, 0, 0},
	{"Fuji Astia 100F", "FUJIFILM", "100", 2, 0, 0, 0, 2},
	{"Fuji Sensia 100", "FUJIFILM", "100", 2, 0, 0, 0, 0},
	{"Superia 200 X-Pro", "FUJIFILM", "200", 7, 0, 0, 0, 0},
	{"Kodak Kodachrome 25", "KODAK", "25", 2, 2, -1, 0, 0},
	{"Kodachrome 200", "KODAK", "200", 2, 2, -1, 0, 0},
	{"Kodak E100GX", "KODAK", "100", 2, 0, 0, 0, 0},
	{"Kodak E100VS", "KODAK", "100", 2, 0, 0, 0, 1},
	{"Elite Chrome 200", "KODAK", "200", 2, 0, 0, 0, 0},
	{"Elite Chrome 400", "KODAK", "400", 2, 0, 0, 0, 0},
	{"ExtraColor 100", "KODAK", "100", 2, 0, 0, 0, 0},
	{"Elite 100 X-Pro", "KODAK", "100", 7, 0, 0, 0, 0},
	{"Agfa Precisa 100", "AGFA", "100", 2, 0, 0, 0, 1},
	{"X-Pro Slide 200", "LOMO", "200", 7, 0, 0, 0, 0},
	{"Vision3 500T", "KODAK", "500", 3, -2, 0, 0, 0},
	{"Kodak 2393 CL-map", "KODAK", "", 3, 1, 0, 0, 2},
	{"Fuji 3510 CL-map", "FUJIFILM", "", 3, 0, 0, 0, 2},
	{"Fuji 3513 CL-map", "FUJIFILM", "", 3, 0, 0, 0, 2},
	{"Kodak T-Max 100", "KODAK", "100", 4, 0, 0, 1, 0},
	{"Kodak T-Max 400", "KODAK", "400", 4, 0, 0, 1, 0},
	{"Kodak T-Max 3200 B", "KODAK", "3200", 4, 0, 0, 1, 5},
	{"Kodak BW400CN", "KODAK", "400", 4, 0, 0, 1, 0},
	{"Kodak HIE Infrared", "KODAK", "", 7, 0, 0, 0, 0},
	{"Ilford Delta 100", "ILFORD", "100", 4, 0, 0, 1, 0},
	{"Ilford Delta 400", "ILFORD", "400", 4, 0, 0, 1, 0},
	{"Ilford Delta 3200 B", "ILFORD", "3200", 4, 0, 0, 1, 4},
	{"Ilford FP4 Plus 125", "ILFORD", "125", 4, 0, 0, 1, 0},
	{"Pan F Plus 50", "ILFORD", "50", 4, 0, 0, 1, 0},
	{"Ilford HPS 800", "ILFORD", "800", 4, 0, 0, 1, 0},
	{"Ilford XP2", "ILFORD", "400", 4, 0, 0, 1, 0},
	{"Fuji Neopan 1600 B", "FUJIFILM", "1600", 4, 0, 0, 1, 4},
	{"X-T3 Mono", "FUJIFILM", "", 4, 0, 0, 0, 3},
	{"Agfa APX 25", "AGFA", "25", 4, 0, 0, 1, 0},
	{"Agfa APX 100", "AGFA", "100", 4, 0, 0, 1, 0},
	{"Rollei Retro 80S", "ROLLEI", "80", 4, 0, 0, 1, 0},
	{"Retro 100 Tonal", "ROLLEI", "100", 4, 0, 0, 1, 0},
	{"Rollei Ortho 25", "ROLLEI", "25", 4, 0, 0, 1, 0},
	{"Rollei IR 400", "ROLLEI", "400", 7, 0, 0, 0, 0},
	{"Fuji FP-100C", "FUJIFILM", "", 5, 0, 0, 0, 20},
	{"Fuji FP-3000B", "FUJIFILM", "", 5, 0, 0, 0, 13},
	{"Polaroid 664", "POLAROID", "", 5, 0, 0, 0, 0},
	{"Polaroid 665", "POLAROID", "", 5, 0, 0, 0, 8},
	{"Polaroid 667", "POLAROID", "", 5, 0, 0, 0, 0},
	{"Polaroid 669", "POLAROID", "", 5, 0, 0, 0, 10},
	{"Polaroid 672", "POLAROID", "", 5, 0, 0, 0, 0},
	{"Polaroid 690", "POLAROID", "", 5, 0, 0, 0, 15},
	{"Polaroid Polachrome", "POLAROID", "", 5, 0, 0, 0, 0},
	{"PX-100UV+ Cold", "POLAROID", "", 5, 0, 0, 0, 11},
	{"Polaroid PX-680", "POLAROID", "", 5, 0, 0, 0, 15},
	{"Polaroid PX-70", "POLAROID", "", 5, 0, 0, 0, 15},
	{"TimeZero Exp", "POLAROID", "", 5, 0, 0, 0, 9},
	{"Aerochrome IR", "KODAK", "", 7, 0, 0, 0, 0},
	{"X-T3 Sepia", "FUJIFILM", "", 7, 0, 0, 0, 0},
	{"Fortia SP 50", "FUJIFILM", "50", 2, 0, 0, 0, 0},
	{"ColorPlus 200", "KODAK", "200", 1, 0, 0, 1, 0},
	{"Kodak E100G", "KODAK", "100", 2, 0, 0, 0, 0},
}
