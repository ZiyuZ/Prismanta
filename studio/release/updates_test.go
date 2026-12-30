package release

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRollback(t *testing.T) {
	dir := t.TempDir()
	data := map[string][]byte{}
	for _, f := range files {
		data[f] = []byte("new")
	}
	path := filepath.Join(dir, "MyStudio.exe")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replace(dir, "MyStudio.exe", data, func() error { return errors.New("launch failed") }); err == nil {
		t.Fatal("expected startup failure")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "old" {
		t.Fatal("did not restore original app")
	}
}
