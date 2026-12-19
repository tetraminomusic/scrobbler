// The statistics page opens "request" when it needs fresh artwork. Keep the
// database closed between requests, including during USB mass storage mode.
package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	maxBytes    = 4 << 20
	maxPictures = 384
	maxTracks   = 12000
)

type tags [3]string

type source struct {
	ID           uint32
	File         string
	Offset, Size int64
}

type match struct {
	Tags    tags   `json:"tags"`
	ID      uint32 `json:"id"`
	Picture int    `json:"picture"`
}

type index struct {
	Tracks    []match `json:"tracks"`
	Directory string  `json:"directory"`
}

type cachedPicture struct {
	file os.FileInfo
	path string
	size int
}

type pictures map[source]cachedPicture

type coverSession struct {
	dir     string
	sources [][]source
	done    map[int]bool
	files   pictures
	bytes   int
}

func played(path string) (map[tags]int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	wanted := make(map[tags]int)
	keys := make(map[string]tags)
	scanner := bufio.NewScanner(io.LimitReader(f, 8<<20))
	for scanner.Scan() {
		prefix, _, _, ok := listenedFields(scanner.Bytes())
		if !ok {
			continue
		}
		key, known := keys[string(prefix)]
		if !known {
			raw := string(prefix)
			key = diaryTags(raw, "Unknown Artist")
			keys[raw] = key
		}
		wanted[key]++
		if len(wanted) >= maxTracks {
			break
		}
	}
	return wanted, scanner.Err()
}

