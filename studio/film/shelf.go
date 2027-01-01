package film

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

// A shelf is local to this Studio build. It never opens a camera layout.
type Entry struct {
	Name     string
	Excluded bool
	Favorite bool `json:",omitempty"`
	Version  int
	Grain    int // 0 keeps the camera value, 1..4 specify off through strong.
	Tune     Tune
}

func (f Film) Initial() Entry { return Entry{Name: f.Name, Tune: f.Default, Excluded: !f.Featured} }

func (f Film) Valid(e Entry) bool {
	return e.Name == f.Name && e.Version >= 0 && e.Version < len(f.Versions) && !e.Tune.VLog && e.Tune.Valid(e.Grain)
}

// The editor, local shelf and camera layout use the same adjustment ranges.
func (t Tune) Valid(grain int) bool {
	return grain >= 0 && grain <= 4 && t.Diffusion >= 0 && t.Diffusion <= 4 && t.Halation >= 0 && t.Halation <= 4 &&
		t.Strength >= 0 && t.Strength <= 100 && t.Warm >= -12 && t.Warm <= 12 &&
		t.Tint >= -12 && t.Tint <= 12 && t.Contrast >= -20 && t.Contrast <= 20 &&
		t.Shadows >= -3 && t.Shadows <= 3 && t.Highlights >= -3 && t.Highlights <= 3
}

func (p Preferences) HalfMode() int {
	if p.HalfHide {
		return 2
	}
	if p.HalfExit {
		return 1
	}
	return 0
}

type Preferences struct {
	English, Hold, RestoreLast, HalfExit, HalfHide          bool
	LargeText, TemporaryTune                                bool
	SeparateVideo, ExtendedRecording, OpenGate, SynchroScan bool
	ShutterHz10                                             int // Tenths of a Hz
	HideAfter, EffectInfo, OpenPage, BootNotice             int
	Transparency                                            int
	Key                                                     string
	UpdateMode                                              int
}

var Keys = []string{"Fn1", "Fn2", "Fn3", "Fn4", "MENU/SET", "DISP"}

const (
	Prompt = iota
	Off
	Auto
	OnMenu
)

// PMS2 byte 19, bits 2–3. An unset value keeps the standard menu contrast.
const (
	TransparencyMedium = iota
	TransparencyLow
	TransparencyHigh
)

func (p Preferences) Valid() bool {
	return slices.Contains(Keys, p.Key) && p.UpdateMode >= Prompt && p.UpdateMode <= OnMenu &&
		p.Transparency >= TransparencyMedium && p.Transparency <= TransparencyHigh &&
		p.HideAfter >= 0 && p.HideAfter <= 3 && p.EffectInfo >= 0 && p.EffectInfo <= 2 &&
		p.OpenPage >= 0 && p.OpenPage <= 3 && p.BootNotice >= 0 && p.BootNotice <= 2 &&
		p.ShutterHz10 >= 240 && p.ShutterHz10 <= 10000
}

const DefaultHz10 = 500

func (p Preferences) VideoSettings() bool {
	return p.SeparateVideo || p.ExtendedRecording || p.OpenGate || p.SynchroScan || p.ShutterHz10 != DefaultHz10
}

func DefaultPreferences(english bool) Preferences {
	return Preferences{English: english, Key: "Fn4", RestoreLast: true, HalfHide: true, ShutterHz10: DefaultHz10, UpdateMode: Auto}
}

type Shelf struct {
	Films       []Entry
	LUTs        []LUT
	Preferences Preferences
	// Disk metadata. Saving a draft never acknowledges a camera write.
	CompactScans bool
	Pending      bool   `json:",omitempty"`
	CameraStamp  string `json:",omitempty"`
}

func (s Shelf) HasFilmFavorites() bool {
	return slices.ContainsFunc(s.Films, func(e Entry) bool { return !e.Excluded && e.Favorite })
}

func (s Shelf) Equal(other Shelf) bool {
	return s.Preferences == other.Preferences && slices.Equal(s.Films, other.Films) && slices.Equal(s.LUTs, other.LUTs)
}

func Defaults(english bool) (Shelf, error) {
	films, err := Library()
	if err != nil {
		return Shelf{}, err
	}
	return Load("", films, english)
}

func Load(path string, films []Film, english bool) (Shelf, error) {
	shelf := Shelf{Preferences: DefaultPreferences(english)}
	fresh := true
	if path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			fresh = false
			if err := json.Unmarshal(data, &shelf); err != nil {
				return Shelf{}, err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return Shelf{}, err
		}
	}
	if !shelf.Preferences.Valid() {
		return Shelf{}, errors.New("invalid camera preferences")
	}
	byName := WithAliases(films)
	if !fresh && !shelf.CompactScans {
		for i, e := range shelf.Films {
			shelf.Films[i].Version = byName[e.Name].PreviousScan(e.Version)
		}
		shelf.Films = MergeHPS(shelf.Films)
	}
	shelf.CompactScans = true
	for i, e := range shelf.Films {
		if e.Excluded {
			shelf.Films[i].Favorite = false
		}
		if f, ok := byName[e.Name]; !ok || !f.Valid(e) {
			return Shelf{}, fmt.Errorf("invalid shelf entry %q", e.Name)
		}
		delete(byName, e.Name)
	}
	for _, f := range films {
		if _, ok := byName[f.Name]; ok {
			e := f.Initial()
			e.Favorite = fresh && f.DefaultFavorite
			shelf.Films = append(shelf.Films, e)
		}
	}
	if !slices.ContainsFunc(shelf.Films, func(e Entry) bool { return !e.Excluded }) {
		return Shelf{}, errors.New("empty film selection")
	}
	var err error
	shelf.LUTs, err = loadLUTs(shelf.LUTs)
	return shelf, err
}

func Save(path string, shelf Shelf) error {
	shelf.CompactScans = true
	data, err := json.MarshalIndent(shelf, "", "  ")
	if err != nil {
		return err
	}
	return fileio.WriteFile(path, data)
}
