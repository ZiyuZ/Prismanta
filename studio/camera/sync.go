package camera

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
	"github.com/ZiyuZ/Prismanta/studio/release"
)

type Volume struct {
	Drive, Root string
	Serial      uint32
	ReadOnly    bool
}
type Detector func() (Volume, error)

type Connection struct {
	Volume
	Stamp, Installed string
	Multiple         bool
}

// A stamp starts with the volume serial, followed by the library digest.
func (c Connection) SameCard(saved string) bool {
	serial, digest, ok := strings.Cut(c.Stamp, "-")
	return ok && len(serial) == 8 && serial != "00000000" && digest != "" &&
		strings.HasPrefix(saved, serial+"-")
}

// Probe reads the library index, settings and installed firmware version.
func Probe(detect Detector) Connection {
	v, err := detect()
	if err != nil {
		return Connection{Multiple: errors.Is(err, ErrMultiple)}
	}
	c := Connection{Volume: v}
	dir, err := openLibrary(v)
	if err != nil {
		return c
	}
	defer dir.Close()
	if s, err := current(dir); err == nil {
		c.Stamp = stamp(v, s.index, s.settings)
	}
	if fw, err := read(dir, "FW.BIN", release.MaxImageSize); err == nil {
		c.Installed = release.Firmware(fw)
	}
	return c
}

func (detect Detector) check(target Volume) error {
	v, err := detect()
	if err != nil {
		return err
	}
	if v != target {
		return ErrTarget
	}
	return nil
}

type Plan struct {
	Target        Volume
	Camera, Local film.Shelf
	Conflict      bool
	CompactScans  bool
	detect        Detector
	before        snapshot
}

type snapshot struct {
	index, settings []byte
	layout          layout
}

// The camera omits unpinned defaults from its saved layout. Count the
// catalog instead, before merging the local-only LUTs into the editor.
func (p *Plan) CameraLUTCount() int {
	count := 0
	for i := indexHeader; i < len(p.before.index); i += indexRowSize {
		if p.before.index[i+4] == 0 {
			count++
		}
	}
	return count
}

func read(dir *os.Root, name string, max int) ([]byte, error) {
	if name == "INDEX.PMI" || name == "PRISM/INDEX.PMI" {
		return fileio.ReadAt(dir, name, max, ErrLibraryFull)
	}
	return fileio.ReadAt(dir, name, max, ErrInvalid)
}

func openLibrary(v Volume) (*os.Root, error) {
	root, err := os.OpenRoot(v.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.OpenRoot("PRISM")
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrInstall
	}
	return dir, err
}

var ErrFavorites = errors.New("firmware does not support film favorites")

func supportsFavorites(image []byte) bool {
	return bytes.Contains(image, []byte("\x00PRISM:FAV1\x00"))
}

func open(v Volume, video, favorites bool) (*os.Root, error) {
	dir, err := openLibrary(v)
	if err != nil {
		return nil, err
	}
	fw, err := read(dir, "FW.BIN", release.MaxImageSize)
	if err != nil || !bytes.HasPrefix(fw, []byte("G100")) || !bytes.Contains(fw, []byte("\x00PRISM:LIB3\x00")) || video && !supportsVideo(fw) {
		dir.Close()
		return nil, ErrInstall
	}
	if favorites && !supportsFavorites(fw) {
		dir.Close()
		return nil, ErrFavorites
	}
	return dir, nil
}

func current(dir *os.Root) (snapshot, error) {
	index, err := read(dir, "INDEX.PMI", maxIndexSize)
	if err != nil {
		return snapshot{}, err
	}
	var slots [2][]byte
	for i, name := range []string{"USER0.DAT", "USER1.DAT"} {
		slots[i], err = read(dir, name, maxLayoutSize)
		if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrInvalid) {
			return snapshot{}, err
		}
	}
	return snapshotFrom(index, slots[0], slots[1])
}

func snapshotFrom(index, first, second []byte) (snapshot, error) {
	s := snapshot{index: index}
	for i, data := range [][]byte{first, second} {
		if l, err := decodeLayout(data, i); err == nil && l.revision > s.layout.revision {
			s.layout = l
			s.settings = data
		}
	}
	if s.settings == nil {
		return s, ErrInvalid
	}
	return s, nil
}

func Inspect(detect Detector, local film.Shelf) (*Plan, error) {
	v, err := detect()
	if err != nil {
		return nil, err
	}
	dir, err := open(v, false, local.HasFilmFavorites())
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	s, err := current(dir)
	if err != nil {
		return nil, err
	}
	idx, err := decodeIndex(s.index)
	if err != nil {
		return nil, err
	}
	compact, err := s.layout.compactScans(idx)
	if err != nil {
		return nil, err
	}
	incoming, err := readShelf(local, idx, s.layout, func(id uint32) ([]byte, error) { return read(dir, lutName(id), 2220) })
	if err != nil {
		return nil, err
	}
	if !s.layout.prefs.SeparateVideo {
		n := len(incoming.Films)
		incoming.Films = film.MergeHPS(incoming.Films)
		compact = compact || len(incoming.Films) != n
	}
	incoming.CameraStamp = stamp(v, s.index, s.settings)
	return &Plan{Target: v, Camera: incoming, Local: local, detect: detect, before: s, CompactScans: compact, Conflict: local.CameraStamp != incoming.CameraStamp}, nil
}

