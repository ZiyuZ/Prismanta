package film

import (
	_ "embed"
	"math"
)

// Camera grids composed from the ARRI LogC3 v1.2.1 Rec.709 cubes below.
//
//go:embed arri.nlut
var arriPack []byte

var studioCodes = [...]string{"arri_classic_709", "arri_709_v1"}

// Only these ARRI LogC3 package transforms target a Gamma 2.4 Rec.709 display.
func arri709(name string) string {
	switch name {
	case "ARRI_LogC3-to-Gamma24_Rec709_D65-Classic_33.cube":
		return "ARRI Classic 709"
	case "ARRI_LogC3-to-Gamma24_Rec709_D65-v1_33.cube":
		return "ARRI 709 v1"
	}
	return ""
}

// Compose at import time. Keep scene-linear values unclipped through the
// D65 gamut conversion and only clamp at the source cube's input domain.
func (c *cube) fromVLog(r, g, b int) (int, int, int) {
	x, y, z := decodeVLog(r), decodeVLog(g), decodeVLog(b)
	// inverse(AWG3 to XYZ) * (Panasonic V-Gamut to XYZ)
	return c.sample(triple{
		logC3(1.092000*x - 0.100675*y + 0.008673*z),
		logC3(-0.072658*x + 0.983773*y + 0.088885*z),
		logC3(-0.014945*x + 0.053426*y + 0.961519*z),
	})
}

func decodeVLog(code int) float64 {
	v := float64(code) / 255
	if v < 0.181 {
		return (v - 0.125) / 5.6
	}
	return math.Pow(10, (v-0.598206)/0.241514) - 0.00873
}

// ARRI LogC3, EI 800, linear scene exposure.
func logC3(v float64) float32 {
	if v <= 0.010591 {
		return float32(5.367655*v + 0.092809)
	}
	return float32(0.247190*math.Log10(5.555556*v+0.052272) + 0.385537)
}
