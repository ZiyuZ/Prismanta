package native

import (
	"image"
	"image/color"
	"testing"
)

func TestTexture(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 321, 241))
	for y := range 241 {
		for x := range 321 {
			l := byte(45)
			if x > 130 && x < 180 && y > 90 && y < 150 {
				l = 255
			}
			im.SetRGBA(x, y, color.RGBA{l, l, l, 255})
		}
	}
	if Texture(im, 0, 0) != im {
		t.Fatal("bypass should reuse source")
	}
	img := Texture(im, 3, 3)
	if im.RGBAAt(129, 120).R != 45 || img.RGBAAt(129, 120).R <= 45 {
		t.Fatal("highlight spill missing or source modified")
	}
}
