package film

import (
	"strconv"
	"strings"
)

// Preview scenes are Studio-only. The camera library stores only the LUT.
const (
	SceneCity = iota
	ScenePortrait
	SceneLandscape
	SceneCoast
	SceneSunset
	SceneBlossom
	SceneTram
	SceneNight
	SceneMarket
	SceneClassic
	SceneAlpine
	SceneSurf
	ScenePet
	SceneStorefront
	SceneAutumn
)

// The numeric part of the LUMIX Lab code identifies the look across
// locales, sorting and download count changes.
func (v LUT) PreviewScene() int {
	if v.StudioBuiltin() {
		for i, spec := range cinemaCatalog {
			if v.Code == spec.code {
				return i
			}
		}
	}
	id, _ := strconv.Atoi(strings.TrimPrefix(v.Code, "lut_"))
	switch id {
	case 9, 16, 38, 48, 67, 82, 88, 93, 109, 132, 153, 183, 196, 199:
		return SceneCity
	case 18, 24, 57, 65, 84, 96, 112, 116, 137, 156, 194, 195:
		return ScenePortrait
	case 110, 174:
		return SceneAutumn
	case 182, 186:
		return SceneStorefront
	case 187:
		return ScenePet
	case 4, 10, 11, 27, 33, 45, 56, 59, 69, 73, 76, 79, 130, 141, 150, 164, 166, 175, 189, 191, 193, 201:
		return SceneLandscape
	case 8, 29, 36, 46, 52, 72, 91, 98, 107, 115, 118, 122, 125, 148, 159, 163, 168, 190, 197, 204, 208:
		return SceneCoast
	case 1, 5, 12, 13, 31, 60, 94, 95, 102, 106, 120, 121, 123, 138, 171, 181, 200, 205:
		return SceneSunset
	case 2, 22, 28, 41, 47, 55, 64, 77, 111, 119, 128, 139, 149, 162, 177, 184:
		return SceneBlossom
	case 6, 17, 23, 35, 43, 51, 66, 78, 83, 86, 87, 92, 100, 108, 113, 134, 142, 146, 152, 158, 176, 203, 207:
		return SceneTram
	case 3, 14, 15, 21, 30, 34, 39, 54, 70, 71, 80, 97, 114, 127, 133, 143, 154, 161, 170:
		return SceneNight
	case 53, 61, 68, 74, 89, 131, 140, 147, 157, 178, 185:
		return SceneMarket
	case 7, 19, 25, 32, 37, 44, 49, 63, 81, 90, 101, 117, 124, 135, 145, 160, 169, 192, 209:
		return SceneClassic
	case 26, 40, 62, 85, 99, 103, 104, 129, 144, 151, 165, 167, 172, 173, 180, 198, 206:
		return SceneAlpine
	case 20, 42, 50, 58, 75, 105, 126, 136, 155, 179, 188, 202, 210:
		return SceneSurf
	}
	return SceneCity
}
