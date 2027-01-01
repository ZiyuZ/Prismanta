package film

import (
	"context"
	"image"
)

// Tune is applied to the 729 nodes before interpolation, as in prismanta_output_table.
type Tune struct {
	Diffusion, Halation                                 int // 0 retains the camera setting, 1..4 override off through high.
	Strength, Warm, Tint, Contrast, Shadows, Highlights int
	VLog                                                bool
}

func clip(c int) int { return min(255, max(0, c)) }
func ycc(r, g, b int) (int, int, int) {
	return (19595*r + 38470*g + 7471*b + 32768) >> 16, clip(128 + ((-11059*r - 21709*g + 32768*b) >> 16)), clip(128 + ((32768*r - 27439*g - 5329*b) >> 16))
}
func rgb(y, cb, cr int) (int, int, int) {
	cb -= 128
	cr -= 128
	return clip(y + ((91881 * cr) >> 16)), clip(y - ((22554*cb + 46802*cr) >> 16)), clip(y + ((116130 * cb) >> 16))
}

// The final interval ends at 255, so it is one code shorter than the others.
func cell(v int) (int, int) {
	if v >= 224 {
		return 7, (v - 224) * 256 / 31
	}
	return v / 32, (v % 32) * 8
}
func encode(v int) byte {
	if v <= 224 {
		return byte((v + 2) / 4)
	}
	return byte(56 + ((v-224)*7+15)/31)
}
func decode(q int) int {
	if q <= 56*256 {
		return (q*4 + 128) >> 8
	}
	return 224 + ((q-56*256)*31/7+128)/256
}

func (rec Record) sample(r, g, b int) (int, int, int) {
	y, cb, cr := ycc(r, g, b)
	i, u := cell(y)
	j, v := cell(cb)
	k, w := cell(cr)
	t := rec.table[(i*81+j*9+k)*3:]
	var c [3]int
	for channel := range c {
		// Q8 weights on each axis. Retain all 24 fractional bits until the final sum.
		var yz [2]int
		for a := range 2 {
			p := channel + a*243
			low := int(t[p])*(256-w) + int(t[p+3])*w
			high := int(t[p+27])*(256-w) + int(t[p+30])*w
			yz[a] = low*(256-v) + high*v
		}
		c[channel] = decode((yz[0]*(256-u) + yz[1]*u + 32768) >> 16)
	}
	return rgb(c[0], c[1], c[2])
}

func (rec Record) adjusted(p Tune) Record {
	// JPEG effects are spatial. They must never trigger a second pass over
	// the colour grid, including when the user explicitly turns them off.
	p.Diffusion, p.Halation = 0, 0
	if p == (Tune{Strength: 100}) {
		return rec
	}
	if p.Strength == 0 {
		rec.table = grid(nil)
		return rec
	}
	if p == (Tune{Strength: p.Strength}) {
		// Match the firmware's direct node blend, including ties to even.
		table := grid(nil)
		for i, base := range table {
			n := int(base)*(100-p.Strength) + int(rec.table[i])*p.Strength
			table[i] = byte((n + 49 + (n / 100 & 1)) / 100)
		}
		rec.table = table
		return rec
	}
	rec.table = grid(rec.transform(p))
	return rec
}

