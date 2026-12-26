package release

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelection(t *testing.T) {
	if !Newer("0.1.0-alpha.10", "0.1.0-alpha.9") || !Newer("0.1.0", "0.1.0-rc.1") || Newer("0.1.0-alpha.2", "0.1.0-beta.1") {
		t.Fatal("version precedence")
	}
	u := Updates{}
	list := Listing{Tag: "firmware-g100d-v0.1.10", Assets: []Asset{{Name: "Prismanta-G100D-0.1.10.zip", State: "uploaded", Size: 11}}}
	u.consider(list, "0.1.9")
	if u.Firmware.Version != "" {
		t.Fatal("missing digest")
	}
	list.Assets[0].Digest = "sha256:" + strings.Repeat("a", 64)
	u.consider(list, "0.1.9")
	if u.Firmware.Version != "0.1.10" {
		t.Fatal(u)
	}
}

func TestFirmwareSelection(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, Cache), 0700); err != nil {
		t.Fatal(err)
	}
	for path, v := range map[string]string{File: "0.1.9", filepath.Join(Cache, File): "0.1.10"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte("G100Prismanta v"+v+"\x00PRISM:LIB3\x00"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := Preferred(dir)
	if err != nil || Firmware(b) != "0.1.10" {
		t.Fatal("firmware selection", err)
	}
	if Firmware(append(b, "Prismanta vbad"...)) != "" {
		t.Fatal("ambiguous version accepted")
	}
}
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
