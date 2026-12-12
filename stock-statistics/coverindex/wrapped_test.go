package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestYearAndPlaylist(t *testing.T) {
	dir := t.TempDir()
	history := filepath.Join(dir, "history")
	rows := "A\tRecord\tFirst\t1\t30\tL\t1767225600\nA\tRecord\tFirst\t1\t45\tL\t1798761599\nA\tRecord\tFirst\t1\t30\tS\t1767225601\nB\tOther\tКарта\t2\t60\tL\t1767225602\nB\tOther\tOther year\t3\t30\tL\t1798761600\nC\tUnknown\tMissing\t1\t20\tL\t1767225600\nD\tUnknown\tAmbiguous\t1\t20\tL\t1767225600\n"
	if err := os.WriteFile(history, []byte(rows), 0644); err != nil {
		t.Fatal(err)
	}
	year, err := readYear(history, 2026)
	if err != nil || year.Plays != 5 || year.Songs != 4 || year.Seconds != 175 || year.Track.Title != "First" || year.Artist.Title != "A" || year.Album.Title != "Record" {
		t.Fatal(year, err)
	}
	empty, err := readYear(history, 2024)
	if err != nil || empty.Plays != 0 {
		t.Fatal(empty, err)
	}
	database := filepath.Join(dir, "library.db")
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE object_body(object_id INTEGER PRIMARY KEY,parent_id INTEGER,filename TEXT,title TEXT,artist_id INTEGER,album_id INTEGER,media_type INTEGER);
    CREATE TABLE artists(id INTEGER PRIMARY KEY,value TEXT);CREATE TABLE albums(id INTEGER PRIMARY KEY,value TEXT);
    INSERT INTO artists VALUES(1,'A'),(2,'B'),(3,'D');INSERT INTO albums VALUES(1,'Record'),(2,'Other'),(3,'Unknown');
    INSERT INTO object_body VALUES(1,0,'internal',NULL,0,0,0),(2,0,'external',NULL,0,0,0),(3,1,'MUSIC',NULL,0,0,0),(4,2,'MUSIC',NULL,0,0,0),
    (5,3,'first.flac','First',1,1,1),(6,4,'Карта.flac','Карта',2,2,1),(7,3,'x','Ambiguous',3,3,1),(8,4,'y','Ambiguous',3,3,1);`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	roots := map[string]string{"internal": filepath.Join(dir, "internal"), "external": filepath.Join(dir, "external")}
	for drive, filename := range map[string]string{"internal": "first.flac", "external": "Карта.flac"} {
		music := filepath.Join(roots[drive], "MUSIC")
		if err := os.MkdirAll(music, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(music, filename), []byte("music"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		p, err := exportYear(database, year, roots)
		if err != nil || p.Internal != 1 || p.Card != 1 || p.Missing != 2 || len(p.Files) != 2 {
			t.Fatal(p, err)
		}
	}
	for drive, filename := range map[string]string{"internal": "first.flac", "external": "Карта.flac"} {
		matches, _ := filepath.Glob(filepath.Join(roots[drive], "MUSIC", "*.m3u"))
		if len(matches) != 1 {
			t.Fatal(matches)
		}
		data, err := os.ReadFile(matches[0])
		if err != nil || string(data) != "#EXTM3U\r\n./"+filename+"\r\n" {
			t.Fatal(string(data), err)
		}
	}
	internal, _ := filepath.Glob(filepath.Join(roots["internal"], "MUSIC", "*.m3u"))
	if err := os.WriteFile(internal[0], []byte("hand edited"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := exportYear(database, year, roots); err == nil {
		t.Fatal("overwrote a user's playlist")
	}
	for _, p := range []string{"..", "bad/path", "bad\\file", "bad\nname", "E:foo"} {
		if validPart(p) {
			t.Fatal(p)
		}
	}
}
func BenchmarkAnnual(b *testing.B) {
	var log strings.Builder
	for i := 0; i < 120000; i++ {
		fmt.Fprintf(&log, "Artist %d\tAlbum %d\tSong %d\t1\t250\tL\t1767225600\t\n", i%100, i%50, i%1500)
	}
	path := filepath.Join(b.TempDir(), "history")
	if err := os.WriteFile(path, []byte(log.String()), 0644); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, err := readYear(path, 2026)
		if err != nil || r.Songs != 1500 || r.Plays != 120000 || len(r.Top) != 25 {
			b.Fatal(r.Songs, r.Plays, err)
		}
	}
}
