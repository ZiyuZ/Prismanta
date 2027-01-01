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

// Identify published display transforms by file content, including renamed
// copies. Never apply a log conversion just because a custom LUT shares a name.
var displayTransforms = map[string]struct {
	label string
	input logInput
}{
	"29212a71808ab22f2819b904b3730fa4231b5841d883e43ec17610096dc38879": {"ARRI Classic 709", arriInput},
	"241aff344709aa90b468f8658144888db38f29f9aa1b3c0d917cf327ca3b354e": {"ARRI 709 v1", arriInput},
	"2a9145b2cc33a188dd208c62ee647c3e58e45904f319404a31344a1df07d35bb": {"Leica Cine", leicaInput},
	"775fda1cdc3e4e4c929c096f51b0c3f6aa0629bf9ff1dcfd250f69e8691b32d3": {"Leica Pure", leicaInput},
	"db63646152f28ef6544eebfc2d2e1ebfd3900397c6cb4bf4a92edfe788531a7d": {"Leica Spectra", leicaInput},
	"129ae7c9ead6f228cdb576e526a92492d609613e7f077a66c2e07c7a73c81cea": {"Leica Classic", leicaInput},
	"79f33e0dba22f5e2e9710ef58c6ca3d331304a6dc2b66b5ed5047145acc37a4d": {"Sony s709", sonyInput},
	"ea12a69096cffba29f1c7eb4878f6025d60e8bf35880223ffa19ee764b8a6c00": {"BURANO Cool", sonyInput},
	"0b9db0c9446e50f0024860bd4930514674130a553e419781a473e7e9d20ea641": {"BURANO Warm", sonyInput},
	"54191fe29b49babed8e14cb18e5ce347468e034cf27603c808b34174dfb65c6f": {"BURANO Vintage", sonyInput},
	"4f6a8b09849b09af3faf8af0fd7646b5c68658bd9f27170480fd4074cb7fbfbe": {"Mavic 4 Pro Vivid", djiInput},
	"ca8bc7d3bf382512ed9501137c8b88d1829ae9b22a84965d7d2e1339f615de72": {"Mavic 4 Pro", djiInput},
	"5cd863a4776a6c2c6adea662d5ff1f06a032a6853506f1b1cd5b5bd910270a90": {"Mavic 3 Vivid", djiInput},
}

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

func (in logInput) compose(c *cube) gradeRGB {
	return func(r, g, b int) (int, int, int) {
		x, y, z := decodeVLog(r), decodeVLog(g), decodeVLog(b)
		var input triple
		for i, m := range in.matrix {
			input[i] = in.encode(m[0]*x + m[1]*y + m[2]*z)
		}
		return c.sample(input)
	}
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
