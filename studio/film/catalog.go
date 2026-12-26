package film

// The order and alternate scans match the embedded film pack.
// Keep IDs stable regardless of the user's display order.
// Keep the original favourites first, then popular stocks across all six groups.
// Five looks plus Off fill a shelf, but larger groups can scroll.
var featured = [...]int{
	0, 2, 13, 18, 1, 5, 10, 14, 21, 22, 23, 4, 7, 19, 83, 88,
	3, 29, 6, 8, 34, 42, // Portra 160/800, UltraMax, Superia, Reala, ProNeg Hi
	11, 12, 46, 52, // Provia, Kodachrome, Astia, E100VS
	15, 16, 17, 59, // CineStill 50D, Vision3, Eterna
	20, 64, 63, 69, 70, 71, 74, // HP5, T-Max, Delta, FP4, XP2
	84, 90, 94, 93, // FP-3000B, 690, PX-70, PX-680
	41, 48, 67, 96, 97, // redscale, cross process, infrared, sepia
}

type stock struct {
	Name, Brand, ISO     string
	Category, Warm, Tint int
	// Negative IDs address builtin_films at -(id+1), the rest address builtin_luts.
	Record int
	Scans  []int
}

var catalog = [...]stock{
	{"Classic Neg", "FUJIFILM", "400", 1, 1, -1, -1, nil},
	{"Classic Chrome", "FUJIFILM", "200", 2, -1, 0, -2, nil},
	{"Portra 400", "KODAK", "400", 1, 2, -1, -3, []int{49, 50, 51}},
	{"Portra 160", "KODAK", "160", 1, 1, -1, -4, []int{45, 46, 47}},
	{"Ektar 100", "KODAK", "100", 1, 1, 0, -5, []int{323}},
	{"Gold 200", "KODAK", "200", 1, 3, 0, -6, nil},
	{"UltraMax 400", "KODAK", "400", 1, 2, 0, -7, nil},
	{"Pro 400H", "FUJIFILM", "400", 1, -1, 1, -8, []int{33, 34, 35}},
	{"Superia 400", "FUJIFILM", "400", 1, -1, 1, -9, []int{80, 81, 82}},
	{"Vista 200", "AGFA", "200", 1, 1, 0, -10, nil},
	{"Velvia 50", "FUJIFILM", "50", 2, 0, -1, -11, []int{285}},
	{"Provia 100F", "FUJIFILM", "100", 2, 0, 0, -12, []int{115, 283}},
	{"Kodachrome 64", "KODAK", "64", 2, 2, -1, -13, []int{132}},
	{"Vision 2383", "KODAK", "500", 3, 1, 0, -14, []int{143, 145}},
	{"CineStill 800T", "CINESTILL", "800", 3, -3, -1, -15, nil},
	{"CineStill 50D", "CINESTILL", "50", 3, 1, 0, -16, nil},
	{"Vision3 250D", "KODAK", "250", 3, 1, 0, -17, nil},
	{"Eterna 250D", "FUJIFILM", "250", 3, -1, 0, -18, nil},
	{"Acros 100", "FUJIFILM", "100", 4, 0, 0, -19, []int{271, 272, 273, 274}},
	{"Tri-X 400", "KODAK", "400", 4, 0, 0, -20, []int{303, 63, 64, 65, 66}},
	{"HP5 Plus 400", "ILFORD", "400", 4, 0, 0, -21, []int{40, 41, 42, 43}},
	{"GR Positive", "RICOH", "", 2, 1, 0, -22, nil},
	{"GR Negative", "RICOH", "", 1, 1, -1, -23, nil},
	{"GR Hi-Contrast B&W", "RICOH", "", 4, 0, 0, -24, nil},
	{"Kodak Portra 160 NC", "KODAK", "160", 1, 2, -1, 25, []int{91, 92, 93, 94}},
	{"Kodak Portra 160 VC", "KODAK", "160", 1, 2, -1, 26, []int{95, 96, 97, 98}},
	{"Kodak Portra 400 NC", "KODAK", "400", 1, 2, -1, 99, []int{100, 101, 102}},
	{"Kodak Portra 400 VC", "KODAK", "400", 1, 2, -1, 107, []int{108, 109, 110}},
	{"Kodak Portra 400 UC", "KODAK", "400", 1, 2, -1, 103, []int{104, 105, 106}},
	{"Kodak Portra 800", "KODAK", "800", 1, 2, -1, 52, []int{53, 54, 55, 56}},
	{"Elite Color 200", "KODAK", "200", 1, 1, 0, 23, nil},
	{"Elite Color 400", "KODAK", "400", 1, 1, 0, 24, nil},
	{"Fuji 160C", "FUJIFILM", "160", 1, -1, 1, 28, []int{29, 30, 31}},
	{"Fuji 800Z", "FUJIFILM", "800", 1, -1, 1, 36, []int{37, 38, 39}},
	{"Fuji Reala 100", "FUJIFILM", "100", 1, -1, 1, 19, nil},
	{"Fuji Superia 100", "FUJIFILM", "100", 1, -1, 1, 71, []int{72, 73, 74}},
	{"Fuji Superia 200", "FUJIFILM", "200", 1, -1, 1, 17, nil},
	{"Fuji Superia 800", "FUJIFILM", "800", 1, -1, 1, 83, []int{84, 85, 86}},
	{"Superia HG 1600", "FUJIFILM", "1600", 1, -1, 1, 18, []int{75, 76, 77, 78}},
	{"Superia X-TRA 800", "FUJIFILM", "800", 1, -1, 1, 20, nil},
	{"Agfa Ultra 100", "AGFA", "100", 1, 1, -1, 15, nil},
	{"Lomo Redscale 100", "LOMO", "100", 7, 0, 0, 27, nil},
	{"X-T3 ProNeg Hi", "FUJIFILM", "", 1, -1, 1, 281, []int{282}},
	{"Fuji Velvia 100 Gen", "FUJIFILM", "100", 2, 0, 0, 121, []int{324}},
	{"Fuji Provia 400F", "FUJIFILM", "400", 2, 0, 0, 117, nil},
	{"Fuji Provia 400X", "FUJIFILM", "400", 2, 0, 0, 118, nil},
	{"Fuji Astia 100F", "FUJIFILM", "100", 2, 0, 0, 113, []int{112, 275}},
	{"Fuji Sensia 100", "FUJIFILM", "100", 2, 0, 0, 119, nil},
	{"Superia 200 X-Pro", "FUJIFILM", "200", 7, 0, 0, 120, nil},
	{"Kodak Kodachrome 25", "KODAK", "25", 2, 2, -1, 130, nil},
	{"Kodachrome 200", "KODAK", "200", 2, 2, -1, 129, nil},
	{"Kodak E100GX", "KODAK", "100", 2, 0, 0, 123, nil},
	{"Kodak E100VS", "KODAK", "100", 2, 0, 0, 124, []int{125}},
	{"Elite Chrome 200", "KODAK", "200", 2, 0, 0, 126, nil},
	{"Elite Chrome 400", "KODAK", "400", 2, 0, 0, 127, nil},
	{"ExtraColor 100", "KODAK", "100", 2, 0, 0, 128, nil},
	{"Elite 100 X-Pro", "KODAK", "100", 7, 0, 0, 22, nil},
	{"Agfa Precisa 100", "AGFA", "100", 2, 0, 0, 111, []int{325}},
	{"X-Pro Slide 200", "LOMO", "200", 7, 0, 0, 133, nil},
	{"Vision3 500T", "KODAK", "500", 3, -2, 0, 317, nil},
	{"Kodak 2393 CL-map", "KODAK", "", 3, 1, 0, 147, []int{146, 148}},
	{"Fuji 3510 CL-map", "FUJIFILM", "", 3, 0, 0, 138, []int{137, 139}},
	{"Fuji 3513 CL-map", "FUJIFILM", "", 3, 0, 0, 141, []int{140, 142}},
	{"Kodak T-Max 100", "KODAK", "100", 4, 0, 0, 300, nil},
	{"Kodak T-Max 400", "KODAK", "400", 4, 0, 0, 302, nil},
	{"Kodak T-Max 3200 B", "KODAK", "3200", 4, 0, 0, 301, []int{57, 58, 59, 60, 61}},
	{"Kodak BW400CN", "KODAK", "400", 4, 0, 0, 298, nil},
	{"Kodak HIE Infrared", "KODAK", "", 7, 0, 0, 299, nil},
	{"Ilford Delta 100", "ILFORD", "100", 4, 0, 0, 290, nil},
	{"Ilford Delta 400", "ILFORD", "400", 4, 0, 0, 292, nil},
	{"Ilford Delta 3200 B", "ILFORD", "3200", 4, 0, 0, 291, []int{87, 88, 89, 90}},
	{"Ilford FP4 Plus 125", "ILFORD", "125", 4, 0, 0, 293, nil},
	{"Pan F Plus 50", "ILFORD", "50", 4, 0, 0, 296, nil},
	{"Ilford HPS 800", "ILFORD", "800", 4, 0, 0, 295, nil},
	{"Ilford XP2", "ILFORD", "400", 4, 0, 0, 297, nil},
	{"Fuji Neopan 1600 B", "FUJIFILM", "1600", 4, 0, 0, 288, []int{67, 68, 69, 70}},
	{"X-T3 Mono", "FUJIFILM", "", 4, 0, 0, 277, []int{278, 279, 280}},
	{"Agfa APX 25", "AGFA", "25", 4, 0, 0, 287, nil},
	{"Agfa APX 100", "AGFA", "100", 4, 0, 0, 286, nil},
	{"Rollei Retro 80S", "ROLLEI", "80", 4, 0, 0, 310, nil},
	{"Retro 100 Tonal", "ROLLEI", "100", 4, 0, 0, 309, nil},
	{"Rollei Ortho 25", "ROLLEI", "25", 4, 0, 0, 308, nil},
	{"Rollei IR 400", "ROLLEI", "400", 7, 0, 0, 307, nil},
	{"Fuji FP-100C", "FUJIFILM", "", 5, 0, 0, 114, []int{149, 150, 151, 152, 153, 154, 155, 156, 157, 158, 159, 160, 161, 162, 163, 164, 165, 166, 167, 168}},
	{"Fuji FP-3000B", "FUJIFILM", "", 5, 0, 0, 169, []int{170, 171, 172, 173, 174, 175, 176, 177, 178, 179, 180, 181, 182}},
	{"Polaroid 664", "POLAROID", "", 5, 0, 0, 304, nil},
	{"Polaroid 665", "POLAROID", "", 5, 0, 0, 183, []int{184, 185, 186, 187, 188, 189, 190, 191}},
	{"Polaroid 667", "POLAROID", "", 5, 0, 0, 305, nil},
	{"Polaroid 669", "POLAROID", "", 5, 0, 0, 134, []int{192, 193, 194, 195, 196, 197, 198, 199, 200, 201}},
	{"Polaroid 672", "POLAROID", "", 5, 0, 0, 306, nil},
	{"Polaroid 690", "POLAROID", "", 5, 0, 0, 135, []int{202, 203, 204, 205, 206, 207, 208, 209, 210, 211, 212, 213, 214, 215, 216}},
	{"Polaroid Polachrome", "POLAROID", "", 5, 0, 0, 136, nil},
	{"PX-100UV+ Cold", "POLAROID", "", 5, 0, 0, 217, []int{218, 219, 220, 221, 222, 223, 224, 225, 226, 227, 228}},
	{"Polaroid PX-680", "POLAROID", "", 5, 0, 0, 229, []int{230, 231, 232, 233, 234, 235, 236, 237, 238, 239, 240, 241, 242, 243, 244}},
	{"Polaroid PX-70", "POLAROID", "", 5, 0, 0, 245, []int{246, 247, 248, 249, 250, 251, 252, 253, 254, 255, 256, 257, 258, 259, 260}},
	{"TimeZero Exp", "POLAROID", "", 5, 0, 0, 261, []int{262, 263, 264, 265, 266, 267, 268, 269, 270}},
	{"Aerochrome IR", "KODAK", "", 7, 0, 0, 320, nil},
	{"X-T3 Sepia", "FUJIFILM", "", 7, 0, 0, 284, nil},
}
