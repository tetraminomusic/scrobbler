package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type wrapSession struct {
	directory, actions string
	prepared           bool
	serial             map[string]int
	latest             recap
	input              os.FileInfo
}

func (s *wrapSession) handle(action, database, history string) error {
	if action == "prepare" {
		if s.prepared {
			return nil
		}
		// All unused tickets share one tmpfs inode and data page. Publishing
		// an individual serial atomically replaces just that directory entry.
		zero := filepath.Join(s.directory, "wrap-zero")
		if err := writeAtomic(zero, []byte("0")); err != nil {
			return err
		}
		for year := 1970; year <= 2099; year++ {
			if err := os.Link(zero, filepath.Join(s.actions, "year-"+strconv.Itoa(year))); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
		}
		if err := writeAtomic(filepath.Join(s.directory, "wrap-ready"), []byte("ready")); err != nil {
			return err
		}
		s.prepared = true
		return nil
	}
	kind, number, ok := strings.Cut(action, "-")
	year, err := strconv.Atoi(number)
	if !ok || (kind != "year" && kind != "save") || err != nil || year < 1970 || year > 2099 || number != strconv.Itoa(year) {
		return nil
	}
	s.serial[action]++
	serial := s.serial[action]
	if err := writeAtomic(filepath.Join(s.actions, action), []byte(strconv.Itoa(serial))); err != nil {
		return err
	}
	reply := wrapReply{Serial: serial}
	if kind == "year" {
		fi, err := os.Stat(history)
		if err != nil {
			reply.Error = "Не удалось открыть журнал прослушиваний."
		} else {
			if s.latest.Year != year || s.input == nil || !sameFile(s.input, fi) {
				s.latest, err = readYear(history, year)
				if err == nil {
					s.input = fi
				} else {
					s.input = nil
				}
			}
			if err != nil {
				reply.Error = "Не удалось прочитать историю за год."
			} else {
				reply.Summary = &s.latest
				if s.latest.Plays > 0 {
					ticket := "save-" + number
					if err := writeAtomic(filepath.Join(s.actions, ticket), []byte(strconv.Itoa(s.serial[ticket]))); err != nil {
						return err
					}
				}
			}
		}
	} else if s.latest.Year != year || s.input == nil {
		reply.Error = "Откройте итоги этого года ещё раз."
	} else {
		result, err := exportYear(database, s.latest, map[string]string{"internal": "/contents", "external": "/contents_ext", "external1": "/contents_ext1"})
		reply.Playlist = &result
		if err != nil {
			reply.Error = fmt.Sprintf("Экспорт прерван. Записано треков: %d. Проверьте носитель и медиатеку.", result.Internal+result.Card)
		}
	}
	return publishReply(filepath.Join(s.directory, action+".json"), reply)
}
