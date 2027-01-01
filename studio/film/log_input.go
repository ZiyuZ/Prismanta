package film

import "math"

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

// Match only the manufacturers' display transforms, not their camera viewing LUTs.
func cinemaInput(name, title string) (string, logInput) {
	if label := arri709(name); label != "" {
		return label, arriInput
	}
	switch name {
	case "Leica_Cine_Rec2020_LLog_to_Rec709_Gamma24_65_.cube":
		return "Leica Cine", leicaInput
	case "Leica_Pure_Rec2020_LLog_to_Rec709_Gamma24_65.cube":
		return "Leica Pure", leicaInput
	case "Leica_Spectra_Rec2020_LLog_to_Rec709_Gamma24_65.cube":
		return "Leica Spectra", leicaInput
	case "Classic_Rec709.cube":
		if title == "Software Leica Camera LUT Film V6.3 Rec709 Gamma 2.4" {
			return "Leica Classic", leicaInput
		}
	case "Slog3-S-Gamut3.Cine_To_s709_V200.cube":
		return "Sony s709", sonyInput
	case "SL3SG3CtoCool_709.cube":
		return "BURANO Cool", sonyInput
	case "SL3SG3CtoWarm_709.cube":
		return "BURANO Warm", sonyInput
	case "SL3SG3CtoVintage_709.cube":
		return "BURANO Vintage", sonyInput
	case "DJI Mavic 4 Pro D-Log to Rec.709 vivid V1.cube":
		return "Mavic 4 Pro Vivid", djiInput
	case "DJI Mavic 4 Pro D-Log to Rec.709 V1.cube":
		return "Mavic 4 Pro", djiInput
	case "DJI Mavic 3 D-Log to Rec.709 vivid V1.cube":
		return "Mavic 3 Vivid", djiInput
	}
	return "", logInput{}
}

// D65 scene-linear transforms: inverse(target RGB to XYZ) * V-Gamut to XYZ.
// Do not clip negative components before encoding the destination log curve.
type logInput struct {
	matrix [3][3]float64
	encode func(float64) float32
}

var (
	arriInput = logInput{[3][3]float64{
		{1.092000, -0.100675, 0.008673}, {-0.072658, 0.983773, 0.088885}, {-0.014945, 0.053426, 0.961519},
	}, logC3}
	// Leica L-Log Reference Manual v2.0, BT.2020 primaries.
	leicaInput = logInput{[3][3]float64{
		{1.07635391, -0.01314546, -0.06320845}, {-0.03186078, 1.15105148, -0.11919070}, {-0.00793186, -0.03480268, 1.04273454},
	}, func(x float64) float32 {
		if x <= 0.006 {
			return float32(8*x + 0.09)
		}
		return float32(0.27*math.Log10(1.3*x+0.0115) + 0.6)
	}}
	// S-Gamut3.Cine, S-Log3 reflection input, normalized 10-bit codes.
	sonyInput = logInput{[3][3]float64{
		{1.11999718, -0.12551260, 0.00551542}, {0.02506211, 0.90764030, 0.06729760}, {0.02376149, 0.01433450, 0.96190401},
	}, func(x float64) float32 {
		if x < 0.01125 {
			return float32((x*(171.2102946929-95)/0.01125 + 95) / 1023)
		}
		return float32((420 + 261.5*math.Log10((x+0.01)/0.19)) / 1023)
	}}
	// DJI D-Gamut and D-Log. D-Log M uses a different encoding.
	djiInput = logInput{[3][3]float64{
		{1.06215694, -0.07073266, 0.00857573}, {-0.04853454, 0.98515635, 0.06337819}, {0.00508549, 0.06382717, 0.93108734},
	}, func(x float64) float32 {
		if x <= 0.0078 {
			return float32(6.025*x + 0.0929)
		}
		return float32(0.256663*math.Log10(0.9892*x+0.0108) + 0.584555)
	}}
)

func (in logInput) compose(c *cube) []byte {
	return fitGrid(func(r, g, b int) (int, int, int) {
		x, y, z := decodeVLog(r), decodeVLog(g), decodeVLog(b)
		var input triple
		for i, m := range in.matrix {
			input[i] = in.encode(m[0]*x + m[1]*y + m[2]*z)
		}
		return c.sample(input)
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
