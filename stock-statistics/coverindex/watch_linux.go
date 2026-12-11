package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"syscall"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: coverindex DATABASE HISTORY DIRECTORY")
		os.Exit(2)
	}
	if err := watch(os.Args[1], os.Args[2], os.Args[3]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func watch(database, history, dir string) error {
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0755); err != nil {
		return err
	}
	marker := filepath.Join(dir, "request")
	if err := os.WriteFile(marker, []byte("ready"), 0644); err != nil {
		return err
	}
	fd, err := syscall.InotifyInit()
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	if _, err = syscall.InotifyAddWatch(fd, marker, syscall.IN_CLOSE_NOWRITE); err != nil {
		return err
	}
	if err := os.Chmod(marker, 0644); err != nil {
		return err
	}
	var events [4096]byte
	for {
		_, err := syscall.Read(fd, events[:])
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		output := filepath.Join(dir, "index.json")
		// A previous result must not end polling before the new card is indexed.
		_ = os.Remove(output)
		if err := generate(database, history, output, os.Open); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		debug.FreeOSMemory()
	}
}
