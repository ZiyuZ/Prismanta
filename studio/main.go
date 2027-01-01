package main

import (
	_ "embed"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/native"
	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed prismanta.png
var studioIcon []byte

type slot struct {
	diffusion, halation *ui.Signal[int]
	film.Film
	grain              *ui.Signal[int]
	icon               *ui.Bitmap
	version            *ui.Signal[string]
	included, favorite *ui.Signal[bool]
	scans              []string

	strength, contrast  *ui.Signal[float64]
	warm, tint          *ui.Signal[float64]
	shadows, highlights *ui.Signal[float64]
}

func makeSlot(f film.Film, e film.Entry) *slot {
	f = f.ForScans(e.Version, 0)
	names := []string{f.Name}
	for _, scan := range f.Versions[1:] {
		names = append(names, scan.Name)
	}
	n := func(i int) *ui.Signal[float64] { return ui.NewSignal(float64(i)) }
	p := e.Tune
	return &slot{
		Film: f, diffusion: ui.NewSignal(p.Diffusion), halation: ui.NewSignal(p.Halation), grain: ui.NewSignal(e.Grain), icon: ui.NewBitmap(native.Canister(f.Versions[0].Name)),
		scans: names, version: ui.NewSignal(names[e.Version]),
		included: ui.NewSignal(!e.Excluded), favorite: ui.NewSignal(e.Favorite && !e.Excluded),
		strength: n(p.Strength), contrast: n(p.Contrast),
		warm: n(p.Warm), tint: n(p.Tint),
		shadows: n(p.Shadows), highlights: n(p.Highlights),
	}
}

func (f *slot) entry() film.Entry {
	return film.Entry{
		Excluded: !f.included.Get(), Favorite: f.included.Get() && f.favorite.Get(), Grain: f.grain.Get(),
		Name: f.Name, Version: slices.Index(f.scans, f.version.Get()),
		Tune: film.Tune{Diffusion: f.diffusion.Get(), Halation: f.halation.Get(),
			Strength: int(f.strength.Get()), Contrast: int(f.contrast.Get()),
			Warm: int(f.warm.Get()), Tint: int(f.tint.Get()),
			Shadows: int(f.shadows.Get()), Highlights: int(f.highlights.Get()),
		},
	}
}

func (f *slot) reset() {
	e := f.Initial()
	e.Grain, e.Tune.Diffusion, e.Tune.Halation = 1, 1, 1 // 0 preserves the card value.
	f.apply(e)
}

// Selection in the library is independent of the film's tuning.
func (f *slot) apply(e film.Entry) {
	f.version.Set(f.scans[e.Version])
	f.grain.Set(e.Grain)
	f.diffusion.Set(e.Tune.Diffusion)
	f.halation.Set(e.Tune.Halation)
	f.strength.Set(float64(e.Tune.Strength))
	f.contrast.Set(float64(e.Tune.Contrast))
	f.warm.Set(float64(e.Tune.Warm))
	f.tint.Set(float64(e.Tune.Tint))
	f.shadows.Set(float64(e.Tune.Shadows))
	f.highlights.Set(float64(e.Tune.Highlights))
}

type studio struct {
	simulatorSupport
	dryRun                        bool
	lastLUT                       *ui.Signal[bool]
	paneWidth                     *ui.Signal[float32]
	paneHidden                    *ui.Signal[bool]
	dialog                        *ui.Signal[*dialog]
	reload                        *ui.Signal[int]
	detect                        camera.Detector
	connection                    *ui.Signal[camera.Connection]
	probeID                       int
	deferredRead, localSaveFailed bool
	flow                          *ui.Signal[step]
	setup                         *installation
	device                        camera.Device
	folder                        string
	settings                      settings
	firmware                      *ui.Signal[string]
	checking                      *ui.Signal[bool]
	checker                       release.Checker
	closing                       bool
	writing                       bool
	window                        *mygo.Window
	path                          string
	catalog                       map[string]film.Film
	slots                         map[string]*slot
	order                         *ui.Signal[[]string]
	saved                         *ui.Signal[film.Shelf]
	prefs                         preferences
	page, sample                  *ui.Signal[int]
	selected                      *ui.Signal[string]
	english, compare              *ui.Signal[bool]
	wipe                          *ui.Signal[float64]
	photos                        [len(samplePhotos)]*photo
	photoOrder                    *ui.Signal[photoOrder]
	samples                       *ui.Signal[samplePair]
	loadingSample                 *ui.Signal[bool]
	local                         *ui.Signal[*photo]
	camera                        *ui.Bitmap
	logo                          *ui.Bitmap
	maximized                     *ui.Signal[bool]
	luts                          map[int]*lutSlot
	lutOrder                      *ui.Signal[[]int]
	nextID                        int
	importing                     *ui.Signal[bool]
	lutIndex                      *ui.Signal[int]
	filmTab, lutTab               *ui.Signal[int]
	filmScroll                    *ui.ScrollState
	filmDetail                    *ui.Signal[string]
	filmFilter, browseFilter      *libraryFilter
	lutFilter                     *libraryFilter
	gallery                       *galleryState
	look                          *ui.Signal[*film.CreatorLook]
	refreshing                    *ui.Signal[bool]
	downloads                     *ui.Signal[map[string]int]
	community                     []film.CreatorLook
}

func newStudio(path string) (*studio, error) {
	return openStudio(path, false)
}
func openStudio(path string, english bool) (*studio, error) {
	films, err := film.Library()
	if err != nil {
		return nil, err
	}
	shelf, err := film.Load(path, films, english)
	if err != nil {
		return nil, err
	}
	community, err := film.Community()
	if err != nil {
		return nil, err
	}
	byName := film.WithAliases(films)
	slots := map[string]*slot{}
	var names []string
	for _, e := range shelf.Films {
		slots[e.Name] = makeSlot(byName[e.Name], e)
		names = append(names, e.Name)
	}
	body, err := ui.DecodeBitmap(embedded("studio/assets/g100d_hero.png"))
	if err != nil {
		return nil, err
	}
	logo, err := ui.DecodeBitmap(studioIcon)
	if err != nil {
		return nil, err
	}
	a := &studio{checking: ui.NewSignal(false), flow: ui.NewSignal(desktop), firmware: ui.NewSignal(""), paneWidth: ui.NewSignal(paneWidth), paneHidden: ui.NewSignal(false), dialog: ui.NewSignal[*dialog](nil), reload: ui.NewSignal(0), path: path, catalog: byName, slots: slots, order: ui.NewSignalFunc(names, slices.Equal), saved: ui.NewSignalFunc(shelf, func(a, b film.Shelf) bool {
		return a.Pending == b.Pending && a.CameraStamp == b.CameraStamp && a.Equal(b)
	}), prefs: makePrefs(shelf.Preferences),
		selected: ui.NewSignal(names[0]), page: ui.NewSignal(0), sample: ui.NewSignal(autoSample), photoOrder: ui.NewSignal(shufflePhotos()), english: ui.NewSignal(english),
		compare: ui.NewSignal(false), wipe: ui.NewSignal(50.0), local: ui.NewSignal[*photo](nil), camera: body,
		logo: logo, maximized: ui.NewSignal(false), community: community, filmTab: ui.NewSignal(filmLibraryTab), filmScroll: ui.NewScrollState(), filmDetail: ui.NewSignal(""), lutTab: ui.NewSignal(discoverTab), refreshing: ui.NewSignal(false),
		luts: map[int]*lutSlot{}, lutOrder: ui.NewSignalFunc([]int{}, slices.Equal), lutIndex: ui.NewSignal(0), lastLUT: ui.NewSignal(false), importing: ui.NewSignal(false)}
	a.downloads = ui.NewSignalFunc[map[string]int](nil, maps.Equal)
	a.browseFilter = newLibraryFilter()
	a.filmFilter, a.lutFilter = newLibraryFilter(), newLibraryFilter()
	a.look = ui.NewSignal[*film.CreatorLook](nil)
	a.samples = ui.NewSignal(samplePair{})
	a.loadingSample = ui.NewSignal(false)
	a.connection = ui.NewSignal(camera.Connection{})
	a.appendLUTs(shelf.LUTs)
	return a, nil
}

func (a *studio) entries() film.Shelf {
	order := a.order.Get()
	entries := make([]film.Entry, 0, len(order))
	for _, name := range order {
		entries = append(entries, a.slots[name].entry())
	}
	return film.Shelf{Films: entries, LUTs: a.lutEntries(), Preferences: a.prefs.value()}
}

func (a *studio) selectedFilms() []string {
	var names []string
	for _, name := range a.order.Get() {
		if a.slots[name].included.Get() {
			names = append(names, name)
		}
	}
	return names
}

func (a *studio) confirmClose(e *mygo.CloseEvent) {
	if a.closing {
		return
	}
	if a.writing {
		e.PreventDefault()
		return
	}
	if !a.unsaved() {
		return
	}
	e.PreventDefault()
	a.window.Update(func() {
		if !a.writing && !a.closing {
			a.askToClose()
		}
	})
}

func main() {
	options, message, err := parseLaunch(os.Args[1:])
	if err != nil {
		fmt.Fprintln(consoleOutput(os.Stderr), err)
		os.Exit(2)
	}
	if message != "" {
		fmt.Fprint(consoleOutput(os.Stdout), message)
		return
	}
	path, err := options.path()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		langs := mygo.App.PreferredLanguages()
		english := len(langs) > 0 && !strings.HasPrefix(strings.ToLower(langs[0]), "zh")
		// A broken shelf must not prevent recovery from the command line.
		if options.reset && !resetBeforeLaunch(path, lang(english)) {
			mygo.App.Quit()
			return
		}
		settings := loadSettings(path, english)
		a, err := openStudio(path, settings.English)
		if err != nil {
			mygo.Dialog.Error("Prismanta Studio", err.Error())
			mygo.App.Quit()
			return
		}
		a.settings = settings
		a.downloads.Set(settings.Downloads)
		exe, _ := os.Executable()
		a.folder = filepath.Dir(exe)
		image, _ := release.BundledFirmware(a.folder)
		a.firmware.Set(release.Firmware(image))
		if !options.dryRun {
			a.detect = camera.Detect
			a.device = camera.Backend(a.folder)
		}
		if a.startSim(options) {
			return
		}
		a.start(options)
		a.page.Set(options.page)
		a.window = mygo.NewWindow(mygo.WindowOptions{
			Title: "Prismanta Studio", Width: 1220, Height: 760,
			TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
			MinWidth: 940, MinHeight: 640, Content: ui.View(a.view),
		})
		if err := a.window.SetIcon(studioIcon); err != nil {
			log.Print(err)
		}
		a.maximized.Set(a.window.IsMaximized())
		a.window.OnMaximize(func() { a.maximized.Set(true) })
		a.window.OnUnmaximize(func() { a.maximized.Set(false) })
		a.window.OnClose(a.confirmClose)
		if options.dryRun {
			return
		}
		changed := func() { a.window.Update(a.checkConnection) }
		if !camera.WatchVolumes(a.window.NativeHandle(), changed) {
			a.window.OnFocus(changed)
		}
		changed()
		release.Started(exe, options.updated)
		if !options.fresh && !a.settings.ManualUpdates && a.flow.Peek() == desktop {
			a.window.Update(func() { a.checkUpdates(false) })
		}
		a.window.OnClosed(func() {
			a.closing = true
			a.closeSim()
		})
	})
	err = mygo.App.Run()
	if err != nil {
		log.Fatal(err)
	}
}
