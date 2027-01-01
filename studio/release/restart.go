package release

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var ErrInterruptedUpdate = errors.New("previous Studio update is incomplete")

const previous = ".prismanta-previous"
const startupMarker = "started"

func restart(exe string, data map[string][]byte) error {
	dir, base := filepath.Dir(exe), filepath.Base(exe)
	return replace(dir, base, data, func() error {
		cmd := exec.Command(exe, "--updated")
		cmd.Dir = dir
		if err := cmd.Start(); err != nil {
			return err
		}
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
		marker := filepath.Join(dir, previous, startupMarker)
		poll := time.NewTicker(100 * time.Millisecond)
		defer poll.Stop()
		for range 450 {
			select {
			case <-exited:
				return errors.New("updated Studio exited during startup")
			case <-poll.C:
				if st, err := os.Stat(marker); err == nil && st.Mode().IsRegular() {
					return nil
				}
			}
		}
		_ = cmd.Process.Kill()
		<-exited
		return errors.New("updated Studio did not start")
	})
}
func replace(dir, base string, data map[string][]byte, start func() error) (err error) {
	old := filepath.Join(dir, previous)
	if strings.EqualFold(base, startupMarker) {
		return invalid
	}
	for _, name := range files {
		if name != app && strings.EqualFold(name, base) {
			return invalid
		}
	}
	stage, err := os.MkdirTemp(dir, ".studio-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, name := range files {
		if len(data[name]) == 0 {
			return invalid
		}
		if err = os.WriteFile(filepath.Join(stage, name), data[name], 0600); err != nil {
			return err
		}
	}
	if err = os.Mkdir(old, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrInterruptedUpdate
		}
		return err
	}
	var moved, installed []string
	defer func() {
		if err == nil {
			return
		}
		// The child can acknowledge startup and exit before the next poll.
		// A partial rollback must not look like a completed update.
		if e := os.Remove(filepath.Join(old, startupMarker)); e != nil && !os.IsNotExist(e) {
			err = errors.Join(err, e)
		}
		for _, name := range installed {
			err = errors.Join(err, os.Rename(filepath.Join(dir, name), filepath.Join(stage, name)))
		}
		for _, name := range moved {
			err = errors.Join(err, os.Rename(filepath.Join(old, name), filepath.Join(dir, name)))
		}
		_ = os.Remove(old)
	}()
	for _, src := range files {
		name := src
		if name == app {
			name = base
		}
		path := filepath.Join(dir, name)
		if info, e := os.Lstat(path); e == nil {
			if !info.Mode().IsRegular() {
				return invalid
			}
			if err = os.Rename(path, filepath.Join(old, name)); err != nil {
				return err
			}
			moved = append(moved, name)
		} else if !os.IsNotExist(e) {
			return e
		}
		if err = os.Rename(filepath.Join(stage, src), path); err != nil {
			return err
		}
		installed = append(installed, name)
	}
	return start()
}

// Only clean up files owned by an acknowledged update. A partial rollback
// without a startup marker must remain available for manual recovery.
func Started(exe string, updated bool) {
	old := filepath.Join(filepath.Dir(exe), previous)
	if st, err := os.Lstat(old); err != nil || !st.IsDir() {
		return
	}
	marker := filepath.Join(old, startupMarker)
	var parent *os.Process
	if updated {
		// The previous Studio waits for this marker before exiting. Keep it
		// until that process actually exits, however long shutdown takes.
		parent, _ = os.FindProcess(os.Getppid())
		f, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			if parent != nil {
				_ = parent.Release()
			}
			return
		}
		f.Close()
		if parent == nil {
			return
		} // Retry cleanup on the next launch.
	} else if st, err := os.Lstat(marker); err != nil || !st.Mode().IsRegular() {
		return
	}
	go func() {
		if parent != nil {
			if _, err := parent.Wait(); err != nil {
				return
			}
		}
		// The v0.6.2 parent backed up all nine entries before launching us.
		for _, name := range legacyFiles {
			if name == app {
				name = filepath.Base(exe)
			}
			if err := os.Remove(filepath.Join(old, name)); err != nil && !os.IsNotExist(err) {
				return
			}
		}
		_ = os.Remove(marker)
		_ = os.Remove(old)
	}()
}
