package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type score struct {
	Plays   int
	Seconds int64
}
type winner struct {
	Title, Detail string
	Plays         int
}
type recap struct {
	Year, Plays, Songs   int
	Seconds              int64
	Track, Artist, Album winner
	Top                  []tags `json:"-"`
}

func outranks(a, b score) bool {
	return a.Plays > b.Plays || a.Plays == b.Plays && a.Seconds > b.Seconds
}

func readYear(path string, year int) (recap, error) {
	result := recap{Year: year}
	f, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return result, err
	}
	if fi.Size() > 8<<20 {
		return result, fmt.Errorf("history exceeds 8 MiB")
	}
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	lo, hi := start.Unix(), start.AddDate(1, 0, 0).Unix()
	scores := make(map[tags]*score)
	byPrefix := make(map[string]*score)
	var ordered []tags
	scanner := bufio.NewScanner(io.LimitReader(f, fi.Size()))
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		prefix, length, stamp, ok := listenedFields(scanner.Bytes())
		if !ok {
			continue
		}
		ts, e := strconv.ParseInt(string(bytes.TrimSpace(stamp)), 10, 64)
		if e != nil || ts < lo || ts >= hi {
			continue
		}
		seconds, e := strconv.ParseInt(string(length), 10, 32)
		if e != nil || seconds < 1 {
			continue
		}
		s := byPrefix[string(prefix)]
		if s == nil {
			raw := string(prefix)
			key := diaryTags(raw, "Неизвестный артист")
			s = scores[key]
			if s == nil {
				s = &score{}
				scores[key] = s
				ordered = append(ordered, key)
			}
			byPrefix[raw] = s
		}
		s.Plays++
		s.Seconds += seconds
		result.Plays++
		result.Seconds += seconds
	}
	if err := scanner.Err(); err != nil {
		return result, err
	}
	result.Songs = len(ordered)
	artists := make(map[string]score)
	albums := make(map[[2]string]score)
	for _, k := range ordered {
		s := scores[k]
		artist := artists[k[0]]
		artists[k[0]] = score{artist.Plays + s.Plays, artist.Seconds + s.Seconds}
		id := [2]string{k[0], k[1]}
		album := albums[id]
		albums[id] = score{album.Plays + s.Plays, album.Seconds + s.Seconds}
	}
	// Ties after duration retain the first occurrence in this year's diary.
	var bestArtist, bestAlbum score
	for _, k := range ordered {
		if a := artists[k[0]]; outranks(a, bestArtist) {
			bestArtist = a
			result.Artist = winner{k[0], "", a.Plays}
		}
		if a := albums[[2]string{k[0], k[1]}]; outranks(a, bestAlbum) {
			bestAlbum = a
			result.Album = winner{k[1], k[0], a.Plays}
		}
	}
	// Keep only the best 25. Stable insertion bounds work and retained memory.
	for _, k := range ordered {
		pos := sort.Search(len(result.Top), func(i int) bool { return outranks(*scores[k], *scores[result.Top[i]]) })
		if pos == 25 {
			continue
		}
		if len(result.Top) < 25 {
			result.Top = append(result.Top, tags{})
		}
		copy(result.Top[pos+1:], result.Top[pos:])
		result.Top[pos] = k
	}
	if len(result.Top) > 0 {
		k := result.Top[0]
		result.Track = winner{k[2], k[0], scores[k].Plays}
	}
	return result, nil
}

type playlistResult struct {
	Internal, Card, Missing int
	Files                   []string
}
type libraryFile struct{ root, relative string }

func validPart(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\:\r\n\x00")
}

