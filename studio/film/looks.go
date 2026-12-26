package film

import (
	"fmt"
	"math"
	"slices"
	"sync"
)

// INDEX.PMI category codes. The NLUT input flag is independent of the menu.
type LUTCategory byte

const (
	Custom LUTCategory = 11 + iota
	Conversion
	Everyday
	Cinematic
	Night
	Creative
)

const QuickCount = 6

// Keep the camera's grid as the single source for preview, sync and export.
// The first six entries are the default Quick list, in display order.
var defaultLooks = sync.OnceValues(func() ([]LUT, error) {
	pack, err := lutPack()
	if err != nil {
		return nil, err
	}
	var list []LUT
	add := func(r Record, group LUTCategory) {
		pin := len(list) < QuickCount
		list = append(list, LUT{Name: r.Name, builtin: &r, category: group, Strength: 100, Quick: pin, featured: pin})
	}
	for _, src := range []struct {
		id    int
		group LUTCategory
	}{
		{3, Cinematic}, {4, Cinematic}, {5, Everyday}, {6, Everyday}, {7, Creative}, {8, Night},
		{9, Creative}, {14, Conversion}, {319, Cinematic}, {321, Conversion}, {322, Night},
	} {
		if src.id >= len(pack) {
			return nil, fmt.Errorf("missing LUT %d", src.id)
		}
		add(pack[src.id], src.group)
	}
	for _, look := range looks {
		add(Record{Name: look.name, table: grid(look.grade)}, look.group)
	}
	// Per-channel transfer and range maps, sampled at the same precision
	// as other LUTs. These do not apply a gamut or white-point transform.
	for _, curve := range []struct {
		name    string
		convert func(float64) float64
	}{
		{"sRGB to linear", func(x float64) float64 {
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}},
		{"Linear to sRGB", func(x float64) float64 {
			if x <= 0.0031308 {
				return 12.92 * x
			}
			return 1.055*math.Pow(x, 1/2.4) - 0.055
		}},
		{"Full to 16-235", func(x float64) float64 { return (16 + 219*x) / 255 }},
		{"16-235 to full", func(x float64) float64 { return (255*x - 16) / 219 }},
	} {
		ch := func(v int) int { return clip(int(math.Round(255 * curve.convert(float64(v)/255)))) }
		table := grid(func(r, g, b int) (int, int, int) { return ch(r), ch(g), ch(b) })
		add(Record{Name: curve.name, table: table}, Conversion)
	}
	return list, nil
})

func lutDefaults() ([]LUT, error) {
	list, err := defaultLooks()
	return slices.Clone(list), err
}

// Five RGB control points map the neutral axis from black through mid-grey
// to white. Saturation is a percentage of the original chroma. Zero gives
// a gradient map, used for the monochrome and duotone looks.
type look struct {
	name       string
	group      LUTCategory
	saturation int
	ramp       [5]uint32
}

var looks = [...]look{
	{"Soft daylight", Everyday, 93, [5]uint32{0x08090a, 0x484747, 0x918c86, 0xcfcac4, 0xfffdf8}},
	{"Clear sky", Everyday, 117, [5]uint32{0x02050b, 0x323d47, 0x7c858b, 0xc5cbd0, 0xfcfdff}},
	{"Honey light", Everyday, 101, [5]uint32{0x100d12, 0x503e35, 0xa28167, 0xe5c79e, 0xfff6dc}},
	{"Pastel mint", Everyday, 76, [5]uint32{0x111b1c, 0x465855, 0x879b91, 0xc7d5c9, 0xfffdf1}},

	{"Dust and sun", Cinematic, 71, [5]uint32{0x150f0d, 0x483727, 0x927255, 0xdcae79, 0xffecc9}},
	{"Cold steel", Cinematic, 54, [5]uint32{0x020712, 0x203245, 0x607589, 0xb4c5d1, 0xf2f7fa}},
	{"Rosewood", Cinematic, 86, [5]uint32{0x0f0711, 0x432439, 0x925b63, 0xdaaa98, 0xffecdb}},

	{"Blue hour", Night, 105, [5]uint32{0x030725, 0x14205a, 0x3c5795, 0x829ed0, 0xe7ebff}},
	{"Neon rain", Night, 138, [5]uint32{0x09051b, 0x221347, 0x733f84, 0xce8fb6, 0xd4fbff}},
	{"Sodium glow", Night, 78, [5]uint32{0x090705, 0x35200d, 0x8e4615, 0xf19330, 0xffedac}},
	{"Moon silver", Night, 22, [5]uint32{0x00030a, 0x1a252c, 0x4c646f, 0x98b1b8, 0xe9f3f3}},

	{"Cyanotype", Creative, 0, [5]uint32{0x021237, 0x083870, 0x3178a6, 0x93c1d0, 0xfffbee}},
	{"Copper teal", Creative, 0, [5]uint32{0x031d25, 0x125356, 0x887259, 0xe79857, 0xffe4ad}},
	{"Cherry ink", Creative, 0, [5]uint32{0x140b21, 0x510f35, 0xc02450, 0xff8f8a, 0xfff1de}},
	{"Solar", Creative, 66, [5]uint32{0x040b20, 0x557db3, 0xf5dfbe, 0xb04b27, 0x151320}},
}

func (l look) grade(r, g, b int) (int, int, int) {
	y, _, _ := ycc(r, g, b)
	i := y / 64
	span := min(64, 255-i*64)
	t := y - i*64
	channel := func(in, shift int) int {
		a := int(l.ramp[i] >> shift & 255)
		b := int(l.ramp[i+1] >> shift & 255)
		return clip((a*(span-t)+b*t+span/2)/span + (in-y)*l.saturation/100)
	}
	return channel(r, 16), channel(g, 8), channel(b, 0)
}
