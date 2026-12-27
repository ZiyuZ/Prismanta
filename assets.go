// Package assets shares the checked-in camera packs and photographs with Studio.
package assets

import "embed"

//go:embed studio/assets/builtin_films.nlut
//go:embed studio/assets/samples/*.jpg studio/assets/samples/*.webp studio/assets/g100d_hero.png
//go:embed studio/assets/g100d-fn4.svg
var Files embed.FS

//go:embed studio/assets/lumix.zip
var Lumix []byte
