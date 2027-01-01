package film

import (
	_ "embed"
	"fmt"
	"sync"
)

// Camera-ready V-Log grids. Input conversions are defined in log_input.go.
// VariCam 33 E-E grades already take V-Log and use full-range output.
//
//go:embed cinema.nlut
var cinemaPack []byte

var featuredCinema = [...]string{"arri_classic_709", "arri_709_v1"}

var cinemaCatalog = [...]struct{ code, name, maker, source, zh, en string }{
	{"arri_classic_709", "ARRI Classic 709", "ARRI", "ARRI", "经典影调，适合日常拍摄。", "Classic contrast for everyday scenes."},
	{"arri_709_v1", "ARRI 709 v1", "ARRI", "ARRI", "高光稍柔，适合明亮的户外场景。", "Slightly softer highlights for bright exteriors."},
	{"arri_9110", "ARRI Dream", "ARRI", "ARRI · 9110", "画面明亮，肤色偏粉，适合自然光人像。", "Bright midtones and rosy skin for daylight portraits."},
	{"arri_3410", "ARRI Teal & Orange", "ARRI", "ARRI · 3410", "青色暗部，暖色肤调，适合海边人像。", "Teal shadows and warm skin for coastal portraits."},
	{"arri_6310", "ARRI Pastel", "ARRI", "ARRI · 6310", "色彩偏淡，阴影偏青，适合阴天街景。", "Muted colors and cool shadows for overcast streets."},
	{"arri_3240", "ARRI Faded", "ARRI", "ARRI · 3240", "黑位抬高，暗部偏暖，适合逆光。", "Raised blacks and warm shadows for backlit scenes."},
	{"arri_1111", "ARRI B&W", "ARRI", "ARRI · 1111", "黑白反差鲜明，适合有侧光的人像。", "Crisp monochrome for portraits in side light."},
	{"arri_3150", "ARRI Bleach Bypass", "ARRI", "ARRI · 3150", "暗部反差强，适合硬光下的街头和建筑。", "Deep shadows and crisp contrast for streets in hard light."},
	{"arri_6240", "ARRI Winter", "ARRI", "ARRI · 6240", "阴影偏蓝，适合雪景和海岸。", "Cool blue shadows for snowy landscapes and coastlines."},
	{"arri_8170", "ARRI 70s", "ARRI", "ARRI · 8170", "暖黄高光和橄榄绿阴影，适合复古人像。", "Warm highlights and olive shadows for vintage portraits."},
	{"varicam_warm", "LoCon Warm", "Panasonic", "Panasonic VariCam", "低反差，色调偏暖，适合傍晚人像。", "Low contrast and warm tones for evening portraits."},
	{"varicam_cool", "LoCon Cool", "Panasonic", "Panasonic VariCam", "低反差，画面偏冷，适合蓝调时刻。", "Low contrast and cool tones for blue hour."},
	{"varicam_vintage", "Vintage", "Panasonic", "Panasonic VariCam", "绿色偏橄榄色，适合树荫和老街。", "Olive greens for leafy streets and old neighborhoods."},
	{"varicam_fashion1", "Fashion 1", "Panasonic", "Panasonic VariCam", "反差较强，突出暖色肤调和青绿背景。", "Strong contrast separates warm skin from teal backgrounds."},
	{"varicam_rose1", "Rose 1", "Panasonic", "Panasonic VariCam", "画面偏玫红，适合花卉和落日。", "A rosy tint for flowers and sunsets."},
	{"leica_classic", "Leica Classic", "Leica", "Leica · SL2-S", "暗部较深，暖色突出，适合街拍。", "Deep shadows and warm accents for street photography."},
	{"leica_pure", "Leica Pure", "Leica", "Leica · L-Log", "色调自然，适合日光下的人像和建筑。", "Natural tones for daylight portraits and architecture."},
	{"leica_cine", "Leica Cine", "Leica", "Leica · L-Log", "高光柔和，色彩偏淡，适合阴天和窗边人像。", "Soft highlights and muted colors for overcast days and window light."},
	{"leica_spectra", "Leica Spectra", "Leica", "Leica · L-Log", "暗部略微提亮，适合柔和光线下的人像。", "Slightly lifted shadows for portraits in soft light."},
	{"mavic3_vivid", "Mavic 3 Vivid", "Hasselblad", "DJI · Hasselblad L2D-20c", "大疆为 Mavic 3 哈苏相机提供的 Vivid 色表，适合海岸和植被。与哈苏 X 系列 HNCS 不同。", "DJI’s Vivid look for the Hasselblad camera on Mavic 3. Suits coastlines and foliage. Distinct from X System HNCS."},
	{"mavic4_709", "Mavic 4 Pro", "Hasselblad", "DJI · Mavic 4 Pro", "大疆为 Mavic 4 Pro 提供的标准色表，反差柔和，适合日光风景。", "DJI’s standard Mavic 4 Pro conversion with soft contrast for daylight landscapes."},
	{"mavic4_vivid", "Mavic 4 Pro Vivid", "Hasselblad", "DJI · Mavic 4 Pro", "色彩更浓，适合海岸和晴天的户外场景。", "Richer colors for coastlines and sunny days."},
	{"sony_s709", "Sony s709", "Sony", "Sony · s709 V200", "肤色偏暖，明暗过渡柔和，适合日常人像。", "Warm skin tones and smooth tonal transitions for everyday portraits."},
	{"sony_cool", "BURANO Cool", "Sony", "Sony · BURANO", "阴影偏蓝，适合海边和城市夜景。", "Cool shadows for coastal scenes and city nights."},
	{"sony_warm", "BURANO Warm", "Sony", "Sony · BURANO", "高光偏暖，适合午后和傍晚的人像。", "Warm highlights for afternoon and evening portraits."},
	{"sony_vintage", "BURANO Vintage", "Sony", "Sony · BURANO", "饱和度较低，亮部偏黄，适合旧街和老建筑。", "Muted colors and yellow highlights for old streets and architecture."},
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
		items[i] = CreatorLook{Code: spec.code, Title: r.Name, Creator: spec.source, Overview: spec.en, OverviewZH: spec.zh, Style: "VLOG", Group: Cinematic, Table: r.table, Manufacturer: spec.maker}
	}
	return items, nil
})
