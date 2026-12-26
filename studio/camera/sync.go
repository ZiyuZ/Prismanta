package camera

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/film"
)

type Volume struct {
	Drive, Root string
	Serial      uint32
	ReadOnly    bool
}
type Detector func() (Volume, error)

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
	detect        Detector
	before        snapshot
}

type snapshot struct {
	index, settings []byte
	layout          layout
}

// The editable shelf also includes local LUTs missing from the card.
func (p *Plan) CameraLUTCount() int {
	l := p.before.layout
	return len(l.rows) - l.films
}

func read(dir *os.Root, name string, max int) ([]byte, error) {
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > max {
		return nil, ErrInvalid
	}
	return data, nil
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

func open(v Volume) (*os.Root, error) {
	dir, err := openLibrary(v)
	if err != nil {
		return nil, err
	}
	fw, err := read(dir, "FW.BIN", 0x70000)
	if err != nil || !bytes.HasPrefix(fw, []byte("G100")) || !bytes.Contains(fw, []byte("\x00PRISM:LIB3\x00")) {
		dir.Close()
		return nil, ErrInstall
	}
	return dir, nil
}

func current(dir *os.Root) (snapshot, error) {
	index, err := read(dir, "INDEX.PMI", 12+28*limit)
	if err != nil {
		return snapshot{}, err
	}
	var slots [2][]byte
	for i, name := range []string{"USER0.DAT", "USER1.DAT"} {
		slots[i], err = read(dir, name, 24+12*limit)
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
	dir, err := open(v)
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
	incoming, err := readShelf(local, idx, s.layout, func(id uint32) ([]byte, error) { return read(dir, lutName(id), 2220) })
	if err != nil {
		return nil, err
	}
	incoming.CameraStamp = stamp(v, s.index, s.settings)
	return &Plan{Target: v, Camera: incoming, Local: local, detect: detect, before: s, Conflict: local.CameraStamp != incoming.CameraStamp}, nil
}

func (p *Plan) unchanged(dir *os.Root) error {
	s, err := current(dir)
	if err != nil {
		return err
	}
	if !bytes.Equal(s.index, p.before.index) || !bytes.Equal(s.settings, p.before.settings) {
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
	if err := p.unchanged(dir); err != nil {
		return film.Shelf{}, err
	}
	return p.Camera, nil
}

// Publish through an exclusive temporary file in the already opened
// directory. Never follow an arbitrary drive letter or an existing temp file.
func replace(dir *os.Root, name string, data []byte) error {
	tmp := "PM-" + rand.Text() + ".tmp"
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = dir.Rename(tmp, name)
	}
	if err != nil {
		_ = dir.Remove(tmp)
	}
	return err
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
	for offset := 12; offset < len(before); offset += 28 {
		if next.resources[le.Uint32(before[offset:])] == nil {
			idx = append(idx, before[offset:offset+28]...)
		}
	}
	n := (len(idx) - 12) / 28
	if n > limit {
		return nil, ErrInvalid
	}
	le.PutUint32(idx[4:], uint32(n))
	le.PutUint32(idx[8:], checksum(idx[12:]))
	return idx, nil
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
	bridge, err := transitionIndex(p.before.index, next)
	if err != nil {
		return empty, err
	}
	if err = p.detect.check(p.Target); err != nil {
		return empty, err
	}
	dir, err := open(p.Target)
	if err != nil {
		return empty, err
	}
	defer dir.Close()
	if err = p.unchanged(dir); err != nil {
		return empty, err
	}
	changed := false
	for id, data := range next.resources {
		name := lutName(id)
		old, err := read(dir, name, len(data))
		if err == nil && bytes.Equal(data, old) {
			continue
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, ErrInvalid) {
			return empty, err
		}
		if err = replace(dir, name, data); err != nil {
			return empty, err
		}
		changed = true
	}
	// A long resource upload can span a camera-side settings change.
	if changed {
		if err = p.unchanged(dir); err != nil {
			return empty, err
		}
	}
	if !bytes.Equal(bridge, p.before.index) {
		if err = replace(dir, "INDEX.PMI", bridge); err != nil {
			return empty, err
		}
	}
	if err = replace(dir, fmt.Sprintf("USER%d.DAT", l.revision%2), settings); err != nil {
		return empty, err
	}
	if !bytes.Equal(bridge, next.index) {
		if err = replace(dir, "INDEX.PMI", next.index); err != nil {
			return empty, err
		}
	}
	if err = replace(dir, "SWATCH.PMI", next.swatches); err != nil {
		return empty, err
	}
	final, err := current(dir)
	if err != nil {
		return empty, err
	}
	if !bytes.Equal(final.index, next.index) || !bytes.Equal(final.settings, settings) {
		return empty, ErrChanged
	}
	if err = p.detect.check(p.Target); err != nil {
		return empty, err
	}
	saved := p.Local
	saved.CameraStamp = stamp(p.Target, next.index, settings)
	saved.Pending = false
	return saved, nil
}