// Resolve only shortlisted files. Ambiguous tag triples cannot identify a recording.
func locate(ctx context.Context, db *sql.DB, top []tags, roots map[string]string) (map[tags]libraryFile, error) {
	ids := make(map[tags]int64, len(top))
	titles := make([]any, 0, len(top))
	for _, k := range top {
		ids[k] = 0
		titles = append(titles, k[2])
	}
	// Most library rows can be discarded by SQLite before joining names or
	// copying strings to Go. The extra cases preserve the logger's fallbacks.
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(titles)), ",")
	rows, err := db.QueryContext(ctx, `SELECT b.object_id,COALESCE(a.value,''),COALESCE(l.value,''),COALESCE(b.title,''),COALESCE(b.filename,'')
        FROM object_body b LEFT JOIN artists a ON a.id=b.artist_id LEFT JOIN albums l ON l.id=b.album_id
        WHERE b.media_type=1 AND (b.title IN (`+placeholders+`) OR b.title IS NULL OR b.title='' OR instr(b.title,char(9))>0)`, titles...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k tags
		var id int64
		var filename string
		if err := rows.Scan(&id, &k[0], &k[1], &k[2], &filename); err != nil {
			return nil, err
		}
		if k[0] == "" {
			k[0] = "Unknown Artist"
		}
		if k[1] == "" {
			k[1] = "Без альбома"
		}
		if k[2] == "" {
			k[2] = strings.TrimSuffix(filename, filepath.Ext(filename))
		}
		for j := range k {
			k[j] = strings.ReplaceAll(k[j], "\t", "")
		}
		candidates := []tags{k}
		if k[0] == "Unknown Artist" {
			candidates = append(candidates, tags{"Неизвестный артист", k[1], k[2]})
		}
		for _, key := range candidates {
			if prior, ok := ids[key]; ok {
				if prior != 0 {
					ids[key] = -1
				} else {
					ids[key] = id
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	found := make(map[tags]libraryFile)
	for _, k := range top {
		if ids[k] <= 0 {
			continue
		}
		tree, err := db.QueryContext(ctx, `WITH RECURSIVE tree(id,parent,name,depth) AS (
          SELECT object_id,parent_id,COALESCE(NULLIF(filename,''),title,''),0 FROM object_body WHERE object_id=?
          UNION ALL SELECT b.object_id,b.parent_id,COALESCE(NULLIF(b.filename,''),b.title,''),t.depth+1
          FROM object_body b JOIN tree t ON t.parent=b.object_id WHERE t.depth<64 AND t.parent>0)
          SELECT parent,name FROM tree ORDER BY depth DESC`, ids[k])
		if err != nil {
			return nil, err
		}
		var parts []string
		complete := false
		for tree.Next() {
			var parent int64
			var name string
			if err = tree.Scan(&parent, &name); err != nil {
				tree.Close()
				return nil, err
			}
			if len(parts) == 0 {
				complete = parent == 0
			}
			if !validPart(name) {
				complete = false
			}
			parts = append(parts, name)
		}
		err = tree.Err()
		tree.Close()
		if err != nil {
			return nil, err
		}
		if !complete || len(parts) < 3 || roots[parts[0]] == "" || !strings.EqualFold(parts[1], "MUSIC") {
			continue
		}
		rel := filepath.Join(parts[2:]...)
		music := filepath.Join(roots[parts[0]], parts[1])
		path := filepath.Join(music, rel)
		// Reject links outside MUSIC, including unexpected links in parent folders.
		base, e := filepath.EvalSymlinks(music)
		if e != nil {
			continue
		}
		actual, e := filepath.EvalSymlinks(path)
		if e != nil || actual != filepath.Join(base, rel) {
			continue
		}
		info, e := os.Stat(actual)
		if e == nil && info.Mode().IsRegular() {
			found[k] = libraryFile{music, filepath.ToSlash(rel)}
		}
	}
	return found, nil
}

func savePlaylist(music string, year int, tracks []string) (string, error) {
	var content strings.Builder
	content.WriteString("#EXTM3U\r\n")
	for _, track := range tracks {
		content.WriteString("./" + track + "\r\n")
	}
	data := []byte(content.String())
	hash := sha256.Sum256(data)
	name := fmt.Sprintf("Walkman Wrapped %d - %x.m3u", year, hash[:6])
	dest := filepath.Join(music, name)
	// An identical export reuses its file. Never replace an unrelated playlist.
	if fi, err := os.Lstat(dest); err == nil {
		if fi.Mode().IsRegular() && fi.Size() == int64(len(data)) {
			existing, err := os.ReadFile(dest)
			if err == nil && bytes.Equal(existing, data) {
				return name, nil
			}
		}
		return "", fmt.Errorf("playlist name already in use")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	// O_EXCL also protects a file created concurrently. Clean up short writes.
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(dest)
		return "", err
	}
	return name, nil
}

func exportYear(database string, r recap, roots map[string]string) (playlistResult, error) {
	var result playlistResult
	if len(r.Top) == 0 {
		return result, nil
	}
	p := filepath.ToSlash(database)
	if filepath.VolumeName(database) != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	uri := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(500)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return result, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	found, err := locate(ctx, db, r.Top, roots)
	if err != nil {
		return result, err
	}
	lists := make(map[string][]string)
	for _, k := range r.Top {
		if f, ok := found[k]; ok {
			lists[f.root] = append(lists[f.root], f.relative)
		} else {
			result.Missing++
		}
	}
	var dirs []string
	for dir := range lists {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		name, err := savePlaylist(dir, r.Year, lists[dir])
		if err != nil {
			return result, err
		}
		result.Files = append(result.Files, name)
		if filepath.Dir(dir) == roots["internal"] {
			result.Internal += len(lists[dir])
		} else {
			result.Card += len(lists[dir])
		}
	}
	return result, nil
}

type wrapReply struct {
	Serial   int
	Summary  *recap
	Playlist *playlistResult
	Error    string
}

func publishReply(path string, r wrapReply) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}
