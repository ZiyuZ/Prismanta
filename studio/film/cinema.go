package film

import (
	_ "embed"
	"fmt"
	"sync"
)

// Camera-ready V-Log grids. ARRI LogC3 to Rec.709 uses fromVLog (EI 800).
// VariCam 33 E-E grades already take V-Log and use full-range output.
//
//go:embed cinema.nlut
var cinemaPack []byte

var featuredCinema = [...]string{"arri_classic_709", "arri_709_v1"}

var cinemaCatalog = [...]struct{ code, name, source, zh, en string }{
	{"arri_classic_709", "ARRI Classic 709", "ARRI", "经典影调，适合日常拍摄。", "Classic contrast for everyday scenes."},
	{"arri_709_v1", "ARRI 709 v1", "ARRI", "高光稍柔，适合明亮的户外场景。", "Slightly softer highlights for bright exteriors."},
	{"arri_9110", "ARRI Dream", "ARRI · 9110", "画面明亮，肤色偏粉，适合自然光人像。", "Bright midtones and rosy skin for daylight portraits."},
	{"arri_3410", "ARRI Teal & Orange", "ARRI · 3410", "青色暗部，暖色肤调，适合海边人像。", "Teal shadows and warm skin for coastal portraits."},
	{"arri_6310", "ARRI Pastel", "ARRI · 6310", "色彩偏淡，阴影偏青，适合阴天街景。", "Muted colors and cool shadows for overcast streets."},
	{"arri_3240", "ARRI Faded", "ARRI · 3240", "黑位抬高，暗部偏暖，适合逆光。", "Raised blacks and warm shadows for backlit scenes."},
	{"arri_1111", "ARRI B&W", "ARRI · 1111", "黑白反差鲜明，适合有侧光的人像。", "Crisp monochrome for portraits in side light."},
	{"varicam_warm", "LoCon Warm", "Panasonic VariCam", "低反差，色调偏暖，适合傍晚人像。", "Low contrast and warm tones for evening portraits."},
	{"varicam_cool", "LoCon Cool", "Panasonic VariCam", "低反差，画面偏冷，适合蓝调时刻。", "Low contrast and cool tones for blue hour."},
	{"varicam_vintage", "Vintage", "Panasonic VariCam", "绿色偏橄榄色，适合树荫和老街。", "Olive greens for leafy streets and old neighborhoods."},
	{"varicam_fashion1", "Fashion 1", "Panasonic VariCam", "反差较强，突出暖色肤调和青绿背景。", "Strong contrast separates warm skin from teal backgrounds."},
	{"varicam_rose1", "Rose 1", "Panasonic VariCam", "画面偏玫红，适合花卉和落日。", "A rosy tint for flowers and sunsets."},
}

var Cinema = sync.OnceValues(func() ([]CreatorLook, error) {
	records, err := decodePack("cinema.nlut", cinemaPack)
	if err != nil || len(records) != len(cinemaCatalog) {
		return nil, fmt.Errorf("invalid cinema LUT pack")
	}
	items := make([]CreatorLook, len(records))
	for i, r := range records {
		spec := cinemaCatalog[i]
		if r.Name != spec.name || r.group != 0x8b || r.base != styleCode("VLOG") {
			return nil, fmt.Errorf("invalid cinema LUT %s", spec.code)
		}
		items[i] = CreatorLook{Code: spec.code, Title: r.Name, Creator: spec.source, Overview: spec.en, OverviewZH: spec.zh, Style: "VLOG", Group: Cinematic, Table: r.table, cinema: true}
	}
	return items, nil
})
