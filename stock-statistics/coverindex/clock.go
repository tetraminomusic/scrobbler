package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func validClockMode(mode string) bool {
	return mode == "right" || mode == "center" || mode == "off-right" || mode == "off-center"
}

func initClock(directory, preference string) error {
	if err := os.Mkdir(directory, 0755); err != nil {
		return err
	}
	if err := os.Chmod(directory, 0755); err != nil {
		return err
	}
	mode := "right"
	if info, err := os.Stat(preference); err == nil && info.Mode().IsRegular() && info.Size() <= 32 {
		if data, err := os.ReadFile(preference); err == nil && validClockMode(strings.TrimSpace(string(data))) {
			mode = strings.TrimSpace(string(data))
		}
	}
	for _, name := range []string{"right", "center", "off-right", "off-center"} {
		if err := writeAtomic(filepath.Join(directory, name), nil); err != nil {
			return err
		}
	}
	return writeAtomic(filepath.Join(directory, "current"), []byte(mode))
}

func validTapeMode(mode string) bool {
	for _, candidate := range tapeModes {
		if candidate == mode {
			return true
		}
	}
	return false
}

var tapeModes = [...]string{"tape-off", "tape-silver", "tape-charcoal", "tape-amber", "tape-custom-1", "tape-custom-2", "tape-custom-3"}

func initTape(directory, preference string) error {
	mode := "tape-off"
	if info, err := os.Stat(preference); err == nil && info.Mode().IsRegular() && info.Size() <= 32 {
		if data, err := os.ReadFile(preference); err == nil && validTapeMode(strings.TrimSpace(string(data))) {
			mode = strings.TrimSpace(string(data))
		}
	}
	for _, name := range tapeModes {
		if err := writeAtomic(filepath.Join(directory, name), nil); err != nil {
			return err
		}
	}
	return writeAtomic(filepath.Join(directory, "tape-current"), []byte(mode))
}

func setTapeMode(directory, preference, mode string) error {
	if !validTapeMode(mode) {
		return fmt.Errorf("invalid cassette mode")
	}
	if err := writeAtomic(preference, []byte(mode)); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(directory, "tape-current"), []byte(mode))
}

func setClockMode(directory, preference, mode string) error {
	if !validClockMode(mode) {
		return fmt.Errorf("invalid clock position")
	}
	if err := writeAtomic(preference, []byte(mode)); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(directory, "current"), []byte(mode))
}
