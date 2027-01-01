package film

import (
	"math"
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

// Fit the interpolated image, not just the values at the 729 grid points.
// Keep neutral nodes fixed and regularize weakly sampled boundary nodes
// toward the direct conversion. The last passes solve in 6-bit codes.
func fitGrid(grade func(int, int, int) (int, int, int)) []byte {
	table := grid(grade)
	m := cameraFit()
	// Accumulate Aᵀb in fractional output codes, including the shorter final cell.
	type color [3]float64
	rhs := make([]color, 729)
	for _, p := range m.points {
		r, g, b := grade(p.rgb[0], p.rgb[1], p.rgb[2])
		y := .299*float64(r) + .587*float64(g) + .114*float64(b)
		target := color{y, 128 + (float64(b)-y)/1.772, 128 + (float64(r)-y)/1.402}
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
	x := make([]color, 729)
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
	return table
}