func (rec Record) transform(p Tune) func(int, int, int) (int, int, int) {
	if p.VLog && p.Warm == 0 && p.Tint == 0 && p.Contrast == 0 && p.Shadows == 0 && p.Highlights == 0 {
		return func(r, g, b int) (int, int, int) {
			x, y, z := rec.sample(sdrToLog(r, g, b))
			if p.Strength == 100 {
				return x, y, z
			}
			mix := func(a, b int) int { return clip((100*a + (b-a)*p.Strength + 50) / 100) }
			return mix(r, x), mix(g, y), mix(b, z)
		}
	}
	mix := func(in, out int) int {
		m := (in-128)*100 + (out-in)*p.Strength
		return clip((m*(50+p.Contrast) + 128*5000 + 2500) / 5000)
	}
	return func(r, g, b int) (int, int, int) {
		ri, gi, bi := clip((r*2+3*p.Warm)/2), clip((g*100+77*p.Tint)/100), clip((b*40-51*p.Warm)/40)
		if p.VLog {
			ri, gi, bi = sdrToLog(ri, gi, bi)
		}
		x, z, w := rec.sample(ri, gi, bi)
		r, g, b = mix(r, x), mix(g, z), mix(b, w)
		d := (77*r+150*g+29*b+128)>>8 - 128
		amount := p.Highlights
		if d < 0 {
			d, amount = -d, p.Shadows
		}
		delta := amount * d * (128 - d) / 512
		return clip(r + delta), clip(g + delta), clip(b + delta)
	}
}

// A nil grade gives the identity grid. An RGB round trip would clip
// out-of-gamut YCbCr nodes and distort their neighbours during interpolation.
func grid(grade func(int, int, int) (int, int, int)) []byte {
	nodes := [...]int{0, 32, 64, 96, 128, 160, 192, 224, 255}
	table := make([]byte, 0, tableBytes)
	for _, y := range nodes {
		for _, cb := range nodes {
			for _, cr := range nodes {
				l, u, v := y, cb, cr
				if grade != nil {
					l, u, v = ycc(grade(rgb(y, cb, cr)))
				}
				table = append(table, encode(l), encode(u), encode(v))
			}
		}
	}
	return table
}

// Precompute both curves once for the per-pixel V-Log preview.
var logCodes, logOffsets = func() ([256]int, [256]int) {
	var codes, offsets [256]int
	curve := [...]int{32, 35, 39, 45, 52, 59, 65, 71, 77, 83, 88, 93, 97, 101, 105, 109, 113, 116, 119, 122, 125, 128, 131, 133, 136, 138, 141, 143, 145, 147, 149, 151, 153}

	anchors := [...]int{4, 28, 80, 140, 204, 242, 255}
	for c := range codes {
		i, t := c>>3, c&7
		codes[c] = (curve[i]*(8-t) + curve[i+1]*t + 4) >> 3
		// Invert the Classic 709 neutral ramp at V-Log codes 32..224.
		i = 1
		for c > anchors[i] {
			i++
		}
		span := anchors[i] - anchors[i-1]
		offsets[c] = 32*i + ((max(c, anchors[i-1])-anchors[i-1])*32+span/2)/span - codes[c]
	}
	return codes, offsets
}()

// Match pm_sdr_to_log. A shared offset preserves simulated log chroma.
func sdrToLog(r, g, b int) (int, int, int) {
	y, _, _ := ycc(r, g, b)
	delta := logOffsets[y]
	return clip(logCodes[r] + delta), clip(logCodes[g] + delta), clip(logCodes[b] + delta)
}

// Render consumes an opaque photo and never changes its pixels. Superseded slider
// requests can stop at the next row without blocking the window.
func (rec Record) Render(ctx context.Context, src *image.RGBA, p Tune) (*image.RGBA, error) {
	if p.Strength == 0 {
		return src, nil
	}
	// Apply the log conversion directly to SDR photo pixels, keeping
	// the original SDR value for the strength blend. Exports still use
	// adjusted because they must fit the camera grid.
	var sample func(int, int, int) (int, int, int)
	if p.VLog {
		sample = rec.transform(p)
	} else {
		sample = rec.adjusted(p).sample
	}
	dst := image.NewRGBA(src.Bounds())
	for y := range src.Rect.Dy() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		in := src.Pix[y*src.Stride:]
		out := dst.Pix[y*dst.Stride:]
		for x := 0; x < dst.Stride; x += 4 {
			r, g, b := sample(int(in[x]), int(in[x+1]), int(in[x+2]))
			out[x], out[x+1], out[x+2], out[x+3] = byte(r), byte(g), byte(b), 255
		}
	}
	return dst, nil
}
