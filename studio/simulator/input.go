package simulator

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime"
	"unsafe"
)

var leaf = regexp.MustCompile(`^(USER[01]\.DAT|INDEX\.PMI|SWATCH\.PMI|[0-9A-F]{8}\.LUT)$`)

// Mount a private in-memory snapshot. Simulator writes never reach a real card.
func (e *Engine) Open(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		const maxPack = 4 << 20
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, maxPack+1))
		if err != nil {
			return err
		}
		if len(b) < 8 || len(b) > maxPack {
			return fmt.Errorf("invalid NLUT size")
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
	names, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer names.Close()
	entries, err := names.ReadDir(-1)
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
		f, err := dir.Open(key)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(f, 128*1024+1))
		f.Close()
		if err != nil {
			return err
		}
		budget -= len(b)
		if len(b) > 128*1024 || budget < 0 {
			return fmt.Errorf("invalid virtual card size")
		}
		card[key] = b
	}
	return e.Mount(card, -1, 0)
}
func (e *Engine) MenuOpen() bool { return e.call("is_open") != 0 }
func (e *Engine) Active() bool   { return e.call("lut_active") != 0 }
