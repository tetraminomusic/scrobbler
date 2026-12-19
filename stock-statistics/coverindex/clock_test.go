package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClockPreference(t *testing.T) {
	dir := t.TempDir()
	pref := filepath.Join(dir, ".walkman-clock-mode")
	first := filepath.Join(dir, "clock")
	if err := initClock(first, pref); err != nil {
		t.Fatal(err)
	}
	if err := setClockMode(first, pref, "off-center"); err != nil {
		t.Fatal(err)
	}
	if err := setClockMode(first, pref, "../invalid"); err == nil {
		t.Fatal("invalid clock position accepted")
	}
	second := filepath.Join(dir, "next-boot")
	if err := initClock(second, pref); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{pref, filepath.Join(first, "current"), filepath.Join(second, "current")} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != "off-center" {
			t.Fatalf("unexpected preference at %s: %q, %v", path, data, err)
		}
	}
}
