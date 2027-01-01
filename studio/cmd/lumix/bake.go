package main

import (
	"encoding/binary"
	"fmt"
	"image"
	_ "image/jpeg"
	"io/fs"
	"os"
	"path/filepath"

	assets "github.com/ZiyuZ/Prismanta"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
	_ "golang.org/x/image/webp"
)

func photoSamples() ([][3]int, error) {
	paths, err := fs.Glob(assets.Files, "studio/assets/samples/*")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no reference photos in studio/assets/samples")
	}
	var pixels [][3]int
	for _, path := range paths {
		f, err := assets.Files.Open(path)
		if err != nil {
			return nil, err
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		bounds := img.Bounds()
		for i := range 40 {
			for j := range 40 {
				r, g, b, _ := img.At(bounds.Min.X+i*bounds.Dx()/40, bounds.Min.Y+j*bounds.Dy()/40).RGBA()
				pixels = append(pixels, [3]int{int(r >> 8), int(g >> 8), int(b >> 8)})
			}
		}
	}
	return pixels, nil
}

func bake(path, cinemaCode string, photos [][3]int) (film.LUT, error) {
	f, err := os.Open(path)
	if err != nil {
		return film.LUT{}, err
	}
	defer f.Close()
	v, err := film.BakeCube(path, f, cinemaCode, photos)
	if err != nil {
		return film.LUT{}, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

func buildCinema(root string, photos [][3]int) error {
	items, err := film.Cinema()
	if err != nil {
		return err
	}
	var pack []byte
	for _, c := range items {
		name, ok := cinemaSources[c.Code]
		if !ok {
			return fmt.Errorf("missing cinema source for %s", c.Code)
		}
		v, err := bake(filepath.Join(root, name+".cube"), c.Code, photos)
		if err != nil {
			return err
		}
		if !v.VLog {
			return fmt.Errorf("%s: expected V-Log input", name)
		}
		c.Table = v.Custom.Table
		rec, _ := c.LUT().CameraRecord()
		data := rec.Pack()
		if pack == nil {
			pack = data
		} else {
			pack = append(pack, data[8:]...)
		}
	}
	binary.LittleEndian.PutUint16(pack[4:], uint16(len(items)))
	const output = "studio/film/cinema.nlut"
	if err := fileio.WriteFile(output, pack); err != nil {
		return err
	}
	fmt.Printf("%s: %d looks\n", output, len(items))
	return nil
}

// Use exact filenames to distinguish log curves and display transforms.
var cinemaSources = map[string]string{
	"arri_classic_709": "ARRI_LogC3-to-Gamma24_Rec709_D65-Classic_33",
	"arri_709_v1":      "ARRI_LogC3-to-Gamma24_Rec709_D65-v1_33",
	"arri_9110":        "9110-Dream",
	"arri_3410":        "3410-Film-Teal-and-orange",
	"arri_6310":        "6310-Pastel",
	"arri_3240":        "3240-Faded",
	"arri_1111":        "1111-Black-and-White",
	"arri_3150":        "3150-Film-process-Bleach-bypass",
	"arri_6240":        "6240-Winter",
	"arri_8170":        "8170-70s",
	"varicam_warm":     "LoCon Warm 33 E-E",
	"varicam_cool":     "LoCon Cool 33 E-E",
	"varicam_vintage":  "Vintage 33 E-E",
	"varicam_fashion1": "Fashion 1 33 E-E",
	"varicam_rose1":    "Rose 1 33 E-E",
	"leica_classic":    "Classic_Rec709",
	"leica_pure":       "Leica_Pure_Rec2020_LLog_to_Rec709_Gamma24_65",
	"leica_cine":       "Leica_Cine_Rec2020_LLog_to_Rec709_Gamma24_65_",
	"leica_spectra":    "Leica_Spectra_Rec2020_LLog_to_Rec709_Gamma24_65",
	"mavic3_vivid":     "DJI Mavic 3 D-Log to Rec.709 vivid V1",
	"mavic4_709":       "DJI Mavic 4 Pro D-Log to Rec.709 V1",
	"mavic4_vivid":     "DJI Mavic 4 Pro D-Log to Rec.709 vivid V1",
	"sony_s709":        "Slog3-S-Gamut3.Cine_To_s709_V200",
	"sony_cool":        "SL3SG3CtoCool_709",
	"sony_warm":        "SL3SG3CtoWarm_709",
	"sony_vintage":     "SL3SG3CtoVintage_709",
}
