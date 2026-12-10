package resolver

import (
	"database/sql"
	"testing"
)

func TestResolveUsesStorageAndFolderPath(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE object_body (object_id INTEGER PRIMARY KEY, parent_id INTEGER,
			filename TEXT, title TEXT, series_no INTEGER, artist_id INTEGER, album_id INTEGER);
		CREATE TABLE artists (id INTEGER PRIMARY KEY, value TEXT);
		CREATE TABLE albums (id INTEGER PRIMARY KEY, value TEXT);
		CREATE TABLE object_ext_int (object_id INTEGER, akey INTEGER, value INTEGER);
		INSERT INTO artists VALUES (1, 'Artist');
		INSERT INTO albums VALUES (1, 'Album');
		INSERT INTO object_body VALUES
			(1,0,'internal','internal',NULL,NULL,NULL),
			(2,0,'external','external',NULL,NULL,NULL),
			(3,1,'MUSIC','MUSIC',NULL,NULL,NULL),
			(4,2,'MUSIC','MUSIC',NULL,NULL,NULL),
			(5,3,'Live','Live',NULL,NULL,NULL),
			(6,4,'Live','Live',NULL,NULL,NULL),
			(7,5,'Song 1.flac','Internal song',1,1,1),
			(8,6,'Song 1.flac','SD song',1,1,NULL),
			(9,4,'Tagless.flac','',2,NULL,NULL);
		INSERT INTO object_ext_int VALUES (7,12,120000),(8,12,240000),(9,12,60000);
	`)
	if err != nil {
		t.Fatal(err)
	}
	r := DBResolver{db: db}
	for _, tc := range []struct {
		uri, title, artist string
		duration           uint
	}{
		{"/data/mnt/internal/MUSIC/Live/Song 1.flac", "Internal song", "Artist", 120},
		{"/data/mnt/external/MUSIC/Live/Song 1.flac", "SD song", "Artist", 240},
		{"file:///contents_ext/MUSIC/Live/Song%201.flac", "SD song", "Artist", 240},
		{"/contents_ext/MUSIC/Tagless.flac", "Tagless", "Unknown Artist", 60},
	} {
		content, err := r.Resolve(tc.uri)
		if err != nil {
			t.Errorf("%s: %v", tc.uri, err)
			continue
		}
		if content.Track != tc.title || content.Artist != tc.artist || content.Duration != tc.duration {
			t.Errorf("%s: unexpected metadata %+v", tc.uri, content)
		}
	}
	if _, err := r.Resolve("/mnt/MUSIC/Live/Song 1.flac"); err == nil {
		t.Error("ambiguous path unexpectedly resolved")
	}
}
