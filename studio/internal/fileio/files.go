// Package fileio provides bounded reads and atomic replacement for Studio files.
package fileio

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func ReadLimit(r io.Reader, max int64, tooLarge error) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, tooLarge
	}
	return b, nil
}

func ReadAt(dir *os.Root, name string, max int, tooLarge error) ([]byte, error) {
	f, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadLimit(f, int64(max), tooLarge)
}

// WriteFile publishes a local file in its own directory.
func WriteFile(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	dir, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	return replace(dir, filepath.Base(path), data, false)
}

// Publish keeps the card directory pinned and flushes the new file before rename.
func Publish(dir *os.Root, name string, data []byte) error {
	return replace(dir, name, data, true)
}

func replace(dir *os.Root, name string, data []byte, flush bool) error {
	tmp := "PM-" + rand.Text() + ".tmp"
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil && flush {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = dir.Rename(tmp, name)
	}
	if err != nil {
		_ = dir.Remove(tmp)
	}
	return err
}
