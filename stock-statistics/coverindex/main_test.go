package main

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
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
	                         (2,'/data/mnt/external/MUSIC/file.flac',17,0);
	INSERT INTO object_body VALUES(1,1,1,'One',1,0,1),(2,1,2,'Two',0,2,1),(3,1,2,'Skip',2,0,1);`)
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
	open := func(name string) (*os.File, error) {
		if name == "/data/mnt/internal/MUSIC/file.mp3" || card && name == "/contents_ext/MUSIC/file.flac" {
			return os.Open(media)
		}
		return nil, os.ErrNotExist
	}
	output := filepath.Join(dir, "index.json")
	for _, card = range []bool{true, false, true} {
		if err := generate(path, history, output, open); err != nil {
			t.Fatal(err)
		}
		var result index
		b, err := os.ReadFile(output)
		if err != nil || json.Unmarshal(b, &result) != nil || len(result.Tracks) != 2 {
			t.Fatal(err, string(b))
		}
		for _, track := range result.Tracks {
			if track.ID == 3 || (track.Picture > 0) != (track.ID == 1 || card) {
				t.Fatal(track)
			}
		}
		for _, picture := range result.Pictures {
			raw, err := base64.StdEncoding.DecodeString(picture)
			if err != nil {
				t.Fatal(err)
			}
			im, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil || im.Bounds().Dx() != 64 || im.Bounds().Dy() != 64 {
				t.Fatal("bad thumbnail", err)
			}
		}
	}
	for _, s := range []source{
		{File: "/data/mnt/internal/../../etc/passwd"},
		{File: "/contents_ext/MUSIC/file.flac", Offset: -1},
		{File: "/contents_ext/MUSIC/file.flac", Size: maxBytes + 1},
		{File: "/contents_ext/MUSIC/file.flac", Offset: 17, Size: 4},
	} {
		if _, err := thumbnail(s, open); err == nil {
			t.Fatal("unsafe or truncated image accepted", s)
		}
	}
}
