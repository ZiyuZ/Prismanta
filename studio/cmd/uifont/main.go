// Command uifont renders the firmware fallback glyphs from NotoSansSC-VF.ttf.
// Run from the repository root. Output goes to stdout for explicit review.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/vector"
)

const priority = " Prismanta已加载loaded胶片无模拟取景返回设置微调参考线LUT0123456789%"
const legacy = "上下义位低保偏全关内准出击切列创到加动包半单卡压原参反取右启唤回图士复外失好存安定实富对左已应度开强彩影徕微快恢意或拟择持挂按换捷收放数整旁无时景暗更未机标框槽模比浏添清温片珀琥生用电白相知确移空粒红线绿置考胶自色菜藏表视览认设请读调负败起路身转载返退选透部重键长闭除青颗黑默"

func source(name string) string {
	b, err := os.ReadFile("firmware/core/" + name)
	if err != nil {
		log.Fatal(err)
	}
	return string(b)
}

func render(face *font.Face, r rune, size int) (image.Rectangle, int, []byte) {
	id, ok := face.NominalGlyph(r)
	if !ok {
		log.Fatalf("missing glyph %c", r)
	}
	scale := float32(size) / float32(face.Upem())
	advance := int(math.Round(float64(face.HorizontalAdvance(id) * scale)))
	if r == ' ' {
		return image.Rectangle{}, advance, nil
	}
	outline, ok := face.GlyphDataOutline(id)
	if !ok {
		log.Fatalf("no outline %c", r)
	}
	span := 3 * size
	mask := image.NewAlpha(image.Rect(0, 0, span, span))
	z := vector.NewRasterizer(span, span)
	for _, seg := range outline.Segments {
		pts := seg.Args
		for i, p := range pts {
			pts[i].X = float32(size) + p.X*scale
			pts[i].Y = float32(2*size) - p.Y*scale
		}
		switch seg.Op {
		case ot.SegmentOpMoveTo:
			z.MoveTo(pts[0].X, pts[0].Y)
		case ot.SegmentOpLineTo:
			z.LineTo(pts[0].X, pts[0].Y)
		case ot.SegmentOpQuadTo:
			z.QuadTo(pts[0].X, pts[0].Y, pts[1].X, pts[1].Y)
		case ot.SegmentOpCubeTo:
			z.CubeTo(pts[0].X, pts[0].Y, pts[1].X, pts[1].Y, pts[2].X, pts[2].Y)
		}
	}
	z.Draw(mask, mask.Bounds(), image.NewUniform(color.White), image.Point{})
	var box image.Rectangle
	for i, v := range mask.Pix {
		if v != 0 {
			x, y := i%span, i/span
			box = box.Union(image.Rect(x, y, x+1, y+1))
		}
	}
	if box.Empty() || box.Dx()*box.Dy() > size*size {
		log.Fatalf("invalid glyph bounds %c: %v", r, box)
	}
	data := make([]byte, (box.Dx()*box.Dy()+1)/2)
	for n := range box.Dx() * box.Dy() {
		alpha := mask.AlphaAt(box.Min.X+n%box.Dx(), box.Min.Y+n/box.Dx()).A
		data[n/2] |= byte((int(alpha)+8)/17) << uint(4-4*(n%2))
	}
	return box.Sub(image.Pt(size, 2*size)), advance, data
}

func requiredGlyphs() []rune {
	chars := []rune(legacy)
	for c := ' '; c <= '~'; c++ {
		chars = append(chars, c)
	}
	for _, name := range []string{"prismanta_core.c", "library.inc", "library_menu.inc"} {
		for _, r := range source("src/" + name) {
			if r >= '一' && r <= '鿿' {
				chars = append(chars, r)
			}
		}
	}
	slices.Sort(chars)
	return slices.Compact(chars)
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: uifont NotoSansSC-VF.ttf")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	face, err := font.ParseTTF(f)
	if err != nil {
		log.Fatal(err)
	}
	face.SetVariations([]font.Variation{{Tag: ot.MustNewTag("wght"), Value: 530}})
	_, header, _ := strings.Cut(source("include/prismanta_core.h"), "#define PRISMANTA_FONT_PX ")
	var size int
	if _, err = fmt.Sscanf(header, "%du", &size); err != nil || size < 1 || size > 127 {
		log.Fatal("invalid font size")
	}
	chars := requiredGlyphs()
	var out, masks bytes.Buffer
	out.WriteString(`/* Generated from Noto Sans SC.
 * Copyright 2014-2021 Adobe. SIL OFL 1.1, see UI_FONT_LICENSE.txt. */
#pragma once
#include <stdint.h>

typedef struct {
    uint16_t code;
    int8_t left, top;
    uint8_t width, height, advance;
} pm_glyph_t;

static pm_glyph_t PM_GLYPHS[] = {
`)
	order := make([]int, len(chars))
	for i, r := range chars {
		order[i] = i
		box, advance, data := render(face, r, size)
		fmt.Fprintf(&out, "    { 0x%04Xu, %d, %d, %d, %d, %d }, /* %c */\n", r, box.Min.X, -box.Min.Y, box.Dx(), box.Dy(), advance, r)
		masks.WriteString("    {")
		if len(data) == 0 {
			masks.WriteByte('0')
		}
		for _, v := range data {
			fmt.Fprintf(&masks, "%d,", v)
		}
		masks.WriteString("},\n")
	}
	fmt.Fprintf(&out, "};\n\nstatic uint8_t PM_COVERAGE[][%d] = {\n", (size*size+1)/2)
	out.Write(masks.Bytes())
	out.WriteString("};\n\nstatic const uint16_t PM_FONT_ORDER[] = {\n")
	rank := func(i int) int {
		j := strings.IndexRune(priority, chars[i])
		if j < 0 {
			return len(priority)
		}
		return j
	}
	slices.SortStableFunc(order, func(a, b int) int { return rank(a) - rank(b) })
	for i, v := range order {
		fmt.Fprintf(&out, " %d,", v)
		if i%20 == 19 {
			out.WriteByte('\n')
		}
	}
	out.WriteString("\n};\n")
	if _, err = out.WriteTo(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
