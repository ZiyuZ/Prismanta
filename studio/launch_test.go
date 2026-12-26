package main

import "testing"

func TestLaunch(t *testing.T) {
	if _, text, err := parseLaunch([]string{"--help"}); err != nil || text == "" {
		t.Fatal("help should bypass Studio")
	}
	if _, _, err := parseLaunch([]string{"--luts", "--films"}); err == nil {
		t.Fatal("ambiguous start page")
	}
	l, _, err := parseLaunch([]string{"--fresh", "--preferences"})
	if err != nil || l.page != 3 {
		t.Fatal(l, err)
	}
	if path, err := l.path(); err != nil || path != "" {
		t.Fatal("temporary mode should not use the shelf")
	}
}