func checkSnapshot(dir *os.Root, index, settings []byte) error {
	s, err := current(dir)
	if err != nil {
		return err
	}
	if !bytes.Equal(s.index, index) || !bytes.Equal(s.settings, settings) {
		return ErrChanged
	}
	return nil
}

// Accept a read only after the same volume and revision are still present.
func (p *Plan) Read() (film.Shelf, error) {
	if err := p.detect.check(p.Target); err != nil {
		return film.Shelf{}, err
	}
	dir, err := openLibrary(p.Target)
	if err != nil {
		return film.Shelf{}, err
	}
	defer dir.Close()
	if err := checkSnapshot(dir, p.before.index, p.before.settings); err != nil {
		return film.Shelf{}, err
	}
	return p.Camera, nil
}

type cardWriter struct {
	dir      *os.Root
	progress Progress
	report   func(Progress)
}

// Stop on the first error. Only published files count towards progress.
func (w *cardWriter) publish(files ...cardFile) error {
	for _, file := range files {
		if err := fileio.Publish(w.dir, file.name, file.data); err != nil {
			return err
		}
		if w.report != nil {
			w.progress.Done++
			w.report(w.progress)
		}
	}
	return nil
}

func verifyFile(dir *os.Root, name string, data []byte) error {
	got, err := read(dir, name, len(data))
	if err != nil {
		return err
	}
	if !bytes.Equal(got, data) {
		return ErrInvalid
	}
	return nil
}

// Keep the previous layout mountable across a disconnect between index
// and layout publication, including when a selected film was removed.
func transitionIndex(before []byte, next catalog) ([]byte, error) {
	idx := bytes.Clone(next.index)
	// A firmware update can reuse unchanged resources without rewriting them.
	present := make(map[uint32]bool)
	for offset := indexHeader; offset < len(idx); offset += indexRowSize {
		present[le.Uint32(idx[offset:])] = true
	}
	for offset := indexHeader; offset < len(before); offset += indexRowSize {
		if !present[le.Uint32(before[offset:])] {
			idx = append(idx, before[offset:offset+indexRowSize]...)
		}
	}
	if len(idx) > maxIndexSize {
		return nil, ErrLibraryFull
	}
	finishIndex(idx)
	return idx, nil
}

func (next catalog) revisionFiles(before []byte, l layout, settings []byte) ([]cardFile, error) {
	bridge, err := transitionIndex(before, next)
	if err != nil {
		return nil, err
	}
	// Keep both revisions mountable until the new layout is in place.
	var files []cardFile
	if !bytes.Equal(bridge, before) {
		files = append(files, cardFile{"INDEX.PMI", bridge})
	}
	files = append(files, cardFile{fmt.Sprintf("USER%d.DAT", l.revision%2), settings})
	if !bytes.Equal(bridge, next.index) {
		files = append(files, cardFile{"INDEX.PMI", next.index})
	}
	files = append(files, cardFile{"SWATCH.PMI", next.swatches})
	return files, nil
}

// Commit runs only after the user confirms the exact snapshot in this plan.
func (p *Plan) Commit() (film.Shelf, error) {
	var empty film.Shelf
	if p.Target.ReadOnly {
		return empty, ErrReadOnly
	}
	next, l, err := build(p.Local, p.before.layout)
	if err != nil {
		return empty, err
	}
	settings := l.encode()
	files, err := next.revisionFiles(p.before.index, l, settings)
	if err != nil {
		return empty, err
	}
	if err = p.detect.check(p.Target); err != nil {
		return empty, err
	}
	dir, err := open(p.Target, l.prefs.VideoSettings(), p.Local.HasFilmFavorites())
	if err != nil {
		return empty, err
	}
	defer dir.Close()
	if err = checkSnapshot(dir, p.before.index, p.before.settings); err != nil {
		return empty, err
	}
	for id, data := range next.resources {
		name := lutName(id)
		old, err := read(dir, name, len(data))
		if err == nil && bytes.Equal(data, old) {
			continue
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrInvalid) {
			return empty, err
		}
		if err = fileio.Publish(dir, name, data); err != nil {
			return empty, err
		}
	}
	// Even comparing unchanged resources can span a settings change.
	if err = checkSnapshot(dir, p.before.index, p.before.settings); err != nil {
		return empty, err
	}
	writer := cardWriter{dir: dir}
	if err = writer.publish(files...); err != nil {
		return empty, err
	}
	if err = checkSnapshot(dir, next.index, settings); err != nil {
		return empty, err
	}
	if err = p.detect.check(p.Target); err != nil {
		return empty, err
	}
	saved := p.Local
	saved.CameraStamp = stamp(p.Target, next.index, settings)
	saved.Pending = false
	return saved, nil
}