func lookup(ctx context.Context, database string, wanted map[tags]int) (map[tags]source, map[[2]string][]source, error) {
	if len(wanted) == 0 {
		return nil, nil, nil
	}
	dbPath := filepath.ToSlash(database)
	if filepath.VolumeName(database) != "" && !strings.HasPrefix(dbPath, "/") {
		dbPath = "/" + dbPath
	}
	uri := url.URL{Scheme: "file", Path: dbPath, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(500)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `
        SELECT b.object_id,COALESCE(a.value,''),COALESCE(l.value,''),b.title,
               COALESCE(m.value,''),COALESCE(m.dataoffset,0),COALESCE(m.datasize,0),
               COALESCE(o.value,''),COALESCE(o.dataoffset,0),COALESCE(o.datasize,0)
        FROM object_body b
        LEFT JOIN artists a ON a.id=b.artist_id
        LEFT JOIN albums l ON l.id=b.album_id
        LEFT JOIN images m ON m.id=b.mthumb_id
        LEFT JOIN images o ON o.id=b.othumb_id
        WHERE b.media_type=1 AND b.title<>'' AND b.object_id BETWEEN 1 AND 4294967295
        ORDER BY b.object_id`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	found := make(map[tags]source)
	albums := make(map[[2]string][]source)
	for key := range wanted {
		albums[albumKey(key)] = nil
	}
	for rows.Next() {
		var key tags
		var medium, original source
		if err := rows.Scan(&medium.ID, &key[0], &key[1], &key[2], &medium.File, &medium.Offset, &medium.Size,
			&original.File, &original.Offset, &original.Size); err != nil {
			return nil, nil, err
		}
		original.ID = medium.ID
		for i := range key {
			key[i] = strings.ReplaceAll(key[i], "\t", "")
		}
		if key[0] == "" {
			key[0] = "Unknown Artist"
		}
		if key[1] == "" {
			key[1] = "Без альбома"
		}
		if wanted[key] > 0 && found[key].ID == 0 {
			found[key] = source{ID: medium.ID}
		}
		album := albumKey(key)
		if candidates, known := albums[album]; known && len(candidates) < 6 {
			for _, cover := range []source{medium, original} {
				if len(candidates) >= 6 || !validCoverSource(cover) {
					continue
				}
				duplicate := false
				for _, prior := range candidates {
					if cover.File == prior.File && cover.Offset == prior.Offset && cover.Size == prior.Size {
						duplicate = true
						break
					}
				}
				if !duplicate {
					candidates = append(candidates, cover)
				}
			}
			albums[album] = candidates
		}
	}
	return found, albums, rows.Err()
}

func validCoverSource(s source) bool {
	return len(mediaPaths(s.File)) > 0 && s.Offset >= 0 && s.Size >= 0 && s.Size <= maxBytes
}

// Only use Sony's media roots. Images may be embedded in the track or in a
// separate file. Sony supplies the byte range for the embedded image.
func mediaPaths(name string) []string {
	name = filepath.ToSlash(filepath.Clean(name))
	for _, pair := range [][2]string{
		{"/data/mnt/internal/", "/contents/"},
		{"/data/mnt/external/", "/contents_ext/"},
		{"/data/mnt/external1/", "/contents_ext1/"},
	} {
		for _, prefix := range pair {
			if rel, ok := strings.CutPrefix(name, prefix); ok && rel != "" {
				return []string{pair[0] + rel, pair[1] + rel}
			}
		}
	}
	return nil
}

func openImage(s source, open func(string) (*os.File, error)) (*os.File, os.FileInfo, int64, error) {
	if s.Offset < 0 || s.Size < 0 || s.Size > maxBytes {
		return nil, nil, 0, fmt.Errorf("invalid image range")
	}
	var file *os.File
	for _, name := range mediaPaths(s.File) {
		f, err := open(name)
		if err == nil {
			file = f
			break
		}
	}
	if file == nil {
		return nil, nil, 0, os.ErrNotExist
	}
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || s.Offset >= stat.Size() {
		file.Close()
		return nil, nil, 0, fmt.Errorf("unavailable image")
	}
	if s.Size == 0 {
		s.Size = stat.Size() - s.Offset
	}
	if s.Size > maxBytes || s.Size > stat.Size()-s.Offset {
		file.Close()
		return nil, nil, 0, fmt.Errorf("image too large or truncated")
	}
	return file, stat, s.Size, nil
}

func thumbnail(reader *io.SectionReader) ([]byte, error) {
	config, _, err := image.DecodeConfig(reader)
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 4000000/config.Height {
		return nil, fmt.Errorf("unsupported image dimensions")
	}
	if _, err = reader.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(reader)
	if err != nil {
		return nil, err
	}
	const side = 64
	small := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			small.Set(x, y, img.At(x*config.Width/side, y*config.Height/side))
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, small, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func albumKey(key tags) [2]string {
	if key[1] == "Без альбома" {
		return [2]string{key[0], key[1] + "\x00" + key[2]}
	}
	return [2]string{key[0], key[1]}
}

func preparePicture(s source, path string, remaining int, previous pictures, open func(string) (*os.File, error)) (cachedPicture, error) {
	file, stat, size, err := openImage(s, open)
	if err != nil {
		return cachedPicture{}, err
	}
	defer file.Close()
	if old, ok := previous[s]; ok && old.size <= remaining && sameFile(old.file, stat) {
		if err := os.Link(old.path, path); err == nil {
			return cachedPicture{stat, path, old.size}, nil
		}
	}
	data, err := thumbnail(io.NewSectionReader(file, s.Offset, size))
	if err != nil {
		return cachedPicture{}, err
	}
	if len(data) > remaining {
		return cachedPicture{}, fmt.Errorf("thumbnail exceeds remaining budget")
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return cachedPicture{}, err
	}
	if err := os.Chmod(path, 0644); err != nil {
		return cachedPicture{}, err
	}
	return cachedPicture{stat, path, len(data)}, nil
}

func sameFile(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func prepareIndex(db, history, directory string) (index, *coverSession, error) {
	wanted, err := played(history)
	if err != nil {
		return index{}, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	found, candidates, err := lookup(ctx, db, wanted)
	if err != nil {
		return index{}, nil, err
	}
	dir, err := os.MkdirTemp(directory, "covers-")
	if err != nil {
		return index{}, nil, err
	}
	committed := false
	defer func() {
		if !committed {
			os.RemoveAll(dir)
		}
	}()
	if err := os.Chmod(dir, 0755); err != nil {
		return index{}, nil, err
	}
	requests := filepath.Join(dir, "requests")
	if err := os.Mkdir(requests, 0755); err != nil {
		return index{}, nil, err
	}
	if err := os.Chmod(requests, 0755); err != nil {
		return index{}, nil, err
	}
	result := index{Tracks: []match{}, Directory: filepath.Base(dir)}
	albums := make(map[[2]string]int)
	session := &coverSession{dir: dir, done: make(map[int]bool), files: make(pictures)}
	keys := make([]tags, 0, len(found))
	for key := range found {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if wanted[keys[i]] != wanted[keys[j]] {
			return wanted[keys[i]] > wanted[keys[j]]
		}
		return found[keys[i]].ID < found[keys[j]].ID
	})
	for _, key := range keys {
		album := albumKey(key)
		if len(candidates[album]) == 0 {
			continue
		}
		picture := albums[album]
		if picture == 0 {
			if len(session.sources) >= maxPictures {
				continue
			}
			picture = len(session.sources) + 1
			path := filepath.Join(requests, strconv.Itoa(picture))
			// A zero-length trigger reserves no data blocks in tmpfs.
			if err := os.WriteFile(path, nil, 0644); err != nil {
				return index{}, nil, err
			}
			if err := os.Chmod(path, 0644); err != nil {
				return index{}, nil, err
			}
			session.sources = append(session.sources, candidates[album])
			albums[album] = picture
		}
	}
	for _, key := range keys {
		album := albumKey(key)
		id := found[key].ID
		if len(candidates[album]) > 0 {
			id = candidates[album][0].ID
		}
		result.Tracks = append(result.Tracks, match{key, id, albums[album]})
	}
	committed = true
	return result, session, nil
}

func (s *coverSession) fetch(number int, previous pictures, open func(string) (*os.File, error)) error {
	if number < 1 || number > len(s.sources) || s.done[number] {
		return nil
	}
	base := filepath.Join(s.dir, strconv.Itoa(number))
	result := "none"
	for _, source := range s.sources[number-1] {
		if s.bytes >= 2<<20 {
			break
		}
		file, err := preparePicture(source, base+".jpg", (2<<20)-s.bytes, previous, open)
		if err == nil {
			s.files[source] = file
			s.bytes += file.size
			result = "jpg"
			break
		}
		_ = os.Remove(base + ".jpg")
	}
	if err := writeAtomic(base+".state", []byte(result)); err != nil {
		return err
	}
	s.done[number] = true
	return nil
}

func writeIndex(output string, result index) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if len(data) > maxBytes {
		return fmt.Errorf("index exceeds limit")
	}
	return writeAtomic(output, data)
}

func writeAtomic(output string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(output), ".covers-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Chmod(0644); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), output)
}
