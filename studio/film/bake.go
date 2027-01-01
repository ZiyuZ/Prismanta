package film

import (
	"bytes"
	"io"
	"math"
	"math/rand/v2"
)

// BakeCube is the offline catalog builder's entry point. The additional
// photo and perceptual checks are not run when importing a user's LUT.
func BakeCube(name string, input io.Reader, cinemaCode string, photos [][3]int) (LUT, error) {
	return convertCube(name, input, cinemaCode, func(grade gradeRGB, log bool) []byte {
		base, candidate := fitGrid(grade)
		if bytes.Equal(candidate, base) || !acceptBake(grade, [2]Record{{table: base}, {table: candidate}}, log, photos) {
			return base
		}
		return candidate
	})
}

func acceptBake(grade gradeRGB, pair [2]Record, log bool, photos [][3]int) bool {
	// Keep the evaluation sets separate so a gain in one cannot hide a loss
	// in another. Exclude synthetic colors already used in the solver.
	trained := make(map[[3]int]bool, len(cameraFit().points))
	for _, p := range cameraFit().points {
		trained[p.rgb] = true
	}
	var linear [256]float64
	for i := range linear {
		v := float64(i) / 255
		linear[i] = v / 12.92
		if v > .04045 {
			linear[i] = math.Pow((v+.055)/1.055, 2.4)
		}
	}
	lab := func(r, g, b int) [3]float64 {
		x, y, z := linear[r], linear[g], linear[b]
		l := math.Cbrt(.4122214708*x + .5363325363*y + .0514459929*z)
		m := math.Cbrt(.2119034982*x + .6806995451*y + .1073969566*z)
		s := math.Cbrt(.0883024619*x + .2817188376*y + .6299787005*z)
		return [3]float64{.2104542553*l + .793617785*m - .0040720468*s, 1.9779984951*l - 2.428592205*m + .4505937099*s, .0259040371*l + .7827717662*m - .808675766*s}
	}
	for group := range 5 {
		rng := rand.New(rand.NewPCG(987, 123))
		var rgbError, labError [2]float64
		count := 5000
		if group == 4 {
			count = len(photos)
		}
		for i := range count {
			r, g, b := rng.IntN(256), rng.IntN(256), rng.IntN(256)
			switch group {
			case 1:
				g = 35 + rng.IntN(146)
				r = g + rng.IntN(49) - 24
				b = g + rng.IntN(49) - 24
			case 2:
				g = 55 + rng.IntN(98)
				r = g + 8 + rng.IntN(16)
				b = g - 4 - rng.IntN(13)
			case 3:
				r, b = g, g
			case 4:
				r, g, b = photos[i][0], photos[i][1], photos[i][2]
				if log {
					r, g, b = sdrToLog(r, g, b)
				}
			}
			if group != 4 && trained[[3]int{r, g, b}] {
				continue
			}
			x, y, z := grade(r, g, b)
			ref := lab(x, y, z)
			for j, rec := range pair {
				a, t, c := rec.sample(r, g, b)
				rgbError[j] += math.Abs(float64(a-x)) + math.Abs(float64(t-y)) + math.Abs(float64(c-z))
				out := lab(a, t, c)
				var squared float64
				for k, v := range out {
					d := v - ref[k]
					squared += d * d
				}
				labError[j] += math.Sqrt(squared)
			}
		}
		if rgbError[1] > rgbError[0] || labError[1] > labError[0] {
			return false
		}
	}
	// Allow at most 2% extra step error over six smooth brightness ramps.
	var slope [2]int
	for _, offset := range [][2]int{{20, -10}, {-15, 18}, {-20, -12}, {10, 4}, {-5, 6}, {1, -3}} {
		var last [2][3]int
		for g := 24; g < 229; g++ {
			r, b := g+offset[0], g+offset[1]
			x, y, z := grade(r, g, b)
			for j, rec := range pair {
				a, t, c := rec.sample(r, g, b)
				for k, d := range [3]int{a - x, t - y, c - z} {
					if g > 24 {
						slope[j] += int(math.Abs(float64(d - last[j][k])))
					}
					last[j][k] = d
				}
			}
		}
	}
	return 100*slope[1] <= 102*slope[0]
}
