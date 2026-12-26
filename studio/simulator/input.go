package simulator

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"runtime"
	"unsafe"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
)

var errCardSize = errors.New("invalid virtual card size")
var leaf = regexp.MustCompile(`^(USER[01]\.DAT|INDEX\.PMI|SWATCH\.PMI|[0-9A-F]{8}\.LUT)$`)

// Mount a private in-memory snapshot. Simulator writes never reach a real card.
func (e *Engine) Open(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		const maxPack = 4 << 20
		errSize := errors.New("invalid NLUT size")
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		b, err := fileio.ReadLimit(f, maxPack, errSize)
		if err != nil {
			return err
		}
		if len(b) < 8 {
			return errSize
		}
		n := e.call("init_pack", uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
		runtime.KeepAlive(b)
		if n != 0 {
			return fmt.Errorf("invalid NLUT: %d", n)
		}
		e.Key(0)
		return nil
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	if sub, err := dir.OpenRoot("PRISM"); err == nil {
		dir = sub
		defer dir.Close()
	}
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return err
	}
	card := map[string][]byte{}
	budget := 12 << 20
	for _, entry := range entries {
		key := entry.Name()
		if !leaf.MatchString(key) || !entry.Type().IsRegular() {
			continue
		}
		b, err := fileio.ReadAt(dir, key, min(128<<10, budget), errCardSize)
		if err != nil {
			return err
		}
		budget -= len(b)
		card[key] = b
	}
	return e.Mount(card, -1, 0)
}
func (e *Engine) MenuOpen() bool { return e.call("is_open") != 0 }
func (e *Engine) Active() bool   { return e.call("lut_active") != 0 }
