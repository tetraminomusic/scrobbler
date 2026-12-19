package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibraryCovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE object_body(object_id,artist_id,album_id,title,othumb_id,mthumb_id,media_type);
	CREATE TABLE artists(id,value);
	CREATE TABLE albums(id,value);
	CREATE TABLE images(id,value,dataoffset,datasize);
	INSERT INTO artists VALUES(1,'Artist');
	INSERT INTO albums VALUES(1,'Internal'),(2,'Card');
	INSERT INTO images VALUES(1,'/data/mnt/internal/MUSIC/file.mp3',17,0),
	                         (2,'/data/mnt/external/MUSIC/file.flac',17,0),
	                         (3,'/data/mnt/internal/MUSIC/missing.jpg',0,0);
	INSERT INTO object_body VALUES(1,1,1,'One',3,1,1),(2,1,2,'Two',0,0,1),(3,1,2,'Skip',2,0,1);`)
	if err != nil {
		t.Fatal(err)
	}
	history := filepath.Join(dir, "history")
	data := "Artist\tInternal\tOne\t1\t70\tL\t1\nArtist\tCard\tTwo\t2\t80\tL\t2\nArtist\tCard\tSkip\t3\t90\tS\t3\n"
	if err := os.WriteFile(history, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	buf.Write(make([]byte, 17))
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	media := filepath.Join(dir, "media")
	if err := os.WriteFile(media, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	card := true
	opens := 0
	open := func(name string) (*os.File, error) {
		opens++
		if name == "/data/mnt/internal/MUSIC/file.mp3" || card && name == "/contents_ext/MUSIC/file.flac" {
			return os.Open(media)
		}
		return nil, os.ErrNotExist
	}
	var prior pictures
	var firstInternal os.FileInfo
	for _, card = range []bool{true, false, true} {
		opens = 0
		result, session, err := prepareIndex(path, history, dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Tracks) != 2 || opens != 0 {
			t.Fatal("indexing must not open audio files", result, opens)
		}
		for _, track := range result.Tracks {
			if track.ID == 0 || track.Picture == 0 {
				t.Fatal(track)
			}
			base := filepath.Join(session.dir, fmt.Sprint(track.Picture))
			if _, err := os.Stat(base + ".jpg"); !os.IsNotExist(err) {
				t.Fatal("image exists before demand", err)
			}
			if err := session.fetch(track.Picture, prior, open); err != nil {
				t.Fatal(err)
			}
			previousOpens := opens
			if err := session.fetch(track.Picture, prior, open); err != nil || opens != previousOpens {
				t.Fatal("a repeated request opened a file", err)
			}
			status, err := os.ReadFile(base + ".state")
			if err != nil {
				t.Fatal(err)
			}
			if track.Tags[2] == "Two" && !card {
				if string(status) != "none" {
					t.Fatal("missing card should complete with a fallback")
				}
				continue
			}
			if string(status) != "jpg" {
				t.Fatal("thumbnail missing", string(status))
			}
			path := base + ".jpg"
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			im, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil || im.Bounds().Dx() != 64 || im.Bounds().Dy() != 64 {
				t.Fatal("bad thumbnail", err)
			}
			if track.ID == 1 {
				stat, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if firstInternal != nil && !os.SameFile(stat, firstInternal) {
					t.Fatal("unchanged thumbnail should be linked from the previous generation")
				}
				firstInternal = stat
			}
		}
		prior = session.files
	}
	for _, s := range []source{
		{File: "/data/mnt/internal/../../etc/passwd"},
		{File: "/contents_ext/MUSIC/file.flac", Offset: -1},
		{File: "/contents_ext/MUSIC/file.flac", Size: maxBytes + 1},
		{File: "/contents_ext/MUSIC/file.flac", Offset: 17, Size: 4},
	} {
		if f, _, size, err := openImage(s, open); err == nil {
			_, err = thumbnail(io.NewSectionReader(f, s.Offset, size))
			f.Close()
			if err == nil {
				t.Fatal("unsafe or truncated image accepted", s)
			}
		}
	}
	if _, err := thumbnail(io.NewSectionReader(strings.NewReader("broken"), 0, 6)); err == nil {
		t.Fatal("corrupt image accepted")
	}
}
