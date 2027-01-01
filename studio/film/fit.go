package film

import (
	"math"
	"math/rand/v2"
	"sync"
)

// A sample touches eight corners of one cell. Two nodes interact only if
// they share a cell, so the normal matrix has at most 27 entries per row.
type fitPoint struct {
	rgb     [3]int
	nodes   [8]int
	weights [8]float64
}
type fitNeighbor struct {
	i      int
	weight float64
}
type fitModel struct {
	points []fitPoint
	rows   [729][]fitNeighbor
	diag   [729]float64
}

var cameraFit = sync.OnceValue(func() *fitModel {
	m := &fitModel{points: make([]fitPoint, 0, 18000)}
	const radius = 81 + 9 + 1
	gram := make([][2*radius + 1]float64, 729)
	add := func(r, g, b int) {
		y, cb, cr := ycc(r, g, b)
		i, u := cell(y)
		j, v := cell(cb)
		k, w := cell(cr)
		p := fitPoint{rgb: [3]int{r, g, b}}
		wy, wu, wv := [2]int{256 - u, u}, [2]int{256 - v, v}, [2]int{256 - w, w}
		for a := range 2 {
			for b := range 2 {
				for c := range 2 {
					d := a*4 + b*2 + c
					p.nodes[d] = (i+a)*81 + (j+b)*9 + k + c
					p.weights[d] = float64(wy[a]*wu[b]*wv[c]) / (256 * 256 * 256)
				}
			}
		}
		m.points = append(m.points, p)
		for a, n := range p.nodes {
			for b, l := range p.nodes {
				gram[n][radius+l-n] += p.weights[a] * p.weights[b]
			}
		}
	}
	// Sample the RGB cube and give extra support to the low-chroma region
	// occupied by log footage. Avoid spending precision on invalid YCbCr.
	for r := 0; r <= 256; r += 16 {
		for g := 0; g <= 256; g += 16 {
			for b := 0; b <= 256; b += 16 {
				add(min(r, 255), min(g, 255), min(b, 255))
			}
		}
	}
	// The narrower grid gives fine color differences around gray extra weight.
	chroma := func(start, end, extent, step int) {
		for y := start; y < end; y += 8 {
			for u := -extent; u <= extent; u += step {
				for v := -extent; v <= extent; v += step {
					add(rgb(y, 128+u, 128+v))
				}
			}
		}
	}
	chroma(4, 256, 40, 5)
	chroma(32, 193, 12, 2)
	for i, row := range gram {
		m.diag[i] = row[radius]
		for j, w := range row {
			if w > 0 && j != radius {
				m.rows[i] = append(m.rows[i], fitNeighbor{i + j - radius, w})
			}
		}
	}
	return m
})

type fitColor [3]float64

// Fit the interpolated image, not just the values at the 729 grid points.
// Keep neutral nodes fixed and regularize weakly sampled boundary nodes
// toward the direct conversion. The last passes solve in 6-bit codes.
func fitGrid(grade gradeRGB) (base, selected []byte) {
	table := grid(grade)
	m := cameraFit()
	// Accumulate Aᵀb in fractional output codes, including the shorter final cell.
	targets := make([][3]byte, len(m.points))
	rhs := make([]fitColor, 729)
	for idx, p := range m.points {
		r, g, b := grade(p.rgb[0], p.rgb[1], p.rgb[2])
		targets[idx] = [3]byte{byte(r), byte(g), byte(b)}
		y := .299*float64(r) + .587*float64(g) + .114*float64(b)
		target := fitColor{y, 128 + (float64(b)-y)/1.772, 128 + (float64(r)-y)/1.402}
		for c, x := range target {
			q := x / 4
			if x > 224 {
				q = 56 + (x-224)*7/31
			}
			for j, n := range p.nodes {
				rhs[n][c] += p.weights[j] * q
			}
		}
	}
	x := make([]fitColor, 729)
	for i := range x {
		for c := range 3 {
			x[i][c] = float64(table[i*3+c])
		}
	}
	// Alternate sweep direction to reduce bias. Limit extrapolation at
	// sparsely sampled edges to 14 codes (roughly a quarter of the range).
	const prior, maxDelta = 0.5, 14
	for pass := range 12 {
		for n := range x {
			i := n
			if pass%2 != 0 {
				i = len(x) - 1 - n
			}
			if i%81 == 4*9+4 || m.diag[i] == 0 {
				continue
			}
			residual := rhs[i]
			for _, e := range m.rows[i] {
				for c := range 3 {
					residual[c] -= e.weight * x[e.i][c]
				}
			}

			for c := range 3 {
				base := float64(table[i*3+c])
				v := (residual[c] + prior*base) / (m.diag[i] + prior)
				v = min(63, base+maxDelta, max(0, base-maxDelta, v))
				if pass >= 8 {
					v = math.Round(v)
				}
				x[i][c] = v
			}
		}
	}
	for i, node := range x {
		for c, v := range node {
			table[i*3+c] = byte(v)
		}
	}
	candidate := m.refine(table, x, targets)
	if improvesGrid(grade, Record{table: table}, Record{table: candidate}) {
		return table, candidate
	}
	return table, table
}

