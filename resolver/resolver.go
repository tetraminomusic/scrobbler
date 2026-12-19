package resolver

import (
	"database/sql"
	"fmt"
	"log/slog"
	_ "modernc.org/sqlite"
	"net/url"
	"path"
	"strings"
)

// The following fields comprise each line, and are tab (\t) separated (strip any tab characters from the data):
//
// - artist name
// - album name (optional)
// - track name
// - track position on album (optional)
// - song duration in seconds
// - rating (L if listened at least 50% or S if skipped)
// - unix timestamp when song started playing
// - MusicBrainz Track ID (optional)

type Content struct {
	Artist         string
	Album          string
	Track          string
	TrackNumber    string
	Duration       uint
	Rating         bool // true if listened more than 50% of duration
	StartedAt      int64
	MusicBrainzTID string
	PlaybackOutput string
	SampleRate     int
	Bitrate        int
	Channels       int
	BitDepth       int
	Attempted      bool
}

type DBContent struct {
	Artist      sql.NullString
	Album       sql.NullString
	Track       sql.NullString
	TrackNumber sql.NullString
	Duration    sql.NullInt32
}

var Skipped = "S"
var Listened = "L"

// Valid checks if fields required for scrobbler are filled
func (c *Content) Valid() bool {
	if c.Artist == "" || c.Track == "" || c.Duration == 0 || c.StartedAt == 0 {
		return false
	}

	return true
}

// produces scrobbler-compatible string
func (c *Content) String() string {
	rating := Skipped
	if c.Rating {
		rating = Listened
	}

	line := fmt.Sprintf("%s\t%s\t%s\t%s\t%d\t%s\t%d\t",
		strings.ReplaceAll(c.Artist, "\t", ""),
		strings.ReplaceAll(c.Album, "\t", ""),
		strings.ReplaceAll(c.Track, "\t", ""),
		strings.ReplaceAll(c.TrackNumber, "\t", ""),
		c.Duration,
		rating,
		c.StartedAt,
	)
	if c.PlaybackOutput == "wired" || c.PlaybackOutput == "bluetooth" {
		line += "\t" + c.PlaybackOutput
	}
	return line
}

type DBResolver struct {
	db *sql.DB
}

type Resolver interface {
	Resolve(string) (*Content, error)
}

func New() (*DBResolver, error) {
	r := &DBResolver{}
	var err error

	r.db, err = sql.Open("sqlite", "file:/db/MTPDB.dat?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("cannot open db: %w", err)
	}

	err = r.db.Ping()
	if err != nil {
		r.db.Close()
		return nil, fmt.Errorf("cannot ping db: %w", err)
	}

	return r, nil
}

func (r *DBResolver) GetFileParams(objectId int32, akey int) (int, error) {
	rows, err := r.db.Query("SELECT value from object_ext_int where object_id = :object_id and akey= :akey",
		sql.Named("object_id", objectId), sql.Named("akey", akey),
	)

	if err != nil {
		return 0, fmt.Errorf("cannot query db: %w", err)
	}
	defer rows.Close()

	var result sql.NullInt32
	for rows.Next() {
		if err = rows.Scan(&result); err != nil {
			return 0, fmt.Errorf("cannot scan: %w", err)
		}
	}

	return int(result.Int32), nil
}

// Sony records the same library tree under different mount paths.
func libraryPath(uri string) (string, string, string) {
	if strings.HasPrefix(uri, "file://") {
		if u, err := url.Parse(uri); err == nil && u.Host == "" {
			uri = u.Path
		}
	}
	uri = path.Clean(uri)
	for _, root := range []struct{ prefix, storage string }{
		{"/data/mnt/internal/", "internal"},
		{"/data/mnt/external/", "external"},
		{"/data/mnt/external1/", "external1"},
		{"/contents/", "internal"},
		{"/contents_ext/", "external"},
		{"/contents_ext1/", "external1"},
	} {
		if relative, ok := strings.CutPrefix(uri, root.prefix); ok {
			return root.storage, relative, uri
		}
	}
	return "", "", uri
}

