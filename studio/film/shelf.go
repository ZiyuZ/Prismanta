package film

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// A shelf is local to this Studio build. It never opens a camera layout.
type Entry struct {
	Name     string
	Excluded bool
	Version  int
	Grain    int // 0 keeps the camera value, 1..4 specify off through strong.
	Tune     Tune
}

func (f Film) Initial() Entry { return Entry{Name: f.Name, Tune: f.Default, Excluded: !f.Featured} }

func (f Film) Valid(e Entry) bool {
	t := e.Tune
	return t.Diffusion >= 0 && t.Diffusion <= 4 && t.Halation >= 0 && t.Halation <= 4 && e.Grain >= 0 && e.Grain <= 4 && !t.VLog && e.Name == f.Name && e.Version >= 0 && e.Version < len(f.Versions) &&
		t.Strength >= 0 && t.Strength <= 100 && t.Warm >= -12 && t.Warm <= 12 &&
		t.Tint >= -12 && t.Tint <= 12 && t.Contrast >= -20 && t.Contrast <= 20 &&
		t.Shadows >= -3 && t.Shadows <= 3 && t.Highlights >= -3 && t.Highlights <= 3
}

type Preferences struct {
	English, Hold, RestoreLast, HalfExit bool
	Key                                  string
	UpdateMode                           int
}

var Keys = []string{"Fn1", "Fn2", "Fn3", "Fn4", "MENU/SET", "DISP"}

const (
	Prompt = iota
	Off
	Auto
)

func DefaultPreferences(english bool) Preferences {
	return Preferences{English: english, Key: "Fn4", RestoreLast: true, HalfExit: true}
}

type Shelf struct {
	Films       []Entry
	LUTs        []LUT
	Preferences Preferences
	// Disk metadata. Saving a draft never acknowledges a camera write.
	Pending     bool   `json:",omitempty"`
	CameraStamp string `json:",omitempty"`
}

func (s Shelf) Equal(other Shelf) bool {
	return s.Preferences == other.Preferences && slices.Equal(s.Films, other.Films) && slices.Equal(s.LUTs, other.LUTs)
}

func Load(path string, films []Film, english bool) (Shelf, error) {
	shelf := Shelf{Preferences: DefaultPreferences(english)}
	if path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			if err := json.Unmarshal(data, &shelf); err != nil {
				return Shelf{}, err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return Shelf{}, err
		}
	}
	p := shelf.Preferences
	if !slices.Contains(Keys, p.Key) || p.UpdateMode < Prompt || p.UpdateMode > Auto {
		return Shelf{}, errors.New("invalid camera preferences")
	}
	entries := shelf.Films
	byName := make(map[string]Film, len(films))
	for _, f := range films {
		byName[f.Name] = f
	}
	for _, e := range entries {
		if f, ok := byName[e.Name]; !ok || !f.Valid(e) {
			return Shelf{}, fmt.Errorf("invalid shelf entry %q", e.Name)
		}
		delete(byName, e.Name)
	}
	for _, f := range films {
		if _, ok := byName[f.Name]; ok {
			entries = append(entries, f.Initial())
		}
	}
	shelf.Films = entries
	if !slices.ContainsFunc(entries, func(e Entry) bool { return !e.Excluded }) {
		return Shelf{}, errors.New("empty film selection")
	}
	luts, err := loadLUTs(shelf.LUTs)
	shelf.LUTs = luts
	return shelf, err
}

func Save(path string, shelf Shelf) error {
	data, err := json.MarshalIndent(shelf, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(path, data)
}

func WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "shelf-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