// Correct the remaining RGB error after clipping. Keep the nine gray nodes
// fixed and stay within four codes of the regularized solution. This runs
// only during import, never on the camera or on a preview frame.
func (m *fitModel) refine(table []byte, x []fitColor, targets [][3]byte) []byte {
	candidate := make([]byte, len(table))
	for range 8 {
		var update [729]fitColor
		for i, p := range m.points {
			var q fitColor
			for j, n := range p.nodes {
				for c := range 3 {
					q[c] += x[n][c] * p.weights[j]
				}
			}
			// Float approximation of decode and rgb. The shifts in rgb truncate
			// the two added chroma terms and the subtracted green term.
			for c, v := range q {
				q[c] = max(4*v, 224+(v-56)*31/7)
			}
			y, u, v := q[0], q[1]-128, q[2]-128
			diff := func(val float64, c int) float64 {
				return min(16, max(-16, float64(targets[i][c])-min(255, max(0, val))))
			}
			r, g, b := diff(y+1.402*v-.5, 0), diff(y-.344136*u-.714136*v+.5, 1), diff(y+1.772*u-.5, 2)
			dy := .299*r + .587*g + .114*b
			delta := fitColor{dy / 4, (b - dy) / 7.088, (r - dy) / 5.608}
			for j, n := range p.nodes {
				for c := range 3 {
					update[n][c] += p.weights[j] * delta[c]
				}
			}
		}
		for i := range x {
			if i%81 == 4*9+4 {
				continue
			}
			for c := range 3 {
				base := float64(table[3*i+c])
				val := x[i][c] + .43*(update[i][c]-.1*(x[i][c]-base))/(m.diag[i]+.25)
				x[i][c] = min(63, base+4, max(0, base-4, val))
			}
		}
	}
	for i, node := range x {
		for c, v := range node {
			candidate[3*i+c] = byte(math.Round(v))
		}
	}
	return candidate
}

// Compare the actual quantized grids on independent samples. A gain
// across the full gamut must not conceal a loss in muted or warm colors.
func improvesGrid(grade func(int, int, int) (int, int, int), before, after Record) bool {
	var delta [3]int
	rng := rand.New(rand.NewPCG(1, 2))
	for range 1024 {
		g := 36 + rng.IntN(144)
		samples := [3][3]int{
			{rng.IntN(256), rng.IntN(256), rng.IntN(256)},
			{g + rng.IntN(49) - 24, g, g + rng.IntN(49) - 24},
			{g + 8 + rng.IntN(16), g, g - 4 - rng.IntN(13)},
		}
		for j, p := range samples {
			r, g, b := grade(p[0], p[1], p[2])
			distance := func(rec Record) int {
				a, t, c := rec.sample(p[0], p[1], p[2])
				return max(a-r, r-a) + max(t-g, g-t) + max(c-b, b-c)
			}
			delta[j] += distance(after) - distance(before)
		}
	}
	return delta[0] < 0 && delta[1] <= 0 && delta[2] <= 0
}