// Resolve finds the exact path under the Sony library root when available.
func (r *DBResolver) Resolve(uri string) (*Content, error) {
	storage, relative, uri := libraryPath(uri)
	dir, filename := path.Split(uri)
	directory := path.Base(dir)

	rows, err := r.db.Query(`WITH RECURSIVE folders(track_id, parent_id, name, relative_path, depth) AS (
		SELECT ob.object_id, parent.parent_id,
			COALESCE(NULLIF(parent.filename, ''), parent.title), ob.filename, 0
		FROM object_body ob JOIN object_body parent ON parent.object_id = ob.parent_id
		WHERE ob.filename = :filename
		UNION ALL
		SELECT folders.track_id, parent.parent_id,
			COALESCE(NULLIF(parent.filename, ''), parent.title),
			folders.name || '/' || folders.relative_path, folders.depth + 1
		FROM folders JOIN object_body parent ON parent.object_id = folders.parent_id
		WHERE folders.depth < 64 AND folders.parent_id > 0
	)
	SELECT ob.object_id, a.value, alb.value, ob.title, ob.series_no, info.value
	FROM object_body ob
	LEFT JOIN artists a ON a.id = ob.artist_id
	LEFT JOIN albums alb ON alb.id = ob.album_id
	JOIN object_ext_int info ON info.object_id = ob.object_id AND info.akey = 12
	WHERE ob.object_id IN (
		SELECT track_id FROM folders
		WHERE (:storage <> '' AND parent_id = 0 AND name = :storage AND relative_path = :relative)
			OR (:storage = '' AND depth = 0 AND name = :directory)
	)
	LIMIT 2`,
		sql.Named("filename", filename), sql.Named("directory", directory),
		sql.Named("storage", storage), sql.Named("relative", relative),
	)

	if err != nil {
		return nil, fmt.Errorf("cannot query db: %w", err)
	}
	defer rows.Close()

	dbc := &DBContent{}
	var objectId sql.NullInt32

	for rows.Next() {
		if objectId.Valid {
			return nil, fmt.Errorf("ambiguous track: %q", uri)
		}
		if err = rows.Scan(&objectId, &dbc.Artist, &dbc.Album, &dbc.Track, &dbc.TrackNumber, &dbc.Duration); err != nil {
			return &Content{}, fmt.Errorf("cannot scan row: %w", err)
		}
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error: %w", err)
	}
	if !objectId.Valid {
		return nil, fmt.Errorf("track not found in Sony library: %q", uri)
	}

	c := &Content{}
	if dbc.Artist.Valid {
		c.Artist = dbc.Artist.String
	}
	if c.Artist == "" {
		c.Artist = "Unknown Artist"
	}

	if dbc.Duration.Valid && dbc.Duration.Int32 > 0 {
		c.Duration = uint(dbc.Duration.Int32) / 1000 // to seconds
	}

	if dbc.Track.Valid {
		c.Track = dbc.Track.String
	}
	if c.Track == "" {
		c.Track = strings.TrimSuffix(filename, path.Ext(filename))
	}

	if dbc.Album.Valid {
		c.Album = dbc.Album.String
	}

	if dbc.TrackNumber.Valid {
		c.TrackNumber = dbc.TrackNumber.String
	}

	if objectId.Valid {
		c.SampleRate, err = r.GetFileParams(objectId.Int32, 16)
		if err != nil {
			slog.Error("failed to get sample rate", "error", err.Error(), "object_id", objectId.Int32)
		}

		c.Bitrate, err = r.GetFileParams(objectId.Int32, 19)
		if err != nil {
			slog.Error("failed to get bitrate", "error", err.Error(), "object_id", objectId.Int32)
		}

		c.Channels, err = r.GetFileParams(objectId.Int32, 17)
		if err != nil {
			slog.Error("failed to get channels", "error", err.Error(), "object_id", objectId.Int32)
		}

		c.BitDepth, err = r.GetFileParams(objectId.Int32, 78)
		if err != nil {
			slog.Error("failed to get bit depth", "error", err.Error(), "object_id", objectId.Int32)
		}
	}

	c.Rating = false

	return c, nil
}
