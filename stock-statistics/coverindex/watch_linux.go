package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

type inputs struct {
	files  [4]os.FileInfo
	mounts string
}

func snapshot(database, history string) (inputs, bool) {
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return inputs{}, false
	}
	state := inputs{mounts: string(mounts)}
	for i, path := range [...]string{history, database, database + "-wal", database + "-journal"} {
		f, err := os.Stat(path)
		if err != nil && (i < 2 || !errors.Is(err, os.ErrNotExist)) {
			return inputs{}, false
		}
		state.files[i] = f
	}
	return state, true
}

func (a inputs) unchanged(b inputs) bool {
	if a.mounts != b.mounts {
		return false
	}
	for i, f := range a.files {
		other := b.files[i]
		if f == nil && other == nil {
			continue
		}
		if f == nil || other == nil || !sameFile(f, other) {
			return false
		}
	}
	return true
}

func main() {
	wrapped := len(os.Args) == 5 && os.Args[4] == "--wrapped"
	if len(os.Args) != 4 && !wrapped {
		fmt.Fprintln(os.Stderr, "usage: coverindex DATABASE HISTORY DIRECTORY [--wrapped]")
		os.Exit(2)
	}
	// Most disk and image work runs on this thread. Let playback and input
	// take priority while the user is listening and using the screen.
	runtime.LockOSThread()
	if priority, err := syscall.Getpriority(syscall.PRIO_PROCESS, 0); err == nil && 20-priority < 8 {
		_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 8)
	}
	if err := watch(os.Args[1], os.Args[2], os.Args[3], wrapped); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func watch(database, history, dir string, wrapped bool) error {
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
	clockDirectory := filepath.Join(dir, "clock")
	clockPreference := filepath.Join(filepath.Dir(history), ".walkman-clock-mode")
	tapePreference := filepath.Join(filepath.Dir(history), ".walkman-cassette-mode")
	if err := initClock(clockDirectory, clockPreference); err != nil {
		return err
	}
	if err := initTape(clockDirectory, tapePreference); err != nil {
		return err
	}
	clockWatch, err := syscall.InotifyAddWatch(fd, clockDirectory, syscall.IN_CLOSE_NOWRITE)
	if err != nil {
		return err
	}
	wrapWatch := -1
	actions := filepath.Join(dir, "actions")
	wrap := wrapSession{directory: dir, actions: actions, serial: make(map[string]int)}
	if wrapped {
		if err := os.Mkdir(actions, 0755); err != nil {
			return err
		}
		if err := os.Chmod(actions, 0755); err != nil {
			return err
		}
		wrapWatch, err = syscall.InotifyAddWatch(fd, actions, syscall.IN_CLOSE_NOWRITE)
		if err != nil {
			return err
		}
		if err := writeAtomic(filepath.Join(actions, "prepare"), []byte("ready")); err != nil {
			return err
		}
	}
	mainWatch, err := syscall.InotifyAddWatch(fd, marker, syscall.IN_CLOSE_NOWRITE)
	if err != nil {
		return err
	}
	if err := os.Chmod(marker, 0644); err != nil {
		return err
	}
	var events [4096]byte
	output := filepath.Join(dir, "index.json")
	var currentState inputs
	var priorOK bool
	var current, previous *coverSession
	pictureWatch := -1
	var lastRefresh time.Time

	refresh := func() error {
		state, stateOK := snapshot(database, history)
		if stateOK && priorOK && time.Since(lastRefresh) < 15*time.Minute && state.unchanged(currentState) {
			if _, err := os.Stat(output); err == nil {
				return nil
			}
		}
		// Invalidate the published index before opening the library again.
		_ = os.Remove(output)
		result, next, err := prepareIndex(database, history, dir)
		if err != nil {
			return err
		}
		wd, err := syscall.InotifyAddWatch(fd, filepath.Join(next.dir, "requests"), syscall.IN_CLOSE_NOWRITE)
		if err != nil {
			_ = os.RemoveAll(next.dir)
			return err
		}
		if err := writeIndex(output, result); err != nil {
			_, _ = syscall.InotifyRmWatch(fd, uint32(wd))
			_ = os.RemoveAll(next.dir)
			return err
		}
		if pictureWatch >= 0 {
			_, _ = syscall.InotifyRmWatch(fd, uint32(pictureWatch))
		}
		if previous != nil {
			_ = os.RemoveAll(previous.dir)
		}
		previous = nil
		if current != nil {
			if stateOK && priorOK && state.mounts == currentState.mounts {
				// Only cached image files can be reused after replacing the
				// index. The old candidate lists and completion map aren't read again.
				current.sources = nil
				current.done = nil
				previous = current
			} else {
				_ = os.RemoveAll(current.dir)
			}
		}
		pictureWatch, current, currentState, priorOK = wd, next, state, stateOK
		lastRefresh = time.Now()
		return nil
	}

	for {
		n, err := syscall.Read(fd, events[:])
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		for offset := 0; offset+syscall.SizeofInotifyEvent <= n; {
			event := events[offset:]
			wd := int(int32(binary.NativeEndian.Uint32(event)))
			mask := binary.NativeEndian.Uint32(event[4:])
			length := int(binary.NativeEndian.Uint32(event[12:]))
			first := offset + syscall.SizeofInotifyEvent
			offset = first + length
			if offset > n {
				break
			}
			if mask&syscall.IN_CLOSE_NOWRITE == 0 {
				continue
			}
			if wd == mainWatch {
				if err := refresh(); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
				continue
			}
			if wd == clockWatch {
				mode := string(bytes.TrimRight(events[first:offset], "\x00"))
				if validClockMode(mode) {
					if err := setClockMode(clockDirectory, clockPreference, mode); err != nil {
						fmt.Fprintln(os.Stderr, err)
					}
				} else if validTapeMode(mode) {
					if err := setTapeMode(clockDirectory, tapePreference, mode); err != nil {
						fmt.Fprintln(os.Stderr, err)
					}
				}
				continue
			}
			if wd == wrapWatch {
				action := string(bytes.TrimRight(events[first:offset], "\x00"))
				if err := wrap.handle(action, database, history); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
				continue
			}
			if wd != pictureWatch || current == nil {
				continue
			}
			number, err := strconv.Atoi(string(bytes.TrimRight(events[first:offset], "\x00")))
			if err != nil {
				continue
			}
			var reuse pictures
			if previous != nil {
				reuse = previous.files
			}
			if err := current.fetch(number, reuse, os.Open); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
}
